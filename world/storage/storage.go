package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	leveldbStorage "github.com/df-mc/goleveldb/leveldb/storage"
	"github.com/spf13/afero"
)

var errReadOnly = errors.New("leveldb/storage: storage is read-only")

const logSizeThreshold = 1024 * 1024

// Open opens a LevelDB storage backed by the given afero file system.
func Open(fs afero.Fs, path string, readOnly bool) (leveldbStorage.Storage, error) {
	if fs == nil {
		fs = afero.NewOsFs()
	}
	if fi, err := fs.Stat(path); err == nil {
		if !fi.IsDir() {
			return nil, fmt.Errorf("leveldb/storage: open %s: not a directory", path)
		}
	} else if os.IsNotExist(err) && !readOnly {
		if err := fs.MkdirAll(path, 0755); err != nil {
			return nil, err
		}
	} else {
		return nil, err
	}

	var (
		logw    afero.File
		logSize int64
		err     error
	)
	if !readOnly {
		logw, err = fs.OpenFile(filepath.Join(path, "LOG"), os.O_WRONLY|os.O_CREATE, 0644)
		if err != nil {
			return nil, err
		}
		logSize, err = logw.Seek(0, io.SeekEnd)
		if err != nil {
			_ = logw.Close()
			return nil, err
		}
	}

	return &aferoStorage{
		fs:       fs,
		path:     path,
		readOnly: readOnly,
		logw:     logw,
		logSize:  logSize,
	}, nil
}

type aferoStorage struct {
	fs       afero.Fs
	path     string
	readOnly bool

	mu      sync.Mutex
	slock   *storageLock
	logw    afero.File
	logSize int64
	buf     []byte
	open    int
	day     int
	closed  bool
}

type storageLock struct {
	storage *aferoStorage
}

func (lock *storageLock) Unlock() {
	if lock.storage == nil {
		return
	}
	lock.storage.mu.Lock()
	defer lock.storage.mu.Unlock()
	if lock.storage.slock == lock {
		lock.storage.slock = nil
	}
}

func (s *aferoStorage) Lock() (leveldbStorage.Locker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, leveldbStorage.ErrClosed
	}
	if s.readOnly {
		return &storageLock{}, nil
	}
	if s.slock != nil {
		return nil, leveldbStorage.ErrLocked
	}
	s.slock = &storageLock{storage: s}
	return s.slock, nil
}

