# Salix, BFT Leaderless Majority Quorum Constant-Round Consensus

## What is Salix?

Salix is a protocol that enables consensus within a constant number of rounds in conventional BFT consensus systems, without a centralised leader and using only a quorum exceeding half of the total nodes.

Its key characteristics include leaderless consensus, addressing the centralised write-distribution bottleneck associated with leaders in conventional View-Change approaches. By employing digital signatures, consensus can be achieved with only f+1 signatures, which is fewer than the 2f+1 lower bound associated with oral-message and partially synchronous models.

Similar existing approaches often rely on Dolev-Strong-based fallback mechanisms, resulting in high communication complexity. Salix, however, eliminates the need for such fallback mechanisms and maintains a constant number of rounds even in the worst case, making it comparatively lightweight.

## Assumptions

- A synchronous network model is assumed. Consensus completion cannot be guaranteed before GST.
- The system assumes n > 2f+1. The quorum size is f+1.
- Clients may also be Byzantine.
- Byzantine behaviours include crashes, collusion, silence, equivocation, malformed requests, and replay attacks.
- Digital signatures are used, with mutually verifiable public keys and unforgeable signatures.
- The arrival order of client requests is not guaranteed.
- Failure recovery is not guaranteed, although it may be added at the implementation level.
- Hash conflicts are not assumed.
- The log is assumed to be insertable rather than append-only.
- Clients can communicate with every node.

## Guaranteed Properties

Salix guarantees the following properties.

1. Agreement: Every honest node eventually applies an honest proposal to its own State Machine.
2. Liveness: Byzantine behaviour does not prevent consensus from progressing, and consensus terminates within a finite amount of time.
3. Validity: Byzantine participants cannot commit an invalid value.

## Data Structure Definitions

The following data structures are defined for consensus.

```
ProposeId: H(RequestId, ClientId, ClientSignature, RequestBody)

Proposal {
    ProposeId

    RequestId
    ClientId
    ClientSignature
    RequestBody
}

Request {
    Proposal

    Term
    Valid
}

CommitCert {
    valid
    Request
    Threshold [{
        NodeId
        NodeSignature
    }, ...]
}
```

Note: This is pseudocode intended for conceptual understanding.

## Propagation Mechanisms

Salix uses two communication mechanisms.

### Type 1 Broadcast

```
on Type1Broadcast(data)
    for i in all nodes
        i.send(data)
```

This mechanism sends data to every node.

If the round-trip communication time is t, the response takes t time.

A node broadcasts data to all other nodes, excluding itself. When an honest node performs a Type 1 Broadcast, all nodes become aware of the broadcast.

### Type 2 Broadcast

```
on Type2Broadcast(data)
    if broadcasted(data)
        return

    Type1Broadcast(data)

on sent(data)
    Type2BroadCast(data)
```

This mechanism allows every node to propagate data to every other node.

Each node receives the data and performs a Type 1 Broadcast if it has not already propagated that data.

If at least one honest node exists, the Type 1 Broadcast mechanism ensures that all nodes eventually receive the data.

If the round-trip communication time is t, the total time required is 2t.

## Consensus Specification

### Propose

> Propose(proposal) -> ()

Propose is the starting point of consensus.

The client distributes its request to every node. The beginning of consensus is defined as the point at which the client successfully delivers the request to at least one honest node.

The client distributes the request using Type 1 Broadcast.

### Prepare

> Prepare(proposal, latestCC) -> (clientRequest, latestCC)

If the client is Byzantine, it may prevent some honest nodes from receiving the Propose message.

This phase addresses Byzantine client behaviour, including equivocation and silence.

A node receiving a Propose message performs Prepare and propagates the request to all nodes using Type 2 Broadcast.

According to the definition of Type 2 Broadcast, a request that has already been propagated is not propagated again.

Additionally, the latest CC is received during this phase to determine the latest Term.

Before this phase begins, each honest node records its current Term. Any Term increments caused by other concurrent consensus operations after this point do not affect the recorded Term.

If a node receives a CC newer than the one it previously shared during Prepare, it may propagate that CC again, as it represents a different request.

### Vote

> Vote(request, valid, signature) -> (request, signature)

