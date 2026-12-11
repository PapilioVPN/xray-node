package accounts

import (
	"errors"
	"fmt"
)

// Chunks retains received account changes until the indexed batch is complete.
type Chunks map[uint64][]User

// Add takes ownership of users. Results preserve the arrival order for the
// same index and sort different indices in Complete.
func (chunks Chunks) Add(index uint64, users []User) {
	if previous, ok := chunks[index]; ok {
		chunks[index] = append(previous, users...)
		return
	}
	chunks[index] = users
}

// Complete validates every index through last before exposing the batch.
func (chunks Chunks) Complete(last uint64) ([]User, error) {
	if last >= uint64(len(chunks)) {
		return nil, errors.New("missing chunk index")
	}
	total := 0
	for i := uint64(0); i <= last; i++ {
		part, ok := chunks[i]
		if !ok {
			return nil, fmt.Errorf("missing chunk index %d", i)
		}
		total += len(part)
	}
	if total == 0 {
		return nil, errors.New("no users received")
	}
	if last == 0 {
		return chunks[0], nil
	}
	users := make([]User, 0, total)
	for i := uint64(0); i <= last; i++ {
		users = append(users, chunks[i]...)
	}
	return users, nil
}
