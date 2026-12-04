# Salix, BFT Leaderless Majority Quorum Constant Round Consensus

## Salix란?
기존 BFT 합의에서, 중앙화된 리더의 미존재와 절반 이상 쿼럼만으로 상수 라운드 내에 합의에 도달할 수 있게 해주는 프로토콜.

특징으론, 기존의 View-Change 방식은 Leader의 중앙화된 Write 분산의 어려움을 해결하기 위한 leaderless 기반의 합의, 디지털 서명을 사용하여 정상 노드가 오랄/부분동기 메시지의 하한인 2f+1개 미만인 f+1개 초과 조건만으로 합의 도달 가능, 기존 비슷한 연구들은 Fallback으로 Dolev-Strong 기반의 것을 사용하여 높은 통신 복잡도를 가졌지만 이는 항상 상수 라운드에 Fallback이 없는 형태라 최악시 상대적으로 가벼움.

## 가정
- 동기식 가정을 사용 한다. GST 이전에는 합의 완료를 보장 할 순 없다.
- n > 2f+1를 가정한다. Quorum은 f+1이다.
- 클라이언트 또한 비잔틴일 수 있다.
- 비잔틴 행동은 크래시, 담합, 사일런트, 이퀴보케이션, 거짓 요청, 리플레이등이 있다.
- 공개키는 서로 확인이 가능하고, 위조 될 수 없는 서명인 디지털 서명을 사용한다.
- 클라이언트 요청 도착 순서는 보장되지 않는다.
- Fail Recovery는 보장되지 않으나 구현체 단에서 추가할 수 있다.
- Hash Conflict는 가정하지 않는다.
- 로그는 Append-only가 아닌 Insertable하다 가정한다.
- 클라이언트는 모든 노드와 통신 할 수 있다.

## 보장 성질
Salix는 다음 성질을 보장한다.
1. Agreement: 모든 정직 노드는 정직한 제안을 보고 최종적으로 이를 자신의 State Machine에 적용한다.
2. Liveness: Byzantine이 영향을 주더라도 합의는 영향을 안 받으며 합의는 유한한 시간내 종료된다.
3. Validity: Byzantine이 부정한 값을 commit 시킬 수 없다.

## 자료 구조 정의
다음은 합의에 필요한 자료 구조를 정의한다.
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
참고, 이는 이해만을 위한 Psuedo Code이다.

## 전파 기법 정의
Salix는 2개의 통신 방법을 사용한다.
### 제 1종 전파
```
on Type1Broadcast(data)
    for i in all nodes
        i.send(data)
```
모든 노드에게 보내는 방법이다. 왕복 통신 시간이 t라면 응답까지 t의 시간이 걸린다
한 노드가 자신을 제외한 다른 노드에게 전파를 하는 전파 방법이다. 정직 노드가 제 1종 전파를 수행하면, 모든 노드가 이 전파의 존재를 알게 된다. 

### 제 2종 전파
```
on Type2Broadcast(data)
    if broadcasted(data)
        return
    
    Type1Broadcast(data)

on sent(data)
    Type2BroadCast(data)
```
모든 노드가 다른 모든 노드들에게 전파를 하는 전파 기법이다. 모든 노드는 전파를 받고 자신이 전파를 하지 않았다면 제 1종 전파를 수행한다. 정직 노드가 최소 1개 이상 있을시, 제 1종 전파에 의해 모든 노드는 이 전파를 듣게 된다. 왕복 통신 시간이 t라면 총 2t의 시간이 걸린다.


## 합의 명세
### Propose
> Propose(proposal) -> ()

Propose는 합의의 시작점이다. 클라이언트는 모든 노드에게 요청을 전달한다. 합의의 시작은, 이 단에서 클라이언트가 1개 이상의 정직 노드에게 요청을 전달했다로 정의된다. 클라이언트는 제 1종 전파로 해당 요청을 전달한다.

### Prepare
> Prepare(proposal, latestCC) -> (clientRequest, latestCC)

