# Salix Go Implementation

This module implements the protocol paths supported by the current Salix specification in Go. It is an executable prototype, not a claim that the protocol proofs or the code have been formally verified.

## Requirements and commands

- Go 1.23 or newer
- Docker Engine with Docker Compose v2 plugin for the containerized E2E suite
- Run tests: `go test ./...`
- Run race detector: `go test -race ./...`
- Static checks: `go vet ./...`

Run these commands from `lab/implemention/`, where `go.mod` is located. Running `go test ./...` from the repository root fails because the repository is not a Go module root. Docker Compose v2 is installed on the current host, but the current user cannot access `/var/run/docker.sock`; the host requires membership in the `docker` group or another authorized daemon context to run the containerized E2E suite. The local TCP integration test runs without Docker.

## Docker and end-to-end testing

The Docker setup builds a minimal runtime image, starts four independent Go node processes on a Compose network (`n=4, f=1`), and runs a separate Go test container. The E2E test sends a signed proposal over TCP and checks each node's HTTP status endpoint for application of the same ProposeId. Node private keys are placed in per-node volumes, mounted read-only only into their respective nodes; the client key is separately mounted read-only into the E2E container. These generated keys and the TCP transport are for local testing only, not production deployment.

- `Dockerfile`: multi-stage, unprivileged node CLI image.
- `Dockerfile.e2e`: Go test runner image.
- `compose.yaml`: key generation and four consensus nodes; `compose.e2e.yaml` adds the one-shot Docker test runner.
- `test-docker.sh`: checks Docker/Compose prerequisites, runs the Compose E2E test, then tears the test cluster down.
- `tcp_transport.go`: bounded length-prefixed TCP transport and concurrent receiver.
- `cmd/salix-docker/`: node, key generation, client proposal, and commit-status commands.
- `tcp_transport_test.go`: local multi-process-equivalent TCP consensus test that runs without Docker.
- `cmd/salix-docker/e2e_test.go`: Docker-network E2E plus status/config unit tests.

Run `go test ./...` for the regular unit/integration suite, including a real TCP transport cluster test. With Docker Compose v2 and a running daemon accessible to your user, run `sh ./test-docker.sh` from this directory for the containerized E2E test. It starts key generation and four nodes, then the E2E container submits a signed proposal and verifies that all four report the commitment. To leave nodes running for manual inspection, run `docker compose -f compose.yaml up --build -d node-0 node-1 node-2 node-3`, then `docker compose -f compose.yaml run --rm --no-deps --profile manual e2e-propose` (the client command waits for all nodes). `docker compose -f compose.yaml down -v` removes containers and generated key volumes. Standalone images can be built with `make docker-image` and `make docker-e2e-build`.

## Package structure

- `types.go`, `encoding.go`: logical Proposal, Request, CommitCert data and canonical representations.
- `crypto.go`: SHA-256 identifiers, Ed25519 client/node signatures, and certificate checks.
- `broadcast.go`: independent peer Type1 transmissions and node-local Type2 deduplication.
- `messages.go`: bounded protocol message kinds, phase identifiers, and Retry classification.
- `sequence.go`: local Prepare snapshots, latest-CC tracking, and one-per-Sequence advancement.
- `validator.go`, `application.go`: deterministic application validation, state-machine, and notification interfaces. Defaults are accept-all validation and no-op application/notification.
- `client.go`: client Type1 proposal submission.
- `node.go`: per-ProposeId phase state, Prepare/Vote/Commit handling, signature collection, CC dissemination, application, and response replay.
- `*_test.go`: unit, integration, and adversarial tests using a deterministic in-memory transport.

## Protocol-to-implementation mapping

