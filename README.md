# Salix, BFT Leaderless Majority Quorum Constant Round Consensus

## What is Salix?
A protocol that enables consensus to be reached within a constant number of rounds using only a majority quorum, without a centralised leader, in existing BFT consensus systems.

Its characteristics include leaderless consensus designed to address the difficulty of centralised write distribution in existing View-Change approaches; using digital signatures, consensus can be reached with more than f+1 but fewer than 2f+1 normal nodes, which is the lower bound for oral messages / partial synchrony; and, whereas similar existing research uses a Dolev-Strong-based fallback, resulting in high communication complexity, this protocol always operates in a constant number of rounds without a fallback, making its worst case relatively lightweight.

## Assumptions
- A synchronous assumption is used. Consensus completion cannot be guaranteed before GST.
- We assume n > 2f+1. The quorum is f+1.
- Clients may also be Byzantine.
- Byzantine behaviours include crashes, collusion, silence, equivocation, false requests, replay, and so on.
- Digital signatures are used, with publicly verifiable public keys and signatures that cannot be forged.
- The arrival order of client requests is not guaranteed.
- Fail Recovery is not guaranteed, but may be added at the implementation level.
- Hash Conflict is not assumed.
- The log is assumed to be Insertable rather than Append-only.
- Clients can communicate with all nodes.

## Guaranteed Properties
Salix guarantees the following properties.
1. Agreement: Every honest node that observes an honest proposal eventually applies it to its own State Machine.
2. Liveness: Consensus is not affected even if Byzantine nodes exert influence, and consensus terminates within a finite amount of time.
3. Validity: Byzantine nodes cannot commit an invalid value.

## Data Structure Definitions
The following data structures required for consensus are defined.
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

    Sequence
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
Note that this is Pseudocode intended only to aid understanding.

## Propagation Method Definitions
Salix uses two communication methods.

### Type 1 Propagation
```
on Type1Broadcast(data)
    for i in all nodes
        i.send(data)
```
This is a method of sending to all nodes.
If the round-trip communication time is t, it takes t time for a response.
It is a propagation method in which one node propagates to all other nodes except itself. If an honest node performs Type 1 propagation, all nodes become aware of the existence of this propagation.

### Type 2 Propagation
```
on Type2Broadcast(data)
    if broadcasted(data)
        return

    Type1Broadcast(data)

on sent(data)
    Type2BroadCast(data)
```
This is a propagation method in which all nodes propagate to every other node. Every node receives the propagation and, if it has not propagated it itself, performs Type 1 propagation. If at least one honest node exists, all nodes will hear this propagation through Type 1 propagation. If the round-trip communication time is t, the total time is 2t.

## Consensus Specification

### Propose
> Propose(proposal) -> ()

Propose is the starting point of consensus. The client delivers the request to all nodes. The start of consensus is defined as the client having delivered the request to one or more honest nodes. The client delivers this request using Type 1 propagation.

### Prepare
> Prepare(proposal, latestCC) -> (clientRequest, latestCC)

If the client is Byzantine, not all honest nodes may hear Propose. This phase is intended to handle Byzantine nodes performing Equivocation or Silent behaviour. A node that receives Propose performs Prepare and executes Type 2 propagation to all nodes. By the definition of Type 2 propagation, a request that has already been propagated is not propagated again. In this phase, the latest CC is also obtained to provide the latest Sequence. Before this phase begins, an honest node records its current Sequence. Even if the Sequence increases due to another consensus running in parallel after this phase, the recorded Sequence is unaffected. If a node receives a newer CC during Prepare than the CC it previously shared, it may propagate it again because it belongs to a different request.

### Vote
> Vote(requet, valid, signature) -> (request, signature)

This phase forms the signature set. After validating the client request, the node checks the Sequence and Valid status, then propagates it to the other nodes. A node receiving the request generates a signature for it if its own Sequence and Valid status match.

### Commit

> Commit(request, commitCert) -> (request, commitCert)

This phase is intended to establish consistent states among honest nodes when a Byzantine node sends only some of the signatures contributing to its CC. In this phase, a CC is formed by combining the Request with f+1 honest signatures obtained in the Vote phase. The CC is then propagated using Type 2 propagation. A CC corresponding to a particular Request is sent only once. That is, as specified above, even if the signatures are not identical, they are regarded as the same CC if the Request matches; and even if the nodes contributing to the CC differ, a CC containing only honest signatures is shared only once. Every node records the CC when it obtains an honest CC in this phase, applies it to the SM, and increments Sequence by one. An honest node that receives it reports this to the Client and terminates consensus.

