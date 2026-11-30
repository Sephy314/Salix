------------------------ MODULE LemmaB ------------------------
EXTENDS Naturals, FiniteSets

CONSTANTS
    Nodes,          \* 전체 노드 N
    HonestNodes,    \* 정직 노드 H
    Requests,       \* 유효 요청(ProposeId)
    FakeRequests,   \* 정직 노드가 검증상 거부하는 요청
    EligibleRequests, \* 모든 정직 노드가 Vote 단계에 진입 가능한 요청
    F               \* 허용 Byzantine 수 f

ByzNodes == Nodes \ HonestNodes
N == Cardinality(Nodes)
Q == F + 1
LowerBound == N > 2 * F + 1
WorstCaseQuorumReachable == N - F - 1 >= Q

ASSUME HonestNodes \subseteq Nodes
ASSUME HonestNodes # {}
ASSUME Nodes # {}
ASSUME F \in Nat
ASSUME Cardinality(ByzNodes) <= F
ASSUME Requests \cap FakeRequests = {}
ASSUME EligibleRequests \subseteq Requests

(* q=f+1을 n-f-1개의 다른 정직 노드가 제공할 수 있는 조건.
   이 등가식은 가정하지 않고 구성된 n,f에 대해 검사한다. *)
LowerBoundEquivalent == LowerBound <=> WorstCaseQuorumReachable

(* 실제 고장 수가 F 이하일 때 각 정직 수신자에게 필요한 정직 표가 있음. *)
QuorumAvailability ==
    LowerBound =>
        \A i \in HonestNodes :
            Cardinality(HonestNodes \ {i}) >= Q

ByzantineCannotReachThreshold == Cardinality(ByzNodes) < Q

VARIABLES
    votes,          \* <<투표자, 수신자, 요청>>
    honestVoted,    \* <<정직 투표자, 요청>>: 중복/이중 투표 방지
    accepted,       \* <<정직 노드, 요청>>: 단계 전환용 f+1 응답 수용
    commitCerts     \* <<정직 노드, 요청>>: f+1개 정직 서명 CC 확보

vars == <<votes, honestVoted, accepted, commitCerts>>

Init ==
    /\ votes = {}
    /\ honestVoted = {}
    /\ accepted = {}
    /\ commitCerts = {}

(* Eligible은 Propose/Prepare/검증/Sequence 검사가 끝난 조건을 추상화한다.
   정직 노드는 해당 요청을 한 번 서명해 자신을 제외한 모든 노드에 보낸다. *)
HonestVote(i, r) ==
    /\ i \in HonestNodes
    /\ r \in Requests
    /\ r \in EligibleRequests
    /\ <<i, r>> \notin honestVoted
    /\ honestVoted' = honestVoted \cup {<<i, r>>}
    /\ votes' = votes \cup {<<i, j, r>> : j \in Nodes \ {i}}
    /\ UNCHANGED <<accepted, commitCerts>>

(* Byzantine 노드는 자기 키로 임의 요청에 투표하거나 침묵/이퀴보케이션한다.
   표는 서명자 ID로 집계되므로 중복 메시지는 쿼럼을 늘리지 않는다. *)
ByzVote(k, j, r) ==
    /\ k \in ByzNodes
    /\ j \in Nodes \ {k}
    /\ r \in Requests \cup FakeRequests
    /\ <<k, j, r>> \notin votes
    /\ votes' = votes \cup {<<k, j, r>>}
    /\ UNCHANGED <<honestVoted, accepted, commitCerts>>

Support(i, r) ==
    {v \in Nodes \ {i} : <<v, i, r>> \in votes}

Accept(i, r) ==
    /\ i \in HonestNodes
    /\ r \in Requests \cup FakeRequests
    /\ <<i, r>> \notin accepted
    /\ Cardinality(Support(i, r)) >= Q
    /\ accepted' = accepted \cup {<<i, r>>}
    /\ UNCHANGED <<votes, honestVoted, commitCerts>>

