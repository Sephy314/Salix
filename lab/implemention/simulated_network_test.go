package salix

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

type queuedMessage struct {
	from    NodeID
	to      NodeID
	payload []byte
}

type ByzantineNode struct {
	ID         NodeID
	Network    *simulatedNetwork
	PrivateKey ed25519.PrivateKey
	Policy     func(queuedMessage) bool
}

func (node *ByzantineNode) Send(to NodeID, payload []byte) error {
	if node.Network == nil {
		return errors.New("Byzantine test node has no network")
	}
	message := queuedMessage{from: node.ID, to: to, payload: append([]byte(nil), payload...)}
	if node.Policy != nil && !node.Policy(message) {
		return nil
	}
	return node.Network.Send(context.Background(), node.ID, to, payload)
}

func (node *ByzantineNode) Equivocate(to NodeID, messages ...[]byte) error {
	for _, message := range messages {
		if err := node.Send(to, message); err != nil {
			return err
		}
	}
	return nil
}

func (node *ByzantineNode) Duplicate(to NodeID, payload []byte, count int) error {
	for i := 0; i < count; i++ {
		if err := node.Send(to, payload); err != nil {
			return err
		}
	}
	return nil
}

func (node *ByzantineNode) InvalidVote(to NodeID, request Request) error {
	payload, err := MarshalMessage(Message{
		Kind:      MessageVote,
		Request:   requestPointer(request),
		Signer:    node.ID,
		Signature: []byte("forged-signature"),
	})
	if err != nil {
		return err
	}
	return node.Send(to, payload)
}

type simulatedNetwork struct {
	mu        sync.Mutex
	queue     []queuedMessage
	nodes     map[NodeID]*Node
	drop      func(queuedMessage) bool
	sentCount map[NodeID]int
}

func newSimulatedNetwork() *simulatedNetwork {
	return &simulatedNetwork{
		nodes:     make(map[NodeID]*Node),
		sentCount: make(map[NodeID]int),
	}
}

func (network *simulatedNetwork) Send(ctx context.Context, from, to NodeID, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message := queuedMessage{from: from, to: to, payload: append([]byte(nil), payload...)}
	network.mu.Lock()
	network.sentCount[from]++
	drop := network.drop != nil && network.drop(message)
	if !drop {
		network.queue = append(network.queue, message)
	}
	network.mu.Unlock()
	return nil
}

func (network *simulatedNetwork) attach(node *Node) {
	network.mu.Lock()
	defer network.mu.Unlock()
	network.nodes[node.ID()] = node
}

func (network *simulatedNetwork) pending() int {
	network.mu.Lock()
	defer network.mu.Unlock()
	return len(network.queue)
}

func (network *simulatedNetwork) sentBy(sender NodeID) int {
	network.mu.Lock()
	defer network.mu.Unlock()
	return network.sentCount[sender]
}

func (network *simulatedNetwork) takeMessages(matches func(queuedMessage) bool) []queuedMessage {
	network.mu.Lock()
	defer network.mu.Unlock()
	var selected []queuedMessage
	remaining := network.queue[:0]
	for _, message := range network.queue {
		if matches(message) {
			copyOf := message
			copyOf.payload = append([]byte(nil), message.payload...)
			selected = append(selected, copyOf)
			continue
		}
		remaining = append(remaining, message)
	}
	network.queue = remaining
	return selected
}

func (network *simulatedNetwork) deliverFirst(t *testing.T) (bool, error) {
	t.Helper()
	return network.deliverAt(t, 0)
}

func (network *simulatedNetwork) deliverLast(t *testing.T) (bool, error) {
	t.Helper()
	network.mu.Lock()
	index := len(network.queue) - 1
	network.mu.Unlock()
	if index < 0 {
		return false, nil
	}
	return network.deliverAt(t, index)
}

func (network *simulatedNetwork) deliverAt(t *testing.T, index int) (bool, error) {
	t.Helper()
	network.mu.Lock()
	if index < 0 || index >= len(network.queue) {
		network.mu.Unlock()
		return false, nil
	}
	message := network.queue[index]
	copy(network.queue[index:], network.queue[index+1:])
	network.queue = network.queue[:len(network.queue)-1]
	node := network.nodes[message.to]
	network.mu.Unlock()
	if node == nil {
		return true, fmt.Errorf("no node registered at destination %q", message.to)
	}
	err := node.Handle(context.Background(), message.from, append([]byte(nil), message.payload...))
	return true, err
}

func (network *simulatedNetwork) deliverMatching(t *testing.T, matches func(queuedMessage) bool) (bool, error) {
	t.Helper()
	network.mu.Lock()
	index := -1
	for i, message := range network.queue {
		if matches(message) {
			index = i
			break
		}
	}
	network.mu.Unlock()
	if index < 0 {
		return false, nil
	}
	return network.deliverAt(t, index)
}

