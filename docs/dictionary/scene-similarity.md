# 두 장면의 의미 유사도 살펴보기

예약을 바꾸려는 대화와 취소하려는 대화는 같은 단어를 많이 써도 목적이 다르다. 두 장면을 모델이 얼마나 비슷하게 보는지 다음 예시로 확인할 수 있다.

[사전 구축](build.md) 후 `pipeline`에서 실행한다. 이 명령은 로컬 E5 모델로 장면 설명을 비교하는 평가 도구다. 실습 생성과 발행 과정에서는 실행하지 않는다.

```powershell
'{"queries":["A guest wants to change a reservation."],"history":["A guest wants to cancel a reservation."]}' | uv run --offline --no-sync python -m evaluation.scene_similarity
```

표준 입력으로 UTF-8 JSON 한 건을 읽는다. `queries`와 `history`에는 각각 공백이 아닌 문자열을 담는다. 두 목록의 합은 최대 1,024건이고 각 문자열은 최대 4,096자다. 모델은 접두사를 포함해 처음 128토큰까지만 읽으므로 대화의 목적과 결과를 앞부분에 간결하게 적는다.

출력은 코사인 유사도 행렬이다. 행은 `queries` 순서이고 열은 `history` 뒤에 `queries`를 이어 붙인 순서다. 위 예시에서 첫 값은 예약 변경과 취소의 유사도이고 다음 값은 동일한 질의끼리 비교한 결과다. 점수가 높아도 취소와 변경처럼 대화의 목적이 다를 수 있다. 중복 여부는 실제 발화와 상대에게 기대하는 행동을 함께 보고 판단한다.
