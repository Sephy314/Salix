package salix

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"sort"
	"sync"
)

type NodeConfig struct {
	ID               NodeID
	Nodes            []NodeID
	FaultBound       int
	PrivateKey       ed25519.PrivateKey
	NodePublicKeys   map[NodeID]ed25519.PublicKey
	ClientPublicKeys map[ClientID]ed25519.PublicKey
	Transport        Transport
	Validator        Validator
	StateMachine     StateMachine
	ClientNotifier   ClientNotifier
}

type consensusInstance struct {
	proposal         Proposal
	snapshot         uint64
	latestCC         *CommitCert
	request          *Request
	phase            Phase
	validating       bool
	invalid          bool
	prepareAnnounced bool
	prepareResponses map[NodeID]Message
	votes            map[NodeID][]byte
	commitResponses  map[NodeID]struct{}
	phaseResponses   map[Phase]Message
	certFormed       bool
	certBroadcast    bool
	complete         bool
}

type Node struct {
	id               NodeID
	nodes            []NodeID
	peers            map[NodeID]struct{}
	faultBound       int
	privateKey       ed25519.PrivateKey
	nodePublicKeys   map[NodeID]ed25519.PublicKey
	clientPublicKeys map[ClientID]ed25519.PublicKey
	transport        Transport
	type1            *Type1Broadcaster
	type2            *Type2Broadcaster
	validator        Validator
	stateMachine     StateMachine
	notifier         ClientNotifier
	sequence         *SequenceManager

	mu             sync.Mutex
	instances      map[ProposeID]*consensusInstance
	pendingPrepare map[ProposeID]map[NodeID]Message
	pendingVotes   map[[32]byte]map[NodeID]Message
	applied        map[[32]byte]struct{}
	pendingCerts   map[[32]byte]CommitCert
	requestsByID   map[ProposeID]Request
	applyMu        sync.Mutex
}

func NewNode(config NodeConfig) (*Node, error) {
	if config.ID == "" {
		return nil, errors.New("node ID must not be empty")
	}
	if config.FaultBound < 0 {
		return nil, fmt.Errorf("fault bound must be non-negative: %d", config.FaultBound)
	}
	if len(config.PrivateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 private key length: %d", len(config.PrivateKey))
	}
	if config.Transport == nil {
		return nil, errors.New("transport must not be nil")
	}
	if len(config.Nodes) == 0 {
		return nil, errors.New("node set must not be empty")
	}
	if len(config.Nodes) <= 2*config.FaultBound+1 {
		return nil, fmt.Errorf("node set size %d must satisfy n > 2f+1 for f=%d", len(config.Nodes), config.FaultBound)
	}

	nodes := append([]NodeID(nil), config.Nodes...)
	peers := make(map[NodeID]struct{}, len(nodes)-1)
	seenNodes := make(map[NodeID]struct{}, len(nodes))
	containsSelf := false
	for _, id := range nodes {
		if id == "" {
			return nil, errors.New("node set contains an empty ID")
		}
		if _, exists := seenNodes[id]; exists {
			return nil, fmt.Errorf("node set contains duplicate ID %q", id)
		}
		seenNodes[id] = struct{}{}
		if id == config.ID {
			containsSelf = true
		} else {
			peers[id] = struct{}{}
		}
	}
	if !containsSelf {
		return nil, errors.New("node set does not contain this node")
	}
	if len(config.NodePublicKeys) < len(nodes) {
		return nil, fmt.Errorf("need a public key for each of the %d nodes", len(nodes))
	}
	publicKeys := make(map[NodeID]ed25519.PublicKey, len(config.NodePublicKeys))
	for id, key := range config.NodePublicKeys {
		if _, known := seenNodes[id]; !known {
			return nil, fmt.Errorf("public key configured for unknown node %q", id)
		}
		if len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("invalid Ed25519 public key length for node %q: %d", id, len(key))
		}
		publicKeys[id] = append(ed25519.PublicKey(nil), key...)
	}
	if !publicKeys[config.ID].Equal(config.PrivateKey.Public().(ed25519.PublicKey)) {
		return nil, errors.New("local public key does not match private key")
	}

	clientKeys := make(map[ClientID]ed25519.PublicKey, len(config.ClientPublicKeys))
	for id, key := range config.ClientPublicKeys {
		if id == "" || len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("invalid Ed25519 public key configured for client %q", id)
		}
		clientKeys[id] = append(ed25519.PublicKey(nil), key...)
	}
	if config.Validator == nil {
		config.Validator = AcceptAllValidator{}
	}
	if config.StateMachine == nil {
		config.StateMachine = NoopStateMachine{}
	}
	if config.ClientNotifier == nil {
		config.ClientNotifier = NoopClientNotifier{}
	}

	node := &Node{
		id:               config.ID,
		nodes:            nodes,
		peers:            peers,
		faultBound:       config.FaultBound,
		privateKey:       append(ed25519.PrivateKey(nil), config.PrivateKey...),
		nodePublicKeys:   publicKeys,
		clientPublicKeys: clientKeys,
		transport:        config.Transport,
		validator:        config.Validator,
		stateMachine:     config.StateMachine,
		notifier:         config.ClientNotifier,
		sequence:         NewSequenceManager(),
		instances:        make(map[ProposeID]*consensusInstance),
		pendingPrepare:   make(map[ProposeID]map[NodeID]Message),
		pendingVotes:     make(map[[32]byte]map[NodeID]Message),
		applied:          make(map[[32]byte]struct{}),
		pendingCerts:     make(map[[32]byte]CommitCert),
		requestsByID:     make(map[ProposeID]Request),
	}
	node.type1 = NewType1Broadcaster(config.ID, nodes, config.Transport)
	node.type2 = NewType2Broadcaster(node.type1)
	return node, nil
}

