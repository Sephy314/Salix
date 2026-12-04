package salix

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type Transport interface {
	Send(context.Context, NodeID, NodeID, []byte) error
}

type Type1Broadcaster struct {
	sender    NodeID
	destNodes []NodeID
	transport Transport
}

func NewType1Broadcaster(sender NodeID, destinations []NodeID, transport Transport) *Type1Broadcaster {
	seen := make(map[NodeID]struct{}, len(destinations))
	peers := make([]NodeID, 0, len(destinations))
	for _, destination := range destinations {
		if destination == sender {
			continue
		}
		if _, exists := seen[destination]; exists {
			continue
		}
		seen[destination] = struct{}{}
		peers = append(peers, destination)
	}
	return &Type1Broadcaster{sender: sender, destNodes: peers, transport: transport}
}

func (b *Type1Broadcaster) Broadcast(ctx context.Context, message []byte) error {
	if b == nil || b.transport == nil {
		return errors.New("Type1Broadcast has no transport")
	}
	var wait sync.WaitGroup
	var errorMu sync.Mutex
	var sendErrors []error
	for _, destination := range b.destNodes {
		destination := destination
		payload := append([]byte(nil), message...)
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := b.transport.Send(ctx, b.sender, destination, payload); err != nil {
				errorMu.Lock()
				sendErrors = append(sendErrors, fmt.Errorf("send to %q: %w", destination, err))
				errorMu.Unlock()
			}
		}()
	}
	wait.Wait()
	return errors.Join(sendErrors...)
}

type Type2Broadcaster struct {
	type1 *Type1Broadcaster
	mu    sync.Mutex
	seen  map[string]struct{}
}

func NewType2Broadcaster(type1 *Type1Broadcaster) *Type2Broadcaster {
	return &Type2Broadcaster{
		type1: type1,
		seen:  make(map[string]struct{}),
	}
}

func (b *Type2Broadcaster) Broadcast(ctx context.Context, identity, message []byte) (bool, error) {
	if b == nil || b.type1 == nil {
		return false, errors.New("Type2Broadcast has no Type1 broadcaster")
	}
	if len(identity) == 0 {
		return false, errors.New("Type2Broadcast identity must not be empty")
	}
	key := string(identity)
	b.mu.Lock()
	if _, exists := b.seen[key]; exists {
		b.mu.Unlock()
		return false, nil
	}
	b.seen[key] = struct{}{}
	b.mu.Unlock()
	if err := b.type1.Broadcast(ctx, message); err != nil {
		return true, err
	}
	return true, nil
}

func (b *Type2Broadcaster) HasBroadcast(identity []byte) bool {
	key := string(identity)
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.seen[key]
	return ok
}
