package logger

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

var logFile *os.File

// Init configures the global slog logger to write to the run log file and, in dev mode, stdout.
func Init(path string, isDev bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	logFile = f

	var out io.Writer = f
	level := slog.LevelInfo
	if isDev {
		out = io.MultiWriter(os.Stdout, f)
		level = slog.LevelDebug
	}

	h := slog.NewTextHandler(out, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(h))
	return nil
}

// Close flushes and closes the underlying log file if open.
func Close() {
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}
