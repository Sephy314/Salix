------------------------ MODULE LemmaD ------------------------
EXTENDS Naturals, FiniteSets

CONSTANTS
	Nodes,          \* 전체 노드
	HonestNodes,    \* 정직 노드 H
	F,              \* 허용 Byzantine 수 f
	MaxSeq,         \* 유한 모델에서의 최대 Sequence
	Requests,       \* RequestId 집합
	InitialSeq0Nodes, \* Prepare 시작 전 Sequence 0 CC를 가진 정직 노드
	InitialSeq2Nodes, \* Prepare 시작 전 Sequence 2 CC를 가진 정직 노드
	CCSignatures0,  \* Sequence 0 CC의 서명자 집합
	CCSignatures1,  \* Sequence 1 CC의 서명자 집합
	CCSignatures2   \* Sequence 2 CC의 서명자 집합

ByzNodes == Nodes \ HonestNodes
SeqValues == 0..MaxSeq
Quorum == F + 1
OnlyRequest == CHOOSE r \in Requests : TRUE

CCSigners(s) ==
	IF s = 0 THEN CCSignatures0
	ELSE IF s = 1 THEN CCSignatures1
	ELSE CCSignatures2

ASSUME Nodes # {}
ASSUME HonestNodes # {}
ASSUME HonestNodes \subseteq Nodes
ASSUME F \in Nat
ASSUME MaxSeq = 2
ASSUME Requests # {}
ASSUME Cardinality(Requests) = 1
ASSUME Cardinality(ByzNodes) <= F
ASSUME Cardinality(Nodes) > 2 * F + 1
ASSUME InitialSeq0Nodes \subseteq HonestNodes
ASSUME InitialSeq2Nodes \subseteq HonestNodes
ASSUME InitialSeq0Nodes \cap InitialSeq2Nodes = {}
ASSUME InitialSeq0Nodes \cup InitialSeq2Nodes = HonestNodes
ASSUME CCSignatures0 \subseteq Nodes
ASSUME CCSignatures1 \subseteq Nodes
ASSUME CCSignatures2 \subseteq Nodes

\* CCSignatures는 Prepare 전에 실제로 생성된 서명 기록이다.
\* CC는 같은 RequestId와 Sequence에 대한 서로 다른 노드의 서명 F+1개로만 유효하다.
ValidCC(r, s) ==
	/\ r = OnlyRequest
	/\ Cardinality(CCSigners(s)) >= Quorum

ASSUME ValidCCHasHonestSigner ==
	\A r \in Requests, s \in SeqValues :
		ValidCC(r, s) =>
			CCSigners(s) \cap HonestNodes # {}

ValidKnownCCs ==
	{cc \in HonestNodes \X Requests \X SeqValues :
		ValidCC(cc[2], cc[3])}

InitialCCs ==
	{<<i, r, 0>> : i \in InitialSeq0Nodes, r \in Requests}
	\cup {<<i, r, 2>> : i \in InitialSeq2Nodes, r \in Requests}

ASSUME InitialCCs \subseteq ValidKnownCCs

VARIABLES
	seq,            \* 현재까지 관측한 유효 CC 중 가장 높은 Sequence
	recordedSeq,    \* Prepare 시작 시 고정한 Sequence snapshot
	prepared,       \* Prepare를 시작한 정직 노드
	knownCC,        \* <<노드, RequestId, Sequence>>: 정직 노드가 검증한 CC
	inbox,          \* <<발신자, 수신자, RequestId, Sequence>> 전달 대기 메시지
	observed,       \* <<수신자, 발신자, RequestId, Sequence>> 수신 이력
	sent,           \* <<발신자, 수신자, RequestId, Sequence>> 전송 이력
	relayed,        \* <<정직 노드, RequestId, Sequence>> Type-2 재전파 기록
	prepareDone     \* 모든 정직 노드의 Prepare가 완료되었는지 여부

vars == <<seq, recordedSeq, prepared, knownCC, inbox, observed, sent, relayed, prepareDone>>

MaxValue(S) ==
	CHOOSE m \in S : \A x \in S : x <= m

MaxKnownSeq(i, ccs) ==
	MaxValue({0} \cup
		{s \in SeqValues : \E r \in Requests : <<i, r, s>> \in ccs})

Init ==
	/\ knownCC = InitialCCs
	/\ seq = [i \in HonestNodes |-> MaxKnownSeq(i, knownCC)]
	/\ recordedSeq = [i \in HonestNodes |-> MaxKnownSeq(i, knownCC)]
	/\ prepared = {}
	/\ inbox = {}
	/\ observed = {}
	/\ sent = {}
	/\ relayed = {}
	/\ prepareDone = FALSE

