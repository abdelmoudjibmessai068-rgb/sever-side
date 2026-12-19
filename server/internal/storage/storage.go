package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const MaxUploadBytes = 10 << 20 // 10 MiB

var (
	ErrEmptyFile       = errors.New("file is empty")
	ErrUnsupportedType = errors.New("unsupported file type: upload PDF, PNG, JPEG, or plain text")
)

var allowedTypes = map[string]bool{
	"application/pdf": true,
	"image/png":       true,
	"image/jpeg":      true,
	"text/plain":      true,
}

type SavedFile struct {
	OriginalName string
	StorageKey   string
	ContentType  string
	SizeBytes    int64
	SHA256Hex    string
}

type Store struct {
	dir string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create storage dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Save validates content type via magic bytes, computes SHA-256, and writes to a random key.
func (s *Store) Save(originalName string, src io.Reader) (SavedFile, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return SavedFile{}, err
	}
	if n == 0 {
		return SavedFile{}, ErrEmptyFile
	}
	head = head[:n]

	detected := strings.Split(http.DetectContentType(head), ";")[0]
	if !allowedTypes[detected] {
		return SavedFile{}, ErrUnsupportedType
	}

	key, err := randomHex(16)
	if err != nil {
		return SavedFile{}, err
	}

	dstPath := s.pathFor(key)
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o640)
	if err != nil {
		return SavedFile{}, err
	}

	hasher := sha256.New()
	mw := io.MultiWriter(dst, hasher)

	written, err := mw.Write(head)
	total := int64(written)
	if err == nil {
		var rest int64
		rest, err = io.Copy(mw, io.LimitReader(src, MaxUploadBytes-total+1))
		total += rest
	}
	closeErr := dst.Close()

	if err != nil {
		_ = os.Remove(dstPath)
		return SavedFile{}, err
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return SavedFile{}, closeErr
	}
	if total > MaxUploadBytes {
		_ = os.Remove(dstPath)
		return SavedFile{}, fmt.Errorf("file exceeds %d bytes limit", MaxUploadBytes)
	}

	return SavedFile{
		OriginalName: filepath.Base(originalName),
		StorageKey:   key,
		ContentType:  detected,
		SizeBytes:    total,
		SHA256Hex:    hex.EncodeToString(hasher.Sum(nil)),
	}, nil
}

// Open verifies the stored file still matches expectedSHA256 before returning an open reader.
func (s *Store) Open(key, expectedSHA256 string) (*os.File, error) {
	p := s.pathFor(key)
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		_ = f.Close()
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != expectedSHA256 {
		_ = f.Close()
		return nil, errors.New("stored file integrity check failed")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func (s *Store) pathFor(key string) string {
	return filepath.Join(s.dir, filepath.Base(key))
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