func (s *aferoStorage) Log(str string) {
	if s.readOnly {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.log(time.Now(), str)
}

func (s *aferoStorage) log(t time.Time, str string) {
	if s.logSize > logSizeThreshold {
		_ = s.logw.Close()
		s.logw = nil
		s.logSize = 0
		_ = s.fs.Rename(filepath.Join(s.path, "LOG"), filepath.Join(s.path, "LOG.old"))
	}
	if s.logw == nil {
		var err error
		s.logw, err = s.fs.OpenFile(filepath.Join(s.path, "LOG"), os.O_WRONLY|os.O_CREATE, 0644)
		if err != nil {
			return
		}
		s.day = 0
	}
	if s.day != t.Day() {
		s.day = t.Day()
		_, _ = s.logw.Write([]byte("=============== " + t.Format("Jan 2, 2006 (MST)") + " ===============\n"))
	}
	s.buf = appendTime(s.buf[:0], t)
	s.buf = append(s.buf, []byte(str)...)
	s.buf = append(s.buf, '\n')
	n, _ := s.logw.Write(s.buf)
	s.logSize += int64(n)
}

func (s *aferoStorage) SetMeta(fd leveldbStorage.FileDesc) error {
	if !leveldbStorage.FileDescOk(fd) {
		return leveldbStorage.ErrInvalidFile
	}
	if s.readOnly {
		return errReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return leveldbStorage.ErrClosed
	}
	return s.setMeta(fd)
}

func (s *aferoStorage) setMeta(fd leveldbStorage.FileDesc) error {
	content := genName(fd) + "\n"
	currentPath := filepath.Join(s.path, "CURRENT")
	if _, err := s.fs.Stat(currentPath); err == nil {
		b, err := afero.ReadFile(s.fs, currentPath)
		if err != nil {
			s.log(time.Now(), fmt.Sprintf("backup CURRENT: %v", err))
			return err
		}
		if string(b) == content {
			return nil
		}
		if err := writeFileSynced(s.fs, currentPath+".bak", b, 0644); err != nil {
			s.log(time.Now(), fmt.Sprintf("backup CURRENT: %v", err))
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	path := fmt.Sprintf("%s.%d", currentPath, fd.Num)
	if err := writeFileSynced(s.fs, path, []byte(content), 0644); err != nil {
		s.log(time.Now(), fmt.Sprintf("create CURRENT.%d: %v", fd.Num, err))
		return err
	}
	if err := s.fs.Rename(path, currentPath); err != nil {
		s.log(time.Now(), fmt.Sprintf("rename CURRENT.%d: %v", fd.Num, err))
		return err
	}
	return nil
}

func (s *aferoStorage) GetMeta() (leveldbStorage.FileDesc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return leveldbStorage.FileDesc{}, leveldbStorage.ErrClosed
	}
	names, err := readDirNames(s.fs, s.path)
	if err != nil {
		return leveldbStorage.FileDesc{}, err
	}

	type currentFile struct {
		name string
		fd   leveldbStorage.FileDesc
	}
	tryCurrent := func(name string) (*currentFile, error) {
		b, err := afero.ReadFile(s.fs, filepath.Join(s.path, name))
		if err != nil {
			if os.IsNotExist(err) {
				err = os.ErrNotExist
			}
			return nil, err
		}
		var fd leveldbStorage.FileDesc
		if len(b) < 1 || b[len(b)-1] != '\n' || !parseNamePtr(string(b[:len(b)-1]), &fd) {
			s.log(time.Now(), fmt.Sprintf("%s: corrupted content: %q", name, b))
			return nil, &leveldbStorage.ErrCorrupted{
				Err: errors.New("leveldb/storage: corrupted or incomplete CURRENT file"),
			}
		}
		if _, err := s.fs.Stat(filepath.Join(s.path, genName(fd))); err != nil {
			if os.IsNotExist(err) {
				s.log(time.Now(), fmt.Sprintf("%s: missing target file: %s", name, fd))
				err = os.ErrNotExist
			}
			return nil, err
		}
		return &currentFile{name: name, fd: fd}, nil
	}
	tryCurrents := func(names []string) (*currentFile, error) {
		var (
			cur     *currentFile
			lastErr error
		)
		for _, name := range names {
			var err error
			cur, err = tryCurrent(name)
			if err == nil {
				break
			}
			if err == os.ErrNotExist {
				continue
			}
			if _, ok := err.(*leveldbStorage.ErrCorrupted); ok {
				lastErr = err
				continue
			}
			return nil, err
		}
		if cur == nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, os.ErrNotExist
		}
		return cur, nil
	}

	var nums []int64
	for _, name := range names {
		if strings.HasPrefix(name, "CURRENT.") && name != "CURRENT.bak" {
			i, err := strconv.ParseInt(name[8:], 10, 64)
			if err == nil {
				nums = append(nums, i)
			}
		}
	}

	var (
		pendCur   *currentFile
		pendErr   = os.ErrNotExist
		pendNames []string
	)
	if len(nums) > 0 {
		sort.Slice(nums, func(i, j int) bool { return nums[i] > nums[j] })
		pendNames = make([]string, len(nums))
		for i, num := range nums {
			pendNames[i] = fmt.Sprintf("CURRENT.%d", num)
		}
		pendCur, pendErr = tryCurrents(pendNames)
		if pendErr != nil && pendErr != os.ErrNotExist && !isCorrupted(pendErr) {
			return leveldbStorage.FileDesc{}, pendErr
		}
	}

	curCur, curErr := tryCurrents([]string{"CURRENT", "CURRENT.bak"})
	if curErr != nil && curErr != os.ErrNotExist && !isCorrupted(curErr) {
		return leveldbStorage.FileDesc{}, curErr
	}
	if pendCur != nil && (curCur == nil || pendCur.fd.Num > curCur.fd.Num) {
		curCur = pendCur
	}
	if curCur != nil {
		if !s.readOnly && (curCur.name != "CURRENT" || len(pendNames) != 0) {
			if err := s.setMeta(curCur.fd); err == nil {
				for _, name := range pendNames {
					if err := s.fs.Remove(filepath.Join(s.path, name)); err != nil {
						s.log(time.Now(), fmt.Sprintf("remove %s: %v", name, err))
					}
				}
			}
		}
		return curCur.fd, nil
	}
	if isCorrupted(pendErr) {
		return leveldbStorage.FileDesc{}, pendErr
	}
	return leveldbStorage.FileDesc{}, curErr
}

func (s *aferoStorage) List(ft leveldbStorage.FileType) ([]leveldbStorage.FileDesc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, leveldbStorage.ErrClosed
	}
	names, err := readDirNames(s.fs, s.path)
	if err != nil {
		return nil, err
	}
	fds := make([]leveldbStorage.FileDesc, 0)
	for _, name := range names {
		if fd, ok := parseName(name); ok && fd.Type&ft != 0 {
			fds = append(fds, fd)
		}
	}
	return fds, nil
}

