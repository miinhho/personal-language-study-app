# 실습과 학습 이벤트 전송 계약

| Firestore 경로 | 발행자 | 수신자 | 예시 |
|---|---|---|---|
| `users/{uid}/practices/{id}` | PC | Android | [영어 v1](practice.json) · [기존 일본어 v1](practice-ja.json) · [일본어 v2](practice-ja-v2.json) |
| `users/{uid}/events/{id}` | Android | PC | [열람](event.json) · [완료](completion.json) · [수집](collect-ja.json) · [생성 설정](generation.json) |

## 수신 확인과 재전송

문서는 정수 `version`, UTF-8 JSON 문자열 `payload`, 불리언 `acked: false`로 시작한다. 모든 학습 이벤트와 영어 실습은 버전 1이다. 일본어 실습은 모든 발화에 `ruby`가 있으면 버전 2, 모두 생략하면 버전 1이다. 두 형식을 한 실습에 섞거나 버전과 본문을 다르게 보낼 수 없다. 문서 ID는 본문 `id`와 일치하며 영숫자, 밑줄, 하이픈 1~128자다.

[Firestore 문서 제한](https://firebase.google.com/docs/firestore/quotas)에 따라 `__.*__`에 일치하는 문서 ID는 사용할 수 없다. 예를 들어 `___`는 허용하고 `____`와 `__train__`은 거부한다. PC는 문서 경로와 나머지 필드를 위한 공간을 남기기 위해 직렬화된 실습 payload를 UTF-8 기준 1,000,000바이트 이하로 제한한다. 이 한도를 넘으면 실습과 전송 대기열 모두 저장하지 않는다.

- 발행자는 로컬 변경과 전송 대기열을 함께 저장하고 ACK가 올 때까지 같은 ID와 원문으로 재전송한다.
- 수신자는 로컬 저장이 끝난 뒤 `acked`만 true로 바꾼다. 같은 ID와 같은 본문은 중복 저장 없이 다시 확인한다. 같은 ID의 다른 본문, 알 수 없는 버전과 잘못된 본문은 확인 처리하지 않는다.
- 필수 필드나 해석을 바꾸면 버전을 올리고 수신자를 먼저 배포한다. 선택 필드도 기존 수신자의 해석 가능 여부를 확인한다. [문서 보존과 정리](../firebase/README.md#전달-기록과-복구)는 PC가 담당한다.

## 실습 분류와 표지

PC는 실습의 `category`에 분류 이름을 보낸다. Android는 [새 실습 분류별 표지](category-covers.json)를 기준으로 두 언어에 같은 그림을 표시하며 색상만 언어에 맞춘다. 이 대응표는 양쪽 테스트에서만 사용한다. 표지 이름은 전송하지 않는다. 이전 자료나 가져온 실습에서 처음 보는 분류를 받으면 이름을 유지하고 기본 대화 표지를 표시한다.

## 원문과 선택 범위

실습의 `lines`는 발화 순서다. 두 화자의 발화와 최소 한 개의 사전 용례가 필요하다. `line`은 0부터 센다. 원문 `text`를 바꿀 때는 새 실습 ID를 부여한다. 일본어 읽기 `reading`과 번역 `translation`은 원문과 별도로 표시한다.

**정규화하지 않은 원문의 UTF-16 코드 단위**로 `[start, end)`를 센다. 시작은 포함하고 끝은 제외한다. 재생 `offset`도 같은 단위다. 서로게이트 쌍을 나누지 않고 `surface`는 해당 구간과 정확히 일치해야 한다. 예를 들어 `🚆急いで`에서 `急いで`는 `[2, 5)`다.

| 표현 | 범위와 의미 ID |
|---|---|
| 사전 용례 `uses` | 범위가 겹치지 않도록 시작 순서로 정렬한다. `lemma`와 `sense`는 사전 기본형과 의미 ID다. |
| 문맥 구절 `chunks` | 발화당 최대 8개다. 시작 위치 오름차순, 시작 위치가 같으면 끝 위치 내림차순으로 정렬한다. 구절끼리 또는 용례와 겹치거나 포함될 수 있지만 같은 범위는 중복하지 않는다. 의미 ID는 `chunk:{practiceId}:{line}:{start}:{end}`다. |
| 임의 선택 | 사용자가 고른 구간을 `manual:{practiceId}:{line}:{start}:{end}`로 식별한다. |

구절과 임의 선택은 원문 조각을 기본형으로 쓴다. 구절의 뜻은 문맥에 맞는 한국어 풀이이고 임의 선택의 뜻은 문장 번역이다. PC는 발화 번호, 재생 위치, 선택 범위와 의미를 저장된 실습에 대조한다.

### 일본어 독음

버전 2는 각 발화에 원문 순서대로 겹치지 않는 `ruby` 배열을 둔다. 각 항목은 원문의 UTF-16 범위 `start`, `end`와 그 부분의 독음 `kana`를 담는다. 독음은 히라가나(ぁ~ゖ) 한 글자 이상으로 쓰고 장음 기호 ー를 허용한다.

- 한자(々, 〇 포함), 영문자와 숫자(전각 포함), %％℃¥￥를 빠짐없이 한 번씩 묶는다. 대상이 없으면 `[]`를 보낸다. 가나와 문장 부호 등은 묶지 않는다.
- 각 범위를 독음으로 치환하고 나머지 원문을 그대로 이어 붙인 값이 `reading`과 같아야 한다. 용례와 구절은 독음 묶음 중간에서 시작하거나 끝날 수 없다.
- [예시](practice-ja-v2.json)의 ‘🚆 今送るね。’에서 ‘今’은 `[3,4)`에 ‘いま’, ‘送’은 `[4,5)`에 ‘おく’다. ‘送る’와 ‘今送る’는 같은 범위를 공유해 각각 ‘おくる’, ‘いまおくる’로 읽는다.

수집 이벤트는 기존처럼 실습과 원문 범위를 가리킨다. 독음은 실습에서 읽는다. 기존 버전 1 본문에는 `ruby`를 추가하지 않는다.

## 이벤트 필드

`lang`은 `en` 또는 `ja`다. `at`과 모든 시각은 Unix 밀리초, `day`는 활동 시 기기에서 기록한 ISO 현지 날짜다. 전송 순서가 뒤바뀌어도 수집에 앞서 도착한 복습 평가를 저장한다.

| kind | 추가 내용 |
|---|---|
| open, position, bookmark, play, repeat | practiceId, progress 스냅샷 |
| completion | practiceId, progress 스냅샷과 열람 시각(firstAt, lastAt) |
| lookup | practiceId, source |
| collect | practiceId, source, wordId, memory |
| grade | wordId, memory, rating(1~4), direction, algorithm, parameters |
| folder | folder의 id, name, 최초 소속 wordIds(0~1개) |
| deleteFolder | folderId |
| addMember, removeMember | folderId, wordId |
| generation | generation의 daily(0~10), unreadLimit(1~100) |

실습을 완료하면 `completion` 이벤트의 `progress.completedAt`에 이벤트 시각 `at`을 담고, 완료를 취소하면 이 필드를 생략하거나 `null`로 보낸다. 두 경우 모두 열람 시각은 유지한다. 이후 진행 상태에도 완료 시각을 그대로 담는다. 기존 자료처럼 완료 시각이 없는 스냅샷은 미완료 상태다. PC는 완료 여부와 관계없이 열람 기록으로 미열람 수를 계산한다. 기존 PC는 새 이벤트와 필드를 인식하지 못하므로 앱보다 먼저 업데이트한다.

첫 수집 시 기억 상태의 `rating`, `stability`, `difficulty`, `due`는 모두 0이고 `lastReview`는 없다. 다른 용례를 추가할 때는 기존 기억 상태를 보낸다.

`wordId`는 단어장의 수집 항목을, `source`는 이번에 저장한 원문 위치를 가리킨다. 같은 실습에서 종류와 원문 조각, 한국어 뜻이 같은 구절이나 임의 선택을 다른 위치에서 다시 담으면 같은 `wordId`로 새 `collect` 이벤트를 보낸다. `source.usage.sense`에는 이번 위치의 `chunk:` 또는 `manual:` ID를 사용한다. 이미 연결된 위치를 다시 담을 때는 수집 이벤트를 보내지 않는다.

단어장 소속 변경은 한 항목씩 보낸다. 생성 이후 전체 소속 목록을 보내지 않는다. 삭제는 단어장 ID만 전송하며 수집 항목을 삭제하지 않는다.

### 생성 설정

`generation`에는 두 값을 함께 보내고 실습, 진행, 복습 평가 필드는 넣지 않는다. PC는 언어별로 `day`가 계획 날짜보다 앞선 이벤트 중 `at`이 가장 큰 것을 고른다. 동률이면 ID 내림차순의 첫 이벤트를 사용한다. [하루 수량 계산](../docs/DOMAIN.md#하루-실습-수량)은 처음 계획을 세울 때 적용한다.

## 구현 대조

필드 정의는 [Kotlin](../android/app/src/main/java/io/github/miinhho/study/model/Models.kt), [기억 상태](../android/app/src/main/java/io/github/miinhho/study/model/Fsrs.kt), [Go](../backend/internal/wire/wire.go)에 있다. 필드 이름은 대소문자를 구분하고 중복하지 않는다. 선택 필드는 생략할 수 있다. 실습 태그와 폴더의 wordIds는 각각 중복 없이 보낸다.