Client가 비잔틴이면, 모든 정직 노드가 Propose를 듣지 못 할 수도 있다. 비잔틴 노드가 Equivocation을 행하거나 Silent를 대비하기 위한 단이다. Propose를 받은 노드는 Prepare을 수행하며 제 2종 전파를 모든 노드들에게 수행한다. 제 2종 전파의 정의에 의해, 한번 전파한 요청은 다시 전파하지 않는다. 또 이 단에서 최신 CC를 들어 최신 Sequence를 제공 받는다. 이 단 시작전에 정직 노드는 현재 Sequence를 기록한다.이 단 이후 병렬적으로 실행되는 다른 합의로 인한 Sequence 증가가 이루어지더라도, 기록된 Sequence에는 영향을 못 준다. 만약 자신이 이전에 공유한 CC보다 최신 CC를 Prepare도중 받으면, 이는 다른 요청이기에 재전파 가능하다.

### Vote
> Vote(requet, valid, signature) -> (request, signature)

이 값은 서명 집합을 형성하기 위한 단계이다. 클라이언트 요청을 자신이 검증한 후, Sequence와 Valid 여부를 검토후, 다른 노드들한테 전파한다. 요청을 받은 노드는 자신의 Sequence와 Valid가 일치하면 이를 위한 서명을 생성한다. 

### Commit

> Commit(request, commitCert) -> (request, commitCert)

이 단은 Byzantine 노드가 자신의 CC에 기여될 Signature을 일부 전송 하여서, 정직 노드간 상태 일치를 만들기 위한 단이다. 이 단에선, Vote단에서 습득한 정직한 서명중 f+1개를 Request와 합쳐 CC를 형성한다. 그 후 이 CC를 제 2종 전파를 통하여 전파한다. 어떤 Request에 해당하는 CC는 오직 한번만 보낸다. 즉, 앞에 명시한것 처럼 서명이 같지 않더라도 Request가 일치하면 같은 CC로 간주하고 CC에 기여한 노드가 다르더라도 그 서명이 모두 정직하면 그 모두 정직한 서명을 가진 CC는 오직 한번 공유된다. 모든 노드는 이 단에서 정직한 CC 확보시, 이를 기록하며 SM에 적용하고, Sequence를 하나 늘린다. 이를 받은 정직 노드는 Client에게 이를 보고하고 합의를 종료한다.

### Phase 전환
이는 로컬로 실행되며, 같은 응답을 지지하는 f+1개의 응답이 오면, 다음 페이즈로 넘어간다. 이전 페이즈에 대한 요청은 바뀌지 않으며 자신이 응답했던 값을 보내주며, 자신이 현재 위치한 페이즈의 미래의 페이즈에 대한 요청은 retry응답을 준다. 이는 어느 주장도 아니며 이 응답을 받은 정상 노드는 추후 구현체 정책에 따라 재요청 처리를 한다. 

### Sequence 규칙
Sequence는 기본적으로, 대소 비교를 하나, 프로토콜 상에서는 같은 시퀀스에 여러 합의가 해당될 수 있으며, 이는 의도된 사항이다. 프로토콜 가정에 따라, 합의가 클라이언트의 요청 순서는 항상 반영하지 않으며, 여기서의 자세한 조건은, 어떤 합의가 끝나기 전에 동시에 요청된것에 한한것이다. 그럼에도 불구하고, 합의는 Agreement를 보장해야하므로, proposeId를 해시하여 대소비교를 통하여 순서를 정한다. 같은 Sequence의 CC는 최대 1번 Sequence를 증가시킬 수 있다.

### Valid 검증
노드는 어떤 Proposal을 받았다면, 이에 대하여 Valid 검증을 한다. Valid 검증이란, ProposeId 해시 검증, Phase 검증, 서명 검증등을 수행한다. 추가 명시된 경우는 이도 실행한다. Validation은 No-op Action이기에, 정직노드라면 항상 같은 결과값을 받는다. 해시 충돌이나 ID값 충돌등은 가정하지 않는다.