LatestKnownCC(i) ==
	{cc \in knownCC : cc[1] = i /\ cc[3] = seq[i]}

UnrelayedLatestCC(i) ==
	{cc \in LatestKnownCC(i) : cc \notin relayed}

PrepareMessages(i) ==
	{<<i, j, cc[2], cc[3]>> :
		j \in HonestNodes \ {i},
		cc \in UnrelayedLatestCC(i)}

RelayMessages(i, r, s) ==
	{<<i, j, r, s>> : j \in HonestNodes \ {i}}

-----------------------------------------------------------------------
\* Prepare 및 전파 동작

\* Prepare 진입 시 snapshot은 한 번만 기록한다. 이때 알려진 최신 CC를 Type-2로 전파한다.
HonestPrepare(i) ==
	/\ ~prepareDone
	/\ i \in HonestNodes
	/\ i \notin prepared
	/\ recordedSeq' = [recordedSeq EXCEPT ![i] = seq[i]]
	/\ prepared' = prepared \cup {i}
	/\ relayed' = relayed \cup UnrelayedLatestCC(i)
	/\ sent' = sent \cup PrepareMessages(i)
	/\ inbox' = inbox \cup PrepareMessages(i)
	/\ UNCHANGED <<seq, knownCC, observed, prepareDone>>

\* Byzantine는 임의 Sequence를 주장할 수 있지만, 서명 검증은 수신 시 수행된다.
\* 발신자와 수신자를 메시지에 보존하여 equivocation과 전파 경로를 구분한다.
ByzSend(k, i, r, s) ==
	/\ ~prepareDone
	/\ k \in ByzNodes
	/\ i \in HonestNodes
	/\ r \in Requests
	/\ s \in SeqValues
	/\ <<k, i, r, s>> \notin sent
	/\ sent' = sent \cup {<<k, i, r, s>>}
	/\ inbox' = inbox \cup {<<k, i, r, s>>}
	/\ UNCHANGED <<seq, recordedSeq, prepared, knownCC, observed, relayed, prepareDone>>

\* 수신 메시지는 모두 기록하지만, 유효 서명이 있는 CC만 상태에 반영한다.
Deliver(sender, receiver, r, s) ==
	/\ ~prepareDone
	/\ sender \in Nodes
	/\ receiver \in HonestNodes
	/\ r \in Requests
	/\ s \in SeqValues
	/\ <<sender, receiver, r, s>> \in inbox
	/\ inbox' = inbox \ {<<sender, receiver, r, s>>}
	/\ observed' = observed \cup {<<receiver, sender, r, s>>}
	/\ IF ValidCC(r, s)
		THEN
			/\ knownCC' = knownCC \cup {<<receiver, r, s>>}
			/\ seq' = [seq EXCEPT ![receiver] =
				IF s > seq[receiver] THEN s ELSE seq[receiver]]
		ELSE
			/\ UNCHANGED <<knownCC, seq>>
	/\ UNCHANGED <<recordedSeq, prepared, sent, relayed, prepareDone>>

\* 유효 CC를 관측한 정직 노드는 같은 CC를 한 번만 전체 정직 노드에 재전파한다.
HonestRelay(i, r, s) ==
	/\ ~prepareDone
	/\ i \in HonestNodes
	/\ r \in Requests
	/\ s \in SeqValues
	/\ ValidCC(r, s)
	/\ \E sender \in Nodes : <<i, sender, r, s>> \in observed
	/\ <<i, r, s>> \notin relayed
	/\ relayed' = relayed \cup {<<i, r, s>>}
	/\ sent' = sent \cup RelayMessages(i, r, s)
	/\ inbox' = inbox \cup RelayMessages(i, r, s)
	/\ UNCHANGED <<seq, recordedSeq, prepared, knownCC, observed, prepareDone>>

\* 모든 정직 노드가 Prepare를 시작하고, 전달 대기 메시지가 소진되며,
\* 관측한 유효 CC의 재전파까지 끝난 경우 Prepare를 완료한다.
NoUnrelayedValidObservation ==
	\A <<i, sender, r, s>> \in observed :
		ValidCC(r, s) => <<i, r, s>> \in relayed

FinishPrepare ==
	/\ ~prepareDone
	/\ prepared = HonestNodes
	/\ inbox = {}
	/\ NoUnrelayedValidObservation
	/\ prepareDone' = TRUE
	/\ UNCHANGED <<seq, recordedSeq, prepared, knownCC, inbox, observed, sent, relayed>>

Done ==
	/\ prepareDone
	/\ UNCHANGED vars

