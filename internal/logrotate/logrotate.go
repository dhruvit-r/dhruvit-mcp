// Package logrotate provides a size-based rotating log file writer.
//
// Adapted from github.com/natefinch/lumberjack (MIT license).
// Stripped to the essentials: size-based rotation, backup count/age limits,
// no compression, no Windows support.
package logrotate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	backupTimeFormat = "2006-01-02T15-04-05.000"
	defaultMaxSize   = 100 // megabytes
	megabyte         = 1024 * 1024
)

// Writer is an io.WriteCloser that writes to a file with automatic
// size-based rotation. When a write would cause the file to exceed MaxSize,
// the current file is closed, renamed with a UTC timestamp, and a new file
// is created. Old backups are removed according to MaxBackups and MaxAge.
type Writer struct {
	// Filename is the path to the log file.
	Filename string

	// MaxSize is the maximum size in megabytes before rotation. Defaults to 100.
	MaxSize int

	// MaxAge is the maximum number of days to retain old log files. 0 means no limit.
	MaxAge int

	// MaxBackups is the maximum number of old log files to retain. 0 means no limit.
	MaxBackups int

	mu   sync.Mutex
	file *os.File
	size int64
}

// Write implements io.Writer. If the write would cause the file to exceed
// MaxSize, the file is rotated before writing. A single write larger than
// MaxSize returns an error.
func (w *Writer) Write(p []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	writeLen := int64(len(p))
	if writeLen > w.maxBytes() {
		return 0, fmt.Errorf("write length %d exceeds maximum file size %d", writeLen, w.maxBytes())
	}

	if w.file == nil {
		if err := w.openExistingOrNew(writeLen); err != nil {
			return 0, err
		}
	}

	if w.size+writeLen > w.maxBytes() {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}

	n, err = w.file.Write(p)
	w.size += int64(n)
	return n, err
}

// Close implements io.Closer.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.close()
}

func (w *Writer) close() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *Writer) rotate() error {
	if err := w.close(); err != nil {
		return err
	}
	if err := w.openNew(); err != nil {
		return err
	}
	w.cleanup()
	return nil
}

func (w *Writer) openNew() error {
	dir := filepath.Dir(w.Filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Move existing file aside as a timestamped backup.
	if _, err := os.Stat(w.Filename); err == nil {
		if err := os.Rename(w.Filename, backupName(w.Filename)); err != nil {
			return err
		}
	}

	f, err := os.OpenFile(w.Filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	return nil
}

func (w *Writer) openExistingOrNew(writeLen int64) error {
	w.cleanup()

	info, err := os.Stat(w.Filename)
	if os.IsNotExist(err) {
		return w.openNew()
	}
	if err != nil {
		return err
	}

	if info.Size()+writeLen > w.maxBytes() {
		return w.rotate()
	}

	f, err := os.OpenFile(w.Filename, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	w.file = f
	w.size = info.Size()
	return nil
}

func (w *Writer) cleanup() {
	if w.MaxBackups == 0 && w.MaxAge == 0 {
		return
	}

	files, err := w.backupFiles()
	if err != nil {
		return
	}

	dir := filepath.Dir(w.Filename)
	toRemove := map[string]bool{}

	if w.MaxBackups > 0 {
		for i := w.MaxBackups; i < len(files); i++ {
			toRemove[files[i].name] = true
		}
	}

	if w.MaxAge > 0 {
		cutoff := time.Now().Add(-time.Duration(w.MaxAge) * 24 * time.Hour)
		for _, f := range files {
			if f.timestamp.Before(cutoff) {
				toRemove[f.name] = true
			}
		}
	}

	for name := range toRemove {
		os.Remove(filepath.Join(dir, name))
	}
}

type backup struct {
	name      string
	timestamp time.Time
}

func (w *Writer) backupFiles() ([]backup, error) {
	dir := filepath.Dir(w.Filename)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	base := filepath.Base(w.Filename)
	ext := filepath.Ext(base)
	prefix := base[:len(base)-len(ext)] + "-"

	var files []backup
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ext) {
			continue
		}
		ts := name[len(prefix) : len(name)-len(ext)]
		t, err := time.Parse(backupTimeFormat, ts)
		if err != nil {
			continue
		}
		files = append(files, backup{name: name, timestamp: t})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].timestamp.After(files[j].timestamp)
	})

	return files, nil
}

func backupName(filename string) string {
	dir := filepath.Dir(filename)
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	prefix := base[:len(base)-len(ext)]
	timestamp := time.Now().UTC().Format(backupTimeFormat)
	return filepath.Join(dir, fmt.Sprintf("%s-%s%s", prefix, timestamp, ext))
}

func (w *Writer) maxBytes() int64 {
	if w.MaxSize <= 0 {
		return int64(defaultMaxSize) * megabyte
	}
	return int64(w.MaxSize) * megabyte
}
