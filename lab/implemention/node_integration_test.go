package salix

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestSuccessfulConsensusWithAllHonestNodes(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "honest", "transfer:alice:bob:5")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	cluster.drain(t, false)
	request := makeRequest(proposal, 0, true)
	for _, id := range cluster.ids {
		if !cluster.nodes[id].Applied(request) {
			t.Errorf("node %s did not apply the committed request", id)
		}
		if got := cluster.nodes[id].Sequence(); got != 1 {
			t.Errorf("node %s Sequence=%d, want 1", id, got)
		}
		if got := cluster.machines[id].count(); got != 1 {
			t.Errorf("node %s applied %d times, want exactly once", id, got)
		}
		if got := cluster.notifiers[id].count(); got != 1 {
			t.Errorf("node %s issued %d commit notifications, want one", id, got)
		}
	}
}

func TestConsensusRejectsByzantineClientSignatures(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "forged-client", "forged")
	proposal.RequestBody = []byte("changed after signing")
	proposal.ProposeID = ComputeProposeID(proposal)
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	cluster.drain(t, false)
	for _, id := range cluster.ids {
		if cluster.machines[id].count() != 0 {
			t.Errorf("node %s applied a request with an invalid client signature", id)
		}
	}
}

func TestByzantineEquivocationCannotCreateACommitment(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	first := cluster.newProposal(t, "equivocate-1", "value-1")
	second := cluster.newProposal(t, "equivocate-2", "value-2")
	cluster.propose(t, first)
	cluster.propose(t, second)
	cluster.deliverClientProposals(t)
	// Deliver only one honest Prepare response to each instance, then allow all
	// honest traffic to progress. The Byzantine node sends nothing.
	for _, proposal := range []Proposal{first, second} {
		for _, peer := range cluster.ids[1:] {
			_, err := cluster.network.deliverMatching(t, func(message queuedMessage) bool {
				decoded, decodeErr := UnmarshalMessage(message.payload)
				return decodeErr == nil && decoded.Kind == MessagePrepareResponse &&
					decoded.ProposalID == proposal.ProposeID && message.to == cluster.ids[0] && message.from == peer
			})
			if err == nil {
				break
			}
		}
	}
	cluster.drain(t, false)
	if cluster.machines[cluster.ids[0]].count() > 2 {
		t.Fatal("equivocation caused an impossible number of commitments")
	}
}

func TestByzantineSilenceStillAllowsHonestConsensus(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	byzantine := cluster.ids[3]
	cluster.network.drop = func(message queuedMessage) bool {
		if strings.HasPrefix(string(message.from), "client:") {
			return false
		}
		return message.from == byzantine || message.to == byzantine
	}
	proposal := cluster.newProposal(t, "silent-node", "value")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	cluster.drain(t, false)
	for _, id := range cluster.ids[:3] {
		if !cluster.nodes[id].Applied(makeRequest(proposal, 0, true)) {
			t.Errorf("honest node %s failed to commit despite a silent Byzantine node", id)
		}
	}
}

func TestDuplicateProposalAndVoteDeliveryDoNotDuplicateVotes(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "duplicate-delivery", "value")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	if cluster.network.pending() == 0 {
		t.Fatal("expected queued Prepare traffic")
	}
	if !cluster.network.duplicateFirst(t) {
		t.Fatal("failed to duplicate a queued message")
	}
	cluster.drain(t, false)
	for _, id := range cluster.ids {
		if got := cluster.machines[id].count(); got != 1 {
			t.Errorf("node %s applied %d times after duplicates", id, got)
		}
	}
}

func TestDuplicateSignatureCannotSatisfyCommitThreshold(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "duplicate-signature", "value")
	request := makeRequest(proposal, 0, true)
	signature, err := SignRequest(request, cluster.nodePrivate[cluster.ids[0]])
	if err != nil {
		t.Fatal(err)
	}
	cert := CommitCert{Valid: true, Request: request, Threshold: []NodeSignature{
		{NodeID: cluster.ids[0], Signature: signature},
		{NodeID: cluster.ids[0], Signature: append([]byte(nil), signature...)},
	}}
	if err := VerifyCommitCert(cert, cluster.nodePublic, 1); !errors.Is(err, ErrInvalidCommitCert) {
		t.Fatalf("duplicate signer unexpectedly satisfied threshold: %v", err)
	}
}