func (node *Node) ID() NodeID {
	return node.id
}

func (node *Node) Sequence() uint64 {
	return node.sequence.Snapshot()
}

func (node *Node) Phase(proposalID ProposeID) (Phase, bool) {
	node.mu.Lock()
	defer node.mu.Unlock()
	instance, exists := node.instances[proposalID]
	if !exists {
		return PhaseUnknown, false
	}
	return instance.phase, true
}

func (node *Node) Applied(request Request) bool {
	key, err := requestMapKey(request)
	if err != nil {
		return false
	}
	node.mu.Lock()
	defer node.mu.Unlock()
	_, exists := node.applied[key]
	return exists
}

func (node *Node) Handle(ctx context.Context, from NodeID, payload []byte) error {
	message, err := UnmarshalMessage(payload)
	if err != nil {
		return err
	}
	if message.Kind != MessageProposal {
		if _, known := node.peers[from]; !known {
			return fmt.Errorf("message sender %q is not a peer of %q", from, node.id)
		}
	}
	switch message.Kind {
	case MessageProposal:
		return node.handleProposal(ctx, message, payload)
	case MessagePrepareResponse:
		return node.handlePrepareResponse(ctx, from, message)
	case MessageVote:
		return node.handleVote(ctx, from, message)
	case MessageCommitCert:
		return node.handleCommitCert(ctx, from, *message.CommitCert, payload)
	case MessagePhaseRequest:
		return node.handlePhaseRequest(ctx, from, message)
	case MessageRetry:
		// Retry is a scheduling hint only, never a vote or endorsement.
		return nil
	default:
		return fmt.Errorf("unsupported message kind %q", message.Kind)
	}
}

