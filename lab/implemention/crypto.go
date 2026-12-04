package salix

import (
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
)

var (
	ErrInvalidProposalID = errors.New("proposal ID does not match proposal fields")
	ErrInvalidClientSig  = errors.New("invalid client signature")
	ErrUnknownClient     = errors.New("unknown client")
	ErrInvalidRequest    = errors.New("invalid request")
	ErrInvalidCommitCert = errors.New("invalid commit certificate")
)

func NewProposal(requestID string, clientID ClientID, requestBody []byte, privateKey ed25519.PrivateKey) (Proposal, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return Proposal{}, fmt.Errorf("invalid Ed25519 private key length: %d", len(privateKey))
	}
	proposal := Proposal{
		RequestID:   requestID,
		ClientID:    clientID,
		RequestBody: append([]byte(nil), requestBody...),
	}
	payload, err := clientSigningBytes(proposal.RequestID, proposal.ClientID, proposal.RequestBody)
	if err != nil {
		return Proposal{}, err
	}
	proposal.ClientSignature = ed25519.Sign(privateKey, payload)
	proposal.ProposeID = ComputeProposeID(proposal)
	return proposal, nil
}

func ComputeProposeID(proposal Proposal) ProposeID {
	canonical, err := encodeProposalFields(proposal, false)
	if err != nil {
		return ProposeID{}
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/propose-id/v1")
	encoder.raw(canonical)
	encoded, err := encoder.bytes()
	if err != nil {
		return ProposeID{}
	}
	return ProposeID(sha256.Sum256(encoded))
}

func VerifyProposeID(proposal Proposal) error {
	if ComputeProposeID(proposal) != proposal.ProposeID {
		return ErrInvalidProposalID
	}
	return nil
}

func VerifyProposal(proposal Proposal, publicKey ed25519.PublicKey) error {
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid Ed25519 public key length: %d", len(publicKey))
	}
	if err := VerifyProposeID(proposal); err != nil {
		return err
	}
	payload, err := clientSigningBytes(proposal.RequestID, proposal.ClientID, proposal.RequestBody)
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, payload, proposal.ClientSignature) {
		return ErrInvalidClientSig
	}
	return nil
}

func SignRequest(request Request, privateKey ed25519.PrivateKey) ([]byte, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 private key length: %d", len(privateKey))
	}
	canonical, err := CanonicalRequest(request)
	if err != nil {
		return nil, err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/node-vote-signature/v1")
	encoder.raw(canonical)
	payload, err := encoder.bytes()
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(privateKey, payload), nil
}

func VerifyRequestSignature(request Request, publicKey ed25519.PublicKey, signature []byte) error {
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid Ed25519 public key length: %d", len(publicKey))
	}
	canonical, err := CanonicalRequest(request)
	if err != nil {
		return err
	}
	encoder := &canonicalEncoder{}
	encoder.text("salix/node-vote-signature/v1")
	encoder.raw(canonical)
	payload, err := encoder.bytes()
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, payload, signature) {
		return ErrInvalidRequest
	}
	return nil
}

func prepareResponseSigningBytes(signer NodeID, proposalID ProposeID, sequence uint64, cert *CommitCert) ([]byte, error) {
	encoder := &canonicalEncoder{}
	encoder.text("salix/prepare-response-signature/v1")
	encoder.text(string(signer))
	encoder.raw(proposalID[:])
	encoder.uint64(sequence)
	if cert == nil {
		encoder.boolean(false)
	} else {
		canonical, err := CanonicalCommitCert(*cert)
		if err != nil {
			return nil, err
		}
		encoder.boolean(true)
		encoder.raw(canonical)
	}
	return encoder.bytes()
}

func SignPrepareResponse(signer NodeID, proposalID ProposeID, sequence uint64, cert *CommitCert, privateKey ed25519.PrivateKey) ([]byte, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 private key length: %d", len(privateKey))
	}
	if signer == "" {
		return nil, errors.New("Prepare response signer must not be empty")
	}
	payload, err := prepareResponseSigningBytes(signer, proposalID, sequence, cert)
	if err != nil {
		return nil, err
	}
	return ed25519.Sign(privateKey, payload), nil
}

func VerifyPrepareResponse(message Message, publicKey ed25519.PublicKey) error {
	if message.Kind != MessagePrepareResponse || len(publicKey) != ed25519.PublicKeySize || message.Signer == "" {
		return ErrInvalidRequest
	}
	payload, err := prepareResponseSigningBytes(message.Signer, message.ProposalID, message.Sequence, message.LatestCC)
	if err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, payload, message.Signature) {
		return ErrInvalidRequest
	}
	return nil
}

func VerifyCommitCert(cert CommitCert, publicKeys map[NodeID]ed25519.PublicKey, f int) error {
	if f < 0 {
		return fmt.Errorf("fault bound must be non-negative: %d", f)
	}
	if !cert.Valid || !cert.Request.Valid {
		return fmt.Errorf("%w: certificate and request must both be valid", ErrInvalidCommitCert)
	}
	if len(cert.Threshold) < f+1 {
		return fmt.Errorf("%w: got %d signatures, need at least %d", ErrInvalidCommitCert, len(cert.Threshold), f+1)
	}
	seen := make(map[NodeID]struct{}, len(cert.Threshold))
	for _, entry := range cert.Threshold {
		if _, duplicate := seen[entry.NodeID]; duplicate {
			return fmt.Errorf("%w: duplicate signer %q", ErrInvalidCommitCert, entry.NodeID)
		}
		publicKey, ok := publicKeys[entry.NodeID]
		if !ok {
			return fmt.Errorf("%w: unknown signer %q", ErrInvalidCommitCert, entry.NodeID)
		}
		if err := VerifyRequestSignature(cert.Request, publicKey, entry.Signature); err != nil {
			return fmt.Errorf("%w: signer %q: %v", ErrInvalidCommitCert, entry.NodeID, err)
		}
		seen[entry.NodeID] = struct{}{}
	}
	if len(seen) < f+1 {
		return fmt.Errorf("%w: got %d distinct signers, need at least %d", ErrInvalidCommitCert, len(seen), f+1)
	}
	return nil
}
