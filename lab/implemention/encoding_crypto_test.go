package salix

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestProposeIDGenerationAndVerification(t *testing.T) {
	clientPublic, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := NewProposal("req-1", "client-a", []byte("body"), clientPrivate)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProposal(proposal, clientPublic); err != nil {
		t.Fatalf("valid proposal did not verify: %v", err)
	}
	if proposal.ProposeID != ComputeProposeID(proposal) {
		t.Fatal("computed ProposeId differs from generated ID")
	}

	mutated := CloneProposal(proposal)
	mutated.RequestBody = []byte("modified")
	if err := VerifyProposeID(mutated); !errors.Is(err, ErrInvalidProposalID) {
		t.Fatalf("expected invalid ProposeId, got %v", err)
	}
	if _, err := NewProposal("", "", nil, ed25519.PrivateKey{}); err == nil {
		t.Fatal("expected invalid private key to be rejected")
	}
}

func TestCanonicalProposalDoesNotAliasAndSeparatesFields(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	proposalA, err := NewProposal("ab", "c", []byte("d"), key)
	if err != nil {
		t.Fatal(err)
	}
	proposalB, err := NewProposal("a", "bc", []byte("d"), key)
	if err != nil {
		t.Fatal(err)
	}
	if proposalA.ProposeID == proposalB.ProposeID {
		t.Fatal("length-prefixed encoding conflated distinct field boundaries")
	}
	canonical, err := CanonicalProposal(proposalA)
	if err != nil {
		t.Fatal(err)
	}
	canonical[0] ^= 0xff
	canonicalAgain, err := CanonicalProposal(proposalA)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(canonical, canonicalAgain) {
		t.Fatal("canonical encoding leaked a mutable alias")
	}
}

func TestRequestSignaturesBindAllRequestFields(t *testing.T) {
	clientPublic, clientPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	nodePublic, nodePrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := NewProposal("request", "client", []byte("payload"), clientPrivate)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProposal(proposal, clientPublic); err != nil {
		t.Fatal(err)
	}
	request := Request{Proposal: proposal, Sequence: 8, Valid: true}
	signature, err := SignRequest(request, nodePrivate)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyRequestSignature(request, nodePublic, signature); err != nil {
		t.Fatalf("request signature failed: %v", err)
	}
	request.Sequence++
	if err := VerifyRequestSignature(request, nodePublic, signature); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("signature should bind Sequence; got %v", err)
	}
}

func TestCommitCertValidatesDistinctVerifiedSignatures(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "commit-test", "test")
	request := makeRequest(proposal, 0, true)
	first, err := SignRequest(request, cluster.nodePrivate[cluster.ids[0]])
	if err != nil {
		t.Fatal(err)
	}
	second, err := SignRequest(request, cluster.nodePrivate[cluster.ids[1]])
	if err != nil {
		t.Fatal(err)
	}
	cert := CommitCert{Valid: true, Request: request, Threshold: []NodeSignature{
		{NodeID: cluster.ids[0], Signature: first},
		{NodeID: cluster.ids[1], Signature: second},
	}}
	if err := VerifyCommitCert(cert, cluster.nodePublic, 1); err != nil {
		t.Fatalf("valid certificate rejected: %v", err)
	}

	duplicate := CloneCommitCert(cert)
	duplicate.Threshold[1] = NodeSignature{NodeID: cluster.ids[0], Signature: append([]byte(nil), first...)}
	if err := VerifyCommitCert(duplicate, cluster.nodePublic, 1); !errors.Is(err, ErrInvalidCommitCert) {
		t.Fatalf("duplicate signer must not count: %v", err)
	}

	forged := CloneCommitCert(cert)
	forged.Threshold[1].Signature = append([]byte(nil), first...)
	if err := VerifyCommitCert(forged, cluster.nodePublic, 1); !errors.Is(err, ErrInvalidCommitCert) {
		t.Fatalf("signature from wrong node must not verify: %v", err)
	}

	falseRequest := CloneCommitCert(cert)
	falseRequest.Valid = false
	if err := VerifyCommitCert(falseRequest, cluster.nodePublic, 1); !errors.Is(err, ErrInvalidCommitCert) {
		t.Fatalf("false request should not be a commit certificate: %v", err)
	}
}

func TestCommitCertRejectsDuplicateSignerEntries(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "duplicate-signer-entries", "body")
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
		t.Fatalf("duplicate signer entries should be rejected, got %v", err)
	}
}