func (node *Node) handleProposal(ctx context.Context, message Message, raw []byte) error {
	proposal := CloneProposal(*message.Proposal)
	identity, err := proposalBroadcastIdentity(proposal)
	if err != nil {
		return err
	}
	_, relayErr := node.type2.Broadcast(ctx, identity, raw)

	if err := VerifyProposeID(proposal); err != nil {
		return errors.Join(relayErr, err)
	}
	snapshot, latestCC := node.sequence.PrepareSnapshot()

	node.mu.Lock()
	if prior, exists := node.requestsByID[proposal.ProposeID]; exists {
		if !equalProposals(prior.Proposal, proposal) {
			node.mu.Unlock()
			return errors.Join(relayErr, ErrInvalidProposalID)
		}
		node.mu.Unlock()
		return relayErr
	}
	if existing := node.instances[proposal.ProposeID]; existing != nil {
		node.mu.Unlock()
		return relayErr
	}
	instance := &consensusInstance{
		proposal:         proposal,
		snapshot:         snapshot,
		latestCC:         latestCC,
		phase:            PhasePrepare,
		validating:       true,
		prepareResponses: make(map[NodeID]Message),
		votes:            make(map[NodeID][]byte),
		commitResponses:  make(map[NodeID]struct{}),
		phaseResponses:   make(map[Phase]Message),
	}
	for peer, response := range node.pendingPrepare[proposal.ProposeID] {
		instance.prepareResponses[peer] = response
	}
	delete(node.pendingPrepare, proposal.ProposeID)
	node.instances[proposal.ProposeID] = instance
	node.mu.Unlock()

	publicKey, exists := node.clientPublicKeys[proposal.ClientID]
	if !exists {
		node.markInvalid(instance)
		return errors.Join(relayErr, fmt.Errorf("unknown client %q", proposal.ClientID))
	}
	if err := VerifyProposal(proposal, publicKey); err != nil {
		node.markInvalid(instance)
		return errors.Join(relayErr, err)
	}
	valid, validationErr := node.validator.Validate(ctx, CloneProposal(proposal), snapshot)
	if validationErr != nil {
		node.markInvalid(instance)
		return errors.Join(relayErr, validationErr)
	}

	node.mu.Lock()
	instance.validating = false
	if !valid {
		instance.invalid = true
		instance.phase = PhaseComplete
		node.mu.Unlock()
		return relayErr
	}
	request := Request{Proposal: CloneProposal(proposal), Sequence: snapshot, Valid: true}
	instance.request = &request
	node.requestsByID[proposal.ProposeID] = CloneRequest(request)
	prepareResponse := Message{
		Kind:       MessagePrepareResponse,
		ProposalID: proposal.ProposeID,
		Sequence:   snapshot,
		Signer:     node.id,
	}
	if latestCC != nil {
		copy := CloneCommitCert(*latestCC)
		prepareResponse.LatestCC = &copy
	}
	prepareResponse.Signature, err = SignPrepareResponse(prepareResponse.Signer, prepareResponse.ProposalID, prepareResponse.Sequence, prepareResponse.LatestCC, node.privateKey)
	if err != nil {
		instance.validating = false
		instance.invalid = true
		instance.phase = PhaseComplete
		node.mu.Unlock()
		return errors.Join(relayErr, err)
	}
	instance.phaseResponses[PhasePrepare] = prepareResponse
	node.mu.Unlock()

	responseBytes, err := MarshalMessage(prepareResponse)
	if err != nil {
		return errors.Join(relayErr, err)
	}
	responseIdentity, err := prepareResponseBroadcastIdentity(prepareResponse)
	if err != nil {
		return errors.Join(relayErr, err)
	}
	_, responseErr := node.type2.Broadcast(ctx, responseIdentity, responseBytes)

	node.mu.Lock()
	instance.prepareAnnounced = true
	voteMessage := node.advanceFromPrepareLocked(instance)
	node.mu.Unlock()

	voteErr := node.broadcastVote(ctx, voteMessage)
	return errors.Join(relayErr, responseErr, voteErr)
}

func (node *Node) markInvalid(instance *consensusInstance) {
	node.mu.Lock()
	instance.validating = false
	instance.invalid = true
	instance.phase = PhaseComplete
	node.mu.Unlock()
}

func (node *Node) handlePrepareResponse(ctx context.Context, from NodeID, message Message) error {
	if message.Signer == node.id {
		return nil
	}
	if _, known := node.peers[message.Signer]; !known {
		return fmt.Errorf("Prepare response signer %q is not a peer", message.Signer)
	}
	if err := VerifyPrepareResponse(message, node.nodePublicKeys[message.Signer]); err != nil {
		return err
	}
	if message.LatestCC != nil {
		certPayload, err := MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(*message.LatestCC)})
		if err != nil {
			return err
		}
		if err := node.handleCommitCert(ctx, from, *message.LatestCC, certPayload); err != nil {
			return err
		}
	}
	identity, err := prepareResponseBroadcastIdentity(message)
	if err != nil {
		return err
	}
	responseBytes, err := MarshalMessage(message)
	if err != nil {
		return err
	}
	if _, err := node.type2.Broadcast(ctx, identity, responseBytes); err != nil {
		return err
	}
	node.mu.Lock()
	instance := node.instances[message.ProposalID]
	if instance == nil {
		if node.pendingPrepare[message.ProposalID] == nil {
			node.pendingPrepare[message.ProposalID] = make(map[NodeID]Message)
		}
		if _, exists := node.pendingPrepare[message.ProposalID][message.Signer]; !exists {
			node.pendingPrepare[message.ProposalID][message.Signer] = message
		}
		node.mu.Unlock()
		return nil
	}
	if instance.invalid || instance.phase > PhasePrepare {
		node.mu.Unlock()
		return nil
	}
	if _, exists := instance.prepareResponses[message.Signer]; !exists {
		instance.prepareResponses[message.Signer] = message
	}
	var voteMessage *Message
	if instance.prepareAnnounced {
		voteMessage = node.advanceFromPrepareLocked(instance)
	}
	node.mu.Unlock()
	return node.broadcastVote(ctx, voteMessage)
}