| Protocol concept | Implementation |
|---|---|
| Proposal identity | `ComputeProposeID`, `VerifyProposeID` |
| Client authenticity | `NewProposal`, `VerifyProposal` |
| Request vote signing | `SignRequest`, `VerifyRequestSignature` |
| Type1 broadcast | `Type1Broadcaster.Broadcast` |
| Type2 once-per-message propagation | `Type2Broadcaster.Broadcast`; proposal, signed Prepare-response, Vote, and logical-Request CommitCert identities are canonical |
| Prepare acceptance and local Sequence snapshot | `Node.handleProposal` |
| Prepare peer acknowledgements | `Node.handlePrepareResponse` |
| Vote generation / one signer per node and proposal | `Node.advanceFromPrepareLocked`, `Node.handleVote` |
| `f+1` distinct peer votes / CC formation | `Node.advanceFromVoteLocked` |
| CC validation / application / client notification | `Node.validateCommitCert`, `Node.applyCommitCert`, `Node.applyOneLocked` |
| Phase replay and future-phase Retry | `Node.handlePhaseRequest` |
| First observed valid CC owns the one increment per Sequence | `SequenceManager.ObserveCommitCert`, `SequenceManager.ApplyCommit` |
| Validator/SM policy seam | `Validator`, `StateMachine` |

## Encoding and cryptography

The implementation uses SHA-256 and Ed25519. Canonical encoding is domain-separated and encodes each field as a 4-byte big-endian byte length followed by the bytes. `uint64` and booleans are encoded as fixed-width values before length-prefixing. `ProposeId` is the SHA-256 digest of the domain-separated canonical tuple `(RequestId, ClientId, ClientSignature, RequestBody)`.

The prompt's tuple definition does not specify how the client signature is produced. The implemented non-circular convention signs `(RequestId, ClientId, RequestBody)` under a separate domain; `ProposeId` then commits to that signature and those fields. This is an implementation choice recorded as an ambiguity below, not an algorithm explicitly chosen in the protocol text.

Node signatures cover the canonical full `Request` including Proposal, Sequence, and Valid. Prepare responses are also signed so Byzantine nodes cannot fabricate acknowledgements or lie about their latest CC. CommitCert canonical serialization sorts signer entries, but the logical certificate identity used by Type2 is the complete canonical Request, so different signer sets for the same Request are one logical CC.

## Consensus and concurrency notes

- Each node snapshots its local `SequenceManager` value when it first accepts a `ProposeId`; the snapshot is never rewritten by unrelated commits. A `ProposeId` is bound locally to exactly one complete Request, and conflicting reuse is rejected.
- A node does not sign a Proposal until it has `f+1` distinct peer Prepare responses matching its frozen Sequence. Prepare responses are node-signed and bind the claimed signer, `ProposeId`, frozen Sequence, and included latest CommitCert. It then signs exactly one Request per `ProposeId`.
- Vote messages are verified before counting and indexed by signer NodeID. A replay or duplicate cannot contribute an additional vote.
- Prepare responses and Votes are sent by Type2 when locally generated or first received, as the relay phase messages; Prepare response signatures bind the original signer, `ProposeId`, frozen Sequence, and included latest CommitCert; Votes bind the complete Request. Relays preserve and verify the original signer, and only distinct signer identities count.
- Valid early Votes are retained by logical Request until the local instance reaches Vote; the sender receives Retry while the vote remains a non-counting buffered response until that phase transition.
- A certificate must contain at least `f+1` distinct verified node signatures and both `CommitCert.Valid` and `Request.Valid` must be true. Locally formed and received certificates are validated before Type2 dissemination; invalid proposals are rejected, not certified.
- The protocol-level validity checks are enforced by the node: Proposal ID integrity, registered-client signature, request `Valid`, phase/message shape, frozen Sequence equality for votes, vote signatures, and CommitCert threshold. `Validator` adds deterministic application-specific checks; its default accepts all proposals because the protocol text does not define application-body semantics.
- A future-Sequence certificate is validated before Type2 propagation, then held until the local Sequence reaches it. Its accepted CC reserves that Sequence's increment owner even while application is deferred. The state machine serializes local applications to preserve Sequence dependencies. Reaching a higher CommitCert does not skip missing Sequence entries; whether Prepare should use the snapshot or newest CC's Sequence for its current request remains unresolved in the text.
- At one Sequence, the first valid CommitCert accepted locally owns the sole Sequence increment. Ownership is reserved after signature, validity, and request/instance checks; other valid same-Sequence requests are still applied, and duplicate full Requests are ignored. This is a local arrival rule, so nodes can own different requests if CC arrival order differs. The protocol provides no explicit hash winner for this case; safety relies on every honest node recording and applying every valid CC and incrementing at most once per Sequence.
- Type2 marks a message identity before sending. A transport failure does not retry the same identity, in accordance with the at-most-once rule; retransmission/recovery semantics remain unspecified.
- The `Transport` interface represents authenticated peer identity as its `from` argument. Prepare acknowledgements and votes are cryptographically checked against this identity; a production transport must also authenticate it and enforce synchronous delivery/network assumptions.
- `StateMachine.Apply` is invoked at most once per logical Request by a running node. The interface must be deterministic and should not perform non-idempotent effects outside its state transition. Crash recovery and durable exactly-once semantics are not implemented.