### Phase Transition
This is executed locally. When f+1 responses supporting the same response are received, the node moves to the next phase. Requests for previous phases are not changed; the node sends the value it previously responded with, while requests for future phases beyond its current phase receive a retry response. This does not constitute a claim of any kind, and an honest node receiving this response handles the subsequent retry according to the implementation policy.

### Sequence Rules
Sequence is basically compared by magnitude, but under the protocol, multiple consensus instances may correspond to the same sequence, and this is intentional. Under the protocol assumptions, consensus does not always reflect the order of client requests; the precise condition here is that the requests are concurrent with one another, before any of the consensus instances have completed. Nevertheless, since consensus must guarantee Agreement, the ProposeId is hashed and compared by magnitude to determine the order. A CC for the same Sequence can increase Sequence at most once.

### Validity Verification
When a node receives a Proposal, it performs Validity verification on it. Validity verification includes ProposeId hash verification, Phase verification, signature verification, and so on. Additional checks are also performed where specified. Validation is a No-op Action, so honest nodes always obtain the same result. Hash collisions and ID collisions are not assumed.

### ProposeId and RequestId
One ProposeId corresponds to exactly one Request. According to the definition of ProposeId above, it is the hash of the proposal fields, excluding itself; therefore, at the time of Validity calculation, the node checks whether this is correct. RequestId is a means of allowing the same request to be made twice when necessary at the implementation level, for the sake of idempotency. Repeatedly submitting the same request while changing only RequestId, as well as exceptions such as DDOS, are not considered Byzantine Actions by the consensus protocol; countermeasures for these require restrictions at the Impl level.

## Demonstration

### Assumptions
This section specifies the assumptions required to prove the Liveness and Safety of the protocol, as well as what it guarantees. This protocol guarantees Liveness, Agreement, and Validity, and their mathematical properties are as follows.

| | |
|---|---|
| Network | Synchronous |
| Crytography | Digital Signature |
| Nodes | 2f+2 (minimal) |
| Quorum | f+1 |
| Byzantine Node Actions | Collusion, Equivocation, Silent, Crash |
| Byzantine Client Actions | Collusion, Replay, Malformed Request |

- Liveness

    $\forall i \in H, \forall r \in R_{valid} : Request(r) \Rightarrow \Diamond Decided_i(r)$

- Agreement

    $\forall i, j \in H, \forall r \in R_{valid} : Decision_i(r) = Decision_j(r)$

- Validity

    $\forall i \in H, \forall r \in R_{valid} : Valid_i(r) \Rightarrow Decide_i(r)$

### Lemma A. Properties of Type 2 Propagation
> $\forall i, j \in HonestNodes, \forall k \in All Nodes, \forall r \in Request : T2Broadcast_k(r) \land Observed_i(r) \Rightarrow Observed_j(r) $

If any node k performs Type 2 propagation, and at least one honest node observes it as a result, then all nodes can observe that value.

Proof:  
When an honest node confirms a value corresponding to Type 2 propagation, it performs Type 1 propagation according to the rules, and by the definition of Type 1 propagation, it is propagated to and can be observed by all nodes. $\blacksquare$


Through this, if any node sends a Prepare to at least one honest node, all honest nodes can become aware of the existence of the request in the Prepare phase; and in the Commit phase, if at least one honest node discovers it, all nodes can become aware of that CC.

### Lemma B. Proof of the Lower Bound $n>2f+1$ Under the Current Protocol Rules
> $|N| > |Q| + |F|$

The total number of nodes must always be greater than the quorum plus the number of nodes that may be faulty.

Proof:  
According to Lemma A, if any node propagates a value to at least one honest node through Type 2 propagation, all nodes can observe it. Furthermore, to accept a value, at least q=f+1 supporting votes from nodes other than oneself are required. If a Byzantine node passes a request to only one honest node, then, according to the protocol rules, the other honest nodes must have claims from at least f+1 nodes, excluding themselves, in order to accept it. Also, the number of nodes must be a natural number. Additionally, according to the protocol rules, only one vote per node is recognised. Assuming the worst case in which Byzantine nodes make claims contrary to honest nodes, that is, assuming they hinder honest nodes as much as possible,

$$
\begin{aligned}
q &\leq n - f - 1 \\
\therefore n &> q + f \\
\iff n &> 2f + 1 \quad (\because n, q, f \in \mathbb{N})
\end{aligned}
$$

