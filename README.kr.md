# Salix: Leaderless Byzantine Consensus Without Fallback Mechanisms under Reduced Quorum Requirements 

> A Leaderless Byzantine Consensus Protocol Achieving Reduced Quorum Requirements and Eliminating Dolev–Strong-Style Fallback Mechanisms through Hash-Based Weak Ordering, Synchronous Communication, and Digital Signatures.

<div style="text-align: center;">
<a href="https://github.com/Sephy314/Salix/blob/main/spec/protocol_spec.kr.md">Spec</a> | <a href="https://github.com/Sephy314/Salix/blob/main/paper">Paper</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/tla+">TLA+</a> | <a href="https://github.com/Sephy314/Salix/blob/main/lab/implemention">Implementation</a> | <a href="https://github.com/Sephy314/Salix/blob/main/README.md">English</a>
</div>

## What is Salix?
Byzantine Fault 내성 (BFT)의 내성을 지니며, 오랄 통신 가정에서의 하한인 $n \geq 3f+1$ 보다 높은 Fault 노드 가용성인 $n > 2f + 1$을 보장하며, 중앙화된 리더의 미존재를 통한 뷰 체인지 가용성 공백을 해결과 높은 Fault 노드 가용성을 보장하는 모델의 많은 Fallback 프로토콜인 Dolev-Strong이 필요 없는 설계를 통한 최악시 낮은 통신 복잡도를 동기적 가정, 디지털 서명과 약한 클라이언트 요청 순서 보장으로 분산 합의를 이룬 합의 프로토콜이다.

## The motivation of the research
우리는 전체 노드 수 대비 높은 Byzantine Fault 비율을 허용하는 BFT합의, Leaderless 설계의 BFT를 각각 지원하는 프로토콜을 많이 보았다. 하지만, 이를 동시에 지원하는 프로토콜은 적으며, 있더라도, 대부분 메시지 복잡도외 통신 복잡도가 높은 Dolev-Strong Protocol을 기반으로 한 Fallback을 둔 경우가 많았으며, Ordering 구현또한 매우 복잡하였다. 이를 모두 보장하는 프로토콜은 없었거나 매우 적었으며, 우리는 이 문제를 해결하고자 이 연구를 시작하였다.

## How did we achieve the goal?
우리는 동기식 통신 가정을 사용하여 DLS 설계 밖으로 두었으며, 디지털 서명과 상호 전파등을 통하여 Oral 메시지 쿼럼 하한을 우회하였다. 또한 합의 구분자에 Hash를 이용해 Equivocation의 공격 범위를 줄였고 프로토콜에서 정의된 제 2종 전파의 특성을 이용해 사일런트 공격의 범위도 최소화 하였다. 기존 합의에서 많이 쓰이는 중간자를 없에 완전한 Leaderless를 이루웠으며, 중간자가 Fault시 가용성 이슈를 제거하였다. 

## Protocol Properties
Synchronous Communication과 Digital Signature을 가정한다. Quorum은 폴트 노드보다 많으며 ($q = f + 1$) 전체 노드는 Quorum과 Fault 노드들의 수의 합보다 많다 가정한다. ($n > 2f + 1$) Hash Collision은 가정하지 않으며 Fail-Recovery는 제공되지 않는다. 하지만, CC가 존재하여 안정성이 성립되는한, 구현체 차원에서 Fail-Recovery를 구현 할 수 있다. 프로토콜은 노드간의 Total Ordering은 지원하지만, 클라이언트 요청의 순서는 무조건적으로 지켜지지 않는다. Sequence가 오르는 합의는 직렬적 수행이 되기 때문에, 한 합의 인스턴스의 실행 시간만큼의 클라이언트 요청 순서 오차가 발생 할 수 있다. 하지만, 앞에서 말했다 싶이 노드간의 순서는 일치된다. 이가 논문등에서 말하는 약한 순서 보존의 의미이다.

## Milestone
가능한 2026년 안에, 혹은 2027년 3월 이내 논문 완성을 목표로 잡고 있다.

1st Dec 2026. README를 전면 수정하였다. Validity 제외 프로토콜 명세내 증명이 거의 완성되었으며, 논문 작성의 틀을 만들었다. 또한, 보조정리에 대한 TLA+를 작업중이다.


## References
- Byzantine Generals Problem : 비잔틴 폴트의 시초
    * DOI : 10.1145/357172.357176
- Dolev-Strong : Fallback으로 자주 쓰이는 기존 Dolev-Strong Protocol의 관측값이 거의 $O(n^3)$꼴로 늘어나는것을 문제
    * DOI: 10.1137/0212045
- DLS Impossible Theorem : 부분 동기식 가정의 불가 명시
    * DOI: 10.1145/42282.42283
- EPaxos : Leaderless 합의의 아이디어와 중앙화된 리더의 보틀넥 비판
    * DOI : 10.1145/2517349.2517350
- Leader Consensus Comparison : 리더의 가용성 병목 근거
    * DOI : 10.5281/zenodo.24422667
