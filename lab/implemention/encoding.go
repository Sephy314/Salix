package salix

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
)

type canonicalEncoder struct {
	buffer bytes.Buffer
	err    error
}

func (e *canonicalEncoder) raw(value []byte) {
	if e.err != nil {
		return
	}
	if uint64(len(value)) > uint64(^uint32(0)) {
		e.err = fmt.Errorf("canonical field is too large: %d bytes", len(value))
		return
	}
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(value)))
	_, _ = e.buffer.Write(size[:])
	_, _ = e.buffer.Write(value)
}

func (e *canonicalEncoder) text(value string) {
	e.raw([]byte(value))
}

func (e *canonicalEncoder) uint64(value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	e.raw(encoded[:])
}

func (e *canonicalEncoder) boolean(value bool) {
	if value {
		e.raw([]byte{1})
		return
	}
	e.raw([]byte{0})
}

func (e *canonicalEncoder) bytes() ([]byte, error) {
	if e.err != nil {
		return nil, e.err
	}
	return append([]byte(nil), e.buffer.Bytes()...), nil
}

func encodeProposalFields(proposal Proposal, includeProposeID bool) ([]byte, error) {
	encoder := &canonicalEncoder{}
	encoder.text("salix/proposal/v1")
	if includeProposeID {
		encoder.raw(proposal.ProposeID[:])
	}
	encoder.text(proposal.RequestID)
	encoder.text(string(proposal.ClientID))
	encoder.raw(proposal.ClientSignature)
	encoder.raw(proposal.RequestBody)
	return encoder.bytes()
}

func CanonicalProposal(proposal Proposal) ([]byte, error) {
	return encodeProposalFields(proposal, true)
}

func clientSigningBytes(requestID string, clientID ClientID, requestBody []byte) ([]byte, error) {
	encoder := &canonicalEncoder{}
	encoder.text("salix/client-signature/v1")
	encoder.text(requestID)
	encoder.text(string(clientID))
	encoder.raw(requestBody)
	return encoder.bytes()
}

func CanonicalRequest(request Request) ([]byte, error) {
	proposal, err := CanonicalProposal(request.Proposal)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/request/v1")
	encoder.raw(proposal)
	encoder.uint64(request.Sequence)
	encoder.boolean(request.Valid)
	return encoder.bytes()
}

func RequestKey(request Request) ([sha256.Size]byte, error) {
	canonical, err := CanonicalRequest(request)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/request-key/v1")
	encoder.raw(canonical)
	encoded, err := encoder.bytes()
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

func CanonicalCommitCert(cert CommitCert) ([]byte, error) {
	request, err := CanonicalRequest(cert.Request)
	if err != nil {
		return nil, err
	}
	signatures := make([]NodeSignature, len(cert.Threshold))
	for i, signature := range cert.Threshold {
		signatures[i] = NodeSignature{
			NodeID:    signature.NodeID,
			Signature: append([]byte(nil), signature.Signature...),
		}
	}
	sort.Slice(signatures, func(i, j int) bool {
		if signatures[i].NodeID != signatures[j].NodeID {
			return signatures[i].NodeID < signatures[j].NodeID
		}
		return bytes.Compare(signatures[i].Signature, signatures[j].Signature) < 0
	})

	encoder := &canonicalEncoder{}
	encoder.text("salix/commit-cert/v1")
	encoder.boolean(cert.Valid)
	encoder.raw(request)
	encoder.uint64(uint64(len(signatures)))
	for _, signature := range signatures {
		encoder.text(string(signature.NodeID))
		encoder.raw(signature.Signature)
	}
	return encoder.bytes()
}

func proposalBroadcastIdentity(proposal Proposal) ([]byte, error) {
	canonical, err := CanonicalProposal(proposal)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/type2/proposal/v1")
	encoder.raw(canonical)
	return encoder.bytes()
}

func commitBroadcastIdentity(request Request) ([]byte, error) {
	canonical, err := CanonicalRequest(request)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/type2/commit-request/v1")
	encoder.raw(canonical)
	return encoder.bytes()
}

func prepareResponseBroadcastIdentity(message Message) ([]byte, error) {
	if message.Kind != MessagePrepareResponse || message.Signer == "" {
		return nil, fmt.Errorf("invalid Prepare response identity")
	}
	signed, err := prepareResponseSigningBytes(message.Signer, message.ProposalID, message.Sequence, message.LatestCC)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/type2/prepare-response/v1")
	encoder.raw(signed)
	encoder.raw(message.Signature)
	return encoder.bytes()
}

func voteBroadcastIdentity(message Message) ([]byte, error) {
	if message.Kind != MessageVote || message.Request == nil || message.Signer == "" {
		return nil, fmt.Errorf("invalid Vote identity")
	}
	request, err := CanonicalRequest(*message.Request)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/type2/vote/v1")
	encoder.raw(request)
	encoder.text(string(message.Signer))
	encoder.raw(message.Signature)
	return encoder.bytes()
}

func equalRequests(left, right Request) bool {
	leftBytes, leftErr := CanonicalRequest(left)
	rightBytes, rightErr := CanonicalRequest(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftBytes, rightBytes)
}

func equalProposals(left, right Proposal) bool {
	leftBytes, leftErr := CanonicalProposal(left)
	rightBytes, rightErr := CanonicalProposal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftBytes, rightBytes)
}
