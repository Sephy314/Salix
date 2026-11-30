
------------------------- MODULE LemmaC -------------------------
EXTENDS Naturals, FiniteSets

CONSTANTS
    Nodes,              \* 전체 노드
    HonestNodes,        \* 정직 노드
    F,                  \* 허용 Byzantine 수
    MaxSeq,             \* 유한 모델에서 검사할 최대 Sequence
    Seq0Requests,       \* Sequence 0에서 동시에 제출된 요청 집합
    Seq1Requests        \* Sequence 1에서 동시에 제출된 요청 집합

ByzNodes == Nodes \ HonestNodes
Q == F + 1
SeqDomain == 0..(MaxSeq - 1)
SnapshotDomain == 0..MaxSeq
Requests == Seq0Requests \cup Seq1Requests
CandidateRequests(s) == IF s = 0 THEN Seq0Requests ELSE Seq1Requests

ASSUME HonestNodes \subseteq Nodes
ASSUME HonestNodes # {}
ASSUME Nodes # {}
ASSUME F \in Nat
ASSUME Cardinality(ByzNodes) <= F
ASSUME Cardinality(Nodes) > 2 * F + 1
ASSUME Requests # {}
ASSUME MaxSeq = 2
ASSUME Seq0Requests \subseteq Nat
ASSUME Seq1Requests \subseteq Nat
ASSUME Seq0Requests # {}
ASSUME Seq1Requests # {}
ASSUME Seq0Requests \cap Seq1Requests = {}

(* 요청 식별자의 자연수 값은 ProposeId 해시 비교 순위를 추상화한다.
   Seq0Requests/Seq1Requests는 각 Sequence의 닫힌 동시 요청 집합이다.
   동시 후보 집합의 닫힘 시점은 원문 Spec에서 별도 정의되지 않았다. *)
PriorityWinner(s) ==
    CHOOSE r \in CandidateRequests(s) :
        \A other \in CandidateRequests(s) : r <= other

VARIABLES
    seq,            \* seq[i]: 정직 노드 i의 현재 Sequence
    started,        \* <<i, r, s>>: Prepare 시작 시 고정한 Sequence snapshot
    votes,          \* <<정직 투표자, r, s>>: 서명한 Vote
    voteSeen,       \* <<수신자, 정직 투표자, r, s>>: 전달된 Vote 서명
    validCC,        \* <<r, s>>: f+1 정직 서명으로 만들어 Type-2 전파된 CC
    applied,        \* <<i, r, s>>: 노드 i가 CC를 기록하고 SM에 적용함
    advanceChoice, \* <<r, s>>: Sequence s를 증가시키도록 선택된 요청
    incr            \* <<i, r, s>>: 노드 i가 s에서 s+1로 증가함

vars == <<seq, started, votes, voteSeen, validCC, applied,
          advanceChoice, incr>>

Init ==
    /\ seq = [i \in HonestNodes |-> 0]
    /\ started = {}
    /\ votes = {}
    /\ voteSeen = {}
    /\ validCC = {}
    /\ applied = {}
    /\ advanceChoice = {}
    /\ incr = {}

Start(i, r) ==
    /\ i \in HonestNodes
    /\ seq[i] \in SeqDomain
    \* Models the claimed global C_s -> C_(s+1) barrier. The current
    \* protocol text does not define this as a concrete Prepare guard;
    \* deriving it requires the omitted phase-response/Prepare model.
    /\ (seq[i] = 0 \/ \A j \in HonestNodes : seq[j] = seq[i])
    /\ r \in CandidateRequests(seq[i])
    /\ \A s \in SnapshotDomain : <<i, r, s>> \notin started
    /\ started' = started \cup {<<i, r, seq[i]>>}
    /\ UNCHANGED <<seq, votes, voteSeen, validCC, applied,
                   advanceChoice, incr>>

(* 정직 노드는 Prepare에서 고정한 Sequence snapshot에 서명한다.
    Sequence가 이후 증가해도 snapshot은 바뀌지 않는다. Type-1 전파는
    모든 노드가 서명을 받는 것으로 원자적으로 추상화한다. *)
HonestVote(i, r, s) ==
    /\ i \in HonestNodes
    /\ s \in SeqDomain
    /\ <<i, r, s>> \in started
    /\ <<i, r, s>> \notin votes
    /\ votes' = votes \cup {<<i, r, s>>}
    /\ voteSeen' = voteSeen \cup {<<j, i, r, s>> : j \in Nodes}
    /\ UNCHANGED <<seq, started, validCC, applied, advanceChoice, incr>>

