package test

import (
	"encoding/json"

	"github.com/tidepool-org/go-common/clients"
)

// Seagull returns Settings, a JSON document, for the "settings" collection,
// or Err if it is set. If Block is set, GetCollection waits until it is closed.
type Seagull struct {
	clients.Seagull
	Settings string
	Err      error
	Block    chan struct{}
}

func (s *Seagull) GetCollection(userID, collectionName, token string, v interface{}) error {
	if s.Block != nil {
		<-s.Block
	}
	if s.Err != nil {
		return s.Err
	}
	if collectionName != "settings" || s.Settings == "" {
		return nil
	}
	return json.Unmarshal([]byte(s.Settings), v)
}