### ProposeId와 RequestId
한 ProposeId는 오직 하나의 Request에만 해당한다. ProposeId의 앞서 정의된 정의에 따르면, 자기 자신을 제외한 제안값을 해시한 값이므로, Valid 계산 시점에서, 이가 맞는지 확인한다. RequestId는 같은 요청을 구현체상 두번 해야하는경우를 대비해, 이를 허용하기 위한 수단이다. 같은 요청을 requestId만 바꿔 반복 요청하는 경우 및 DDOS등의 예외는, 합의 프로토콜에서 Byzantine Action으로 보지 않고, 이에 대한 대책은 Impl단에서의 제한을 요구한다.


## Demonstration
### Assumptions
이 단락은 프로토콜의 Liveness와 Safety를 증명하기 위해 필요한 가정과 보장할 것을 명시하는 단이다. 이 프로토콜은 Liveness, Agreement와 Validity를 보장하며, 이의 수학적 성질은 다음과 같다. 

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

    $\forall i \in H, \forall r \in R_{valid} : Decided_i(r) \Rightarrow Valid_i(r)$

### Lemma A. 제 2종 전파의 성질
> $\forall i, j \in HonestNodes, \forall k \in All Nodes, \forall r \in Request : T2Broadcast_k(r) \land Observed_i(r) \Rightarrow Observed_j(r) $

어느 노드 k가 제 2종 전파를 수행했고, 그로 인해 정직 노드가 적어도 하나라도 관측되었으면, 모든 노드가 그 값을 관측 할 수 있다. 

증명:  
정직 노드가 제 2종 관측에 해당되는 값을 확인하면, 규칙에 의해 제 1종 전파를 수행하고, 
제 1종 전파의 정의에 의해 모든 노드한테 전파되고 관측 가능하게 된다. $\blacksquare$

이를 통해, Prepare을 통하면, 어느 노드라도 Prepare을 정직 노드 적어도 하나한테 보냈다면,
모든 정직 노드가 Prepare단에서 요청의 존재를 알 수 있고, 
Commit단에서 이를 발견한 정직 노드가 최소 하나라도 있다면, 
모든 노드가 이 CC를 알 수 있다.

### Lemma B. 현 프로토콜 규칙 내에서 $n>2f+1$ 하한 증명
> $|N| > |Q| + |F|$

전체 노드의 수는 쿼럼과 폴트 가능한 노드의 수보다 항상 많아야만 한다.

증명:  
Lemma A에 따르면, 어느 노드더라도, 제 2종 전파를 통해 적어도 하나의 정직 노드에게 전파가 되었으면, 이는 모든 노드가 관측 할 수 있다. 
그리고, 어떤 값을 수용하려면, 자신을 제외한 $q=f+1$ 이상의 노드의 지지표가 필요하다. 
비잔틴 노드가 어떤 정직 노드 하나에게만 요청을 넘기면, 프로토콜 규칙에 따라, 다른 정직 노드들은 자신 제외 최대 f+1개의 정직 노드의 주장이 있어야 수용이 된다. 
또한, 노드 수는 자연수여야 한다. 추가로, 프로토콜 규칙에 따라 노드당 하나의 표만 인정된다. 
비잔틴은 정직 노드에 반한 주장을 한다는 최악의 상황을 가정하면, 즉 최대한 정직 노드를 방해한다 가정하면, 

$$
\begin{aligned}
q &\leq n - f - 1 \\
\therefore n &> q + f \\
\iff n &> 2f + 1 \quad (\because n, q, f \in \mathbb{N})
\end{aligned}
$$

다음이 성립한다. 
프로토콜 내에서, Quorum이 유의미하게 쓰이는 부분은, Phase 전환, Prepare, Vote, Commit, CC Threshold 갯수 부분이다. 
앞 4개는 이를 이용해 증명 가능하고, 마지막 경우는 $q > f$ 가 항상 성립하므로 된다. $\blacksquare$

### Lemma C. Sequence 증가의 병렬적 증가 불가성
> $\forall s : end(C_s) < start(C_{s+1})$

어떤 합의가 선행되어야하는 다른 합의는 어떤 합의의 실행이 실행에 필수 조건이다. 
즉, Sequence를 증가시키는 합의는 병렬적으로 진행 불가능 하다.