func (s *aferoStorage) Open(fd leveldbStorage.FileDesc) (leveldbStorage.Reader, error) {
	if !leveldbStorage.FileDescOk(fd) {
		return nil, leveldbStorage.ErrInvalidFile
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, leveldbStorage.ErrClosed
	}
	f, err := s.fs.OpenFile(filepath.Join(s.path, genName(fd)), os.O_RDONLY, 0)
	if err != nil {
		if hasOldName(fd) && os.IsNotExist(err) {
			f, err = s.fs.OpenFile(filepath.Join(s.path, genOldName(fd)), os.O_RDONLY, 0)
			if err == nil {
				goto ok
			}
		}
		return nil, err
	}
ok:
	s.open++
	return &fileWrap{File: f, storage: s, fd: fd}, nil
}

func (s *aferoStorage) Create(fd leveldbStorage.FileDesc) (leveldbStorage.Writer, error) {
	if !leveldbStorage.FileDescOk(fd) {
		return nil, leveldbStorage.ErrInvalidFile
	}
	if s.readOnly {
		return nil, errReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, leveldbStorage.ErrClosed
	}
	f, err := s.fs.OpenFile(filepath.Join(s.path, genName(fd)), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return nil, err
	}
	s.open++
	return &fileWrap{File: f, storage: s, fd: fd}, nil
}

func (s *aferoStorage) Remove(fd leveldbStorage.FileDesc) error {
	if !leveldbStorage.FileDescOk(fd) {
		return leveldbStorage.ErrInvalidFile
	}
	if s.readOnly {
		return errReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return leveldbStorage.ErrClosed
	}
	err := s.fs.Remove(filepath.Join(s.path, genName(fd)))
	if err != nil {
		if hasOldName(fd) && os.IsNotExist(err) {
			if e1 := s.fs.Remove(filepath.Join(s.path, genOldName(fd))); !os.IsNotExist(e1) {
				s.log(time.Now(), fmt.Sprintf("remove %s: %v (old name)", fd, err))
				err = e1
			}
		} else {
			s.log(time.Now(), fmt.Sprintf("remove %s: %v", fd, err))
		}
	}
	return err
}

func (s *aferoStorage) Rename(oldfd, newfd leveldbStorage.FileDesc) error {
	if !leveldbStorage.FileDescOk(oldfd) || !leveldbStorage.FileDescOk(newfd) {
		return leveldbStorage.ErrInvalidFile
	}
	if oldfd == newfd {
		return nil
	}
	if s.readOnly {
		return errReadOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return leveldbStorage.ErrClosed
	}
	return s.fs.Rename(filepath.Join(s.path, genName(oldfd)), filepath.Join(s.path, genName(newfd)))
}

func (s *aferoStorage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return leveldbStorage.ErrClosed
	}
	if s.open > 0 {
		s.log(time.Now(), fmt.Sprintf("close: warning, %d files still open", s.open))
	}
	s.closed = true
	if s.logw != nil {
		return s.logw.Close()
	}
	return nil
}

