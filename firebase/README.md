# Firebase 전달 환경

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
npm.cmd ci
npm.cmd test
```

처음 실행할 때 Firebase CLI가 Firestore 에뮬레이터를 내려받는다.
실행 중인 로컬 에뮬레이터가 있으면 포트가 겹치므로 먼저 종료한다.
`npm test`는 매번 빈 에뮬레이터를 실행하고 종료한다.

- Auth 에뮬레이터가 발급한 토큰으로 소유자, 다른 사용자, 익명 요청을 구분한다.
  실습 생성·변조, 이벤트 덮어쓰기, 모바일의 이벤트 ACK와 삭제를 거부하는지 확인한다.
- Go가 임시 SQLite에 저장한 실습을 Firestore로 보내고, 로그인한 REST 클라이언트가
  실습을 읽고 ACK한 뒤 이벤트를 보낸다. PC가 구독으로 받아 저장한 기록과 ACK를 확인한다.
  연결이 끊긴 상태에서 보류된 자료, ACK 유실 후 재수신, 잘못된 ID, 정리 시점도 검사한다.
- 기본 입력은 [전송 계약 예시](../contracts/README.md)다. [로컬 생성 자료로 재검증](../docs/verification.md#생성-데이터로-왕복-확인)할 수도 있다.

[Android SDK와 Room 통합 테스트](../android/SYNC.md#firebase-sdk-실행)는 별도 에뮬레이터를 시작한다. 기기 연결용 프로세스를 먼저 종료한다.

## 기기와 연결하기

1. 위 `firebase` 폴더에서 `npm.cmd start`를 실행한다. Auth는 9099, Firestore는 8080 포트를 쓴다.
2. [PC 서비스](../backend/README.md#빌드와-db-확인)를 빌드한 별도 터미널의 `backend` 폴더에서 아래 명령을 실행한다. 실습을 넣은 DB를 지정한다.
3. [Android USB 연결](../android/SYNC.md#실기기에서-로컬-연결하기)을 진행한다.

```powershell
$env:FIRESTORE_EMULATOR_HOST = '127.0.0.1:8080'
.\bin\study.exe -db data/demo.sqlite -serve
```

한 번만 송수신하려면 `-serve` 대신 `-sync`를 쓴다. 상시 수신과 재전송은 Ctrl+C로 종료한다. 에뮬레이터를 종료하면 에뮬레이터 안의 전달 자료가 사라진다.

데모 프로젝트(`demo-`)에서는 `-db`를 반드시 지정한다. 개인 학습 DB와 별도로 데모 전용 파일을 사용한다.

DB 버전 15부터 `-sync`, `-serve`, `-redeliver-unread` 중 하나를 처음 실행하면 로컬 설정 검사를 통과한 프로젝트 ID와 UID를 연결 전에 DB에 저장한다. 연결에 실패해도 이 값은 유지되며 백업과 복원에도 포함된다. 이후 대상이 다르면 송수신을 중단한다. 실행 인자를 확인하고 다른 프로젝트나 계정을 사용하려면 별도 DB를 지정한다.

버전 14 이하 DB와 백업에는 기존 대상 정보가 없다. 업그레이드 후 첫 연결 전에 이전 프로젝트와 UID가 맞는지 확인한다.

## 전달 기록과 복구

[전송 계약](../contracts/README.md#수신-확인과-재전송)에 따라 수신 확인(ACK)을 처리한다. PC는 잘못된 이벤트를 건너뛰고 다음 이벤트를 받는다. 원본 실습이 없어 거절됐다면 [백업에서 복원](../backend/RECOVERY.md)한 뒤 `-sync`로 다시 확인한다. 저장이나 ACK 전송이 일시적으로 실패하면 구독을 다시 열어 미확인 이벤트를 재시도한다.

PC가 받은 이벤트와 ACK를 확인한 실습은 Firestore 문서 갱신 후 7일이 지나면 정리한다. 지원하지 않는 버전이나 로컬에 같은 본문이 없는 문서는 남긴다. 모바일이 이벤트 ACK를 놓쳤다면 같은 이벤트를 다시 전송할 수 있다. 이미 정리된 실습은 새 기기에 자동 복원되지 않는다.

새 기기에 PC 기준 미열람 실습을 다시 보내려면 [미열람 실습 복구](../backend/RECOVERY.md#새-기기에-미열람-실습-다시-보내기)를 따른다. PC 서비스를 중지하고 기존 DB와 동일한 프로젝트·소유자를 지정해 `-redeliver-unread`를 한 번 실행한다. 같은 본문의 원격 ACK만 해제하며, 정리된 문서는 같은 ID와 본문으로 복원한다. 이후 서비스를 재개하면 새 기기의 ACK를 확인할 때까지 전송 대기가 유지된다. 데모 에뮬레이터에서 이 경로를 자동 검증한다.

## 운영 PC 연결

[운영 앱에서 확인한 UID](../android/SYNC.md#운영-연결을-준비할-때)를 사용하는 운영 전용 [규칙](firestore.rules) 사본을 준비한다. 데모 규칙의 `study-owner`는 로컬 테스트용으로 유지한다. 운영 규칙은 개인 계정만 허용하고, 규칙을 거치지 않는 서버 SDK는 전용 서비스 계정의 IAM 권한을 제한한다.

새 PowerShell에서 Google Application Default Credentials를 설정하고 `backend` 폴더에서 실행한다. 테스트 DB와 운영 DB는 분리한다. 아래 명령은 PC의 기본 개인 DB를 사용한다.

```powershell
$env:FIRESTORE_EMULATOR_HOST = $null
.\bin\study.exe -project '운영 프로젝트 ID' -owner '확인한 UID' -serve
```

운영 환경에서만 실행 전 `$env:STUDY_FCM = '1'`로 [FCM 신호](https://firebase.google.com/docs/cloud-messaging/send/v1-api)를 켤 수 있다. 새 실습 전송 후 공개 `sync` 주제에 동기화 신호만 보낸다. 본문과 사용자 식별자는 포함하지 않는다. 에뮬레이터에서는 이 설정을 무시한다.

참고 자료는 [Auth 에뮬레이터](https://firebase.google.com/docs/emulator-suite/connect_auth)와 [Firestore 필드 제한](https://firebase.google.com/docs/firestore/security/rules-fields)에서 확인할 수 있다.
