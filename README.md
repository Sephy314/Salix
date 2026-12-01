# Salix: Leaderless Byzantine Consensus Without Fallback Mechanisms under Reduced Quorum Requirements

> A Leaderless Byzantine Consensus Protocol Achieving Reduced Quorum Requirements and Eliminating Dolev–Strong-Style Fallback Mechanisms through Hash-Based Weak Ordering, Synchronous Communication, and Digital Signatures.

<div style="text-align: center;">
<a href="https://github.com/Sephy314/Salix/blob/main/spec/protocol_spec.md">Spec</a> | <a href="https://github.com/Sephy314/Salix/blob/main/paper">Paper</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/tla+">TLA+</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/implemention">Implementation</a> | <a href="https://github.com/Sephy314/Salix/blob/main/README.kr.md">Korean</a>
</div>

## What is Salix?

Salix is a consensus protocol that provides Byzantine Fault Tolerance (BFT) and supports a higher fault-node tolerance ratio than the lower bound of $n \geq 3f+1$ under the Oral Communication assumption, achieving $n > 2f+1$.

By eliminating the centralised Leader, it addresses availability gaps arising during View Changes. Furthermore, through a design that does not require Dolev–Strong, a common Fallback protocol used to guarantee high fault-node tolerance, it achieves low communication complexity even in the worst case.

To accomplish this, Salix implements distributed consensus using synchronous communication assumptions, digital signatures, and weak client request ordering guarantees.

## The Motivation of the Research

We have observed numerous BFT consensus protocols that tolerate high Byzantine Fault ratios relative to the total number of nodes, as well as BFT protocols that support Leaderless designs.

However, protocols that support both properties simultaneously are rare. Even when such protocols exist, most tend to employ Dolev–Strong Protocol-based Fallback mechanisms, which often incur high communication complexity in addition to message complexity. Their Ordering implementations are also frequently highly complicated.

Protocols satisfying all these requirements either did not exist or were extremely rare. We therefore initiated this research to address this problem.

## How Did We Achieve the Goal?

We adopted synchronous communication assumptions, placing our design outside the scope of the impossibility results established by DLS. We also circumvented the lower bound on Oral Message Quorums through digital signatures and mutual message propagation.

Additionally, we used Hashes as consensus identifiers to reduce the scope of Equivocation attacks. By exploiting the characteristics of the second type of propagation defined in the protocol, we also minimised the scope of silent attacks.

We eliminated the intermediary commonly employed in existing consensus protocols, achieving a fully Leaderless design. This also removes availability issues caused by intermediary failures.

## Protocol Properties

Salix assumes Synchronous Communication and Digital Signatures.

The Quorum is assumed to be greater than the number of faulty nodes ($q = f + 1$), and the total number of nodes is assumed to exceed the sum of the Quorum and the number of faulty nodes ($n > 2f + 1$).

Hash Collisions are not assumed, and Fail-Recovery is not provided. However, provided that safety is maintained through the existence of a CC, Fail-Recovery can be implemented at the implementation level.

The protocol supports Total Ordering between nodes, but does not guarantee that client requests are always processed in their original order.

Since consensus instances involving increasing Sequences are executed serially, discrepancies in client request ordering may occur for a duration equivalent to the execution time of a single consensus instance.

Nevertheless, as previously mentioned, ordering between nodes remains consistent. This is what we refer to as weak ordering preservation in the context of this paper.

## Milestone

Our goal is to complete the paper by the end of 2026, if possible, or by March 2027 at the latest.

**1 December 2026.** The README has been comprehensively revised. Proofs within the protocol specification are nearly complete, with the exception of Validity. We have also established the initial structure of the paper and are currently working on TLA+ specifications for the auxiliary lemmas.

## References

- **Dolev–Strong:** Identifies the communication complexity of the existing Dolev–Strong Protocol, frequently used as a Fallback mechanism, as a concern due to its observed growth approaching $O(n^3)$.
  - DOI: 10.1137/0212045

- **DLS Impossibility Theorem:** Establishes the impossibility result under partially synchronous assumptions.
  - DOI: 10.1145/42282.42283

- **EPaxos:** Provides inspiration for Leaderless consensus and discusses the bottleneck introduced by centralised Leaders.
  - DOI: 10.1145/2517349.2517350

- **Leader Consensus Comparison:** Provides supporting evidence for the availability bottleneck associated with Leaders.
  - DOI: 10.5281/zenodo.24422667