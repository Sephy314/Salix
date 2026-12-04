package salix

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type Phase uint8

const (
	PhaseUnknown Phase = iota
	PhasePrepare
	PhaseVote
	PhaseCommit
	PhaseComplete
)

func (phase Phase) String() string {
	switch phase {
	case PhasePrepare:
		return "prepare"
	case PhaseVote:
		return "vote"
	case PhaseCommit:
		return "commit"
	case PhaseComplete:
		return "complete"
	default:
		return "unknown"
	}
}

type MessageKind string

const (
	MessageProposal        MessageKind = "proposal"
	MessagePrepareResponse MessageKind = "prepare_response"
	MessageVote            MessageKind = "vote"
	MessageCommitCert      MessageKind = "commit_cert"
	MessagePhaseRequest    MessageKind = "phase_request"
	MessageRetry           MessageKind = "retry"
)

type Message struct {
	Kind         MessageKind `json:"kind"`
	Proposal     *Proposal   `json:"proposal,omitempty"`
	ProposalID   ProposeID   `json:"proposal_id,omitempty"`
	Request      *Request    `json:"request,omitempty"`
	Signer       NodeID      `json:"signer,omitempty"`
	Signature    []byte      `json:"signature,omitempty"`
	CommitCert   *CommitCert `json:"commit_cert,omitempty"`
	LatestCC     *CommitCert `json:"latest_cc,omitempty"`
	Sequence     uint64      `json:"sequence,omitempty"`
	Phase        Phase       `json:"phase,omitempty"`
	CurrentPhase Phase       `json:"current_phase,omitempty"`
}

var ErrMalformedMessage = errors.New("malformed protocol message")

func MarshalMessage(message Message) ([]byte, error) {
	if err := message.validateShape(); err != nil {
		return nil, err
	}
	return json.Marshal(message)
}

func UnmarshalMessage(payload []byte) (Message, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var message Message
	if err := decoder.Decode(&message); err != nil {
		return Message{}, fmt.Errorf("%w: %v", ErrMalformedMessage, err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err == nil {
			return Message{}, fmt.Errorf("%w: trailing JSON value", ErrMalformedMessage)
		}
		return Message{}, fmt.Errorf("%w: trailing data: %v", ErrMalformedMessage, err)
	}
	if err := message.validateShape(); err != nil {
		return Message{}, err
	}
	return message, nil
}

func (message Message) validateShape() error {
	invalid := func(detail string) error {
		return fmt.Errorf("%w: %s", ErrMalformedMessage, detail)
	}
	switch message.Kind {
	case MessageProposal:
		if message.Proposal == nil {
			return invalid("proposal payload is missing")
		}
	case MessagePrepareResponse:
		if message.Proposal != nil || message.Request != nil || message.CommitCert != nil || message.Signer == "" || len(message.Signature) == 0 {
			return invalid("prepare response must identify a proposal and include an authenticated signer")
		}
	case MessageVote:
		if message.Request == nil || message.Signer == "" || len(message.Signature) == 0 {
			return invalid("vote must include request, signer, and signature")
		}
	case MessageCommitCert:
		if message.CommitCert == nil {
			return invalid("commit certificate payload is missing")
		}
	case MessagePhaseRequest:
		if message.Phase < PhasePrepare || message.Phase > PhaseCommit {
			return invalid("phase request is outside Prepare, Vote, and Commit")
		}
	case MessageRetry:
		if message.Phase < PhasePrepare || message.Phase > PhaseCommit {
			return invalid("retry must identify the requested phase")
		}
	default:
		return invalid(fmt.Sprintf("unknown message kind %q", message.Kind))
	}
	return nil
}

type PhaseRequestAction uint8

const (
	PhaseRequestReplay PhaseRequestAction = iota + 1
	PhaseRequestRetry
)

func ClassifyPhaseRequest(current, requested Phase) PhaseRequestAction {
	if requested > current {
		return PhaseRequestRetry
	}
	return PhaseRequestReplay
}