증명:  
Sequence의 증가는 합의의 종료 시점인 CC 획득후에 발생하고, 프로토콜 정의에 의해 같은 Sequence의 합의중 오직 한 요청만 Sequence를 증가시킬 수 있다. 
$C_s$와 $C_{s+1}$이 병렬적으로 실행되는것이 된다 생각해보면, $C_s$가 확정되어야 $C_{s+1}$가 합의 될 수 있다. 
그러므로 합의는 순차적이며 병렬적 합의가 불가능하다. $\blacksquare$

### Lemma D. 정직 노드간 Prepare후 Sequence 일치
> $\text{After Prepare}, \forall i, j \in H : Seq(i) = Seq(j)$

Prepare후 모든 정직 노드의 순서는 일치한다.

증명:  
Prepare시 모든 노드들은 자신의 현재 상태를 서로에게 전파를 한다. 
그 후, 자신보다 높은 Sequence의 CC가 발견될 시, 이를 자신의 Sequence로 한다. 
가장 높은 시퀀스를 가진 노드중 하나를 $n \in N$이라 하면, $n \in H$일때는, 제 1종 전파의 특성 때문에 가장 높은 Sequence를 모든 노드가 알게 된다. 
만약 $n \in F$일때, n은 일부에게 Silent하거나 Equivocate를 할 수 있다. 
모든 정직 노드의 Sequence 일치를 얻으지 못하게 하려면, $1 \leq i < |H|-|F|$만큼의 노드만이 진실된 최대 Sequence를 알아야 하는데, 그러면 1개 이상의 정직 노드가 무조건적으로 암으로 Lemma A에 의해 모든 노드에게 전파가 된다. 
만약 비잔틴 노드가 최대 Sequence를 가진 CC를 숨기더라도, 이는 정직 노드가 가장 높은 Sequenece를 보지 못하게 되나 모든 노드가 같은 최고 시퀀스를 본다는 결론을 깰 수 없다. 
정직 노드는 Prepare에서 공유된것중 가장 큰 Sequence만을 해당 합의의 Sequence로 보기에, 앞에 의하여 모든 정직 노드는 같은 최대 Sequence를 보기에 모든 노드들이 Prepare후 보는 최대 Sequence는 일치한다. $\blacksquare$

### Lemma E. ProposeId의 성질
> $\forall i, j = ProposeId : i = j \Rightarrow Request(i) = Request(j)$

어떤 두 ProposeId가 같다면 이에 해당하는 Request는 같다.

증명:  
ProposeId는 자신을 제외한 제안값을 해시한 결과로 정의된다.
가정에 따라 Hash Collusion을 가정치 않고, Hash의 성질을 보면 만약 제안값이 달라지면 ProposeId는 달라지게 된다. 
이를 대우하면, 두 ProposeId가 같으면, 이 둘의 제안값은 동일해야만 한다. $\blacksquare$

### Lemma F. Valid 함수의 정직 노드간 결과 일치
> $\forall i, j \in H, \forall r \in R : Valid_i(r) = Valid_j(r)$

모든 정직 노드의 Valid 결과는 항상 일치하게 된다.

증명:  
만약 요청을 검증하는 어떤 함수 $Valid(request)$가 결정론적이라면, 이는 모든 노드에서 동일한 결과를 만든다. 
$Valid(request)$는 정의에 의해 Sequence에 관한 검증 빼고 나머지 검증 부분은 결정론적이다. 
이를 통해 $Valid(request)$의 내부 함수 $ValidSequence(request)$가 결정론적이면, 이는 모든 정직 노드에서 같은 결과를 만든다. 
$ValidSequence(request)$는 Sequence를 검사하기에 현 상태에 의존하는 함수이고, 이는 즉 현재 모든 Sequence가 일치하면 이는 모든 노드에서 같은 결과를 만든다.
Lemma D에 의해, Prepare이후 정직 노드간 Sequence는 일치하게된다. 
Valid 검증은 Prepare 이후 단이므로, Sequence가 일치한다.
그러므로, 모든 노드에서 Sequence가 일치하므로 모든 노드에서 이 함수의 결과가 일치되게된다. $\blacksquare$


