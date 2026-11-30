
-------------------- MODULE LemmaA --------------------
EXTENDS FiniteSets

CONSTANTS
    Nodes,          \* 전체 노드
    HonestNodes,    \* 정직 노드 H
    Requests        \* 유효성 검증 대상 요청(ProposeId) 집합

ASSUME HonestNodes \subseteq Nodes
ASSUME Nodes # {}
ASSUME HonestNodes # {}
ASSUME Requests # {}

ByzNodes == Nodes \ HonestNodes

VARIABLES
    inbox,          \* <<수신자, 요청>>: 네트워크 전달 대기 중인 메시지
    observed,       \* <<노드, 요청>>: 노드가 요청을 관측함
    proposed,       \* 클라이언트 Type-1 Propose를 이미 보낸 요청
    type2Invoked,   \* <<노드, 요청>>: Type-2 Broadcast 수행 기록
    byzSent         \* <<Byzantine 발신자, 수신자, 요청>>: 임의 전송 기록

vars == <<inbox, observed, proposed, type2Invoked, byzSent>>

Init ==
    /\ inbox = {}
    /\ observed = {}
    /\ proposed = {}
    /\ type2Invoked = {}
    /\ byzSent = {}

(* 클라이언트의 Type-1 Propose: 모든 노드로 메시지를 보냄. *)
ClientType1(r) ==
    /\ r \in Requests
    /\ r \notin proposed
    /\ proposed' = proposed \cup {r}
    /\ inbox' = inbox \cup {<<i, r>> : i \in Nodes}
    /\ UNCHANGED <<observed, type2Invoked, byzSent>>

(* Byzantine 노드는 수신자를 선택하거나 요청별로 다르게 보낼 수 있음. *)
ByzSend(k, i, r) ==
    /\ k \in ByzNodes
    /\ i \in Nodes
    /\ r \in Requests
    /\ <<k, i, r>> \notin byzSent
    /\ byzSent' = byzSent \cup {<<k, i, r>>}
    /\ inbox' = inbox \cup {<<i, r>>}
    /\ UNCHANGED <<observed, proposed, type2Invoked>>

(* Byzantine 발신자의 Type-2 시작: 전체 노드에 한 번 전송함.
   Byzantine equivocation/부분 전송은 ByzSend로도 표현된다. *)
ByzType2Broadcast(k, r) ==
    /\ k \in ByzNodes
    /\ r \in Requests
    /\ <<k, r>> \notin type2Invoked
    /\ type2Invoked' = type2Invoked \cup {<<k, r>>}
    /\ inbox' = inbox \cup {<<j, r>> : j \in Nodes \ {k}}
    /\ UNCHANGED <<observed, proposed, byzSent>>

Deliver(i, r) ==
    /\ i \in Nodes
    /\ r \in Requests
    /\ <<i, r>> \in inbox
    /\ inbox' = inbox \ {<<i, r>>}
    /\ observed' = observed \cup {<<i, r>>}
    /\ UNCHANGED <<proposed, type2Invoked, byzSent>>

(* 정직 노드가 요청을 관측하면 Prepare의 Type-2를 한 번 수행하고,
   Type-2 규칙에 따라 즉시 Type-1 fan-out을 한다. *)
HonestType2Broadcast(i, r) ==
    /\ i \in HonestNodes
    /\ <<i, r>> \in observed
    /\ <<i, r>> \notin type2Invoked
    /\ type2Invoked' = type2Invoked \cup {<<i, r>>}
    /\ inbox' = inbox \cup {<<j, r>> : j \in Nodes \ {i}}
    /\ UNCHANGED <<observed, proposed, byzSent>>

Next ==
    \/ \E r \in Requests : ClientType1(r)
    \/ \E k \in ByzNodes, i \in Nodes, r \in Requests : ByzSend(k, i, r)
    \/ \E k \in ByzNodes, r \in Requests : ByzType2Broadcast(k, r)
    \/ \E i \in Nodes, r \in Requests : Deliver(i, r)
    \/ \E i \in HonestNodes, r \in Requests : HonestType2Broadcast(i, r)
    \/ UNCHANGED vars

(* Fair delivery/handling to honest nodes abstracts synchronous reliable rounds.
   Byzantine recipients are not assumed to process messages. *)
Fairness ==
    /\ \A i \in HonestNodes, r \in Requests : WF_vars(Deliver(i, r))
    /\ \A i \in HonestNodes, r \in Requests : WF_vars(HonestType2Broadcast(i, r))

Spec == Init /\ [][Next]_vars /\ Fairness

TypeOK ==
    /\ inbox \subseteq Nodes \X Requests
    /\ observed \subseteq Nodes \X Requests
    /\ proposed \subseteq Requests
    /\ type2Invoked \subseteq Nodes \X Requests
    /\ byzSent \subseteq ByzNodes \X Nodes \X Requests

(* 정직 노드가 Type-2를 수행할 때에는 이미 요청을 관측한 상태다. *)
HonestBroadcastWasObserved ==
    \A i \in HonestNodes, r \in Requests :
        <<i, r>> \in type2Invoked => <<i, r>> \in observed

(* 정직 노드의 Type-2가 만든 Type-1 fan-out 후 각 노드는
   관측했거나 네트워크 전달 대기 중이다. *)
Type1ImpliesDelivery ==
    \A i \in HonestNodes, r \in Requests :
        <<i, r>> \in type2Invoked =>
        \A j \in Nodes :
            <<j, r>> \in observed \/ <<j, r>> \in inbox

T2AndHonestObserved(r) ==
    /\ (\E k \in Nodes : <<k, r>> \in type2Invoked)
    /\ (\E i \in HonestNodes : <<i, r>> \in observed)

(* Lemma A: Type-2가 수행되고 정직 노드 하나가 관측하면,
   모든 정직 노드가 결국 관측한다. *)
LemmaA ==
    \A r \in Requests :
        T2AndHonestObserved(r) ~>
            (\A j \in HonestNodes : <<j, r>> \in observed)

(* Prepare의 정직 노드는 관측 후 Type-2/Type-1을 수행하므로
   정직 관측 하나만으로도 같은 전파 결론이 따라온다. *)
HonestObservationFlood ==
    \A r \in Requests :
        (\E i \in HonestNodes : <<i, r>> \in observed) ~>
            (\A j \in HonestNodes : <<j, r>> \in observed)

THEOREM Spec =>
    /\ []TypeOK
    /\ []HonestBroadcastWasObserved
    /\ []Type1ImpliesDelivery
    /\ LemmaA
    /\ HonestObservationFlood

======================================================
