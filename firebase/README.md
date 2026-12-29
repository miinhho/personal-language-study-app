# Firebase 전달 환경

로컬 시험 프로젝트 ID는 `demo-study`, 소유자 UID는 `study-owner`다. 에뮬레이터는
이 PC의 루프백에서만 실행한다. 테스트는 실제 Firebase 계정이나 키를 쓰지 않는다.

## 앱에서 보낸 의견 조회

개인 배포본에서 보낸 의견은 PC가 꺼져 있어도 Firebase App Distribution에서 받는다. 프로젝트의 Firebase App Testers API를 켜고, 앱에서 처음 요청할 때 배포 초대를 받은 계정으로 인증한다. 스크린샷은 [Firebase 콘솔](https://console.firebase.google.com/)의 App Distribution에서 해당 버전의 **Tester feedback**을 열어 확인한다.

PC에서는 Node 24.2 이상과 Firebase CLI에 로그인한 프로젝트 계정을 사용한다. 저장소 루트에서 `firebase/google-services.json`이 올바른 프로젝트의 Android 설정인지 확인한다. 다음 명령은 [App Distribution API](https://firebase.google.com/docs/reference/app-distribution/rest/v1/projects.apps.releases.feedbackReports/list)를 읽는다. 별도 서비스 계정 키는 필요 없다.

```powershell
Set-Location firebase
npm.cmd ci
node feedback.mjs
node feedback.mjs --version 0.1.2 --limit 5 --text
```

기본값은 모든 릴리스에서 최근 20건이다. 버전과 빌드 번호, 등록 시각, 스크린샷 유무를 JSON으로 출력한다. `--text`를 붙이면 의견 본문도 표시하므로 개인 터미널에서만 사용한다. 테스터 계정과 스크린샷 다운로드 주소는 출력하지 않는다. `[]`는 의견이 없음을 뜻한다. 조회가 실패하면 일부 결과를 표시하지 않고 오류로 종료한다.

로그인이 필요하면 `.\node_modules\.bin\firebase.cmd login`을 실행한다. SDK 로그인과 별개로 PC 계정에 App Distribution 조회 권한이 필요하다. `FIREBASE_TOKEN`이 설정된 셸에서는 실행하지 않는다.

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
- 복원 요청은 소유자만 만들 수 있다. 준비 전이나 완료·취소 후에는 소유자도 복원 자료를 읽을 수 없고, 준비된 자료도 PC가 지정한 범위만 읽을 수 있는지 검사한다.
- Go와 Android SDK의 실제 송수신, 재시도와 학습 기록은 [생성 데이터로 왕복 확인](../docs/verification.md#생성-데이터로-왕복-확인)을 따른다.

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

`-run`, `-sync`, `-serve`, `-redeliver-unread` 중 하나를 처음 실행하면 로컬 설정 검사를 통과한 프로젝트 ID와 UID를 연결 전에 DB에 저장한다. 연결에 실패해도 이 값은 유지되며 백업과 복원에도 포함된다. 이후 대상이 다르면 송수신을 중단한다. 실행 인자를 확인하고 다른 프로젝트나 계정을 사용하려면 별도 DB를 지정한다.

최초 연결 전에 프로젝트와 UID를 확인한다. 미배포 개발 DB는 새 스키마와 호환되지 않을 수 있다. 원본을 보존하고 호환되는 DB를 지정한다.

## 전달 기록과 복구

실습은 버전 1과 일본어 후리가나 범위를 담은 버전 2를 지원한다. 이벤트는 버전 1만 사용한다. 버전 2 실습을 발행하기 전에 Android 앱과 운영 규칙을 먼저 업데이트한다. 기존 규칙은 버전 2 실습의 수신 확인을 거부한다.

[전송 계약](../contracts/README.md#수신-확인과-재전송)에 따라 수신 확인(ACK)을 처리한다. PC는 잘못된 이벤트를 건너뛰고 다음 이벤트를 받는다. 원본 실습이 없어 거절됐다면 [백업에서 복원](../backend/RECOVERY.md)한 뒤 `-sync`로 다시 확인한다. 저장이나 ACK 전송이 일시적으로 실패하면 구독을 다시 열어 미확인 이벤트를 재시도한다.

PC가 받은 이벤트와 ACK를 확인한 실습은 Firestore 문서 갱신 후 7일이 지나면 정리한다. 지원하지 않는 버전이거나 버전과 본문이 맞지 않거나 로컬에 같은 본문이 없는 문서는 남긴다. 모바일이 이벤트 ACK를 놓쳤다면 같은 이벤트를 다시 전송할 수 있다.

### 새 기기에 전체 학습 기록 복원

기존 기기에서 동기화를 끝내고 PC가 기록을 수신했는지 확인한다. 기존 기기에만 있는 변경은 복원할 수 없다. 새 기기에서 같은 계정으로 로그인하고 학습을 시작하기 전에 [전체 복원](../android/SYNC.md)을 요청한다. PC가 실행 중이어야 복원 자료를 받을 수 있다. 일반 실습 전달이 끝나 Firestore에서 문서가 정리된 뒤에도 PC에 남아 있는 실습과 학습 기록은 복원 대상이다.

운영에서는 복원 기능을 지원하는 PC 서비스와 소유자 전용 [규칙](firestore.rules)을 먼저 적용한다. 앱은 `users/{uid}/restores/{id}`에서 자신이 요청한 ID로 상태를 확인한다. PC가 `ready`로 표시한 뒤에만 `parts/{index}`를 한 조각씩 읽을 수 있다. 앱이 완료하거나 취소하면 즉시 읽기 권한이 사라진다. 앱에는 복원 요청 목록 조회, 응답 작성, 자료 삭제 권한이 없다.

### 미열람 실습만 다시 보내기

새 기기에 PC 기준 미열람 실습을 다시 보내려면 [미열람 실습 복구](../backend/RECOVERY.md#새-기기에-미열람-실습-다시-보내기)를 따른다. PC 서비스를 중지하고 기존 DB와 동일한 프로젝트·소유자를 지정해 `-redeliver-unread`를 한 번 실행한다. 같은 본문의 원격 ACK만 해제하며, 정리된 문서는 같은 ID와 본문으로 복원한다. 이후 서비스를 재개하면 새 기기의 ACK를 확인할 때까지 전송 대기가 유지된다. 데모 에뮬레이터에서 이 경로를 자동 검증한다.

## 운영 PC 연결

[Firebase Authentication에서 확인한 UID](../android/SYNC.md#운영-연결을-준비할-때)를 사용하는 운영 전용 [규칙](firestore.rules) 사본을 준비한다. 데모 규칙의 `study-owner`는 로컬 테스트용으로 유지한다. 운영 규칙은 개인 계정만 허용하고, 규칙을 거치지 않는 서버 SDK는 전용 서비스 계정의 IAM 권한을 제한한다.

개인 Windows PC에서는 [서비스 계정 대리 인증](https://cloud.google.com/docs/authentication/use-service-account-impersonation)으로 단기 토큰을 받는다. Firebase CLI 로그인, 앱 로그인, GitHub 배포 계정은 각각 별도로 관리한다.

1. 운영 프로젝트에서 Service Account Credentials API를 켜고 `study-pc-sync` 서비스 계정을 만든다. 이 계정에만 본인 Google 계정을 `roles/iam.serviceAccountTokenCreator`로 추가한다.
2. 프로젝트에서 이 서비스 계정에 `roles/datastore.user`를 부여할 때 [DB 조건](https://cloud.google.com/firestore/docs/manage-databases)을 `resource.name=="projects/PROJECT_ID/databases/(default)"`로 한정한다. `PROJECT_ID`를 실제 값으로 바꾼다. 이 권한은 기본 DB의 모든 문서에 적용되므로 다른 사용자의 데이터를 함께 두지 않는다.
3. [Google Cloud CLI](https://cloud.google.com/sdk/docs/downloads-versioned-archives)를 설치한다. 아래 예시는 Windows용 번들을 `%LOCALAPPDATA%\Programs\StudyCloudCLI`에 푼 경우다. 별도 PowerShell에서 실행하고 브라우저에서 본인 Google 계정을 선택한다.

```powershell
$project = Read-Host 'Firebase 프로젝트 ID'
$env:CLOUDSDK_CONFIG = "$env:LOCALAPPDATA\LanguageStudy\gcloud"
$cli = "$env:LOCALAPPDATA\Programs\StudyCloudCLI\google-cloud-sdk\bin\gcloud.cmd"
& $cli auth application-default login --disable-quota-project --project=$project --impersonate-service-account="study-pc-sync@$project.iam.gserviceaccount.com"
if ($LASTEXITCODE) { throw 'Google 로그인 실패' }
```

이 폴더에 저장되는 인증 정보에는 사용자 갱신 토큰이 포함된다. 공유하거나 저장소에 복사하지 않는다. [Windows 자동 실행](../backend/README.md#windows-자동-실행)은 이 폴더의 인증 대상이 해당 프로젝트 전용 계정인지 확인하고 자식 서비스에만 인증 경로를 지정한다. 만료되면 서비스를 중지하고 위 로그인 단계를 다시 실행한 후 시작한다. 사용을 끝내면 서비스를 제거하고 같은 PowerShell 설정으로 `& $cli auth application-default revoke`를 실행한다.

## 새 실습 동기화 신호

운영 프로젝트의 Firebase Cloud Messaging API를 켠다. 프로젝트에 [`cloudmessaging.messages.create`](https://cloud.google.com/iam/docs/roles-permissions/firebasecloudmessaging)만 포함한 맞춤 역할을 만들고 PC 전용 서비스 계정에 부여한다. 권한은 프로젝트에 적용된다. PC는 공개 `sync` 주제에 `{"sync":"1"}`만 전송한다. 실습 본문과 사용자 식별자는 포함하지 않는다.

[Windows 자동 실행](../backend/README.md#windows-자동-실행)의 `Install`에 `-Fcm`을 지정한다. 수동으로 Go 명령을 실행할 때는 해당 PowerShell 세션에 `$env:GOOGLE_APPLICATION_CREDENTIALS = "$env:LOCALAPPDATA\LanguageStudy\gcloud\application_default_credentials.json"`과 `$env:STUDY_FCM = '1'`을 설정한다. 데모 프로젝트와 에뮬레이터에서는 발송할 수 없다.

PC는 Firestore에 새 실습을 하나 이상 만든 전송 작업당 신호를 한 번 보낸다. Android 앱은 소유자와 동기화 대상을 확인한 뒤 주제를 구독한다. 신호를 받으면 화면 알림 없이 WorkManager에 동기화를 요청한다. 신호 전송이 실패해도 실습은 유지되고 앱 실행과 주기 동기화로 받을 수 있다.

**실제 발송을 확인할 때만** `backend`에서 `.\windows\Study.ps1 SendHint`를 실행한다. 새 실습을 만들거나 재전송하지 않고 구독자에게 신호 한 건을 보낸다. [FCM 응답의 메시지 ID](https://firebase.google.com/docs/cloud-messaging/send-topic-messages)는 발송 접수를 확인한다. 실습 수신 여부는 Firestore의 해당 문서에서 `acked`로 별도 확인한다. 이미 수신한 실습에서는 이 값이 바뀌지 않는다.

참고 자료는 [Auth 에뮬레이터](https://firebase.google.com/docs/emulator-suite/connect_auth)와 [Firestore 필드 제한](https://firebase.google.com/docs/firestore/security/rules-fields)에서 확인할 수 있다.
