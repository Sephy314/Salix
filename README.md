# Salix: Leaderless Byzantine Consensus Without Fallback Mechanisms under Reduced Quorum Requirements

> A Leaderless Byzantine Consensus Protocol Achieving Reduced Quorum Requirements and Eliminating Dolev–Strong-Style Fallback Mechanisms through Hash-Based Weak Ordering, Synchronous Communication, and Digital Signatures.

<div style="text-align: center;">
<a href="https://github.com/Sephy314/Salix/blob/main/spec/protocol_spec.md">Spec</a> | <a href="https://github.com/Sephy314/Salix/blob/main/paper">Paper</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/tla+">TLA+</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/implemention">Implementation</a> | <a href="https://github.com/Sephy314/Salix/blob/main/README.kr.md">Korean</a>
</div>

## What is Salix?

Salix is a Byzantine Fault Tolerant (BFT) consensus protocol designed to tolerate a higher proportion of Byzantine nodes than the conventional \(n \geq 3f+1\) bound under the Oral Messages model, operating instead under the requirement \(n > 2f+1\).

By eliminating the centralised leader, Salix addresses availability gaps associated with leader failures and view changes. It also eliminates the need for Dolev–Strong-style fallback mechanisms commonly used in protocols with high Byzantine fault tolerance requirements, aiming to achieve lower worst-case communication complexity.

Salix achieves distributed consensus through synchronous communication, digital signatures, and a weak ordering guarantee for client requests.

## The Motivation of the Research

We observed numerous BFT consensus protocols that support a high Byzantine fault ratio relative to the total number of nodes, as well as protocols that adopt a Leaderless architecture. However, protocols combining both properties remain relatively uncommon.

Among existing approaches, many rely on Dolev–Strong-based fallback mechanisms, which can introduce high communication complexity. Furthermore, implementing ordering mechanisms in such protocols can be considerably complicated.

Protocols that simultaneously address all these concerns appear to be limited. We therefore initiated this research to investigate and address these challenges.

## How Did We Achieve the Goal?

We adopted a synchronous communication model, placing the constraints associated with the DLS partial synchrony setting outside the scope of our design.

Through digital signatures and inter-node propagation mechanisms, we established quorum requirements that differ from those of the conventional Oral Messages model.

Additionally, we use hashes as consensus identifiers to constrain the scope of equivocation attacks. The properties of our protocol's Type 2 propagation mechanism further minimise the impact of silent Byzantine behaviour.

By eliminating the intermediary commonly used in conventional consensus protocols, Salix achieves a fully Leaderless architecture and removes the availability issues associated with failures of a centralised intermediary.

## Protocol Properties

Salix assumes synchronous communication and digital signatures.

The quorum size must exceed the number of Byzantine nodes:

\[
q=f+1
\]

The total number of nodes must exceed the sum of the quorum size and the number of Byzantine nodes:

\[
n>2f+1
\]

Cryptographic hash collisions are assumed to be computationally infeasible.

The protocol does not provide a native fail-recovery mechanism. However, implementations may provide recovery mechanisms using existing Commit Certificates (CCs), provided that the required safety conditions are maintained.

Salix guarantees Total Ordering among nodes, but does not guarantee that client requests are committed in their original submission order.

Since consensus instances that advance the Sequence are executed serially, the ordering of client requests may deviate by up to the execution time of a consensus instance. Nevertheless, all honest nodes maintain consistent ordering of committed requests. This constitutes the weak ordering guarantee discussed in this research.

## Milestone

Our target is to complete the paper by the end of 2026, or no later than March 2027.

**1 December 2026:** The README was comprehensively revised. Most proofs within the protocol specification, excluding Validity, are nearing completion. The paper's initial structure has also been established, and TLA+ formalisation of the supporting lemmas is currently underway.

## References

- **Dolev–Strong:** Motivates the investigation of the communication complexity associated with Dolev–Strong-style fallback mechanisms, particularly the potential growth of communication overhead towards \(O(n^3)\) in certain implementations.
  - DOI: 10.1137/0212045

- **DLS (Dwork–Lynch–Stockmeyer):** Establishes the theoretical foundations of partial synchrony and consensus under partially synchronous communication models.
  - DOI: 10.1145/42282.42283

- **EPaxos:** Provides a reference for Leaderless consensus design and discusses the performance bottlenecks associated with centralised leadership.
  - DOI: 10.1145/2517349.2517350

- **Leader Consensus Comparison:** Provides empirical context for availability bottlenecks associated with leader-based consensus architectures.
  - DOI: 10.5281/zenodo.24422667