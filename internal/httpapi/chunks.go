package httpapi

import (
	"encoding/json"
	"fmt"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

type userChunk struct {
	Index uint64          `json:"index"`
	Last  bool            `json:"last"`
	Users []accounts.User `json:"users"`
}

func readUserChunks(dec *json.Decoder) ([]accounts.User, error) {
	chunks := make(accounts.Chunks)
	for {
		var chunk userChunk
		if err := dec.Decode(&chunk); err != nil {
			return nil, fmt.Errorf("incomplete user chunks: %w", err)
		}
		chunks.Add(chunk.Index, chunk.Users)
		if chunk.Last {
			return chunks.Complete(chunk.Index)
		}
	}
}
