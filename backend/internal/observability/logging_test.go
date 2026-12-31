package observability

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewFileLoggerCreatesFlatTextLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "backend", "api.log")

	logger, closeFn, err := NewFileLogger(path, slog.LevelInfo)
	if err != nil {
		t.Fatalf("NewFileLogger() error = %v", err)
	}
	logger.Debug("hidden debug")
	logger.Info("hello", "key", "value")
	if err := closeFn(); err != nil {
		t.Fatalf("close error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	text := string(data)
	if strings.Contains(text, "hidden debug") {
		t.Fatalf("debug entry logged at info level: %q", text)
	}
	if strings.Contains(text, "{") || !strings.Contains(text, "level=INFO msg=hello key=value") {
		t.Fatalf("log is not flat text format: %q", text)
	}

	appendLogger, appendClose, err := NewFileLogger(path, slog.LevelInfo)
	if err != nil {
		t.Fatalf("second NewFileLogger() error = %v", err)
	}
	appendLogger.Info("second")
	if err := appendClose(); err != nil {
		t.Fatalf("second close error = %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() after append error = %v", err)
	}
	text = string(data)
	if !strings.Contains(text, "msg=hello") || !strings.Contains(text, "msg=second") {
		t.Fatalf("log did not preserve append entry: %q", text)
	}
}
