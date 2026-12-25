# 전송 형식 v1

Firestore 경로는 `users/{uid}/practices/{id}`와 `users/{uid}/events/{id}`다. 문서는 정수 `version: 1`, UTF-8 JSON 문자열 `payload`, 불리언 `acked: false`로 시작한다. 문서 ID는 본문 id와 일치하며 영숫자, 밑줄, 하이픈 1~128자다. PC는 실습만, 모바일은 이벤트만 발행한다. 수신자는 로컬 커밋 후 acked만 true로 바꾼다. 같은 ID의 재전송은 같은 원본이어야 한다. 알 수 없는 버전이나 잘못된 본문을 확인 처리하지 않는다. 필수 필드나 해석을 바꾸면 버전을 올리고 수신자를 먼저 배포한다.

[영어](practice.json)와 [일본어](practice-ja.json)의 lines는 발화 순서다. line은 0부터 시작한다. text는 불변이며 변경 시 새 실습 ID를 부여한다. start와 end는 **정규화하지 않은 원문 UTF-16 코드 단위로 센 [start, end)** 다. 이모지 🚆는 두 단위다. reading과 translation은 별도로 표시한다. 범위는 서로 겹치지 않게 정렬하고 서로게이트 쌍을 나누지 않는다. surface는 범위와 정확히 일치해야 한다. 재생 offset도 같은 단위다. 사용자가 임의로 고른 표현에는 `manual:{practiceId}:{line}:{start}:{end}` 의미 ID를 붙인다.

[열람 이벤트](event.json)의 at과 모든 시각은 Unix 밀리초, day는 활동 시 기기에서 기록한 ISO 현지 날짜다. lang은 en 또는 ja다.

| kind | 추가 내용 |
|---|---|
| open, position, bookmark, play, repeat | practiceId, progress 스냅샷 |
| lookup | practiceId, source |
| collect | practiceId, source, wordId, memory |
| grade | wordId, memory, rating(1~4), direction, algorithm, parameters |
| folder, deleteFolder | folder와 소속 wordIds |

필드 정의는 [Kotlin](../android/app/src/main/java/io/github/miinhho/study/Models.kt)과 [Go](../backend/internal/wire/wire.go)에 있다. optional 필드는 생략할 수 있다. 수신 순서와 활동 순서가 다를 수 있다. 개인화에는 활동 시각을 사용한다.
