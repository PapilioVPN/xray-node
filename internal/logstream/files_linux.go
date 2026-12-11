package logstream

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type Files struct {
	access *os.File
	errors *os.File
}

// OpenFiles opens each configured file once for this native process.
func OpenFiles(work, access, errorPath string) (*Files, error) {
	if access == "" && errorPath == "" {
		return nil, nil
	}
	a, err := openFile(work, access)
	if err != nil {
		return nil, fmt.Errorf("open access log: %w", err)
	}
	e, err := openFile(work, errorPath)
	if err != nil {
		if a != nil {
			_ = a.Close()
		}
		return nil, fmt.Errorf("open error log: %w", err)
	}
	return &Files{access: a, errors: e}, nil
}

func openFile(work, path string) (*os.File, error) {
	if path == "" {
		return nil, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(work, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().IsRegular() {
		return f, nil
	}
	_ = f.Close()
	if err == nil {
		err = errors.New("log destination must be a regular file")
	}
	return nil, err
}

func (f *Files) Close() {
	if f != nil {
		if f.access != nil {
			_ = f.access.Close()
		}
		if f.errors != nil {
			_ = f.errors.Close()
		}
	}
}

// writer has one owner: the log capture loop.
func (f *Files) writer() func(string) error {
	if f == nil {
		return nil
	}
	var access, errorLog *log.Logger
	if f.access != nil {
		access = log.New(f.access, "", 0)
	}
	if f.errors != nil {
		errorLog = log.New(f.errors, "", 0)
	}
	return func(line string) error {
		out := &errorLog
		if isAccess(line) {
			out = &access
		}
		if *out == nil {
			return nil
		}
		if err := (*out).Output(0, line); err != nil {
			// Keep draining Xray even if writing the configured file fails.
			*out = nil
			return err
		}
		return nil
	}
}

func isAccess(line string) bool {
	return strings.Contains(line, "from ") && strings.Contains(line, " email:") &&
		(strings.Contains(line, " accepted tcp:") || strings.Contains(line, " accepted udp:"))
}