func (node *Node) advanceFromPrepareLocked(instance *consensusInstance) *Message {
	if instance.invalid || instance.validating || instance.phase != PhasePrepare || !instance.prepareAnnounced || instance.request == nil {
		return nil
	}
	matchingResponses := 0
	for _, response := range instance.prepareResponses {
		if response.ProposalID == instance.proposal.ProposeID && response.Sequence == instance.snapshot {
			matchingResponses++
		}
	}
	if matchingResponses < node.faultBound+1 {
		return nil
	}
	request := CloneRequest(*instance.request)
	signature, err := SignRequest(request, node.privateKey)
	if err != nil {
		instance.invalid = true
		instance.phase = PhaseComplete
		return nil
	}
	instance.phase = PhaseVote
	instance.votes[node.id] = append([]byte(nil), signature...)
	requestKey, err := requestMapKey(request)
	if err != nil {
		instance.invalid = true
		instance.phase = PhaseComplete
		return nil
	}
	for signer, pending := range node.pendingVotes[requestKey] {
		if signer != node.id && pending.Signer == signer && pending.Request != nil && equalRequests(*pending.Request, request) {
			instance.votes[signer] = append([]byte(nil), pending.Signature...)
		}
	}
	delete(node.pendingVotes, requestKey)
	message := Message{
		Kind:      MessageVote,
		Request:   requestPointer(request),
		Signer:    node.id,
		Signature: append([]byte(nil), signature...),
	}
	instance.phaseResponses[PhaseVote] = message
	return &message
}

func (node *Node) broadcastVote(ctx context.Context, message *Message) error {
	if message == nil {
		return nil
	}
	payload, err := MarshalMessage(*message)
	if err != nil {
		return err
	}
	identity, err := voteBroadcastIdentity(*message)
	if err != nil {
		return err
	}
	_, broadcastErr := node.type2.Broadcast(ctx, identity, payload)
	node.mu.Lock()
	instance := node.instances[message.Request.Proposal.ProposeID]
	var certMessage *Message
	if instance != nil {
		certMessage = node.advanceFromVoteLocked(instance)
	}
	node.mu.Unlock()
	var commitErr error
	if certMessage != nil {
		commitErr = node.broadcastAndApplyCert(ctx, *certMessage)
	}
	return errors.Join(broadcastErr, commitErr)
}

