// Package storage is the Go equivalent of the Shrine setup of the Rails
// application (config/initializers/shrine.rb, FileUploader,
// lib/ext/shrine): uploaded files go to a temporary "cache" storage and are
// promoted to the permanent "store" storage when a submission is finalized.
//
// The file information saved in the uploads.file_data column keeps the JSON
// shape Shrine writes ({"id","storage","metadata":{"filename","size",
// "mime_type"}}).
//
// Storage ids are 32 random hex digits plus a sanitized extension, so the
// client's file name never becomes a storage path; the original name is
// kept only in metadata.filename.
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// Storage keys (Shrine.storages).
const (
	Cache = "cache"
	Store = "store"
)

// ErrNotFound is returned for a missing stored file.
var ErrNotFound = errors.New("file not found in storage")

// ErrInvalidID is returned for a storage id that is not a generated
// location (path traversal protection).
var ErrInvalidID = errors.New("invalid storage id")

// Metadata is the Shrine file metadata.
type Metadata struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
}

// FileData is a Shrine UploadedFile#data.
type FileData struct {
	ID       string   `json:"id"`
	Storage  string   `json:"storage"`
	Metadata Metadata `json:"metadata"`
}

// JSON is UploadedFile#to_json.
func (f FileData) JSON() string {
	b, _ := json.Marshal(f)
	return string(b)
}

// ParseFileData decodes a file_data column value; it returns nil for a
// blank value, "{}", or a value without an id.
func ParseFileData(s string) *FileData {
	s = strings.TrimSpace(s)
	if s == "" || s == "{}" {
		return nil
	}
	var f FileData
	if err := json.Unmarshal([]byte(s), &f); err != nil || f.ID == "" {
		return nil
	}
	return &f
}

// Extension is UploadedFile#extension.
func (f FileData) Extension() string {
	if i := strings.LastIndexByte(f.ID, '.'); i >= 0 {
		return f.ID[i+1:]
	}
	if i := strings.LastIndexByte(f.Metadata.Filename, '.'); i >= 0 {
		return strings.ToLower(f.Metadata.Filename[i+1:])
	}
	return ""
}

// Backend is one Shrine storage (S3 bucket prefix or file system directory).
type Backend interface {
	// Put stores the content under id.
	Put(ctx context.Context, id string, r io.Reader, size int64, contentType string) error
	// Open returns the content stored under id (ErrNotFound if missing).
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	// Exists reports whether id is stored.
	Exists(ctx context.Context, id string) (bool, error)
	// Delete removes id (no error if it is missing).
	Delete(ctx context.Context, id string) error
	// URL returns a download URL valid for expires ("" if the backend has
	// no URLs and the file must be streamed).
	URL(ctx context.Context, id string, expires time.Duration) (string, error)
}

// Storage holds the cache and store backends.
type Storage struct {
	CacheBackend Backend
	StoreBackend Backend
	// Kind is "s3" or "file_system".
	Kind string
}

// Backend returns the backend for a storage key.
func (s *Storage) Backend(key string) (Backend, error) {
	switch key {
	case Cache:
		return s.CacheBackend, nil
	case Store:
		return s.StoreBackend, nil
	}
	return nil, fmt.Errorf("unknown storage %q", key)
}

var (
	reExt = regexp.MustCompile(`[^a-z0-9]`)
	reID  = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9]+)?$`)
)

// GenerateID is Shrine#generate_location: 32 random hex digits plus the
// extension of filename (letters and digits only).
func GenerateID(filename string) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	if i := strings.LastIndexAny(filename, `/\`); i >= 0 {
		filename = filename[i+1:]
	}
	if i := strings.LastIndexByte(filename, '.'); i > 0 {
		if ext := reExt.ReplaceAllString(strings.ToLower(filename[i+1:]), ""); ext != "" {
			id += "." + ext
		}
	}
	return id
}

// ValidID reports whether id can be used as a storage key (no path
// separators or traversal).
func ValidID(id string) bool {
	return len(id) <= 128 && reID.MatchString(id)
}

// Upload stores r in the cache storage (FileUploader.upload(io, :cache)).
func (s *Storage) Upload(ctx context.Context, r io.Reader, meta Metadata) (FileData, error) {
	id := GenerateID(meta.Filename)
	if err := s.CacheBackend.Put(ctx, id, r, meta.Size, meta.MimeType); err != nil {
		return FileData{}, fmt.Errorf("cache upload: %w", err)
	}
	return FileData{ID: id, Storage: Cache, Metadata: meta}, nil
}

// Open returns the content of a stored file.
func (s *Storage) Open(ctx context.Context, f FileData) (io.ReadCloser, error) {
	b, err := s.Backend(f.Storage)
	if err != nil {
		return nil, err
	}
	return b.Open(ctx, f.ID)
}

// Delete removes a stored file (UploadedFile#delete).
func (s *Storage) Delete(ctx context.Context, f FileData) error {
	b, err := s.Backend(f.Storage)
	if err != nil {
		return err
	}
	return b.Delete(ctx, f.ID)
}

// Promote is Attacher#promote: a cached file is copied to the store under a
// new location and the cached copy is deleted. A stored file is returned
// unchanged.
func (s *Storage) Promote(ctx context.Context, f FileData) (FileData, error) {
	if f.Storage != Cache {
		return f, nil
	}
	if src, ok := s.CacheBackend.(*S3); ok {
		if dst, ok := s.StoreBackend.(*S3); ok && src.Bucket == dst.Bucket {
			out := FileData{ID: GenerateID(f.ID), Storage: Store, Metadata: f.Metadata}
			if err := src.CopyTo(ctx, f.ID, dst, out.ID); err != nil {
				return f, fmt.Errorf("promote: %w", err)
			}
			if err := src.Delete(ctx, f.ID); err != nil {
				return out, fmt.Errorf("promote: delete cached: %w", err)
			}
			return out, nil
		}
	}
	in, err := s.CacheBackend.Open(ctx, f.ID)
	if err != nil {
		return f, fmt.Errorf("promote: %w", err)
	}
	defer in.Close()
	out := FileData{ID: GenerateID(f.ID), Storage: Store, Metadata: f.Metadata}
	if err := s.StoreBackend.Put(ctx, out.ID, in, f.Metadata.Size, f.Metadata.MimeType); err != nil {
		return f, fmt.Errorf("promote: %w", err)
	}
	if err := s.CacheBackend.Delete(ctx, f.ID); err != nil {
		return out, fmt.Errorf("promote: delete cached: %w", err)
	}
	return out, nil
}

// URL is UploadedFile#url(expires_in:).
func (s *Storage) URL(ctx context.Context, f FileData, expires time.Duration) (string, error) {
	b, err := s.Backend(f.Storage)
	if err != nil {
		return "", err
	}
	return b.URL(ctx, f.ID, expires)
}
