package accounts

import (
	"fmt"
	"reflect"
	"testing"
)

func TestChunkOrderMatchesReference(t *testing.T) {
	one := []User{{Email: "first-for-one"}}
	chunks := make(Chunks)
	chunks.Add(1, one)
	chunks.Add(0, []User{{Email: "zero"}})
	chunks.Add(1, []User{{Email: "second-for-one"}})
	chunks.Add(2, []User{{Email: "two"}})
	users, err := chunks.Complete(2)
	want := []User{{Email: "zero"}, {Email: "first-for-one"}, {Email: "second-for-one"}, {Email: "two"}}
	if err != nil || !reflect.DeepEqual(users, want) {
		t.Fatalf("complete: %+v, %v", users, err)
	}
	for _, last := range []uint64{3, ^uint64(0)} {
		if users, err := chunks.Complete(last); err == nil || users != nil {
			t.Fatalf("accepted batch with missing index %d", last)
		}
	}
}

// BenchmarkChunks compares the reference map-and-growing-append assembly with
// the same indexed semantics on the same already-decoded Node account values.
// It intentionally excludes wire decoding, Xray calls and end-to-end latency.
func BenchmarkChunks(b *testing.B) {
	for _, chunks := range []int{1, 16, 64} {
		const usersPerChunk = 256
		parts := make([][]User, chunks)
		for i := range parts {
			parts[i] = make([]User, usersPerChunk)
			for j := range parts[i] {
				parts[i][j].Email = fmt.Sprintf("user-%d-%d@example.test", i, j)
			}
		}
		b.Run(fmt.Sprintf("%d/reference", chunks), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				pending := make(map[uint64][]User)
				for i, part := range parts {
					index := uint64(i)
					pending[index] = append(pending[index], part...)
				}
				var all []User
				for i := range parts {
					part, ok := pending[uint64(i)]
					if !ok {
						b.Fatal("reference lost a chunk")
					}
					all = append(all, part...)
				}
				if len(all) != chunks*usersPerChunk {
					b.Fatal("reference lost accounts")
				}
			}
		})
		b.Run(fmt.Sprintf("%d/owned-slices", chunks), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				pending := make(Chunks)
				for i, part := range parts {
					pending.Add(uint64(i), part)
				}
				all, err := pending.Complete(uint64(chunks - 1))
				if err != nil || len(all) != chunks*usersPerChunk {
					b.Fatalf("complete batch: %d users, %v", len(all), err)
				}
			}
		})
	}
}