### Theorem I. Agreement
> $\forall i, j \in H, \forall r \in R_{valid} : Decision_i(r) = Decision_j(r)$

증명:  
Lemma A를 이용하면, 어떤 값을 Commit하면, 이는 프로토콜에 따라 제 2전파를 사용하므로, 모든 노드가 이 존재를 알게 된다. CC가 Valid하면 이를 수락하는데, CC 검증 함수는 오직 서명의 갯수와 검증울 하는 결정론적 함수로만 이루어지기에, 모든 정직 노드가 같은 결과를 낼 수 있게 된다.  $\blacksquare$

### Theorem II. Liveness
> $\forall i \in H, \forall r \in R_{valid} : Request(r) \Rightarrow \Diamond Decided_i(r)$

증명:  
Client가 Propose시 모든 정직 노드는 알게 된다. Lemma B에 의해 f+2개 이상의 노드가 정직값을 안다면 다음 페이즈를 넘어갈 수 있다. Prepare은 진행이 가능하며, Vote의 경우, 같이 f+2개의 정직 노드가 있고, Lemma D에 의해 같은 Sequence를 주장하므로 페이즈 규칙에 의해 동일 주장의 f+1개의 노드가 존재하므로 다음 페이지로 진입 가능하고 Commit단에선 단순 제 2종 전파이므로 다음 페이지 진입, 즉 종료가 가능하다. 그리고, 이는 모두 동기를 가정하므로 유한한 시간 내에 전파가 되며 페이즈 규칙에 의해 각 노드는 페이즈를 순차적으로 병렬적이지 않게 처리한다. 그러므로, Client가 Propose시 모든 정직노드는 이를 알게되며 이에 대한 CC를 생성하고 클라이언트한테 전달 할 수 있다. $\blacksquare$

### Theorem III. Validity
> $\forall i \in H, \forall r \in R_{valid} : Decided_i(r) \Rightarrow Valid_i(r)$

증명:  
Lemma A에 의해 모든 노드는 결국 요청을 알게 된다. 그리고, Lemma E에 의해 같은 ProposeId면 같은 Proposal을 가지게 된다. 
Lemma D에 의하면 Prepare 후 정직 노드의 Sequence를 일치하게되며, 각 노드의 Proposal을 Request로 변환해주는 추상화된 함수를 $R(proposal)$을 정의하면, 이는 Proposal에 Sequence와 Valid의 값에 의존되는데, 이는 Lemma D와 Lemma E에 의해 일치된다. 
그러므로 $R(proposal)$은 모든 정직 노드에 대해서 같은 응답을 한다. 그리고, Lemma F에 따르면 Request의 Valid 검증은 모든 정직 노드에 대하여 같은 판정을 내리므로, 임의의 Proposal에 대해서 모든 정직 노드는 항상 같은 Valid 판정을 하게 된다.
정직 노드의 수는 쿼럼수 이상이므로 유효한 CC 생성 조건을 만족하며 이는 최종적으로 모든 정직 노드는 동일한 제안값에 대하여 동일한 Valid 결과를 내며 항상 CC를 생성 할 수 있게 된다. $\blacksquare$

## 참고 문헌
- Byzantine Generals Problem : 비잔틴 폴트의 시초
    * DOI : 10.1145/357172.357176
- Dolev-Strong : Fallback으로 자주 쓰이는 기존 Dolev-Strong Protocol의 관측값이 거의 $O(n^3)$꼴로 늘어나는것을 문제
    * DOI : 10.1137/0212045
- DLS Impossible Theorem : 부분 동기식 가정의 불가 명시
    * DOI : 10.1145/42282.42283
- EPaxos : Leaderless 합의의 아이디어와 중앙화된 리더의 보틀넥 비판
    * DOI : 10.1145/2517349.2517350
- Leader Consensus Comparison : 리더의 가용성 병목 근거
    * DOI : 10.5281/zenodo.24422667