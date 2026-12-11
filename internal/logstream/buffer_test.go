package logstream

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestLogTailAndLag(t *testing.T) {
	b := New()
	slow := b.Subscribe()
	var data strings.Builder
	for i := 1; i <= logWindow+1; i++ {
		fmt.Fprintln(&data, i)
	}
	b.Capture(strings.NewReader(data.String()), nil)
	b.Close()
	if _, err := slow.Next(t.Context()); !errors.Is(err, ErrLag) {
		t.Fatalf("slow cursor: %v", err)
	}
	recent := b.Subscribe()
	for i := 2; i <= logWindow+1; i++ {
		item, err := recent.Next(t.Context())
		if err != nil || item.Sequence != uint64(i) || item.Detail != fmt.Sprint(i) {
			t.Fatalf("log %d: %+v, %v", i, item, err)
		}
	}
	if _, err := recent.Next(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("end: %v", err)
	}
}
