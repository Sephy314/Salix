package salix

import (
	"bytes"
	"crypto/sha256"
	"sort"
	"sync"
)

type SequenceManager struct {
	mu       sync.RWMutex
	current  uint64
	advanced map[uint64]ProposeID
	applied  map[[sha256.Size]byte]struct{}
	latestCC *CommitCert
}

func NewSequenceManager() *SequenceManager {
	return &SequenceManager{
		advanced: make(map[uint64]ProposeID),
		applied:  make(map[[sha256.Size]byte]struct{}),
	}
}

func (manager *SequenceManager) Snapshot() uint64 {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	return manager.current
}

// CanApply reports whether a request's Sequence is not ahead of the local
// committed frontier. Requests at an already-committed Sequence remain
// applicable because multiple requests may intentionally share a Sequence.
func (manager *SequenceManager) CanApply(sequence uint64) bool {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	return sequence <= manager.current
}

func (manager *SequenceManager) PrepareSnapshot() (uint64, *CommitCert) {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	if manager.latestCC == nil {
		return manager.current, nil
	}
	latest := CloneCommitCert(*manager.latestCC)
	return manager.current, &latest
}

func (manager *SequenceManager) AdvancedBy(sequence uint64) (ProposeID, bool) {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	proposalID, ok := manager.advanced[sequence]
	return proposalID, ok
}

func (manager *SequenceManager) IsAdvancedBy(sequence uint64, proposalID ProposeID) bool {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	winner, ok := manager.advanced[sequence]
	return ok && winner == proposalID
}

func (manager *SequenceManager) LatestCommitCert() (CommitCert, bool) {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	if manager.latestCC == nil {
		return CommitCert{}, false
	}
	return CloneCommitCert(*manager.latestCC), true
}

// ObserveCommitCert records a validated certificate as the latest known CC
// and reserves this Sequence's one increment for the first observed CC. It
// does not apply the Request or advance the local Sequence frontier.
func (manager *SequenceManager) ObserveCommitCert(cert CommitCert) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	manager.observeCommitCertLocked(cert)
}

func (manager *SequenceManager) observeCommitCertLocked(cert CommitCert) {
	if manager.latestCC == nil || cert.Request.Sequence > manager.latestCC.Request.Sequence ||
		(cert.Request.Sequence == manager.latestCC.Request.Sequence &&
			cert.Request.Proposal.ProposeID != manager.latestCC.Request.Proposal.ProposeID) {
		copy := CloneCommitCert(cert)
		manager.latestCC = &copy
	}
	if _, exists := manager.advanced[cert.Request.Sequence]; !exists {
		manager.advanced[cert.Request.Sequence] = cert.Request.Proposal.ProposeID
	}
}

// ApplyCommit applies each logical Request once. The first observed valid CC
// for a Sequence owns its increment; subsequent Requests at that Sequence can
// still apply but cannot advance the frontier again.
func (manager *SequenceManager) ApplyCommit(request Request, cert CommitCert) bool {
	if !equalRequests(request, cert.Request) {
		return false
	}
	key, err := requestMapKey(request)
	if err != nil {
		return false
	}
	manager.mu.Lock()
	defer manager.mu.Unlock()

	sequence := request.Sequence
	if sequence > manager.current {
		return false
	}
	if _, exists := manager.applied[key]; exists {
		return false
	}
	manager.applied[key] = struct{}{}
	manager.observeCommitCertLocked(cert)
	if winner, exists := manager.advanced[sequence]; exists && sequence == manager.current && request.Proposal.ProposeID == winner {
		// Avoid wrapping the logical frontier if uint64 is exhausted.
		if sequence < ^uint64(0) {
			manager.current = sequence + 1
		}
	}

	return true
}

func (manager *SequenceManager) ReserveApplied(request Request, cert CommitCert) bool {
	return manager.ApplyCommit(request, cert)
}

func CompareProposeID(left, right ProposeID) int {
	return bytes.Compare(left[:], right[:])
}

func SortCommitCerts(certs []CommitCert) {
	sort.Slice(certs, func(i, j int) bool {
		if certs[i].Request.Sequence != certs[j].Request.Sequence {
			return certs[i].Request.Sequence < certs[j].Request.Sequence
		}
		return CompareProposeID(certs[i].Request.Proposal.ProposeID, certs[j].Request.Proposal.ProposeID) < 0
	})
}

func requestMapKey(request Request) ([sha256.Size]byte, error) {
	return RequestKey(request)
}