This phase forms the collection of signatures.

Each node validates the client request and checks its Term and Valid status before propagating its vote to other nodes.

A receiving node generates a signature if the request's Term and Valid status match its own state.

### Commit

> Commit(request, commitCert) -> (request, commitCert)

This phase ensures state consistency among honest nodes, even when Byzantine nodes distribute only some of the signatures contributing to their CC.

During this phase, a node constructs a CC by combining a Request with f+1 honest signatures obtained during the Vote phase.

The resulting CC is then propagated using Type 2 Broadcast.

A CC corresponding to a particular Request is broadcast only once.

In other words, as specified above, CCs are considered equivalent if their Requests are identical, even when their signatures differ. Regardless of which nodes contributed to the CC, a CC containing entirely honest signatures for the same Request is shared only once.

When a node obtains an honest CC during this phase, it records the CC, applies it to its State Machine, and increments its Term by one.

An honest node receiving the CC reports the result to the client and terminates the consensus operation.

### Phase Transition

Phase transitions are performed locally.

A node advances to the next phase when it receives f+1 responses supporting the same response.

Requests belonging to previous phases are not modified. The node returns the value it previously responded with.

Requests targeting phases beyond the node's current phase receive a retry response.

A retry response does not represent any claim or assertion. The receiving honest node handles the subsequent retry according to its implementation-level policy.

### Term Rules

Term values are generally compared using their numerical ordering.

However, multiple consensus operations may belong to the same Term. This is intentional.

Under the protocol assumptions, consensus does not necessarily preserve the order in which client requests arrive. More specifically, this applies to requests submitted concurrently before another consensus operation has completed.

Nevertheless, Agreement must be guaranteed. Therefore, requests are ordered by comparing their ProposeId hashes.

Among CCs belonging to the same Term, at most one request may increment the Term.

### Validity Verification

When a node receives a Proposal, it performs Validity verification.

Validity verification includes:

- ProposeId hash verification.
- Phase verification.
- Signature verification.
- Any additional explicitly specified checks.

Validation is a no-op action, meaning that honest nodes always obtain the same result.

Hash collisions and ID collisions are not assumed.

### ProposeId and RequestId

A single ProposeId corresponds to exactly one Request.

According to the definition of ProposeId, it is the hash of the proposal fields excluding ProposeId itself. Therefore, its correctness is verified during Validity checking.

RequestId exists to allow the same request to be submitted more than once when required by the implementation.

Exceptions such as repeatedly submitting the same request with different RequestIds or performing denial-of-service attacks are not considered Byzantine actions at the consensus protocol level. Countermeasures for these cases are required at the implementation level.

## Demonstration

### Assumptions

This section specifies the assumptions and guarantees required to prove the Liveness and Safety properties of the protocol.

The protocol guarantees Liveness, Agreement, and Validity, whose mathematical properties are defined below.

| | |
|---|---|
| Network | Synchronous |
| Cryptography | Digital Signatures |
| Nodes | 2f+2 (minimum) |
| Quorum | f+1 |
| Byzantine Node Actions | Collusion, Equivocation, Silence, Crash |
| Byzantine Client Actions | Collusion, Replay, Malformed Request |

- Liveness

    $\forall i \in H, \forall r \in R_{valid} : Request(r) \Rightarrow \Diamond Decided_i(r)$

- Agreement

    $\forall i, j \in H, \forall r \in R_{valid} : Decision_i(r) = Decision_j(r)$

- Validity

    $\forall i \in H, \forall r \in R_{valid} : Decided_i(r) \Rightarrow Valid_i(r)$

### Lemma A. Properties of Type 2 Broadcast

> $\forall i, j \in HonestNodes, \forall k \in All Nodes, \forall r \in Request : T2Broadcast_k(r) \land Observed_i(r) \Rightarrow Observed_j(r) $

If any node k performs a Type 2 Broadcast and at least one honest node observes the corresponding data, all nodes will eventually observe it.

**Proof:**

When an honest node receives data corresponding to a Type 2 Broadcast, it performs a Type 1 Broadcast according to the protocol rules.