HonestSupport(i, r, s) ==
    {h \in HonestNodes : <<i, h, r, s>> \in voteSeen}

(* FormCC는 최소 f+1개의 서로 다른 정직 서명이 확인된 CC를 만들고,
   Lemma A의 Type-2 보장에 따라 모든 노드가 이를 알게 된 상태를 추상화한다. *)
FormCC(i, r, s) ==
    /\ i \in HonestNodes
    /\ s \in SeqDomain
    /\ r \in CandidateRequests(s)
    /\ <<r, s>> \notin validCC
    /\ Cardinality(HonestSupport(i, r, s)) >= Q
    /\ validCC' = validCC \cup {<<r, s>>}
    /\ UNCHANGED <<seq, started, votes, voteSeen, applied,
                   advanceChoice, incr>>

ApplyCC(i, r, s) ==
    /\ i \in HonestNodes
    /\ s \in SeqDomain
    /\ <<r, s>> \in validCC
    /\ <<i, r, s>> \notin applied
    /\ applied' = applied \cup {<<i, r, s>>}
    /\ UNCHANGED <<seq, started, votes, voteSeen, validCC,
                   advanceChoice, incr>>

(* 같은 Sequence 후보 중 ProposeId 순서상 가장 앞선 요청만
   Sequence 증가 권한을 얻는다. 동일 Sequence의 다른 CC도 적용될 수 있다. *)
ChooseAdvance(r, s) ==
    /\ s \in SeqDomain
    /\ r = PriorityWinner(s)
    /\ <<r, s>> \in validCC
    /\ \A r2 \in Requests : <<r2, s>> \notin advanceChoice
    /\ advanceChoice' = advanceChoice \cup {<<r, s>>}
    /\ UNCHANGED <<seq, started, votes, voteSeen, validCC, applied, incr>>

Increment(i, r, s) ==
    /\ i \in HonestNodes
    /\ s \in SeqDomain
    /\ <<r, s>> \in advanceChoice
    /\ seq[i] = s
    /\ <<i, r, s>> \in applied
    /\ <<i, r, s>> \notin incr
    /\ seq' = [seq EXCEPT ![i] = s + 1]
    /\ incr' = incr \cup {<<i, r, s>>}
    /\ UNCHANGED <<started, votes, voteSeen, validCC, applied, advanceChoice>>

Next ==
    \/ \E startNode \in HonestNodes, startReq \in Requests :
        Start(startNode, startReq)
    \/ \E voteNode \in HonestNodes, voteReq \in Requests,
        voteSeq \in SeqDomain : HonestVote(voteNode, voteReq, voteSeq)
    \/ \E formNode \in HonestNodes, formReq \in Requests,
        formSeq \in SeqDomain : FormCC(formNode, formReq, formSeq)
    \/ \E applyNode \in HonestNodes, applyReq \in Requests,
        applySeq \in SeqDomain : ApplyCC(applyNode, applyReq, applySeq)
    \/ \E advanceReq \in Requests, advanceSeq \in SeqDomain :
        ChooseAdvance(advanceReq, advanceSeq)
    \/ \E incrementNode \in HonestNodes, incrementReq \in Requests,
        incrementSeq \in SeqDomain :
        Increment(incrementNode, incrementReq, incrementSeq)
    \/ UNCHANGED vars

Fairness ==
    /\ \A startNode \in HonestNodes, startReq \in Requests :
        WF_vars(Start(startNode, startReq))
    /\ \A voteNode \in HonestNodes, voteReq \in Requests,
        voteSeq \in SeqDomain :
        WF_vars(HonestVote(voteNode, voteReq, voteSeq))
    /\ \A formNode \in HonestNodes, formReq \in Requests,
        formSeq \in SeqDomain :
        WF_vars(FormCC(formNode, formReq, formSeq))
    /\ \A applyNode \in HonestNodes, applyReq \in Requests,
        applySeq \in SeqDomain :
        WF_vars(ApplyCC(applyNode, applyReq, applySeq))
    /\ \A advanceReq \in Requests, advanceSeq \in SeqDomain :
        WF_vars(ChooseAdvance(advanceReq, advanceSeq))
    /\ \A incrementNode \in HonestNodes, incrementReq \in Requests,
        incrementSeq \in SeqDomain :
        WF_vars(Increment(incrementNode, incrementReq, incrementSeq))

    Spec == Init /\ [][Next]_vars /\ Fairness

