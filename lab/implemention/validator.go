package salix

import "context"

type Validator interface {
	Validate(context.Context, Proposal, uint64) (bool, error)
}

type ValidatorFunc func(context.Context, Proposal, uint64) (bool, error)

func (function ValidatorFunc) Validate(ctx context.Context, proposal Proposal, sequence uint64) (bool, error) {
	return function(ctx, proposal, sequence)
}

type AcceptAllValidator struct{}

func (AcceptAllValidator) Validate(context.Context, Proposal, uint64) (bool, error) {
	return true, nil
}