func (network *simulatedNetwork) deliverAll(t *testing.T, reverse bool, maxSteps int) []error {
	t.Helper()
	var errs []error
	for step := 0; step < maxSteps; step++ {
		var delivered bool
		var err error
		if reverse {
			delivered, err = network.deliverLast(t)
		} else {
			delivered, err = network.deliverFirst(t)
		}
		if !delivered {
			return errs
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if network.pending() != 0 {
		errs = append(errs, fmt.Errorf("network did not quiesce after %d deliveries; %d remain", maxSteps, network.pending()))
	}
	return errs
}

func (network *simulatedNetwork) duplicateFirst(t *testing.T) bool {
	t.Helper()
	network.mu.Lock()
	defer network.mu.Unlock()
	if len(network.queue) == 0 {
		return false
	}
	copyOf := network.queue[0]
	copyOf.payload = append([]byte(nil), copyOf.payload...)
	network.queue = append(network.queue, copyOf)
	return true
}

type recordingStateMachine struct {
	mu       sync.Mutex
	requests []Request
}

func (machine *recordingStateMachine) Apply(_ context.Context, cert CommitCert) error {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	machine.requests = append(machine.requests, CloneRequest(cert.Request))
	return nil
}

func (machine *recordingStateMachine) count() int {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	return len(machine.requests)
}

func (machine *recordingStateMachine) applied(request Request) bool {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	for _, applied := range machine.requests {
		if equalRequests(applied, request) {
			return true
		}
	}
	return false
}

type recordingNotifier struct {
	mu    sync.Mutex
	certs []CommitCert
}

func (notifier *recordingNotifier) NotifyCommitted(_ context.Context, _ ClientID, cert CommitCert) error {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	notifier.certs = append(notifier.certs, CloneCommitCert(cert))
	return nil
}

func (notifier *recordingNotifier) count() int {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	return len(notifier.certs)
}

type testCluster struct {
	network       *simulatedNetwork
	ids           []NodeID
	nodes         map[NodeID]*Node
	machines      map[NodeID]*recordingStateMachine
	notifiers     map[NodeID]*recordingNotifier
	nodePrivate   map[NodeID]ed25519.PrivateKey
	nodePublic    map[NodeID]ed25519.PublicKey
	clientID      ClientID
	clientPrivate ed25519.PrivateKey
	clientPublic  ed25519.PublicKey
}

func newTestCluster(t *testing.T, n, f int) *testCluster {
	t.Helper()
	if n <= 2*f+1 {
		t.Fatalf("test cluster must satisfy n > 2f+1, got n=%d f=%d", n, f)
	}
	network := newSimulatedNetwork()
	ids := make([]NodeID, n)
	privateKeys := make(map[NodeID]ed25519.PrivateKey, n)
	publicKeys := make(map[NodeID]ed25519.PublicKey, n)
	for i := 0; i < n; i++ {
		id := NodeID(fmt.Sprintf("node-%d", i))
		ids[i] = id
		publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		privateKeys[id] = privateKey
		publicKeys[id] = publicKey
	}
	clientPublic, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cluster := &testCluster{
		network:       network,
		ids:           ids,
		nodes:         make(map[NodeID]*Node, n),
		machines:      make(map[NodeID]*recordingStateMachine, n),
		notifiers:     make(map[NodeID]*recordingNotifier, n),
		nodePrivate:   privateKeys,
		nodePublic:    publicKeys,
		clientID:      "test-client",
		clientPrivate: clientPrivate,
		clientPublic:  clientPublic,
	}
	for _, id := range ids {
		machine := &recordingStateMachine{}
		notifier := &recordingNotifier{}
		node, err := NewNode(NodeConfig{
			ID:               id,
			Nodes:            ids,
			FaultBound:       f,
			PrivateKey:       privateKeys[id],
			NodePublicKeys:   publicKeys,
			ClientPublicKeys: map[ClientID]ed25519.PublicKey{cluster.clientID: clientPublic},
			Transport:        network,
			StateMachine:     machine,
			ClientNotifier:   notifier,
		})
		if err != nil {
			t.Fatal(err)
		}
		cluster.nodes[id] = node
		cluster.machines[id] = machine
		cluster.notifiers[id] = notifier
		network.attach(node)
	}
	return cluster
}

func (cluster *testCluster) newProposal(t *testing.T, requestID, body string) Proposal {
	t.Helper()
	proposal, err := NewProposal(requestID, cluster.clientID, []byte(body), cluster.clientPrivate)
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}

func (cluster *testCluster) propose(t *testing.T, proposal Proposal) {
	t.Helper()
	if err := Propose(context.Background(), cluster.clientID, proposal, cluster.ids, cluster.network); err != nil {
		t.Fatal(err)
	}
}

func (cluster *testCluster) deliverClientProposals(t *testing.T) {
	t.Helper()
	for {
		delivered, err := cluster.network.deliverMatching(t, func(message queuedMessage) bool {
			if !strings.HasPrefix(string(message.from), "client:") {
				return false
			}
			decoded, decodeErr := UnmarshalMessage(message.payload)
			return decodeErr == nil && decoded.Kind == MessageProposal
		})
		if err != nil {
			if !errors.Is(err, ErrInvalidClientSig) && !errors.Is(err, ErrInvalidProposalID) && !errors.Is(err, ErrUnknownClient) {
				t.Errorf("deliver client proposal: %v", err)
			}
		}
		if !delivered {
			return
		}
	}
}

func (cluster *testCluster) drain(t *testing.T, reverse bool) {
	t.Helper()
	for _, err := range cluster.network.deliverAll(t, reverse, 10000) {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("protocol message handling failed: %v", err)
		}
	}
}

func makeRequest(proposal Proposal, sequence uint64, valid bool) Request {
	return Request{Proposal: CloneProposal(proposal), Sequence: sequence, Valid: valid}
}