type fileWrap struct {
	afero.File
	storage *aferoStorage
	fd      leveldbStorage.FileDesc
	closed  bool
}

func (fw *fileWrap) Sync() error {
	return fw.File.Sync()
}

func (fw *fileWrap) Close() error {
	fw.storage.mu.Lock()
	defer fw.storage.mu.Unlock()
	if fw.closed {
		return leveldbStorage.ErrClosed
	}
	fw.closed = true
	fw.storage.open--
	err := fw.File.Close()
	if err != nil {
		fw.storage.log(time.Now(), fmt.Sprintf("close %s: %v", fw.fd, err))
	}
	return err
}

func writeFileSynced(fs afero.Fs, name string, data []byte, perm os.FileMode) error {
	f, err := fs.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	n, err := f.Write(data)
	if err == nil && n < len(data) {
		err = io.ErrShortWrite
	}
	if err1 := f.Sync(); err == nil {
		err = err1
	}
	if err1 := f.Close(); err == nil {
		err = err1
	}
	return err
}

func readDirNames(fs afero.Fs, path string) ([]string, error) {
	dir, err := fs.Open(path)
	if err != nil {
		return nil, err
	}
	names, err := dir.Readdirnames(0)
	if closeErr := dir.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	return names, err
}

func isCorrupted(err error) bool {
	_, ok := err.(*leveldbStorage.ErrCorrupted)
	return ok
}

func appendTime(buf []byte, t time.Time) []byte {
	hour, min, sec := t.Clock()
	buf = appendInt(buf, hour, 2)
	buf = append(buf, ':')
	buf = appendInt(buf, min, 2)
	buf = append(buf, ':')
	buf = appendInt(buf, sec, 2)
	buf = append(buf, '.')
	buf = appendInt(buf, t.Nanosecond()/1e3, 6)
	buf = append(buf, ' ')
	return buf
}

func appendInt(buf []byte, i int, width int) []byte {
	u := uint(i)
	if u == 0 && width <= 1 {
		return append(buf, '0')
	}
	var b [32]byte
	pos := len(b)
	for ; u > 0 || width > 0; u /= 10 {
		pos--
		width--
		b[pos] = byte(u%10) + '0'
	}
	return append(buf, b[pos:]...)
}

func genName(fd leveldbStorage.FileDesc) string {
	switch fd.Type {
	case leveldbStorage.TypeManifest:
		return fmt.Sprintf("MANIFEST-%06d", fd.Num)
	case leveldbStorage.TypeJournal:
		return fmt.Sprintf("%06d.log", fd.Num)
	case leveldbStorage.TypeTable:
		return fmt.Sprintf("%06d.ldb", fd.Num)
	case leveldbStorage.TypeTemp:
		return fmt.Sprintf("%06d.tmp", fd.Num)
	default:
		panic("invalid file type")
	}
}

func hasOldName(fd leveldbStorage.FileDesc) bool {
	return fd.Type == leveldbStorage.TypeTable
}

func genOldName(fd leveldbStorage.FileDesc) string {
	if fd.Type == leveldbStorage.TypeTable {
		return fmt.Sprintf("%06d.sst", fd.Num)
	}
	return genName(fd)
}

func parseName(name string) (leveldbStorage.FileDesc, bool) {
	var fd leveldbStorage.FileDesc
	var tail string
	_, err := fmt.Sscanf(name, "%d.%s", &fd.Num, &tail)
	if err == nil {
		switch tail {
		case "log":
			fd.Type = leveldbStorage.TypeJournal
		case "ldb", "sst":
			fd.Type = leveldbStorage.TypeTable
		case "tmp":
			fd.Type = leveldbStorage.TypeTemp
		default:
			return fd, false
		}
		return fd, true
	}
	n, _ := fmt.Sscanf(name, "MANIFEST-%d%s", &fd.Num, &tail)
	if n == 1 {
		fd.Type = leveldbStorage.TypeManifest
		return fd, true
	}
	return fd, false
}

func parseNamePtr(name string, fd *leveldbStorage.FileDesc) bool {
	parsed, ok := parseName(name)
	if fd != nil {
		*fd = parsed
	}
	return ok
}
