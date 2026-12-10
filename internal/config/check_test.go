package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFixture(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckUsesOneNativeInvocation(t *testing.T) {
	dir := t.TempDir()
	first := writeFixture(t, filepath.Join(dir, "first.jsonc"), "{}")
	last := writeFixture(t, filepath.Join(dir, "last.yaml"), "{}")
	tool := writeFixture(t, filepath.Join(dir, "xray"), "#!/bin/sh\nprintf '%s\\n' \"$@\" >> calls\n")
	if _, err := Check(t.Context(), Input{Binary: tool, Files: []string{first, last}}); err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{"convert", "pb", "-o", os.DevNull, first, last}, "\n") + "\n"
	if string(calls) != want {
		t.Fatalf("native arguments %q, want %q", calls, want)
	}
}

func TestCheckSeparatesFailureFromCancellation(t *testing.T) {
	dir := t.TempDir()
	file := writeFixture(t, filepath.Join(dir, "input.json"), "{}")
	tool := writeFixture(t, filepath.Join(dir, "reject"), "#!/bin/sh\nprintf 'native reason\\n' >&2\nexit 1\n")
	in := Input{Binary: tool, Files: []string{file}}
	report, err := Check(t.Context(), in)
	if err == nil || !strings.Contains(report.Diagnostics, "native reason") {
		t.Fatalf("report %+v, error %v", report, err)
	}

	in.Binary = writeFixture(t, filepath.Join(dir, "wait"), "#!/bin/sh\nexec /bin/sleep 120\n")
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	if _, err := Check(ctx, in); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
}

func TestCheckBoundsDiagnosticsAndRejectsUnsupportedInput(t *testing.T) {
	dir := t.TempDir()
	file := writeFixture(t, filepath.Join(dir, "input.json"), "{}")
	tool := writeFixture(t, filepath.Join(dir, "xray"), "#!/bin/sh\n/usr/bin/head -c 17000 /dev/zero | /usr/bin/tr '\\000' 'x'\nexit 1\n")
	report, err := Check(t.Context(), Input{Binary: tool, Files: []string{file}})
	if err == nil || !report.Truncated || len(report.Diagnostics) != maxDiagnostics {
		t.Fatalf("diagnostic length %d, truncated %t, err %v", len(report.Diagnostics), report.Truncated, err)
	}
	files := make([]string, maxFiles+1)
	if err := checkInput(Input{Binary: tool, Files: files}); err == nil {
		t.Fatal("accepted too many sources")
	}
	if err := checkInput(Input{Binary: tool, Files: []string{filepath.Join(dir, "configuration.pb")}}); err == nil {
		t.Fatal("accepted a protobuf input")
	}
}
