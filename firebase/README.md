# 로컬 동기화 확인

프로젝트 ID는 `demo-study`, 소유자 UID는 `study-owner`다. 에뮬레이터는
이 PC의 루프백에서만 실행한다. 테스트는 실제 Firebase 계정이나 키를 쓰지 않는다.

## 자동 검증

Node 24 이상, JDK 25, Go 및 CGO용 C 컴파일러가 필요하다.
다음은 저장소 루트에서 실행하는 Windows PowerShell 예시다.

```powershell
$env:JAVA_HOME = "$HOME\scoop\apps\temurin25-jdk\current"
$env:Path = "$env:JAVA_HOME\bin;$HOME\scoop\apps\go\current\bin;C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = "1"
Set-Location firebase
npm ci
npm test
```

처음 실행할 때 Firebase CLI가 Firestore 에뮬레이터를 내려받는다.
실행 중인 로컬 에뮬레이터가 있으면 포트가 겹치므로 먼저 종료한다.
`npm test`는 매번 빈 에뮬레이터를 실행하고 종료한다.

- Auth 에뮬레이터가 발급한 토큰으로 소유자, 다른 사용자, 익명 요청을 구분한다.
  실습 생성·변조, 이벤트 덮어쓰기, 모바일의 이벤트 ACK와 삭제를 거부하는지 확인한다.
- Go가 임시 SQLite에 저장한 실습을 Firestore로 보내고, 로그인한 REST 클라이언트가
  실습을 읽고 ACK한 뒤 이벤트를 보낸다. PC가 구독으로 받아 저장한 기록과 ACK를 확인한다.
  연결이 끊긴 상태에서 보류된 자료, ACK 유실 후 재수신, 잘못된 ID, 정리 시점도 검사한다.
- 기본 입력은 [전송 계약 예시](../contracts)다. 로컬 생성 실습과 그 실습을 열어 본
  Room 이벤트 배열이 각각 저장소의 `data/generated-practice.json`과
  `data/generated-events.json`에 있으면 `$env:STUDY_GENERATED = "1"`로 설정하고
  `npm test`를 다시 실행한다. 기본 입력으로 돌아갈 때는 `$env:STUDY_GENERATED = $null`로 둔다.

## 개발 중 연결

위 환경에서 `npm start`를 실행하고 별도 터미널에서 [Go 서비스](../backend)를 시작한다.
Go 프로세스에 `FIRESTORE_EMULATOR_HOST=127.0.0.1:8080`을 설정한다.
Android는 [동기화 설정](../android/SYNC.md)을 따른다. Auth는 9099 포트를 사용한다.
에뮬레이터를 종료하면 전달 중인 자료가 사라진다. 이미 ACK가 끝난 자료를 새 기기에
복원하려면 별도 백업이 필요하다.

## 전달과 보존

`users/{uid}/practices/{id}`는 PC가 생성하고 모바일이 수신 확인한다.
`users/{uid}/events/{id}`는 반대 방향이다. 문서에는 정수 `version`, 문자열
`payload`(JSON), 불리언 `acked`를 둔다. 수신자는 저장 후에만 `acked`를 true로 바꾼다.
기존 ID의 본문은 바꿀 수 없다. PC는 같은 ID와 본문으로 재전송된 이벤트에 다시 ACK한다.
PC는 잘못된 이벤트와 원문에 맞지 않는 범위를 ACK하지 않고 다음 이벤트를 계속 받는다.
PC에 원본 실습이 없어 거절됐다면 백업에서 원본을 복원한 뒤 `-sync`로 다시 확인한다.
저장이나 ACK 전송이 일시적으로 실패하면 구독을 다시 열어 미확인 이벤트를 재시도한다.
PC가 받은 이벤트와 ACK를 확인한 실습은 Firestore 문서 갱신 후 7일이 지나면 정리한다.
PC가 지원하지 않는 버전이나 로컬에 동일한 본문이 없는 문서는 정리 대상에서 제외한다.
그 사이 모바일이 이벤트 ACK를 놓치면 같은 이벤트를 다시 전송할 수 있다.

운영 연결 전에는 [규칙](firestore.rules)의 데모 UID를 실제 소유자 UID로 바꾸고
개인 계정의 접근을 확인한다. 서버 SDK는 규칙을 거치지 않으므로 별도 서비스 계정의
IAM 권한을 검토한다. [Auth 에뮬레이터 안내](https://firebase.google.com/docs/emulator-suite/connect_auth)와
[Firestore 필드 제한 안내](https://firebase.google.com/docs/firestore/security/rules-fields)를 참고한다.

운영 환경에서만 `STUDY_FCM=1`을 지정하면 PC가 새 실습을 전송한 뒤
[FCM HTTP v1](https://firebase.google.com/docs/cloud-messaging/send/v1-api)로
`sync` 주제에 동기화 신호 한 건을 보낸다. 주제에는 누구나 가입할 수 있어 본문이나
사용자 식별자를 넣지 않는다. 에뮬레이터에서는 이 설정을 무시한다.