func (node *Node) handleVote(ctx context.Context, from NodeID, message Message) error {
	request := CloneRequest(*message.Request)
	if message.Signer == node.id {
		return nil
	}
	if _, known := node.peers[message.Signer]; !known {
		return fmt.Errorf("Vote signer %q is not a peer", message.Signer)
	}
	if !request.Valid {
		return ErrInvalidRequest
	}
	if err := VerifyProposeID(request.Proposal); err != nil {
		return err
	}
	clientKey, exists := node.clientPublicKeys[request.Proposal.ClientID]
	if !exists {
		return fmt.Errorf("unknown client %q", request.Proposal.ClientID)
	}
	if err := VerifyProposal(request.Proposal, clientKey); err != nil {
		return err
	}
	if err := VerifyRequestSignature(request, node.nodePublicKeys[message.Signer], message.Signature); err != nil {
		return err
	}
	valid, err := node.validator.Validate(ctx, CloneProposal(request.Proposal), request.Sequence)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidRequest
	}
	requestKey, err := requestMapKey(request)
	if err != nil {
		return err
	}
	identity, err := voteBroadcastIdentity(message)
	if err != nil {
		return err
	}
	messageBytes, err := MarshalMessage(message)
	if err != nil {
		return err
	}
	_, relayErr := node.type2.Broadcast(ctx, identity, messageBytes)
	node.mu.Lock()
	instance := node.instances[request.Proposal.ProposeID]
	if instance == nil {
		node.storePendingVoteLocked(requestKey, message)
		node.mu.Unlock()
		return errors.Join(relayErr, node.sendRetry(ctx, message.Signer, request.Proposal.ProposeID, PhaseVote, PhasePrepare))
	}
	if instance.invalid || instance.validating || instance.request == nil {
		current := instance.phase
		if !instance.invalid {
			node.storePendingVoteLocked(requestKey, message)
		}
		node.mu.Unlock()
		return errors.Join(relayErr, node.sendRetry(ctx, message.Signer, request.Proposal.ProposeID, PhaseVote, current))
	}
	if !equalRequests(*instance.request, request) {
		node.mu.Unlock()
		return errors.Join(relayErr, ErrInvalidRequest)
	}
	if instance.phase < PhaseVote {
		current := instance.phase
		node.storePendingVoteLocked(requestKey, message)
		node.mu.Unlock()
		return errors.Join(relayErr, node.sendRetry(ctx, message.Signer, request.Proposal.ProposeID, PhaseVote, current))
	}
	if instance.phase > PhaseVote {
		node.mu.Unlock()
		return relayErr
	}
	if _, exists := instance.votes[message.Signer]; !exists {
		instance.votes[message.Signer] = append([]byte(nil), message.Signature...)
	}
	certMessage := node.advanceFromVoteLocked(instance)
	node.mu.Unlock()
	if certMessage == nil {
		return relayErr
	}
	return errors.Join(relayErr, node.broadcastAndApplyCert(ctx, *certMessage))
}

func (node *Node) storePendingVoteLocked(key [32]byte, message Message) {
	if node.pendingVotes[key] == nil {
		node.pendingVotes[key] = make(map[NodeID]Message)
	}
	if _, exists := node.pendingVotes[key][message.Signer]; !exists {
		copy := message
		copy.Request = requestPointer(*message.Request)
		copy.Signature = append([]byte(nil), message.Signature...)
		node.pendingVotes[key][message.Signer] = copy
	}
}

func (node *Node) advanceFromVoteLocked(instance *consensusInstance) *Message {
	if instance.phase != PhaseVote || instance.invalid || instance.request == nil || len(instance.votes) < node.faultBound+1 {
		return nil
	}
	requestKey, err := requestMapKey(*instance.request)
	if err != nil {
		instance.invalid = true
		instance.phase = PhaseComplete
		return nil
	}
	_ = requestKey
	ids := make([]NodeID, 0, len(instance.votes))
	for id := range instance.votes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	threshold := make([]NodeSignature, 0, node.faultBound+1)
	for _, id := range ids {
		if id == node.id {
			continue
		}
		if len(threshold) == node.faultBound+1 {
			break
		}
		threshold = append(threshold, NodeSignature{
			NodeID:    id,
			Signature: append([]byte(nil), instance.votes[id]...),
		})
	}
	if len(threshold) < node.faultBound+1 {
		return nil
	}
	cert := CommitCert{Valid: instance.request.Valid, Request: CloneRequest(*instance.request), Threshold: threshold}
	instance.phase = PhaseCommit
	instance.certFormed = true
	message := Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)}
	instance.phaseResponses[PhaseCommit] = message
	return &message
}

func (node *Node) broadcastAndApplyCert(ctx context.Context, message Message) error {
	if message.CommitCert == nil {
		return errors.New("commit message has no certificate")
	}
	cert := CloneCommitCert(*message.CommitCert)
	if err := node.validateCommitCert(ctx, cert); err != nil {
		return err
	}
	identity, err := commitBroadcastIdentity(cert.Request)
	if err != nil {
		return err
	}
	payload, err := MarshalMessage(message)
	if err != nil {
		return err
	}
	node.mu.Lock()
	instance := node.instances[cert.Request.Proposal.ProposeID]
	shouldBroadcast := true
	if instance != nil {
		if instance.certBroadcast {
			shouldBroadcast = false
		} else {
			instance.certBroadcast = true
		}
	}
	node.mu.Unlock()

	var broadcastErr error
	if shouldBroadcast {
		_, broadcastErr = node.type2.Broadcast(ctx, identity, payload)
	}
	applyErr := node.applyCommitCert(ctx, cert)
	return errors.Join(broadcastErr, applyErr)
}