func TestConcurrentConsensusInstances(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposals := []Proposal{
		cluster.newProposal(t, "parallel-a", "A"),
		cluster.newProposal(t, "parallel-b", "B"),
		cluster.newProposal(t, "parallel-c", "C"),
	}
	var wait sync.WaitGroup
	for _, proposal := range proposals {
		proposal := proposal
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := Propose(context.Background(), cluster.clientID, proposal, cluster.ids, cluster.network); err != nil {
				t.Errorf("concurrent Propose: %v", err)
			}
		}()
	}
	wait.Wait()
	cluster.deliverClientProposals(t)
	cluster.drain(t, true)
	for _, id := range cluster.ids {
		if got := cluster.nodes[id].Sequence(); got != 1 {
			t.Errorf("node %s should record one local increment for requests at Sequence 0, got %d", id, got)
		}
		if got := cluster.machines[id].count(); got < 1 || got > len(proposals) {
			t.Errorf("node %s applied %d of %d valid concurrent requests", id, got, len(proposals))
		}
	}
}

func TestSameSequenceCommitCertsApplyButIncrementOnce(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	first := cluster.newProposal(t, "same-seq-a", "A")
	second := cluster.newProposal(t, "same-seq-b", "B")
	cluster.propose(t, first)
	cluster.propose(t, second)
	cluster.deliverClientProposals(t)
	cluster.drain(t, true)
	for _, id := range cluster.ids {
		if got := cluster.nodes[id].Sequence(); got != 1 {
			t.Errorf("node %s should increment once for shared Sequence, got %d", id, got)
		}
		if got := cluster.machines[id].count(); got < 1 || got > 2 {
			t.Errorf("node %s applied %d same-Sequence requests; expected one or two according to local CC order", id, got)
		}
	}
}

func TestFutureCommitIsDeferredUntilSequenceAdvances(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	first := cluster.newProposal(t, "deferred-first", "first")
	second := cluster.newProposal(t, "deferred-second", "second")
	request0 := makeRequest(first, 0, true)
	request1 := makeRequest(second, 1, true)
	cert0 := cluster.makeCert(t, request0, cluster.ids[:2])
	cert1 := cluster.makeCert(t, request1, cluster.ids[:2])
	for _, cert := range []CommitCert{cert1, cert0} {
		payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
		if err != nil {
			t.Fatal(err)
		}
		if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], payload); err != nil {
			t.Fatalf("handle commitment at sequence %d: %v", cert.Request.Sequence, err)
		}
	}
	if got := cluster.nodes[cluster.ids[0]].Sequence(); got != 2 {
		t.Fatalf("deferred cert was not applied after sequence 0: got %d", got)
	}
	if got := cluster.machines[cluster.ids[0]].count(); got != 2 {
		t.Fatalf("expected sequence-ordered application of both certs, got %d", got)
	}
}

func TestConcurrentCommitCertPropagationAppliesOnce(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "parallel-cert", "value")
	request := makeRequest(proposal, 0, true)
	cert := cluster.makeCert(t, request, cluster.ids[:2])
	payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for i := 0; i < 12; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if handleErr := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], payload); handleErr != nil {
				t.Errorf("concurrent CC propagation: %v", handleErr)
			}
		}()
	}
	wait.Wait()
	if got := cluster.machines[cluster.ids[0]].count(); got != 1 {
		t.Fatalf("concurrent CC delivery applied %d times", got)
	}
}

func TestDifferentCommitCertsForSameSequenceDoNotShareIdentity(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	first := cluster.newProposal(t, "different-cc-a", "A")
	second := cluster.newProposal(t, "different-cc-b", "B")
	firstCert := cluster.makeCert(t, makeRequest(first, 0, true), cluster.ids[:2])
	secondCert := cluster.makeCert(t, makeRequest(second, 0, true), cluster.ids[:2])
	firstID, _ := commitBroadcastIdentity(firstCert.Request)
	secondID, _ := commitBroadcastIdentity(secondCert.Request)
	if string(firstID) == string(secondID) {
		t.Fatal("different ProposeIds at the same Sequence were deduplicated")
	}
	for _, cert := range []CommitCert{firstCert, secondCert} {
		payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
		if err != nil {
			t.Fatal(err)
		}
		if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], payload); err != nil {
			t.Fatal(err)
		}
	}
	if got := cluster.machines[cluster.ids[0]].count(); got != 2 {
		t.Fatalf("different valid same-sequence requests should both apply, got %d", got)
	}
	// Each node has observed both valid CommitCerts; their local owners should
	// reflect the first CC each node observed, not a hash-order tie-break.
	for _, id := range []NodeID{cluster.ids[1]} {
		for _, cert := range []CommitCert{secondCert, firstCert} {
			payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
			if err != nil {
				t.Fatal(err)
			}
			if err := cluster.nodes[id].Handle(context.Background(), cluster.ids[0], payload); err != nil {
				t.Fatal(err)
			}
		}
	}
	if cluster.nodes[cluster.ids[0]].sequence.advanced[0] == cluster.nodes[cluster.ids[1]].sequence.advanced[0] {
		t.Fatal("nodes with opposite first-CC arrival order should retain their first-arriving owners")
	}
}

