package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// rotatingWriter writes log lines to daily files inside dir.
// A new file is opened when the calendar date changes. Oldest files are
// pruned when the total directory size exceeds maxSizeB or files exceed maxAgeDays.
type rotatingWriter struct {
	mu         sync.Mutex
	dir        string
	maxSizeB   int64
	maxAgeDays int

	cur     *os.File
	curDate string
}

func newRotatingWriter(dir string, maxSizeMB, maxAgeDays int) (*rotatingWriter, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	w := &rotatingWriter{
		dir:        dir,
		maxSizeB:   int64(maxSizeMB) << 20,
		maxAgeDays: maxAgeDays,
	}
	if err := w.pruneOld(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: logger prune: %v\n", err)
	}
	if err := w.openFile(time.Now().Format("2006-01-02")); err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	return w, nil
}

// Write implements io.Writer. Rotates to a new daily file when the date changes.
func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	if today != w.curDate {
		_ = w.cur.Close() // previous day's log file; close error is not actionable
		if err := w.pruneOld(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: logger prune: %v\n", err)
		}
		if err := w.openFile(today); err != nil {
			return 0, fmt.Errorf("rotate log: %w", err)
		}
	}
	return w.cur.Write(p)
}

// Close implements io.Closer.
func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cur == nil {
		return nil
	}
	err := w.cur.Close()
	w.cur = nil
	return err
}

func (w *rotatingWriter) openFile(date string) error {
	path := filepath.Join(w.dir, "ulmi-"+date+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	w.cur = f
	w.curDate = date
	return nil
}

// pruneOld removes files exceeding the age limit then trims by total size.
// Must be called with w.mu held or before concurrent use.
func (w *rotatingWriter) pruneOld() error {
	files, total, err := w.collectLogFiles()
	if err != nil {
		return err
	}
	if w.maxSizeB > 0 && total > w.maxSizeB {
		w.evictBySize(files, total)
	}
	return nil
}

// collectLogFiles scans the log dir, removes age-expired files, and returns
// the surviving entries with their total byte count.
func (w *rotatingWriter) collectLogFiles() ([]logFileEntry, int64, error) {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return nil, 0, fmt.Errorf("read log dir: %w", err)
	}

	cutoff := time.Now().AddDate(0, 0, -w.maxAgeDays)
	var files []logFileEntry
	var total int64

	for _, e := range entries {
		if e.IsDir() || !isOwnedLogFile(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if w.maxAgeDays > 0 && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(w.dir, e.Name()))
			continue
		}
		files = append(files, logFileEntry{
			path:    filepath.Join(w.dir, e.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		total += info.Size()
	}
	return files, total, nil
}

// evictBySize removes the oldest files until total <= w.maxSizeB.
func (w *rotatingWriter) evictBySize(files []logFileEntry, total int64) {
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	for _, f := range files {
		if total <= w.maxSizeB {
			break
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
}

type logFileEntry struct {
	path    string
	size    int64
	modTime time.Time
}

// isOwnedLogFile reports whether name matches the "ulmi-YYYY-MM-DD.log" pattern.
func isOwnedLogFile(name string) bool {
	const prefix = "ulmi-"
	const suffix = ".log"
	return len(name) >= len(prefix)+len(suffix) &&
		name[:len(prefix)] == prefix &&
		name[len(name)-len(suffix):] == suffix
}