Next ==
	\/ \E i \in HonestNodes : HonestPrepare(i)
	\/ \E k \in ByzNodes, i \in HonestNodes, r \in Requests, s \in SeqValues :
		ByzSend(k, i, r, s)
	\/ \E sender \in Nodes, receiver \in HonestNodes, r \in Requests, s \in SeqValues :
		Deliver(sender, receiver, r, s)
	\/ \E i \in HonestNodes, r \in Requests, s \in SeqValues :
		HonestRelay(i, r, s)
	\/ FinishPrepare
	\/ Done

\* 정직 노드의 Prepare, 전달, 재전파와 완료에는 weak fairness를 둔다.
\* Byzantine 전파는 공정화하지 않아 침묵을 허용한다.
Fairness ==
	/\ \A i \in HonestNodes : WF_vars(HonestPrepare(i))
	/\ \A sender \in Nodes, receiver \in HonestNodes, r \in Requests, s \in SeqValues :
		WF_vars(Deliver(sender, receiver, r, s))
	/\ \A i \in HonestNodes, r \in Requests, s \in SeqValues :
		WF_vars(HonestRelay(i, r, s))
	/\ WF_vars(FinishPrepare)

Spec == Init /\ [][Next]_vars /\ Fairness

-----------------------------------------------------------------------
\* 타입 및 검증 속성

TypeOK ==
	/\ seq \in [HonestNodes -> SeqValues]
	/\ recordedSeq \in [HonestNodes -> SeqValues]
	/\ prepared \subseteq HonestNodes
	/\ knownCC \subseteq HonestNodes \X Requests \X SeqValues
	/\ inbox \subseteq Nodes \X HonestNodes \X Requests \X SeqValues
	/\ observed \subseteq HonestNodes \X Nodes \X Requests \X SeqValues
	/\ sent \subseteq Nodes \X HonestNodes \X Requests \X SeqValues
	/\ relayed \subseteq HonestNodes \X Requests \X SeqValues
	/\ prepareDone \in BOOLEAN

\* Prepare snapshot은 시작 시 기록되고 이후 불변이다.
SnapshotPreserved ==
	/\ \A i \in prepared : recordedSeq[i] <= seq[i]

\* Prepare 진입 시 현재 Sequence를 기록하고, 이후에는 해당 노드의 snapshot을 덮어쓰지 않는다.
SnapshotCapturedAtPrepareAction ==
	\A i \in HonestNodes :
		(i \notin prepared /\ i \in prepared') =>
			recordedSeq'[i] = seq[i]

SnapshotCapturedAtPrepare ==
	[][SnapshotCapturedAtPrepareAction]_vars

SnapshotNeverOverwrittenAction ==
	\A i \in prepared : recordedSeq'[i] = recordedSeq[i]

SnapshotNeverOverwritten ==
	[][SnapshotNeverOverwrittenAction]_vars

KnownCCOnlyValid ==
	\A <<i, r, s>> \in knownCC : ValidCC(r, s)

SequenceMatchesKnownCC ==
	\A i \in HonestNodes : seq[i] = MaxKnownSeq(i, knownCC)

CurrentSequenceCertified ==
	\A i \in HonestNodes :
		seq[i] = 0 \/ \E r \in Requests : <<i, r, seq[i]>> \in knownCC

InboxWasSent == inbox \subseteq sent

ObservedWasSent ==
	\A <<receiver, sender, r, s>> \in observed :
		<<sender, receiver, r, s>> \in sent

HonestRelayEvidence ==
	\A <<i, r, s>> \in relayed :
		/\ ValidCC(r, s)
		/\ (<<i, r, s>> \in knownCC \/
			\E sender \in Nodes : <<i, sender, r, s>> \in observed)

RelayedToAllHonest ==
	\A <<i, r, s>> \in relayed :
		\A j \in HonestNodes \ {i} : <<i, j, r, s>> \in sent

HonestMessagesCarryValidCC ==
	\A <<sender, receiver, r, s>> \in sent :
		sender \in HonestNodes => ValidCC(r, s)
\* Lemma D / Agreement: Prepare 완료 후 정직 노드의 최대 유효 Sequence가 일치한다.
Agreement ==
	prepareDone =>
		\A i, j \in HonestNodes : seq[i] = seq[j]

PrepareAgreement == Agreement
PrepareEventuallyCompletes == <>prepareDone

THEOREM Spec =>
	/\ []TypeOK
	/\ []SnapshotPreserved
	/\ SnapshotCapturedAtPrepare
	/\ SnapshotNeverOverwritten
	/\ []KnownCCOnlyValid
	/\ []SequenceMatchesKnownCC
	/\ []CurrentSequenceCertified
	/\ []InboxWasSent
	/\ []ObservedWasSent
	/\ []HonestRelayEvidence
	/\ []RelayedToAllHonest
	/\ []HonestMessagesCarryValidCC
	/\ []Agreement
	/\ PrepareEventuallyCompletes

=======================================================================