the following holds. Within the protocol, the parts in which Quorum is meaningfully used are Phase Transition, Prepare, Vote, Commit, and the number of CC Thresholds. The former four can be proven using this, and the last case holds because $q > f$ always holds. $\blacksquare$

### Lemma C. Impossibility of Parallel Sequence Increments
> $\forall s : end(C_s) < start(C_{s+1})$

A consensus that must precede another consensus is a necessary condition for the execution of that other consensus. In other words, consensus instances that increase Sequence cannot execute in parallel.

Proof:  
Sequence increases after obtaining a CC, which is the end point of consensus, and by the protocol definition, only one request among the consensus instances with the same Sequence can increase Sequence. Suppose that $C_s$ and $C_{s+1}$ can execute in parallel. Then, $C_s$ must be confirmed before $C_{s+1}$ can reach consensus. Therefore, consensus is sequential and parallel consensus is impossible. $\blacksquare$

### Lemma D. Sequence Agreement Among Honest Nodes After Prepare
> $\text{After Prepare}, \forall i, j \in H : Seq(i) = Seq(j)$

After Prepare, the sequence observed by all honest nodes is consistent.

Proof:  
During Prepare, all nodes propagate their current state to one another. After that, if a CC with a higher Sequence than their own is discovered, they set their Sequence to that value. Let $n \in N$ be one of the nodes with the highest Sequence. If $n \in H$, all nodes learn the highest Sequence due to the properties of Type 1 propagation. If $n \in F$, n may behave silently or equivocate towards some nodes. To prevent agreement on the Sequence among all honest nodes, only $1 \leq i < |H|-|F|$ nodes would have to know the true maximum Sequence; however, in that case, at least one honest node is inevitably in the dark, and by Lemma A, the value is propagated to all nodes. Since honest nodes use only the highest Sequence among those shared during Prepare as the Sequence for that consensus instance, all honest nodes see the same maximum Sequence by the argument above, and therefore all nodes see the same maximum Sequence after Prepare. $\blacksquare$

### Lemma E. Properties of Hash-Based ProposeID
> $\forall i, j \in R_{valid} : ProposeId_i = Propose_j$

Requests with the same ProposeId are all identical.

Proof:  
The value of ProposeId is defined as the hash of the Proposal and RequestId for idempotency. By the properties of the hash, if the inputs differ, the output also differs; therefore, if ProposeId is the same, the Request is also the same. $\blacksquare$

### Theorem I. Agreement
> $\forall i, j \in H, \forall r \in R_{valid} : Decision_i(r) = Decision_j(r)$

Proof:  
Using Lemma A, if any value is Committed, it uses Type 2 propagation according to the protocol, so all nodes become aware of its existence. If the CC is Valid, it is accepted. The CC verification function consists only of the number of signatures and verification, and is a deterministic function; therefore, all honest nodes can produce the same result. $\blacksquare$

### Theorem II. Liveness
> $\forall i \in H, \forall r \in R_{valid} : Request(r) \Rightarrow \Diamond Decided_i(r)$

Proof:  
When the Client performs Propose, all honest nodes become aware of it. By Lemma B, if f+2 or more nodes know the honest value, the protocol can move to the next phase. Prepare can proceed, and in the case of Vote, there are likewise f+2 honest nodes, and by Lemma D they claim the same Sequence. Therefore, by the phase rules, there are f+1 nodes with the same claim, allowing entry into the next phase. In the Commit phase, the next phase transition, and thus termination, is possible through simple Type 2 propagation. Furthermore, since all of this assumes synchrony, propagation occurs within a finite amount of time, and according to the phase rules, each node processes phases sequentially rather than in parallel. Therefore, when the Client performs Propose, all honest nodes become aware of it, can generate a CC for it, and can report it to the client. $\blacksquare$
<!-- 
### Theorem III. Validity
> $\forall i \in H, \forall r \in R_{valid} : Valid_i(r) \Rightarrow Decide_i(r)$

Proof:  
The Valid function, apart from Sequence verification, ...  -->


## References
- Dolev-Strong: A problem with the existing Dolev-Strong Protocol, which is often used as a fallback, is that its observed values increase to approximately $O(n^3)$.
    * DOI: 10.1137/0212045
- DLS Impossibility Theorem: Specifies the impossibility under the Partial Synchrony assumption.
    * DOI: 10.1145/42282.42283
- EPaxos: The idea of Leaderless consensus and criticism of the bottleneck caused by a centralised leader.
    * DOI: 10.1145/2517349.2517350
- Leader Consensus Comparison: Evidence for the availability bottleneck of leaders.
    * DOI: 10.5281/zenodo.24422667