package salix

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestTCPFrameRoundTrip(t *testing.T) {
	var frame bytes.Buffer
	wantFrom := NodeID("node-7")
	wantPayload := []byte{0, 1, 2, 0xff, 's', 'a', 'l', 'i', 'x'}
	if err := writeTCPFrame(&frame, wantFrom, wantPayload); err != nil {
		t.Fatal(err)
	}
	gotFrom, gotPayload, err := readTCPFrame(&frame)
	if err != nil {
		t.Fatal(err)
	}
	if gotFrom != wantFrom {
		t.Fatalf("sender=%q, want %q", gotFrom, wantFrom)
	}
	if !bytes.Equal(gotPayload, wantPayload) {
		t.Fatalf("payload=%v, want %v", gotPayload, wantPayload)
	}
}

func TestTCPFrameRejectsOversizeBeforeAllocation(t *testing.T) {
	var header [6]byte
	binary.BigEndian.PutUint16(header[:2], 4)
	binary.BigEndian.PutUint32(header[2:], uint32(maxTCPMessageSize+1))
	if _, _, err := readTCPFrame(bytes.NewReader(header[:])); err == nil {
		t.Fatal("oversized TCP payload was accepted")
	}
}

func TestTCPClusterReachesConsensusAcrossIndependentConnections(t *testing.T) {
	const nodeCount = 4
	const faultBound = 1
	ids := make([]NodeID, nodeCount)
	listeners := make([]net.Listener, nodeCount)
	endpoints := make(map[NodeID]string, nodeCount)
	nodePrivate := make(map[NodeID]ed25519.PrivateKey, nodeCount)
	nodePublic := make(map[NodeID]ed25519.PublicKey, nodeCount)
	for i := 0; i < nodeCount; i++ {
		id := NodeID(fmt.Sprintf("tcp-node-%d", i))
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners[i] = listener
		ids[i] = id
		endpoints[id] = listener.Addr().String()
		publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		nodePrivate[id] = privateKey
		nodePublic[id] = publicKey
	}
	clientID := ClientID("tcp-client")
	clientPublic, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	transport, err := NewTCPTransport(endpoints)
	if err != nil {
		t.Fatal(err)
	}
	transport.SetTimeout(10 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErrors := make(chan error, nodeCount)
	machines := make([]*recordingStateMachine, nodeCount)
	for i, id := range ids {
		machine := &recordingStateMachine{}
		machines[i] = machine
		node, err := NewNode(NodeConfig{
			ID:               id,
			Nodes:            ids,
			FaultBound:       faultBound,
			PrivateKey:       nodePrivate[id],
			NodePublicKeys:   nodePublic,
			ClientPublicKeys: map[ClientID]ed25519.PublicKey{clientID: clientPublic},
			Transport:        transport,
			StateMachine:     machine,
		})
		if err != nil {
			t.Fatal(err)
		}
		listener := listeners[i]
		go func() {
			serveErrors <- ServeTCP(ctx, listener, node)
		}()
	}
	defer func() {
		cancel()
		for _, listener := range listeners {
			_ = listener.Close()
		}
	}()

	proposal, err := NewProposal("tcp-e2e", clientID, []byte("actual-tcp-consensus"), clientPrivate)
	if err != nil {
		t.Fatal(err)
	}
	proposeCtx, proposeCancel := context.WithTimeout(ctx, 10*time.Second)
	defer proposeCancel()
	if err := Propose(proposeCtx, clientID, proposal, ids, transport); err != nil {
		t.Fatalf("Propose over TCP: %v", err)
	}

	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		allApplied := true
		for _, machine := range machines {
			if !machine.applied(Request{Proposal: proposal, Sequence: 0, Valid: true}) {
				allApplied = false
				break
			}
		}
		if allApplied {
			for i, machine := range machines {
				if got := machine.count(); got != 1 {
					t.Errorf("node %s applied %d requests, want 1", ids[i], got)
				}
			}
			return
		}
		select {
		case serveErr := <-serveErrors:
			if serveErr != nil {
				t.Fatalf("TCP node server stopped unexpectedly: %v", serveErr)
			}
		case <-ticker.C:
		case <-deadline.C:
			t.Fatal("timed out waiting for all TCP nodes to apply CommitCert")
		}
	}
}
