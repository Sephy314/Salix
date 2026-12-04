package salix

import "context"

type StateMachine interface {
	Apply(context.Context, CommitCert) error
}

type StateMachineFunc func(context.Context, CommitCert) error

func (function StateMachineFunc) Apply(ctx context.Context, cert CommitCert) error {
	return function(ctx, cert)
}

type NoopStateMachine struct{}

func (NoopStateMachine) Apply(context.Context, CommitCert) error {
	return nil
}

type ClientNotifier interface {
	NotifyCommitted(context.Context, ClientID, CommitCert) error
}

type ClientNotifierFunc func(context.Context, ClientID, CommitCert) error

func (function ClientNotifierFunc) NotifyCommitted(ctx context.Context, clientID ClientID, cert CommitCert) error {
	return function(ctx, clientID, cert)
}

type NoopClientNotifier struct{}

func (NoopClientNotifier) NotifyCommitted(context.Context, ClientID, CommitCert) error {
	return nil
}
