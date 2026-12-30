# 실습과 학습 이벤트 전송 계약

PC는 실습을 한 편씩 보내고 Android는 학습 기록을 묶어서 보낸다. 두 방향 모두 **로컬에 저장한 수신자만 수신 확인(ACK)을 작성한다.** 아래 경로는 모두 `users/{uid}/` 아래에 있다.

| 경로 | 발행자 | 본문 |
|---|---|---|
| `uplinkV2/{stream}-{batchNo}` | Android | [학습 기록 묶음](#학습-기록-묶음) |
| `downlinkV2/{deliveryId}` | PC | [영어 v1](practice.json) · [기존 일본어 v1](practice-ja.json) · [일본어 v2](practice-ja-v2.json) |
| `events/{id}` | Android | 기존 단일 이벤트. [열람](event.json) · [완료](completion.json) · [수집](collect-ja.json) · [복습 평가](grade-ja.json) · [생성 설정](generation.json) |
| `practices/{id}` | PC | 기존 실습 전달 경로. 실습 원문은 새 경로와 같다 |

## 수신 확인과 재전송

상시 실행하는 PC가 `transport/current` 문서가 없을 때 `{version: 2, active: false}`를 만든다. Android가 전체 동기화에서 지원 버전을 확인하고 `active`를 true로 바꾼다. 이후 Android는 새 변경을 별도로 모으고 기존 단일 이벤트의 ACK를 모두 받은 뒤 첫 묶음을 게시한다. PC는 아직 전송을 시도하지 않은 실습부터 새 경로를 쓴다. Android는 두 실습 경로를 계속 확인한다.

### 전송 문서 v2

| 필드 | 대기 중인 문서에서의 의미 |
|---|---|
| `version`, `acked` | 정수 2와 불리언 false. 이 버전은 전달 문서의 형식을 지정한다 |
| `digest` | 전체 본문 UTF-8 바이트의 SHA-256을 소문자 16진수 64자로 표시한다. 직렬화한 그대로 계산한다 |
| `payload` 또는 `count` | 256 KiB 이하는 JSON 문자열 `payload`를 싣는다. 그보다 크면 조각 수 `count`만 넣는다. 둘 중 하나가 필수다 |
| `practiceId`, `practiceVersion` | 하행에만 둘 다 필수다. 실습 본문의 `id` 및 실습 형식 버전과 같아야 한다. 문서 경로의 `deliveryId`는 별도의 소문자 16진수 32자리다 |

큰 본문은 부모 문서와 함께 `parts/{index}`를 한 번에 쓴다. 조각은 최대 8개이며 0부터 시작하는 10진수 순서다. 각 문서의 `data`는 256 KiB의 바이트이고 마지막 조각은 더 짧을 수 있다. 전부 이어 붙인 뒤 UTF-8과 해시를 검사한다.

수신자는 본문 검증과 로컬 저장을 끝낸 뒤 부모를 `{version: 2, acked: true, digest, ackedAt}` 네 필드로 교체한다. `digest`는 그대로 두고 `ackedAt`에는 서버 타임스탬프를 쓴다. 모든 조각도 이때 함께 지운다. 송신자는 ID와 해시가 맞는 ACK를 로컬에 반영한 뒤 해당 ACK를 삭제한다.

문서가 없어도 ACK로 간주하지 않는다. 게시 결과를 모르면 같은 ID를 대조해 없을 때만 같은 바이트로 재게시한다. 이미 처리한 동일 본문은 다시 저장하지 않고 ACK만 보낸다. ID가 같은 다른 본문, 잘못된 버전과 불완전한 본문은 확인하지 않는다. 미열람 실습을 명시적으로 다시 보낼 때는 새 `deliveryId`를 사용한다. [전달함의 수명](../docs/development/sync-redesign.md#전달함의-수명)에 재시도와 만료 조건이 있다.

### 학습 기록 묶음

상행 본문은 다음 네 필드가 모두 있는 JSON 객체다. `records`와 `activityMax` 중 하나는 비어 있어도 된다.

| 필드 | 의미 |
|---|---|
| `stream` | 설치에서 새로 만든 소문자 16진수 32자리. 영어와 일본어가 한 스트림을 공유한다 |
| `batchNo` | 1부터 연속인 정수. 문서 ID의 하이픈 뒤에 같은 번호를 10진수로 쓴다 |
| `records` | 커밋 순서대로 정렬한 [이벤트 객체](#이벤트-필드) 배열. 원래 ID는 유지하고 `stream`은 묶음과 같게, `sequence`는 전송할 이벤트에만 1부터 묶음을 넘어 연속으로 부여한다 |
| `activityMax` | 실습 ID별로 open·collect·play·repeat·lookup 중 가장 늦은 양의 Unix 밀리초를 담는 객체. PC도 기존 값과 비교해 큰 값을 유지한다 |

열람·완료·취소·수집·평가·폴더와 소속 변경·생성 설정은 모두 기록한다. 위치·저장·재생·반복은 [실습별 마지막 진행 상태](../docs/development/sync-redesign.md#휴대폰에서-pc로)만 남긴다. `lookup`은 `activityMax`에만 반영한다. 활동 시각만 보낼 때도 `batchNo`가 증가하고 이벤트 순번은 그대로다.

PC는 앞 번호가 비어 있으면 다음 묶음을 보류한다. 연속된 순번, 실습 원문과 범위, 수집·평가·폴더의 선행 기록을 대조한 뒤 묶음 단위로 저장한다. 이미 적용한 같은 묶음은 해시를 대조한다. 새 묶음에서 이전 이벤트 ID를 재사용할 수 없다.

### 기존 전달 문서와 본문 버전

`events`와 `practices` 문서는 정수 `version`, UTF-8 JSON 문자열 `payload`, 불리언 `acked: false`로 시작한다. 문서 ID는 본문 `id`다. 수신자는 저장 후 `acked`만 true로 바꾼다. 기존 이벤트와 영어 실습의 본문 버전은 1이다. 일본어 실습은 모든 발화에 `ruby`가 있으면 버전 2, 모두 생략하면 버전 1이다. 두 형식을 한 실습에 섞을 수 없다.

실습과 이벤트 ID는 영숫자, 밑줄, 하이픈 1~128자다. [Firestore 문서 제한](https://firebase.google.com/docs/firestore/quotas)에 따라 `__.*__`에 일치하는 문서 ID는 사용할 수 없다. 예를 들어 `___`는 허용하고 `____`와 `__train__`은 거부한다. PC는 직렬화된 실습 본문을 UTF-8 기준 1,000,000바이트 이하로 제한한다. 이 한도를 넘으면 실습과 전송 대기열 모두 저장하지 않는다.

필수 필드나 해석을 바꾸면 해당 버전을 올리고 수신자를 먼저 배포한다. 선택 필드도 기존 수신자의 해석 가능 여부를 확인한다.

## 기기 교체와 복원 순서

PC는 먼저 미수신 자료를 가져와 묶음 순서의 공백을 검사한다. 한 시점의 실습·이벤트 ID 목록을 고정한 뒤 실습 원문 전체를 먼저 보내고 학습 이력을 보낸다. `stream`과 `sequence`가 모두 없는 기존 이벤트는 `at`, ID 순으로, 스트림들은 PC에 처음 저장된 순으로, 각 스트림 안에서는 `sequence` 순으로 읽는다. 아직 보지 못한 마지막 묶음은 감지할 수 없으므로 이전 기기에서 먼저 동기화를 끝내야 한다.

전환을 마친 기기는 복원 버전 2를 요청한다. PC에 묶음이 하나라도 있으면 버전 1 요청에 `issue: incomplete`를 표시한다. 이 경우 새 기기는 같은 요청 ID로 버전 2를 다시 요청할 수 있다. 버전 2에서도 복원 본문은 실습과 이벤트다. PC가 보관한 관심 시각 요약과 이전 기기에만 남은 활동 로그, 전송 묶음 보관함은 옮기지 않는다. 전환 전 PC가 받은 개별 이벤트는 그대로 복원한다. 복원된 이벤트는 원래 ID와 순서를 유지하며 다시 보내지 않는다. 새 기기의 학습은 새 스트림에서 시작한다.

| 경로 (users/{uid} 아래) | 쓰기와 검증 |
|---|---|
| `restores/{id}` | 기기가 새 ID(소문자 16진수 32자리)로 version 1 또는 2, status requested, requestedAt 서버 시각을 기록한다. PC는 전송 중 upload로 작업을 구분하며 원본이 불완전하면 issue에 incomplete를 표시한다. |
| `restores/{id}/parts/{index}` | PC 전용 쓰기. 0부터 시작하는 10진수 문서 ID, data는 최대 512 KiB의 바이트다. 마지막 조각 외에는 모두 512 KiB다. |
| 응답과 수신 확인 | PC가 status ready, count(조각 수), sha256(전체 바이트의 소문자 16진수)을 게시한다. 기기는 Room 반영 후 done, 취소 시 cancelled로만 변경한다. PC가 하위 문서부터 지운다. |

조각을 이어 붙이면 UTF-8 NDJSON이다. 각 줄에는 `{"practice":…}` 또는 `{"event":…}` 중 하나만 들어가며 마지막 줄도 LF로 끝난다. 빈 복원은 0개 조각과 빈 바이트열의 해시를 쓴다. 기기는 해시 확인 후 한 트랜잭션에서 로컬 상태를 재구성한다. 복습은 기존 평가 결과를 그대로 적용한다. 커밋 이후 응답이 유실되면 확인만 다시 보낸다. PC는 요청 후 7일이 지난 미완료 자료를 만료 처리하고 임시 조각을 지운다. 복원은 일일 생성이나 모델 호출을 요청하지 않는다.

## PC 백업 복구

PC가 `transport/recovery`에 `status: requested`와 새 `id`, 현재 `stream`, 연속 수신한 마지막 묶음 번호 `through`와 그 `digest`를 게시한다. 받은 묶음이 없거나 첫 묶음부터 다시 대조할 때는 `through`는 0, 스트림과 해시는 빈 문자열이다.

Android는 기준점을 대조하고 `status: ready`, 현재 `stream`, 확정한 마지막 번호 `last`와 `baseline`을 기록한다. `baseline`은 새 전송을 시작하기 전 또는 기기 복원을 마친 시점의 이벤트 ID를 오름차순으로 나열하고 각 ID 뒤에 LF를 붙인 바이트의 SHA-256 소문자 16진수다.

`pcRecovery/{id}/batches/{stream}-{batchNo}`에는 `through < batchNo ≤ last`에 해당하는 원본만 상행과 같은 형식으로 게시한다. PC는 이전 이력과 묶음을 검증하고 SQLite 반영을 마친 뒤 `closed`로 전환해 임시 문서를 정리한다. 기존 요청을 교체할 때는 먼저 해당 요청을 `cancelled`로 바꾼다. 일반 전달함의 ACK는 복구 근거로 쓰지 않는다. [복구 절차](../docs/operations/recovery.md)에 필요한 백업과 실행 순서가 있다.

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

`lang`은 `en` 또는 `ja`다. `at`과 모든 시각은 Unix 밀리초, `day`는 활동 시 기기에서 기록한 ISO 현지 날짜다. 기존 단일 이벤트 경로에서는 수집에 앞서 도착한 복습 평가도 저장한다. 새 묶음에서는 수집이 먼저 있어야 한다.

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

버전 1의 `memory.phase`는 평가 결과에 따라 **다음에 이어갈 단계**를 나타낸다. 평가를 받은 카드의 `due`는 반드시 `lastReview`보다 늦다.

| `phase` | 의미 | 허용하는 `rating` |
| --- | --- | --- |
| `NEW` | 미평가 | 0 |
| `LEARNING_1` | 첫 학습 단계 | 1, 2 |
| `LEARNING_2` | 두 번째 학습 단계 | 2, 3 |
| `RELEARNING` | 재학습 | 1, 2 |
| `REVIEW` | 장기 복습 | 2, 3, 4 |

구버전에서 `phase`가 누락되거나 `null`이면 Android는 미평가를 `NEW`, 마지막 평가가 다시(1)인 카드를 `RELEARNING`, 나머지를 `REVIEW`로 해석한다. PC는 도착 순서와 관계없이 각 기억 상태를 검증하고 복원 시 원래 단계와 예약 시각을 그대로 전달한다. 이전 PC는 알 수 없는 필드를 거부하므로 `phase`를 보내는 Android보다 PC를 먼저 업데이트한다.

`wordId`는 단어장의 수집 항목을, `source`는 이번에 저장한 원문 위치를 가리킨다. 같은 실습에서 종류와 원문 조각, 한국어 뜻이 같은 구절이나 임의 선택을 다른 위치에서 다시 담으면 같은 `wordId`로 새 `collect` 이벤트를 보낸다. `source.usage.sense`에는 이번 위치의 `chunk:` 또는 `manual:` ID를 사용한다. 이미 연결된 위치를 다시 담을 때는 수집 이벤트를 보내지 않는다.

단어장 소속 변경은 한 항목씩 보낸다. 생성 이후 전체 소속 목록을 보내지 않는다. 삭제는 단어장 ID만 전송하며 수집 항목을 삭제하지 않는다.

### 생성 설정

`generation`에는 두 값을 함께 보내고 실습, 진행, 복습 평가 필드는 넣지 않는다. PC는 언어별로 `day`가 계획 날짜보다 앞선 이벤트 중 `at`이 가장 큰 것을 고른다. 동률이면 ID 내림차순의 첫 이벤트를 사용한다. [하루 수량 계산](../docs/product/DOMAIN.md#하루-실습-수량)은 처음 계획을 세울 때 적용한다.

## 구현 대조

필드 정의는 [Kotlin](../android/app/src/main/java/io/github/miinhho/study/model/Models.kt), [기억 상태](../android/app/src/main/java/io/github/miinhho/study/model/Fsrs.kt), [Go](../backend/internal/wire/wire.go)에 있다. 필드 이름은 대소문자를 구분하고 중복하지 않는다. 선택 필드는 생략할 수 있다. 실습 태그와 폴더의 wordIds는 각각 중복 없이 보낸다.