func (node *Node) handleCommitCert(ctx context.Context, from NodeID, cert CommitCert, raw []byte) error {
	if err := node.validateCommitCert(ctx, cert); err != nil {
		return err
	}
	identity, err := commitBroadcastIdentity(cert.Request)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		raw, err = MarshalMessage(Message{Kind: MessageCommitCert, CommitCert: commitCertPointer(cert)})
		if err != nil {
			return err
		}
	}
	_, relayErr := node.type2.Broadcast(ctx, identity, raw)
	applyErr := node.applyCommitCert(ctx, cert)
	if applyErr != nil {
		return errors.Join(relayErr, applyErr)
	}
	node.recordCommitResponse(from, cert.Request)
	return relayErr
}

func (node *Node) applyCommitCert(ctx context.Context, cert CommitCert) error {
	if err := node.validateCommitCert(ctx, cert); err != nil {
		return err
	}
	key, err := requestMapKey(cert.Request)
	if err != nil {
		return err
	}
	proposalID := cert.Request.Proposal.ProposeID
	node.mu.Lock()
	if instance := node.instances[proposalID]; instance != nil {
		if instance.invalid || !equalProposals(instance.proposal, cert.Request.Proposal) || instance.snapshot != cert.Request.Sequence {
			node.mu.Unlock()
			return ErrInvalidCommitCert
		}
		if instance.request != nil && !equalRequests(*instance.request, cert.Request) {
			node.mu.Unlock()
			return ErrInvalidCommitCert
		}
	}
	if knownRequest, known := node.requestsByID[proposalID]; known && !equalRequests(knownRequest, cert.Request) {
		node.mu.Unlock()
		return fmt.Errorf("%w: ProposeId is already bound to another Request", ErrInvalidCommitCert)
	}
	node.requestsByID[proposalID] = CloneRequest(cert.Request)
	for _, instance := range node.instances {
		if instance.phase != PhasePrepare || instance.invalid {
			continue
		}
		if instance.latestCC == nil || cert.Request.Sequence >= instance.latestCC.Request.Sequence {
			latest := CloneCommitCert(cert)
			instance.latestCC = &latest
		}
	}
	if _, exists := node.applied[key]; exists {
		node.mu.Unlock()
		return nil
	}
	// CommitCert validation and request/instance checks have succeeded. Record
	// this first-observed certificate while holding the node lock so the local
	// Sequence owner follows the order in which this node accepts certificates.
	node.sequence.ObserveCommitCert(cert)
	node.mu.Unlock()

	node.applyMu.Lock()
	defer node.applyMu.Unlock()
	if !node.sequence.CanApply(cert.Request.Sequence) {
		node.mu.Lock()
		node.pendingCerts[key] = CloneCommitCert(cert)
		node.mu.Unlock()
		return nil
	}
	if err := node.applyOneLocked(ctx, key, cert); err != nil {
		return err
	}
	return node.applyReadyPendingLocked(ctx)
}

func (node *Node) validateCommitCert(ctx context.Context, cert CommitCert) error {
	if err := VerifyCommitCert(cert, node.nodePublicKeys, node.faultBound); err != nil {
		return err
	}
	clientKey, exists := node.clientPublicKeys[cert.Request.Proposal.ClientID]
	if !exists {
		return fmt.Errorf("unknown client %q", cert.Request.Proposal.ClientID)
	}
	if err := VerifyProposal(cert.Request.Proposal, clientKey); err != nil {
		return err
	}
	valid, err := node.validator.Validate(ctx, CloneProposal(cert.Request.Proposal), cert.Request.Sequence)
	if err != nil {
		return err
	}
	if !valid || valid != cert.Request.Valid || cert.Valid != cert.Request.Valid {
		return ErrInvalidCommitCert
	}
	node.mu.Lock()
	knownRequest, known := node.requestsByID[cert.Request.Proposal.ProposeID]
	node.mu.Unlock()
	if known && !equalRequests(knownRequest, cert.Request) {
		return fmt.Errorf("%w: ProposeId is already bound to another Request", ErrInvalidCommitCert)
	}
	return nil
}