func TestCommitCertCanonicalEncodingIgnoresThresholdOrder(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "set-order", "body")
	request := makeRequest(proposal, 0, true)
	cert := CommitCert{Valid: true, Request: request}
	for _, id := range cluster.ids[:2] {
		signature, err := SignRequest(request, cluster.nodePrivate[id])
		if err != nil {
			t.Fatal(err)
		}
		cert.Threshold = append(cert.Threshold, NodeSignature{NodeID: id, Signature: signature})
	}
	first, err := CanonicalCommitCert(cert)
	if err != nil {
		t.Fatal(err)
	}
	cert.Threshold[0], cert.Threshold[1] = cert.Threshold[1], cert.Threshold[0]
	second, err := CanonicalCommitCert(cert)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("logical CommitCert encoding depends on signature order")
	}
}

func TestCommitCertMessageRoundTripPreservesSigners(t *testing.T) {
	cluster := newTestCluster(t, 4, 1)
	proposal := cluster.newProposal(t, "round-trip", "body")
	request := makeRequest(proposal, 0, true)
	cert := cluster.makeCert(t, request, cluster.ids[:2])
	payload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalMessage(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.CommitCert.Threshold) != len(cert.Threshold) {
		t.Fatalf("round-trip signer count=%d, want %d; JSON=%s", len(decoded.CommitCert.Threshold), len(cert.Threshold), payload)
	}
	for i, signature := range cert.Threshold {
		if decoded.CommitCert.Threshold[i].NodeID != signature.NodeID {
			t.Fatalf("round-trip signer[%d]=%q, want %q; JSON=%s", i, decoded.CommitCert.Threshold[i].NodeID, signature.NodeID, payload)
		}
	}
}

type recordingTransport struct {
	mu      sync.Mutex
	senders []NodeID
	recvs   []NodeID
	payload [][]byte
	errAt   map[NodeID]error
}

func (transport *recordingTransport) Send(_ context.Context, from, to NodeID, payload []byte) error {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	transport.senders = append(transport.senders, from)
	transport.recvs = append(transport.recvs, to)
	transport.payload = append(transport.payload, append([]byte(nil), payload...))
	return transport.errAt[to]
}

func TestType1BroadcastSendsIndependentlyAndExcludesSelf(t *testing.T) {
	transport := &recordingTransport{errAt: map[NodeID]error{"n2": errors.New("unreachable")}}
	broadcaster := NewType1Broadcaster("n1", []NodeID{"n1", "n2", "n3", "n3"}, transport)
	err := broadcaster.Broadcast(context.Background(), []byte("message"))
	if err == nil {
		t.Fatal("expected per-destination transmission failure")
	}
	if len(transport.recvs) != 2 {
		t.Fatalf("expected distinct peer sends only, got %v", transport.recvs)
	}
	for i, to := range transport.recvs {
		if to == "n1" || transport.senders[i] != "n1" || string(transport.payload[i]) != "message" {
			t.Fatalf("unexpected independent send record: from %q to %q payload %q", transport.senders[i], to, transport.payload[i])
		}
	}
}

func TestType2BroadcastDeduplicatesExactIdentityOnly(t *testing.T) {
	transport := &recordingTransport{}
	type1 := NewType1Broadcaster("n1", []NodeID{"n1", "n2", "n3"}, transport)
	type2 := NewType2Broadcaster(type1)
	first, err := type2.Broadcast(context.Background(), []byte("proposal:A"), []byte("A"))
	if err != nil || !first {
		t.Fatalf("first message should broadcast: first=%t err=%v", first, err)
	}
	second, err := type2.Broadcast(context.Background(), []byte("proposal:A"), []byte("A duplicate with different encoding"))
	if err != nil || second {
		t.Fatalf("duplicate identity should be suppressed: second=%t err=%v", second, err)
	}
	third, err := type2.Broadcast(context.Background(), []byte("proposal:B"), []byte("B"))
	if err != nil || !third {
		t.Fatalf("distinct identity should broadcast: third=%t err=%v", third, err)
	}
	if len(transport.recvs) != 4 {
		t.Fatalf("expected two fan-outs to two peers, got %d sends", len(transport.recvs))
	}
}

func TestType2BroadcastMarksBeforeTransportAndNeverRepeats(t *testing.T) {
	transport := &recordingTransport{errAt: map[NodeID]error{"n2": errors.New("failed")}}
	type2 := NewType2Broadcaster(NewType1Broadcaster("n1", []NodeID{"n1", "n2"}, transport))
	first, err := type2.Broadcast(context.Background(), []byte("identity"), []byte("data"))
	if err == nil || !first {
		t.Fatalf("expected initial attempt and transport error, got first=%t err=%v", first, err)
	}
	second, err := type2.Broadcast(context.Background(), []byte("identity"), []byte("data"))
	if err != nil || second {
		t.Fatalf("Type2 must not retry an identity: second=%t err=%v", second, err)
	}
}