HonestSupport(i, r) ==
    {h \in HonestNodes \ {i} : <<h, i, r>> \in votes}

(* CommitCert의 threshold는 단계 전환 quorum과 달리 f+1개의 정직 서명이다. *)
FormCommitCert(i, r) ==
    /\ i \in HonestNodes
    /\ r \in Requests \cup FakeRequests
    /\ <<i, r>> \notin commitCerts
    /\ Cardinality(HonestSupport(i, r)) >= Q
    /\ commitCerts' = commitCerts \cup {<<i, r>>}
    /\ UNCHANGED <<votes, honestVoted, accepted>>

Next ==
    \/ \E i \in HonestNodes, r \in Requests : HonestVote(i, r)
    \/ \E k \in ByzNodes, j \in Nodes, r \in Requests \cup FakeRequests :
          ByzVote(k, j, r)
    \/ \E i \in HonestNodes, r \in Requests \cup FakeRequests : Accept(i, r)
    \/ \E certNode \in HonestNodes, certReq \in Requests \cup FakeRequests :
          FormCommitCert(certNode, certReq)
    \/ UNCHANGED vars

(* Byzantine 액션에는 fairness를 주지 않아 전원 침묵을 허용한다. *)
Fairness ==
    /\ \A i \in HonestNodes, r \in Requests : WF_vars(HonestVote(i, r))
    /\ \A i \in HonestNodes, r \in Requests :
          WF_vars(Accept(i, r))
    /\ \A certNode \in HonestNodes, certReq \in Requests :
          WF_vars(FormCommitCert(certNode, certReq))

Spec == Init /\ [][Next]_vars /\ Fairness

TypeOK ==
    /\ votes \subseteq Nodes \X Nodes \X (Requests \cup FakeRequests)
    /\ honestVoted \subseteq HonestNodes \X Requests
    /\ accepted \subseteq HonestNodes \X (Requests \cup FakeRequests)
    /\ commitCerts \subseteq HonestNodes \X (Requests \cup FakeRequests)

HonestVotesAreEligible ==
    \A <<v, j, r>> \in votes :
        v \in ByzNodes \/ r \in EligibleRequests

(* q=F+1이고 실제 Byzantine 수는 F 이하이므로, 수용된 증명에는
   적어도 한 명의 정직 서명자가 포함된다. *)
AcceptImpliesHonestSupport ==
    \A <<i, r>> \in accepted :
        \E h \in HonestNodes \ {i} : <<h, i, r>> \in votes

NoFakeAccepted ==
    \A <<i, r>> \in accepted : r \notin FakeRequests

CommitCertImpliesHonestThreshold ==
    \A <<i, r>> \in commitCerts :
        Cardinality(HonestSupport(i, r)) >= Q

NoFakeCommitCert ==
    \A <<i, r>> \in commitCerts : r \notin FakeRequests

EligibleEverywhere(r) ==
    r \in EligibleRequests

(* 모든 정직 노드가 같은 유효 요청/Sequence를 검증했다면,
   하한 조건 아래 Byzantine 전원 침묵이어도 결국 모두 수용한다. *)
QuorumLiveness ==
    \A r \in Requests :
        (LowerBound /\ EligibleEverywhere(r)) =>
            <> (\A i \in HonestNodes : <<i, r>> \in accepted)

CommitCertLiveness ==
    \A r \in Requests :
        (LowerBound /\ EligibleEverywhere(r)) =>
            <> (\A i \in HonestNodes : <<i, r>> \in commitCerts)

THEOREM Spec =>
    /\ []TypeOK
    /\ []HonestVotesAreEligible
    /\ []AcceptImpliesHonestSupport
    /\ []NoFakeAccepted
    /\ []CommitCertImpliesHonestThreshold
    /\ []NoFakeCommitCert
    /\ LowerBoundEquivalent
    /\ QuorumAvailability
    /\ ByzantineCannotReachThreshold
    /\ QuorumLiveness
    /\ CommitCertLiveness
==================================================================