package logrotate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteCreatesFile(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{Filename: filepath.Join(dir, "test.log")}
	defer w.Close()

	if _, err := w.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(w.Filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 6 {
		t.Errorf("expected size 6, got %d", info.Size())
	}
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		Filename: filepath.Join(dir, "test.log"),
		MaxSize:  1, // 1 MB
	}
	defer w.Close()

	chunk := make([]byte, 600*1024) // 600 KB

	// First write: 600 KB, fits within 1 MB.
	if _, err := w.Write(chunk); err != nil {
		t.Fatal(err)
	}

	// Second write: 600 KB + 600 KB > 1 MB, triggers rotation.
	if _, err := w.Write(chunk); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("expected 2 files (current + 1 backup), got %d", len(entries))
		for _, e := range entries {
			t.Logf("  %s", e.Name())
		}
	}
}

func TestMaxBackups(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		Filename:   filepath.Join(dir, "test.log"),
		MaxSize:    1,
		MaxBackups: 1,
	}
	defer w.Close()

	chunk := make([]byte, 600*1024)

	// Three writes: first fits, second triggers rotation (backup 1),
	// third triggers rotation (backup 2, but MaxBackups=1 so backup 1 is removed).
	for range 3 {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond) // ensure distinct backup timestamps
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// current file + 1 backup
	if len(entries) != 2 {
		t.Errorf("expected 2 files, got %d", len(entries))
		for _, e := range entries {
			t.Logf("  %s", e.Name())
		}
	}
}

func TestMaxAge(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		Filename: filepath.Join(dir, "test.log"),
		MaxSize:  1,
		MaxAge:   1, // 1 day
	}
	defer w.Close()

	// Create a fake backup file with a timestamp 2 days ago.
	old := time.Now().UTC().Add(-48 * time.Hour).Format(backupTimeFormat)
	oldBackup := filepath.Join(dir, "test-"+old+".log")
	if err := os.WriteFile(oldBackup, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}

	// Writing triggers openExistingOrNew, which calls cleanup.
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(oldBackup); !os.IsNotExist(err) {
		t.Error("expected old backup to be removed")
	}
}

func TestAppendExisting(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "test.log")

	// First writer: write some data, then close.
	w1 := &Writer{Filename: filename, MaxSize: 1}
	if _, err := w1.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	if err := w1.Close(); err != nil {
		t.Fatal(err)
	}

	// Second writer: should append, not truncate.
	w2 := &Writer{Filename: filename, MaxSize: 1}
	defer w2.Close()
	if _, err := w2.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first\nsecond\n" {
		t.Errorf("expected appended content, got %q", data)
	}
}

func TestWriteExceedsMaxSize(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		Filename: filepath.Join(dir, "test.log"),
		MaxSize:  1,
	}
	defer w.Close()

	// A single write larger than MaxSize (1 MB) should fail.
	huge := make([]byte, 2*1024*1024)
	_, err := w.Write(huge)
	if err == nil {
		t.Fatal("expected error for write exceeding MaxSize")
	}
}