By the definition of Type 1 Broadcast, the data is propagated to every node and becomes observable to all of them. $\blacksquare$

Through this property, if a Prepare message is delivered to at least one honest node, every honest node can become aware of the request during the Prepare phase.

Similarly, if at least one honest node discovers a CC during the Commit phase, all nodes can become aware of that CC.

### Lemma B. Lower Bound of n > 2f+1 Under the Current Protocol Rules

> $|N| > |Q| + |F|$

The total number of nodes must always exceed the sum of the quorum size and the maximum number of faulty nodes.

**Proof:**

According to Lemma A, if data propagated through Type 2 Broadcast reaches at least one honest node, all nodes can eventually observe it.

Furthermore, accepting a value requires at least q=f+1 supporting votes from nodes other than oneself.

If a Byzantine node delivers a request to only one honest node, then, according to the protocol rules, the other honest nodes must have support from at least f+1 honest nodes, excluding themselves, to accept the corresponding claim.

Additionally, the number of nodes must be a natural number. According to the protocol rules, only one vote per node is recognised.

Assuming the worst-case Byzantine behaviour, in which Byzantine nodes make claims opposing honest nodes and attempt to obstruct them as much as possible, we obtain:

$$
\begin{aligned}
q &\leq n - f - 1 \\
\therefore n &> q + f \\
\iff n &> 2f + 1 \quad (\because n, q, f \in \mathbb{N})
\end{aligned}
$$

Therefore, the condition holds.

Within the protocol, quorum requirements are relevant to Phase Transition, Prepare, Vote, Commit, and the CC threshold count.

The first four cases can be justified using this argument, while the final case holds because $q > f$ is always satisfied. $\blacksquare$

### Lemma C. Impossibility of Parallel Term Increments

> $\forall s : end(C_s) < start(C_{s+1})$

A consensus operation that requires another consensus operation to have completed cannot execute independently of that preceding operation.

In other words, consensus operations that increment the Term cannot proceed in parallel.

**Proof:**

The Term is incremented after obtaining a CC, which marks the completion of a consensus operation.

According to the protocol definition, among consensus operations belonging to the same Term, only one request can increment the Term.

Assume that $C_s$ and $C_{s+1}$ can execute in parallel.

For $C_{s+1}$ to be confirmed, $C_s$ must first be confirmed.

Therefore, consensus operations are sequential, and parallel Term increments are impossible. $\blacksquare$

### Lemma D. Agreement on Term Among Honest Nodes After Prepare

> $\text{After Prepare}, \forall i, j \in H : Term(i) = Term(j)$

After Prepare, all honest nodes have the same Term.

**Proof:**

During Prepare, all nodes propagate their current states to one another.

Afterwards, if a CC with a higher Term is discovered, the node updates its Term accordingly.

Let $n \in N$ be a node possessing one of the highest Terms.

If $n \in H$, the properties of Type 1 Broadcast ensure that all nodes become aware of the highest Term.

If $n \in F$, the node may remain silent towards some nodes or equivocate.

For honest nodes to fail to achieve Term agreement, only $1 \leq i < |H|-|F|$ nodes would need to know the actual highest Term. However, in that case, at least one honest node would inevitably propagate the information, allowing all nodes to observe it through Lemma A.

Even if a Byzantine node conceals a CC with the highest Term, this may prevent honest nodes from discovering that highest Term, but it does not invalidate the conclusion that all nodes observe the same highest Term.

Honest nodes use the highest Term among those shared during Prepare as the Term for the corresponding consensus operation.

Therefore, as established above, all honest nodes observe the same maximum Term, and consequently, all honest nodes have the same Term after Prepare. $\blacksquare$

### Lemma E. Properties of ProposeId

> $\forall i, j = ProposeId : i = j \Rightarrow Request(i) = Request(j)$

If two ProposeIds are identical, their corresponding Requests are identical.

**Proof:**

ProposeId is defined as the hash of the proposal fields excluding ProposeId itself.

Under the assumption that hash collisions are not considered, the properties of the hash function imply that different proposal values produce different ProposeIds.

By contraposition, if two ProposeIds are identical, their corresponding proposal values must also be identical. $\blacksquare$