func TestSequenceManagerAllowsManyRequestsAndKeepsFirstObservedWinner(t *testing.T) {
	manager := NewSequenceManager()
	first := Request{Proposal: Proposal{ProposeID: ProposeID{1}}, Sequence: 0, Valid: true}
	second := Request{Proposal: Proposal{ProposeID: ProposeID{2}}, Sequence: 0, Valid: true}
	if !manager.ApplyCommit(first, CommitCert{Valid: true, Request: first}) {
		t.Fatal("first Sequence-0 request should apply")
	}
	if manager.Snapshot() != 1 {
		t.Fatalf("expected one increment, got %d", manager.Snapshot())
	}
	if !manager.ApplyCommit(second, CommitCert{Valid: true, Request: second}) {
		t.Fatal("second request at an already advanced Sequence should still be accepted")
	}
	if manager.Snapshot() != 1 {
		t.Fatalf("same Sequence incremented more than once: %d", manager.Snapshot())
	}
	if !manager.CanApply(0) || manager.CanApply(2) {
		t.Fatal("sequence readiness does not match increment history")
	}
	proposalID, ok := manager.AdvancedBy(0)
	if !ok || proposalID != first.Proposal.ProposeID {
		t.Fatal("first observed CommitCert must own the Sequence increment")
	}
	if manager.ApplyCommit(first, CommitCert{Valid: true, Request: first}) {
		t.Fatal("reapplying one logical Request must be deduplicated")
	}
}

func TestSequenceManagerFirstObservedCCOwnsIncrementBeforeApplication(t *testing.T) {
	manager := NewSequenceManager()
	higher := Request{Proposal: Proposal{ProposeID: ProposeID{9}}, Sequence: 0, Valid: true}
	lower := Request{Proposal: Proposal{ProposeID: ProposeID{3}}, Sequence: 0, Valid: true}
	higherCert := CommitCert{Valid: true, Request: higher}
	lowerCert := CommitCert{Valid: true, Request: lower}
	manager.ObserveCommitCert(higherCert)
	manager.ObserveCommitCert(lowerCert)
	winner, ok := manager.AdvancedBy(0)
	if !ok || winner != higher.Proposal.ProposeID {
		t.Fatalf("increment winner=%v, want first-observed ProposeId %v", winner, higher.Proposal.ProposeID)
	}
	if !manager.ApplyCommit(lower, lowerCert) {
		t.Fatal("a different Request at the same Sequence should still apply")
	}
	if got := manager.Snapshot(); got != 0 {
		t.Fatalf("non-owner CommitCert advanced Sequence to %d before the first CC applied", got)
	}
	if !manager.ApplyCommit(higher, higherCert) {
		t.Fatal("first-observed Request should apply")
	}
	if got := manager.Snapshot(); got != 1 {
		t.Fatalf("first-observed CC should advance frontier once, got %d", got)
	}
}

func TestSequenceManagerObserveSameSequenceCCKeepsFirstOwner(t *testing.T) {
	manager := NewSequenceManager()
	first := Request{Proposal: Proposal{ProposeID: ProposeID{9}}, Sequence: 0, Valid: true}
	second := Request{Proposal: Proposal{ProposeID: ProposeID{1}}, Sequence: 0, Valid: true}
	manager.ObserveCommitCert(CommitCert{Valid: true, Request: first})
	manager.ObserveCommitCert(CommitCert{Valid: true, Request: second})
	if got, ok := manager.AdvancedBy(0); !ok || got != first.Proposal.ProposeID {
		t.Fatalf("same-Sequence CC replaced first owner: got %v, want %v", got, first.Proposal.ProposeID)
	}
	if !manager.ApplyCommit(second, CommitCert{Valid: true, Request: second}) {
		t.Fatal("second same-Sequence request should still apply")
	}
	if got := manager.Snapshot(); got != 0 {
		t.Fatalf("second same-Sequence CC advanced Sequence to %d", got)
	}
	if !manager.ApplyCommit(first, CommitCert{Valid: true, Request: first}) {
		t.Fatal("first CC's Request should apply")
	}
	if got := manager.Snapshot(); got != 1 {
		t.Fatalf("first CC should increment Sequence once, got %d", got)
	}
}

