package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndOpenIntegrity(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	pdf := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n")
	saved, err := st.Save("../../evil.pdf", bytes.NewReader(pdf))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.OriginalName != "evil.pdf" {
		t.Fatalf("expected sanitized basename, got %q", saved.OriginalName)
	}
	if saved.ContentType != "application/pdf" {
		t.Fatalf("ContentType = %q", saved.ContentType)
	}

	f, err := st.Open(saved.StorageKey, saved.SHA256Hex)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_ = f.Close()

	// Tampering on disk must fail integrity verification.
	if err := os.WriteFile(filepath.Join(dir, saved.StorageKey), []byte("tampered"), 0o600); err != nil {
		t.Fatalf("tamper write: %v", err)
	}
	if _, err := st.Open(saved.StorageKey, saved.SHA256Hex); err == nil {
		t.Fatal("expected integrity error after file tampering")
	}
}

func TestSaveRejectsUnsupportedType(t *testing.T) {
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = st.Save("script.html", bytes.NewReader([]byte("<html><script>alert(1)</script></html>")))
	if !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}
}