### Lemma F. Consistency of Validity Results Among Honest Nodes

> $\forall i, j \in H, \forall r \in R : Valid_i(r) = Valid_j(r)$

All honest nodes always obtain the same Validity result.

**Proof:**

If a function $Valid(request)$ used to validate a request is deterministic, it produces the same result on every node.

By definition, all components of $Valid(request)$ other than the Sequence-related checks are deterministic.

Therefore, if the internal function $ValidSequence(request)$ is deterministic, it produces the same result on all honest nodes.

$ValidSequence(request)$ checks the Sequence and therefore depends on the current state. This means that if all nodes currently have the same Sequence, the function produces the same result on every node.

By Lemma D, all honest nodes have the same Sequence after Prepare.

Validity verification takes place after Prepare.

Therefore, all nodes have the same Sequence when this function is executed, and consequently, the function produces the same result on every node. $\blacksquare$

### Theorem I. Agreement

> $\forall i, j \in H, \forall r \in R_{valid} : Decision_i(r) = Decision_j(r)$

**Proof:**

By Lemma A, whenever a value is committed, it is propagated using Type 2 Broadcast according to the protocol, allowing all nodes to become aware of its existence.

If the CC is valid, it is accepted.

The CC verification function consists exclusively of deterministic checks involving the number of signatures and their validity.

Therefore, all honest nodes obtain the same result. $\blacksquare$

### Theorem II. Liveness

> $\forall i \in H, \forall r \in R_{valid} : Request(r) \Rightarrow \Diamond Decided_i(r)$

**Proof:**

When the client performs Propose, all honest nodes eventually become aware of the request.

According to Lemma B, if at least f+2 nodes are aware of the honest request, the protocol can advance to the next phase.

Prepare can therefore proceed.

For Vote, the same f+2 honest nodes are available, and according to Lemma D, they claim the same Term.

Consequently, under the phase transition rules, at least f+1 nodes support the same claim, allowing the protocol to advance to the next phase.

During Commit, the protocol uses a simple Type 2 Broadcast, allowing it to advance to the final phase and terminate.

Furthermore, all communication takes place under the synchronous network assumption, ensuring that propagation completes within a finite amount of time.

The phase transition rules also ensure that each node processes phases sequentially rather than in parallel.

Therefore, once the client performs Propose, all honest nodes eventually become aware of the request, construct the corresponding CC, and can report the result to the client. $\blacksquare$

### Theorem III. Validity

> $\forall i \in H, \forall r \in R_{valid} : Decided_i(r) \Rightarrow Valid_i(r)$

**Proof:**

By Lemma A, all nodes eventually become aware of the request.

Furthermore, by Lemma E, identical ProposeIds imply identical Proposals.

According to Lemma D, all honest nodes have the same Term after Prepare.

Let $R(proposal)$ be an abstract function that transforms a Proposal into a Request. Its output depends on the Proposal, Term, and Valid value.

By Lemmas D and E, these values are consistent among honest nodes.

Therefore, $R(proposal)$ produces the same output for all honest nodes.

Furthermore, according to Lemma F, Request Validity verification produces the same result for all honest nodes.

Consequently, all honest nodes always reach the same Validity judgement for any given Proposal.

Since the number of honest nodes is at least the quorum size, the conditions for constructing a valid CC are satisfied.

Ultimately, all honest nodes reach the same Validity judgement for the same proposal and can always construct the corresponding CC. $\blacksquare$

## References

- Byzantine Generals Problem: The origin of Byzantine fault tolerance.
    * DOI: 10.1145/357172.357176
- Dolev-Strong: A conventional protocol frequently used as a fallback mechanism. Its communication complexity, which can approach $O(n^3)$, is a concern.
    * DOI: 10.1137/0212045
- DLS Impossibility Theorem: Establishes the impossibility result under partial synchrony.
    * DOI: 10.1145/42282.42283
- EPaxos: A leaderless consensus protocol and a discussion of the bottleneck introduced by centralised leaders.
    * DOI: 10.1145/2517349.2517350
- Leader Consensus Comparison: Evidence regarding leader availability bottlenecks.
    * DOI: 10.5281/zenodo.24422667