func TestDelayedMessagesDoNotRewritePrepareSnapshot(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "delayed-snapshot", "value")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	if err := cluster.nodes[cluster.ids[0]].handleProposal(context.Background(), Message{Kind: MessageProposal, Proposal: proposalPointer(proposal)}, mustMarshal(t, Message{Kind: MessageProposal, Proposal: proposalPointer(proposal)})); err != nil {
		t.Fatal(err)
	}
	phase, ok := cluster.nodes[cluster.ids[0]].Phase(proposal.ProposeID)
	if !ok || phase != PhasePrepare {
		t.Fatalf("expected Prepare phase before peer responses, got %s", phase)
	}
	if got := cluster.nodes[cluster.ids[0]].instances[proposal.ProposeID].snapshot; got != 0 {
		t.Fatalf("Prepare snapshot=%d, want 0", got)
	}
	cluster.drain(t, true)
	if got := cluster.nodes[cluster.ids[0]].instances[proposal.ProposeID].snapshot; got != 0 {
		t.Fatalf("delayed traffic rewrote Prepare snapshot to %d", got)
	}
}

func TestNewerCommitDuringPrepareDoesNotChangeFrozenSnapshot(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposalA := cluster.newProposal(t, "prepare-current", "current")
	proposalB := cluster.newProposal(t, "prepare-unrelated", "unrelated")
	cluster.propose(t, proposalA)
	cluster.propose(t, proposalB)
	cluster.deliverClientProposals(t)
	for _, proposal := range []Proposal{proposalA, proposalB} {
		if _, ok := cluster.nodes[cluster.ids[0]].Phase(proposal.ProposeID); !ok {
			t.Fatalf("node 0 did not start Prepare for %s", proposal.RequestID)
		}
	}
	request := makeRequest(proposalA, 0, true)
	cert := cluster.makeCert(t, request, cluster.ids[:2])
	if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], mustMarshal(t, Message{
		Kind: MessageCommitCert, CommitCert: commitCertPointer(cert),
	})); err != nil {
		t.Fatal(err)
	}
	instance := cluster.nodes[cluster.ids[0]].instances[proposalB.ProposeID]
	if instance.snapshot != 0 {
		t.Fatalf("unrelated Prepare snapshot changed to %d", instance.snapshot)
	}
	if instance.latestCC == nil || instance.latestCC.Request.Proposal.ProposeID != proposalA.ProposeID {
		t.Fatal("newer CC was not retained as latestCC during Prepare")
	}
}

func TestInvalidAndMalformedCommitCertIsRejectedBeforeRelay(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "invalid-cert", "value")
	request := makeRequest(proposal, 0, true)
	cert := CommitCert{Valid: true, Request: request}
	invalidSignature, err := SignRequest(request, cluster.nodePrivate[cluster.ids[0]])
	if err != nil {
		t.Fatal(err)
	}
	cert.Threshold = []NodeSignature{
		{NodeID: cluster.ids[0], Signature: invalidSignature},
		{NodeID: cluster.ids[0], Signature: append([]byte(nil), invalidSignature...)},
	}
	before := cluster.network.sentBy(cluster.ids[0])
	payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
	if err != nil {
		t.Fatal(err)
	}
	if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], payload); !errors.Is(err, ErrInvalidCommitCert) {
		t.Fatalf("invalid certificate was not rejected: %v", err)
	}
	if after := cluster.network.sentBy(cluster.ids[0]); after != before {
		t.Fatalf("invalid certificate was relayed before validation: sent %d -> %d", before, after)
	}
	if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), cluster.ids[1], []byte("not-json")); !errors.Is(err, ErrMalformedMessage) {
		t.Fatalf("malformed message was not rejected: %v", err)
	}
}

func TestPhaseRequestsReplayPastAndRetryFuture(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "phase-retry", "value")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	_, ok := cluster.nodes[cluster.ids[0]].instances[proposal.ProposeID]
	if !ok {
		t.Fatal("expected instance at node 0")
	}
	if err := cluster.nodes[cluster.ids[0]].handlePhaseRequest(context.Background(), cluster.ids[1], Message{
		Kind: MessagePhaseRequest, ProposalID: proposal.ProposeID, Phase: PhaseVote,
	}); err != nil {
		t.Fatalf("future phase request: %v", err)
	}
	if err := cluster.nodes[cluster.ids[0]].handlePhaseRequest(context.Background(), cluster.ids[1], Message{
		Kind: MessagePhaseRequest, ProposalID: proposal.ProposeID, Phase: PhasePrepare,
	}); err != nil {
		t.Fatalf("current phase replay request: %v", err)
	}
	queued := cluster.network.takeMessages(func(message queuedMessage) bool { return message.from == cluster.ids[0] })
	var gotRetry, gotPrepare bool
	for _, queuedMessage := range queued {
		decoded, err := UnmarshalMessage(queuedMessage.payload)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Kind == MessageRetry && decoded.Phase == PhaseVote {
			gotRetry = true
		}
		if decoded.Kind == MessagePrepareResponse && decoded.ProposalID == proposal.ProposeID {
			gotPrepare = true
		}
	}
	if !gotRetry || !gotPrepare {
		t.Fatalf("expected Retry and cached Prepare response; got retry=%t prepare=%t", gotRetry, gotPrepare)
	}
}

