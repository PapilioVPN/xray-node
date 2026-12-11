package logstream

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func TestWaitingReadersWakeIndependently(t *testing.T) {
	b := New()
	idle := b.Subscribe()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	const n = 8
	type outcome struct {
		first, next Log
		err         error
	}
	outcomes := make(chan outcome, n)
	var waiting sync.WaitGroup
	waiting.Add(n)
	for range n {
		cursor := b.Subscribe()
		go func() {
			waiting.Done()
			first, err := cursor.Next(ctx)
			if err != nil {
				outcomes <- outcome{err: err}
				return
			}
			next, err := cursor.Next(ctx)
			if err != nil {
				outcomes <- outcome{err: err}
				return
			}
			_, err = cursor.Next(ctx)
			outcomes <- outcome{first, next, err}
		}()
	}
	waiting.Wait()

	abandoned, end := context.WithCancel(ctx)
	end()
	if _, err := idle.Next(abandoned); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled reader: %v", err)
	}
	b.Publish("first")
	b.Publish("second")
	b.Close()
	for range n {
		select {
		case received := <-outcomes:
			if received.first != (Log{Sequence: 1, Detail: "first"}) ||
				received.next != (Log{Sequence: 2, Detail: "second"}) || !errors.Is(received.err, io.EOF) {
				t.Fatalf("reader result: %+v", received)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
