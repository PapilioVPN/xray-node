package logstream

import (
	"bufio"
	"context"
	"errors"
	"io"
	"sync"
)

const (
	logWindow   = 10_000
	logBytes    = 8 << 20
	logFragment = 16 << 10
)

var ErrLag = errors.New("log reader fell behind")

// Log records belong to one execution. Each record is one input line or a
// bounded fragment of a long line.
type Log struct {
	Sequence uint64 `json:"sequence"`
	Detail   string `json:"detail"`
}

type Buffer struct {
	mu      sync.Mutex
	entries [logWindow]string
	first   uint64
	next    uint64
	bytes   int
	changed chan struct{}
	closed  bool
}

func New() *Buffer { return &Buffer{} }

func (b *Buffer) Capture(r io.Reader, files *Files) {
	input := bufio.NewReaderSize(r, logFragment)
	write := files.writer()
	for {
		data, _, err := input.ReadLine()
		if err != nil {
			return
		}
		line := string(data)
		if write != nil {
			if err := write(line); err != nil {
				b.Publish("Xray log file write failed: " + err.Error())
			}
		}
		b.Publish(line)
	}
}

func (b *Buffer) Publish(line string) {
	if len(line) > logFragment {
		line = line[:logFragment]
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	for b.next-b.first == logWindow || b.bytes+len(line) > logBytes {
		slot := b.first % logWindow
		b.bytes -= len(b.entries[slot])
		b.entries[slot] = ""
		b.first++
	}
	b.entries[b.next%logWindow] = line
	b.next++
	b.bytes += len(line)
	b.notify()
}

// notify runs under the lock. With no waiting readers, publishing needs no
// per-reader copies or notification allocations.
func (b *Buffer) notify() {
	if b.changed != nil {
		close(b.changed)
		b.changed = nil
	}
}

func (b *Buffer) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.notify()
}

// Cursor is a per-call cursor. Only one goroutine may call Next on it.
type Cursor struct {
	buffer *Buffer
	next   uint64
}

func (b *Buffer) Subscribe() *Cursor {
	b.mu.Lock()
	defer b.mu.Unlock()
	return &Cursor{buffer: b, next: b.first}
}

func (l *Cursor) Next(ctx context.Context) (Log, error) {
	b := l.buffer
	for {
		if err := ctx.Err(); err != nil {
			return Log{}, err
		}
		b.mu.Lock()
		if l.next < b.first {
			b.mu.Unlock()
			return Log{}, ErrLag
		}
		if l.next < b.next {
			entry := Log{Sequence: l.next + 1, Detail: b.entries[l.next%logWindow]}
			l.next++
			b.mu.Unlock()
			return entry, nil
		}
		if b.closed {
			b.mu.Unlock()
			return Log{}, io.EOF
		}
		if b.changed == nil {
			b.changed = make(chan struct{})
		}
		changed := b.changed
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return Log{}, ctx.Err()
		case <-changed:
		}
	}
}
