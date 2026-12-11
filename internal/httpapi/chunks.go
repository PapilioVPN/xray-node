package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

type userChunk struct {
	Index uint64          `json:"index"`
	Last  bool            `json:"last"`
	Users []accounts.User `json:"users"`
}

func readUserChunks(dec *json.Decoder) ([]accounts.User, error) {
	chunks := make(map[uint64][]accounts.User)
	for {
		var chunk userChunk
		if err := dec.Decode(&chunk); err != nil {
			return nil, fmt.Errorf("incomplete user chunks: %w", err)
		}
		chunks[chunk.Index] = append(chunks[chunk.Index], chunk.Users...)
		if chunk.Last {
			return assembleUserChunks(chunks, chunk.Index)
		}
	}
}

func assembleUserChunks(chunks map[uint64][]accounts.User, last uint64) ([]accounts.User, error) {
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
	users := make([]accounts.User, 0, total)
	for i := uint64(0); i <= last; i++ {
		users = append(users, chunks[i]...)
	}
	return users, nil
}