func TestSequenceManagerDefersFutureSequence(t *testing.T) {
	manager := NewSequenceManager()
	future := Request{Proposal: Proposal{ProposeID: ProposeID{2}}, Sequence: 1, Valid: true}
	if manager.ApplyCommit(future, CommitCert{Valid: true, Request: future}) {
		t.Fatal("future sequence must be deferred")
	}
	if manager.Snapshot() != 0 {
		t.Fatalf("future commit unexpectedly advanced Sequence to %d", manager.Snapshot())
	}
}

func TestPhaseTransitionClassification(t *testing.T) {
	if ClassifyPhaseRequest(PhaseCommit, PhasePrepare) != PhaseRequestReplay {
		t.Fatal("past phase request should replay the original response")
	}
	if ClassifyPhaseRequest(PhaseVote, PhaseVote) != PhaseRequestReplay {
		t.Fatal("current phase request should replay the original response")
	}
	if ClassifyPhaseRequest(PhasePrepare, PhaseVote) != PhaseRequestRetry {
		t.Fatal("future phase request should receive Retry")
	}
}

func TestMessageRejectsMalformedAndTrailingJSON(t *testing.T) {
	if _, err := UnmarshalMessage([]byte(`{"kind":"vote"}`)); !errors.Is(err, ErrMalformedMessage) {
		t.Fatalf("missing Vote fields should fail: %v", err)
	}
	if _, err := UnmarshalMessage([]byte(`{"kind":"proposal","proposal":{}} {}`)); !errors.Is(err, ErrMalformedMessage) {
		t.Fatalf("trailing JSON must fail: %v", err)
	}
	if _, err := UnmarshalMessage([]byte(`{"kind":"proposal","unknown":1,"proposal":{}}`)); !errors.Is(err, ErrMalformedMessage) {
		t.Fatalf("unknown fields should fail: %v", err)
	}
}

func TestPrepareResponseSignatureBindsLatestCert(t *testing.T) {
	_, signerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signerPublic := signerPrivate.Public().(ed25519.PublicKey)
	proposal, err := NewProposal("prepare-response", "client", []byte("payload"), signerPrivate)
	if err != nil {
		t.Fatal(err)
	}
	request := Request{Proposal: proposal, Sequence: 0, Valid: true}
	cert := CommitCert{Valid: true, Request: request}
	cert.Threshold = make([]NodeSignature, 2)
	for i, nodeID := range []NodeID{"a", "b"} {
		_, privateKey, keyErr := ed25519.GenerateKey(rand.Reader)
		if keyErr != nil {
			t.Fatal(keyErr)
		}
		signature, signErr := SignRequest(request, privateKey)
		if signErr != nil {
			t.Fatal(signErr)
		}
		cert.Threshold[i] = NodeSignature{NodeID: nodeID, Signature: signature}
	}
	prepareSig, err := SignPrepareResponse("signer", ProposeID{9}, 1, &cert, signerPrivate)
	if err != nil {
		t.Fatal(err)
	}
	message := Message{Kind: MessagePrepareResponse, ProposalID: ProposeID{9}, Sequence: 1, Signer: "signer", Signature: prepareSig, LatestCC: &cert}
	if err := VerifyPrepareResponse(message, signerPublic); err != nil {
		t.Fatalf("valid Prepare response should verify: %v", err)
	}
	message.LatestCC.Request.Sequence++
	if err := VerifyPrepareResponse(message, signerPublic); err == nil {
		t.Fatal("changed latestCC must invalidate Prepare signature")
	}
}

func TestPrepareResponseRejectsWrongPeerAndModifiedSnapshot(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	proposalID := ProposeID{7}
	signature, err := SignPrepareResponse("node-a", proposalID, 4, nil, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	message := Message{Kind: MessagePrepareResponse, ProposalID: proposalID, Sequence: 4, Signer: "node-a", Signature: signature}
	if err := VerifyPrepareResponse(message, publicKey); err != nil {
		t.Fatalf("valid Prepare response failed verification: %v", err)
	}
	message.Sequence++
	if err := VerifyPrepareResponse(message, publicKey); err == nil {
		t.Fatal("modified Prepare snapshot must invalidate its signature")
	}
	message.Sequence = 4
	message.Signer = "node-b"
	if err := VerifyPrepareResponse(message, publicKey); err == nil {
		t.Fatal("Prepare response signer identity is not bound to the signature")
	}
	message.Signer = "node-a"
	otherPublicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyPrepareResponse(message, otherPublicKey); err == nil {
		t.Fatal("Prepare response signed by a different peer must fail")
	}
}