func (node *Node) applyOneLocked(ctx context.Context, key [32]byte, cert CommitCert) error {
	node.mu.Lock()
	if _, exists := node.applied[key]; exists {
		node.mu.Unlock()
		return nil
	}
	node.mu.Unlock()
	if !node.sequence.CanApply(cert.Request.Sequence) {
		return fmt.Errorf("Sequence %d is not yet applicable", cert.Request.Sequence)
	}
	if err := node.stateMachine.Apply(ctx, CloneCommitCert(cert)); err != nil {
		return fmt.Errorf("apply request to state machine: %w", err)
	}
	if !node.sequence.ReserveApplied(cert.Request, cert) {
		return fmt.Errorf("Sequence %d became inapplicable before commit", cert.Request.Sequence)
	}
	node.mu.Lock()
	delete(node.pendingCerts, key)
	node.applied[key] = struct{}{}
	if instance := node.instances[cert.Request.Proposal.ProposeID]; instance != nil && instance.request == nil {
		request := CloneRequest(cert.Request)
		instance.request = &request
	}
	node.mu.Unlock()
	if err := node.notifier.NotifyCommitted(ctx, cert.Request.Proposal.ClientID, CloneCommitCert(cert)); err != nil {
		return fmt.Errorf("notify client after commitment: %w", err)
	}
	return nil
}

func (node *Node) applyReadyPendingLocked(ctx context.Context) error {
	for {
		node.mu.Lock()
		ready := make([]CommitCert, 0, len(node.pendingCerts))
		for _, cert := range node.pendingCerts {
			if node.sequence.CanApply(cert.Request.Sequence) {
				ready = append(ready, CloneCommitCert(cert))
			}
		}
		node.mu.Unlock()
		if len(ready) == 0 {
			return nil
		}
		SortCommitCerts(ready)
		for _, cert := range ready {
			key, err := requestMapKey(cert.Request)
			if err != nil {
				return err
			}
			if err := node.applyOneLocked(ctx, key, cert); err != nil {
				return err
			}
		}
	}
}

func (node *Node) recordCommitResponse(from NodeID, request Request) {
	if from == node.id {
		return
	}
	node.mu.Lock()
	defer node.mu.Unlock()
	instance := node.instances[request.Proposal.ProposeID]
	if instance == nil || instance.invalid || instance.phase != PhaseCommit || instance.request == nil || !equalRequests(*instance.request, request) {
		return
	}
	instance.commitResponses[from] = struct{}{}
	if len(instance.commitResponses) >= node.faultBound+1 {
		instance.phase = PhaseComplete
		instance.complete = true
	}
}

func (node *Node) handlePhaseRequest(ctx context.Context, from NodeID, message Message) error {
	node.mu.Lock()
	instance := node.instances[message.ProposalID]
	if instance == nil {
		node.mu.Unlock()
		return node.sendRetry(ctx, from, message.ProposalID, message.Phase, PhasePrepare)
	}
	if message.Phase > instance.phase {
		current := instance.phase
		node.mu.Unlock()
		return node.sendRetry(ctx, from, message.ProposalID, message.Phase, current)
	}
	cached, exists := instance.phaseResponses[message.Phase]
	current := instance.phase
	node.mu.Unlock()
	if !exists {
		return node.sendRetry(ctx, from, message.ProposalID, message.Phase, current)
	}
	return node.sendDirect(ctx, from, cached)
}

func (node *Node) sendRetry(ctx context.Context, peer NodeID, proposalID ProposeID, requested, current Phase) error {
	return node.sendDirect(ctx, peer, Message{
		Kind:         MessageRetry,
		ProposalID:   proposalID,
		Phase:        requested,
		CurrentPhase: current,
	})
}

func (node *Node) sendDirect(ctx context.Context, peer NodeID, message Message) error {
	payload, err := MarshalMessage(message)
	if err != nil {
		return err
	}
	return node.transport.Send(ctx, node.id, peer, payload)
}

func requestPointer(request Request) *Request {
	copy := CloneRequest(request)
	return &copy
}

func commitCertPointer(cert CommitCert) *CommitCert {
	copy := CloneCommitCert(cert)
	return &copy
}
