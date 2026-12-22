// Package files keeps uploaded files on disk, named after the id of their item:
// "12" is complete, "12.part" is still being uploaded, "12.thumb" is a preview.
package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrOffset means the data does not continue the file; the right offset is returned with it.
	ErrOffset = errors.New("upload out of step")
	// ErrBusy means an earlier request is still writing and does not end.
	ErrBusy = errors.New("upload busy")
)

type writer struct {
	stop func()
	done chan struct{}
}

// Store is the folder with the files.
type Store struct {
	dir     string
	mu      sync.Mutex
	writers map[int64]*writer
}

// Open creates the folder when needed.
func Open(dir string) (*Store, error) {
	return &Store{dir: dir, writers: map[int64]*writer{}}, os.MkdirAll(dir, 0o755)
}

// Dir is the folder with the files.
func (s *Store) Dir() string { return s.dir }

// Path of a complete file.
func (s *Store) Path(id int64) string { return filepath.Join(s.dir, strconv.FormatInt(id, 10)) }

func (s *Store) part(id int64) string { return s.Path(id) + ".part" }

// ThumbPath of the preview.
func (s *Store) ThumbPath(id int64) string { return s.Path(id) + ".thumb" }

// Create prepares an empty upload.
func (s *Store) Create(id int64) error {
	f, err := os.OpenFile(s.part(id), os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// Received is how much of an upload has arrived.
func (s *Store) Received(id int64) int64 {
	for _, p := range []string{s.part(id), s.Path(id)} {
		if info, err := os.Stat(p); err == nil {
			return info.Size()
		}
	}
	return 0
}

// Idle is how long ago an upload last grew. A missing file counts as idle forever.
func (s *Store) Idle(id int64) time.Duration {
	info, err := os.Stat(s.part(id))
	if err != nil {
		if _, err := os.Stat(s.Path(id)); err == nil {
			return 0 // complete, only not marked yet
		}
		return 1 << 62
	}
	return time.Since(info.ModTime())
}

// Writing reports whether a request is writing to the upload right now.
func (s *Store) Writing(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writers[id] != nil
}

// lock lets one request write at a time. A newer request ends an older one: after a lost
// connection the old one would otherwise wait for data that never comes.
func (s *Store) lock(id int64, stop func()) (unlock func(), err error) {
	deadline := time.After(5 * time.Second)
	for {
		s.mu.Lock()
		old := s.writers[id]
		if old == nil {
			w := &writer{stop: stop, done: make(chan struct{})}
			s.writers[id] = w
			s.mu.Unlock()
			return func() {
				s.mu.Lock()
				delete(s.writers, id)
				s.mu.Unlock()
				close(w.done)
			}, nil
		}
		s.mu.Unlock()
		old.stop()
		select {
		case <-old.done:
		case <-deadline:
			return nil, ErrBusy
		}
	}
}

// Append adds body to an upload of the given total size, moves the file into place when it
// is complete, and returns how much has arrived. What came in before an error is kept.
// stop must make a pending read of body fail; progress is called about once a second.
func (s *Store) Append(id, offset, size int64, body io.Reader, stop func(), progress func(received int64)) (int64, error) {
	unlock, err := s.lock(id, stop)
	if err != nil {
		return offset, err
	}
	defer unlock()

	f, err := os.OpenFile(s.part(id), os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, os.ErrNotExist) {
		if info, statErr := os.Stat(s.Path(id)); statErr == nil && info.Size() == size {
			return size, nil // completed by an earlier request whose answer got lost
		}
	}
	if err != nil {
		return offset, err
	}
	received, err := s.copy(f, offset, size, body, progress)
	if err == nil && received == size {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && received == size {
		err = os.Rename(s.part(id), s.Path(id))
	}
	return received, err
}

func (s *Store) copy(f *os.File, offset, size int64, body io.Reader, progress func(int64)) (int64, error) {
	info, err := f.Stat()
	if err != nil {
		return offset, err
	}
	received := info.Size()
	if received != offset {
		return received, ErrOffset
	}
	buf := make([]byte, 256<<10)
	last := time.Now()
	for {
		n, readErr := body.Read(buf)
		if received+int64(n) > size {
			return received, errors.New("more data than announced")
		}
		if n > 0 {
			w, err := f.Write(buf[:n])
			received += int64(w)
			if err != nil {
				return received, err
			}
		}
		if time.Since(last) > time.Second {
			last = time.Now()
			progress(received)
		}
		if readErr == io.EOF {
			return received, nil
		}
		if readErr != nil {
			return received, readErr
		}
	}
}

// Remove deletes everything that belongs to an item, and ends a running upload.
func (s *Store) Remove(id int64) {
	s.mu.Lock()
	w := s.writers[id]
	s.mu.Unlock()
	if w != nil {
		w.stop()
		select {
		case <-w.done:
		case <-time.After(5 * time.Second):
		}
	}
	for _, p := range []string{s.part(id), s.Path(id), s.ThumbPath(id)} {
		_ = os.Remove(p)
	}
}

// RemoveOrphans deletes files older than age whose item does not exist.
func (s *Store) RemoveOrphans(age time.Duration, exists func(int64) (bool, error)) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name, _, _ := strings.Cut(e.Name(), ".")
		id, err := strconv.ParseInt(name, 10, 64)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < age {
			continue
		}
		if known, err := exists(id); err == nil && !known {
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}

// Used is the space all files take.
func (s *Store) Used() (n int64) {
	entries, _ := os.ReadDir(s.dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			n += info.Size()
		}
	}
	return n
}
