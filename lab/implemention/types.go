package salix

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"sort"
)

type NodeID string
type ClientID string

func (id NodeID) MarshalText() ([]byte, error) {
	return []byte(id), nil
}

func (id *NodeID) UnmarshalText(text []byte) error {
	*id = NodeID(text)
	return nil
}

func (id ClientID) MarshalText() ([]byte, error) {
	return []byte(id), nil
}

func (id *ClientID) UnmarshalText(text []byte) error {
	*id = ClientID(text)
	return nil
}

type ProposeID [sha256.Size]byte

func (id ProposeID) String() string {
	return hex.EncodeToString(id[:])
}

type Proposal struct {
	ProposeID       ProposeID `json:"propose_id"`
	RequestID       string    `json:"request_id"`
	ClientID        ClientID  `json:"client_id"`
	ClientSignature []byte    `json:"client_signature"`
	RequestBody     []byte    `json:"request_body"`
}

type Request struct {
	Proposal Proposal `json:"proposal"`
	Sequence uint64   `json:"sequence"`
	Valid    bool     `json:"valid"`
}

type NodeSignature struct {
	NodeID    NodeID `json:"node_id"`
	Signature []byte `json:"node_signature"`
}

type CommitCert struct {
	Valid     bool            `json:"valid"`
	Request   Request         `json:"request"`
	Threshold []NodeSignature `json:"threshold"`
}

func CloneProposal(proposal Proposal) Proposal {
	proposal.ClientSignature = append([]byte(nil), proposal.ClientSignature...)
	proposal.RequestBody = append([]byte(nil), proposal.RequestBody...)
	return proposal
}

func CloneRequest(request Request) Request {
	request.Proposal = CloneProposal(request.Proposal)
	return request
}

func CloneCommitCert(cert CommitCert) CommitCert {
	cert.Request = CloneRequest(cert.Request)
	threshold := cert.Threshold
	cert.Threshold = make([]NodeSignature, len(threshold))
	for i, signature := range threshold {
		cert.Threshold[i] = NodeSignature{
			NodeID:    signature.NodeID,
			Signature: append([]byte(nil), signature.Signature...),
		}
	}
	sort.Slice(cert.Threshold, func(i, j int) bool {
		if cert.Threshold[i].NodeID != cert.Threshold[j].NodeID {
			return cert.Threshold[i].NodeID < cert.Threshold[j].NodeID
		}
		return bytes.Compare(cert.Threshold[i].Signature, cert.Threshold[j].Signature) < 0
	})
	return cert
}