## Unresolved protocol and production questions

1. **Client signature bytes:** the specification defines `ProposeId` using `ClientSignature` but never defines the client-signed message. The implementation uses the canonical `(RequestId, ClientId, RequestBody)` tuple to avoid circularity.
2. **Prepare state updates:** the local Sequence snapshot is fixed at Prepare entry. A newer CC learned during Prepare updates `latestCC` but does not rewrite the current Request's frozen Sequence. This follows the explicit snapshot requirement; how a newly learned CC affects the active instance's eventual Request Sequence is not defined, and this behavior does not establish cross-node agreement under all schedules.
3. **Sequence increment winner:** the implementation follows the clarified rule: the first valid CC observed locally owns the one increment at its Sequence. Different delivery orders may produce different local owners. The protocol's safety argument must establish why this does not cause divergent state/order; this implementation assumes each valid CC is eventually disseminated/applied and Sequence increments are idempotent per Sequence.
4. **Total ordering/application ordering:** same-Sequence requests are applied in local valid-CC arrival order. The specification mentions hash-based ordering but gives no exact byte comparison/direction or activation/closure point. A deterministic global order is therefore not invented here.
5. **Application semantics:** the base protocol validity checks listed above are implemented. The spec does not define application-body validation or state-machine effects; the prototype defaults to accept-all application validation and a no-op SM. Applications must supply deterministic `Validator`/`StateMachine` implementations for domain-specific rules.
6. **Phase transition response definitions:** Prepare matches the same `ProposeId` and frozen Sequence; Vote matches the full Request and `f+1` distinct peer signatures; Commit matches the full Request and `f+1` distinct peer CC senders. Prepare responses are signed to prevent equivocation from being counted as honest agreement. The exact Prepare acknowledgement and Commit response wire schemas are not fully specified in the protocol document. Early valid Votes are retained locally and paired with Retry to preserve later processing; that buffering policy is an implementation interpretation, not explicit pseudocode.
7. **Commit threshold honesty:** code verifies `f+1` distinct valid signatures. It cannot determine which signers are honest; correctness relies on the stated upper bound of `f` Byzantine nodes.
8. **CC `Valid`:** the implementation requires `CommitCert.Valid == Request.Valid == true`. The structure's two fields were not defined further in the protocol text; the reject-false behavior is an explicit prototype policy and should be confirmed by the protocol designer.
9. **Retry and delivery policy:** Retry is modeled as an unsigned, non-voting scheduling hint. Backoff, retry timing, message authentication/anti-replay at the transport, and synchronous timeout handling are not specified.
10. **Authentication/key lifecycle:** trusted node/client key provisioning is injected; membership changes, key rotation, revocation, persistence, crash recovery, and network framing are outside this module.
11. **Contradictory sequence assumptions:** implementation request asks to support arbitrary concurrent instances, while Lemma C / README assert that sequence-incrementing consensus is serialized. The code allows concurrent instances but defers application of future Sequence commits; a complete protocol-level barrier/retry scheme is not defined.
12. **Sequence winner across same-Sequence requests:** first valid CC arrival owns the local increment, as clarified. Distinct local owners are possible under different delivery orders. The implementation does not introduce a hash tie-break, candidate-set closure, or additional protocol round.

These points are not hidden by the implementation. The clarified first-CC rule is used as requested; global safety still depends on the protocol's claim that all valid CCs are eventually recorded/applied and that only one increment per Sequence is relevant to ordering.