package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	salix "salix/implementation"
)

type commitRecord struct {
	ProposeID string    `json:"propose_id"`
	RequestID string    `json:"request_id"`
	Sequence  uint64    `json:"sequence"`
	AppliedAt time.Time `json:"applied_at"`
}

type commitRegistry struct {
	mu      sync.RWMutex
	records map[salix.ProposeID]commitRecord
}

func newCommitRegistry() *commitRegistry {
	return &commitRegistry{records: make(map[salix.ProposeID]commitRecord)}
}

func (registry *commitRegistry) Apply(_ context.Context, cert salix.CommitCert) error {
	id := cert.Request.Proposal.ProposeID
	record := commitRecord{
		ProposeID: id.String(),
		RequestID: cert.Request.Proposal.RequestID,
		Sequence:  cert.Request.Sequence,
		AppliedAt: time.Now().UTC(),
	}
	registry.mu.Lock()
	registry.records[id] = record
	registry.mu.Unlock()
	return nil
}

func (registry *commitRegistry) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /commits/{proposeID}", func(writer http.ResponseWriter, request *http.Request) {
		encodedID := request.PathValue("proposeID")
		idBytes, err := hex.DecodeString(encodedID)
		if err != nil || len(idBytes) != 32 {
			http.Error(writer, "invalid ProposeId", http.StatusBadRequest)
			return
		}
		var id salix.ProposeID
		copy(id[:], idBytes)
		registry.mu.RLock()
		record, exists := registry.records[id]
		registry.mu.RUnlock()
		if !exists {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(record)
	})
	return mux
}