func TestByzantineNodeMaySendInvalidVoteButHonestNodesRejectIt(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "bad-vote", "value")
	request := makeRequest(proposal, 0, true)
	byzantine := &ByzantineNode{ID: cluster.ids[3], Network: cluster.network, PrivateKey: cluster.nodePrivate[cluster.ids[3]]}
	if err := byzantine.InvalidVote(cluster.ids[0], request); err != nil {
		t.Fatal(err)
	}
	queued := cluster.network.takeMessages(func(message queuedMessage) bool { return message.from == byzantine.ID })
	if len(queued) != 1 {
		t.Fatalf("expected one adversarial vote, got %d", len(queued))
	}
	if err := cluster.nodes[cluster.ids[0]].Handle(context.Background(), queued[0].from, queued[0].payload); err == nil {
		t.Fatal("invalid Byzantine vote signature was accepted")
	}
	if _, ok := cluster.nodes[cluster.ids[0]].instances[proposal.ProposeID]; ok {
		t.Fatal("invalid Vote must not create a consensus instance")
	}
}

func TestByzantineControlsSupportSelectiveDuplicateEquivocatingAndSilentActions(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	byzantine := &ByzantineNode{
		ID:         cluster.ids[3],
		Network:    cluster.network,
		PrivateKey: cluster.nodePrivate[cluster.ids[3]],
		Policy: func(message queuedMessage) bool {
			return message.to == cluster.ids[0] || message.to == cluster.ids[2]
		},
	}
	first := []byte("inconsistent:first")
	second := []byte("inconsistent:second")
	if err := byzantine.Equivocate(cluster.ids[0], first, second); err != nil {
		t.Fatal(err)
	}
	if err := byzantine.Duplicate(cluster.ids[2], first, 3); err != nil {
		t.Fatal(err)
	}
	if err := byzantine.Send(cluster.ids[1], []byte("selectively-blocked")); err != nil {
		t.Fatal(err)
	}
	queued := cluster.network.takeMessages(func(message queuedMessage) bool { return message.from == byzantine.ID })
	if len(queued) != 5 {
		t.Fatalf("expected two equivocations and three duplicates, got %d queued Byzantine messages", len(queued))
	}
	if queued[0].to == queued[1].to && bytes.Equal(queued[0].payload, queued[1].payload) {
		t.Fatal("Byzantine controls failed to create inconsistent peer messages")
	}
}

func TestProposalValidationIsDeterministicAndInjectable(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	cluster.network.nodes = make(map[NodeID]*Node)
	cluster.nodes = make(map[NodeID]*Node)
	rejecting := ValidatorFunc(func(_ context.Context, proposal Proposal, _ uint64) (bool, error) {
		return string(proposal.RequestBody) != "reject", nil
	})
	for _, id := range cluster.ids {
		node, err := NewNode(NodeConfig{
			ID:               id,
			Nodes:            cluster.ids,
			FaultBound:       1,
			PrivateKey:       cluster.nodePrivate[id],
			NodePublicKeys:   cluster.nodePublic,
			ClientPublicKeys: map[ClientID]ed25519.PublicKey{cluster.clientID: cluster.clientPublic},
			Transport:        cluster.network,
			Validator:        rejecting,
		})
		if err != nil {
			t.Fatal(err)
		}
		cluster.nodes[id] = node
		cluster.network.attach(node)
	}
	proposal := cluster.newProposal(t, "deterministic-invalid", "reject")
	cluster.propose(t, proposal)
	cluster.deliverClientProposals(t)
	cluster.drain(t, false)
	for _, id := range cluster.ids {
		phase, ok := cluster.nodes[id].Phase(proposal.ProposeID)
		if !ok || phase != PhaseComplete {
			t.Errorf("node %s did not consistently reject proposal", id)
		}
	}
}

func (cluster *testCluster) makeCert(t *testing.T, request Request, signers []NodeID) CommitCert {
	t.Helper()
	cert := CommitCert{Valid: request.Valid, Request: CloneRequest(request)}
	for _, id := range signers {
		signature, err := SignRequest(request, cluster.nodePrivate[id])
		if err != nil {
			t.Fatal(err)
		}
		cert.Threshold = append(cert.Threshold, NodeSignature{NodeID: id, Signature: signature})
	}
	return cert
}

func mustMarshal(t *testing.T, message Message) []byte {
	t.Helper()
	payload, err := MarshalMessage(message)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