TypeOK ==
    /\ seq \in [HonestNodes -> SnapshotDomain]
    /\ started \subseteq HonestNodes \X Requests \X SnapshotDomain
    /\ votes \subseteq HonestNodes \X Requests \X SeqDomain
    /\ voteSeen \subseteq Nodes \X HonestNodes \X Requests \X SeqDomain
    /\ validCC \subseteq Requests \X SeqDomain
    /\ applied \subseteq HonestNodes \X Requests \X SeqDomain
    /\ advanceChoice \subseteq Requests \X SeqDomain
    /\ incr \subseteq HonestNodes \X Requests \X SeqDomain

QuorumAvailability ==
    \A i \in HonestNodes : Cardinality(HonestNodes \ {i}) >= Q

PriorityIsMinimum ==
    \A s \in SeqDomain :
        \A r \in CandidateRequests(s) :
            PriorityWinner(s) <= r

StartedInCandidateBatch ==
    \A <<i, r, s>> \in started : r \in CandidateRequests(s)

VotesMatchPrepare ==
    \A <<i, r, s>> \in votes : <<i, r, s>> \in started

VoteBroadcastComplete ==
    \A <<i, r, s>> \in votes, j \in Nodes :
        <<j, i, r, s>> \in voteSeen

CCsHaveHonestThreshold ==
    \A <<r, s>> \in validCC :
        \E i \in HonestNodes : Cardinality(HonestSupport(i, r, s)) >= Q

AppliedOnlyCertified ==
    \A <<i, r, s>> \in applied : <<r, s>> \in validCC

ChosenAdvancesArePrioritized ==
    \A <<r, s>> \in advanceChoice : r = PriorityWinner(s)

IncrementIsChosen ==
    \A <<i, r, s>> \in incr : <<r, s>> \in advanceChoice

UniqueSnapshot ==
    \A i \in HonestNodes, r \in Requests :
        Cardinality({s \in SnapshotDomain : <<i, r, s>> \in started}) <= 1

(* 한 Sequence에 서로 다른 요청 CC가 여러 개 적용되는 것은 허용한다.
   제한되는 것은 그중 Sequence를 증가시키는 요청이 하나라는 점이다. *)
UniqueIncrementPerSequence ==
    \A s \in SeqDomain :
        Cardinality(
            {r \in Requests :
                \E i \in HonestNodes : <<i, r, s>> \in incr}
        ) <= 1

SeqIsIncrCount ==
    \A i \in HonestNodes :
        seq[i] =
            Cardinality(
                {s \in SeqDomain :
                    \E r \in Requests : <<i, r, s>> \in incr}
            )

(* C_s의 Sequence 증가 결정과 적용 이후에만 해당 노드가
   C_(s+1)의 Prepare snapshot을 만들 수 있다. *)
LemmaC ==
    \A i \in HonestNodes, r \in Requests, s \in 1..MaxSeq :
        <<i, r, s>> \in started =>
            /\ <<PriorityWinner(s - 1), s - 1>> \in advanceChoice
            /\ \A j \in HonestNodes :
                  <<j, PriorityWinner(s - 1), s - 1>> \in incr

SequenceStartBarrier ==
    \A <<i, r, s>> \in started :
        s = 0 \/ \A j \in HonestNodes :
                  <<j, PriorityWinner(s - 1), s - 1>> \in incr

SequenceEventuallyConverges ==
    [](
        (\E i, j \in HonestNodes : seq[i] # seq[j])
        =>
        <>(\A i, j \in HonestNodes : seq[i] = seq[j])
    )

IncrementFollowsApplication ==
    \A <<i, r, s>> \in incr :
        <<i, r, s>> \in applied

SnapshotHistoryMonotonic == started \subseteq started'
SequenceMonotonic ==
    \A i \in HonestNodes : seq'[i] >= seq[i]
SnapshotHistoryMonotonicProp == [][SnapshotHistoryMonotonic]_vars
SequenceMonotonicProp == [][SequenceMonotonic]_vars

THEOREM Spec =>
    /\ []TypeOK
    /\ []QuorumAvailability
    /\ []PriorityIsMinimum
    /\ []StartedInCandidateBatch
    /\ []VotesMatchPrepare
    /\ []VoteBroadcastComplete
    /\ []CCsHaveHonestThreshold
    /\ []AppliedOnlyCertified
    /\ []ChosenAdvancesArePrioritized
    /\ []IncrementIsChosen
    /\ []UniqueSnapshot
    /\ []UniqueIncrementPerSequence
    /\ []SeqIsIncrCount
    /\ []LemmaC
    /\ []SequenceStartBarrier
    /\ SequenceEventuallyConverges
    /\ []IncrementFollowsApplication
    /\ SnapshotHistoryMonotonicProp
    /\ SequenceMonotonicProp

=====================================================================
