package salix

import (
	"context"
	"errors"
	"fmt"
)

func Propose(ctx context.Context, clientID ClientID, proposal Proposal, nodes []NodeID, transport Transport) error {
	if clientID == "" || proposal.ClientID != clientID {
		return errors.New("proposal client ID does not match proposer")
	}
	if err := VerifyProposeID(proposal); err != nil {
		return err
	}
	message, err := MarshalMessage(Message{Kind: MessageProposal, Proposal: proposalPointer(proposal)})
	if err != nil {
		return err
	}
	if transport == nil {
		return errors.New("proposal broadcast has no transport")
	}
	sender := NodeID("client:" + string(clientID))
	if err := NewType1Broadcaster(sender, nodes, transport).Broadcast(ctx, message); err != nil {
		return fmt.Errorf("broadcast proposal: %w", err)
	}
	return nil
}

func proposalPointer(proposal Proposal) *Proposal {
	copy := CloneProposal(proposal)
	return &copy
}
