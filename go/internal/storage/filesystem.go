package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// FileSystem is Shrine::Storage::FileSystem: files under a directory.
type FileSystem struct {
	Dir string
}

// NewFileSystem returns the file system storage of SHRINE_STORAGE_DIR, with
// "upload" (store) and "upload_cache" (cache) subdirectories.
func NewFileSystem(dir string) (*Storage, error) {
	s := &Storage{Kind: "file_system"}
	for key, sub := range map[string]string{Store: "upload", Cache: "upload_cache"} {
		d := filepath.Join(dir, sub)
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, fmt.Errorf("storage directory: %w", err)
		}
		if key == Store {
			s.StoreBackend = &FileSystem{Dir: d}
		} else {
			s.CacheBackend = &FileSystem{Dir: d}
		}
	}
	return s, nil
}

func (f *FileSystem) path(id string) (string, error) {
	if !ValidID(id) {
		return "", ErrInvalidID
	}
	return filepath.Join(f.Dir, id), nil
}

// Put implements Backend.
func (f *FileSystem) Put(_ context.Context, id string, r io.Reader, _ int64, _ string) error {
	p, err := f.path(id)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.Dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("put %s: %w", id, err)
	}
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return fmt.Errorf("put %s: %w", id, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("put %s: %w", id, err)
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("put %s: %w", id, err)
	}
	return nil
}

// Open implements Backend.
func (f *FileSystem) Open(_ context.Context, id string) (io.ReadCloser, error) {
	p, err := f.path(id)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return file, err
}

// Exists implements Backend.
func (f *FileSystem) Exists(_ context.Context, id string) (bool, error) {
	p, err := f.path(id)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Delete implements Backend.
func (f *FileSystem) Delete(_ context.Context, id string) error {
	p, err := f.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", id, err)
	}
	return nil
}

// URL implements Backend: file system files have no public URL; downloads
// are streamed by GET /download/:id.
func (f *FileSystem) URL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
