# 전송 형식 v1

Firestore 경로는 `users/{uid}/practices/{id}`와 `users/{uid}/events/{id}`다. 문서는 정수 `version: 1`, UTF-8 JSON 문자열 `payload`, 불리언 `acked: false`로 시작한다. 문서 ID는 본문 id와 일치하며 영숫자, 밑줄, 하이픈 1~128자다. PC는 실습만, 모바일은 이벤트만 발행한다. 수신자는 로컬 커밋 후 acked만 true로 바꾼다. 같은 ID의 재전송은 같은 원본이어야 한다. 알 수 없는 버전이나 잘못된 본문을 확인 처리하지 않는다. 필수 필드나 해석을 바꾸면 버전을 올리고 수신자를 먼저 배포한다.

[Firestore 문서 제한](https://firebase.google.com/docs/firestore/quotas)에 따라 `__.*__`에 일치하는 문서 ID는 사용할 수 없다. 예를 들어 `___`는 허용하고 `____`와 `__train__`은 거부한다. PC는 문서 경로와 나머지 필드를 위한 공간을 남기기 위해 직렬화된 실습 payload를 UTF-8 기준 1,000,000바이트 이하로 제한한다. 이 한도를 넘으면 실습과 전송 대기열 모두 저장하지 않는다.

[영어](practice.json)와 [일본어](practice-ja.json)의 lines는 발화 순서다. line은 0부터 시작한다. text는 불변이며 변경 시 새 실습 ID를 부여한다. start와 end는 **정규화하지 않은 원문 UTF-16 코드 단위로 센 [start, end)** 다. 이모지 🚆는 두 단위다. reading과 translation은 별도로 표시한다. 범위는 서로 겹치지 않게 정렬하고 서로게이트 쌍을 나누지 않는다. surface는 범위와 정확히 일치해야 한다. 재생 offset도 같은 단위다. 사용자가 임의로 고른 표현에는 `manual:{practiceId}:{line}:{start}:{end}` 의미 ID를 붙인다.

발화의 선택 필드 `chunks`는 해당 문맥에서 익힐 구절을 최대 8개 담는다. 구절은 시작 위치 오름차순, 시작 위치가 같으면 끝 위치 내림차순으로 정렬한다. 구절끼리 또는 `uses`와 겹치거나 서로 포함될 수 있지만 같은 범위를 중복 등록할 수 없다. 각 항목은 용례와 같은 필드를 사용하며 `lemma`는 원문 `surface`와 같다. `sense`는 `chunk:{practiceId}:{line}:{start}:{end}`로 구성하고 `meaning`에는 문맥에 맞는 한국어 뜻을 적는다. 구절 ID는 사전 의미 ID를 나타내지 않는다. 구형 실습은 `chunks`를 생략한다. 이 선택 필드를 사용하는 PC는 지원하는 모바일 앱 배포 후 활성화한다.

[열람 이벤트](event.json)의 at과 모든 시각은 Unix 밀리초, day는 활동 시 기기에서 기록한 ISO 현지 날짜다. lang은 en 또는 ja다.

| kind | 추가 내용 |
|---|---|
| open, position, bookmark, play, repeat | practiceId, progress 스냅샷 |
| lookup | practiceId, source |
| collect | practiceId, source, wordId, memory |
| grade | wordId, memory, rating(1~4), direction, algorithm, parameters |
| folder, deleteFolder | folder와 소속 wordIds |
| generation | generation의 daily(0~10), unreadLimit(1~100) |

[생성 설정 예시](generation.json)의 daily가 0이면 자동 생성을 멈춘다.
두 설정값은 항상 함께 보낸다. day는 기기에서 설정을 바꾼 현지 날짜이고,
PC는 다음 현지 날짜부터 해당 설정을 적용한다. 언어별 이벤트는 수신 순서와 관계없이
at이 가장 큰 것을 우선하며, at이 같으면 ID로 순서를 결정한다.
설정 이벤트에는 실습, 학습 진행, 복습 평가 등의 추가 필드를 넣지 않는다.

필드 정의는 [Kotlin](../android/app/src/main/java/io/github/miinhho/study/model/Models.kt), [기억 상태](../android/app/src/main/java/io/github/miinhho/study/model/Fsrs.kt), [Go](../backend/internal/wire/wire.go)에 있다. 필드 이름은 대소문자를 구분하고 중복하지 않는다. 선택 필드는 생략할 수 있다. 실습 태그와 폴더의 wordIds는 각각 중복 없이 보낸다.

PC는 발화 번호와 재생 위치, 선택 범위와 의미를 원본 실습에 대조한다. 직접 선택한 표현은 원문 그대로를 기본형으로, 문장 번역을 뜻으로 보낸다. [일본어 수집 예시](collect-ja.json)처럼 첫 수집 시에는 기억 상태의 rating, stability, difficulty, due가 모두 0이고 lastReview는 없다. 다른 용례를 추가할 때는 기존 기억 상태를 보낸다. 수신 순서와 활동 순서가 다를 수 있으므로 복습 평가가 수집보다 먼저 도착해도 저장한다. 개인화에는 활동 시각을 사용한다.
