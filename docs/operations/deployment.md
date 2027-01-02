# 내 계정으로 동기화하고 앱 배포하기

[예문을 USB로 보내 볼 때](../guide/start.md#첫-대화-받기)는 이 설정을 건너뛴다. 여기서는 한 사람의 학습 기록을 전달할 Firebase 프로젝트, Windows PC, 서명한 Android 앱을 연결한다.

## 개인 계정으로 전환하기

데모 DB에는 이미 로컬 프로젝트와 소유자가 등록돼 있다. 개인 학습용 DB를 따로 준비하고 학습 기록과 백업, Firebase 설정과 인증 정보, 앱 서명 키를 공개 저장소에 올리지 않는다.

1. [Android 앱과 서명 지문을 등록](#운영-연결을-준비할-때)하고 Google 로그인을 설정한다. 소유자 UID를 앱과 Firestore 규칙, PC에 동일하게 지정한다.
2. [PC 전용 서비스 계정](#운영-pc-연결)의 권한을 제한한다. 운영 규칙이 다른 사용자의 접근을 거부하는지 확인한다.
3. [동기화 신호](#새-실습-동기화-신호)와 절전 모드에서 돌아온 뒤의 수신, [백업 복원](recovery.md)을 확인한 후 [개인 기기에 배포](#개인-기기에-배포하기)한다.

## 기존 설치 업데이트

Firestore 소유자 규칙을 먼저 배포하고 Windows 서비스를 업데이트한 다음 Android 앱을 배포한다. PC가 수동 동기화(`-sync`) 또는 상시 서비스로 지원 버전을 알리면 앱이 이전 전송 대기열을 확인한 뒤 묶음 전송으로 전환한다. 전환 후에는 구버전 PC와 앱이 새 기록을 처리할 수 없다. 업데이트 전 백업을 보관하고 [PC 복구 절차](recovery.md#기존-휴대폰과-대조)를 따른다.

## 운영 연결을 준비할 때

릴리스 앱은 설정이 비어 있으면 로컬 학습만 제공한다. [Google 로그인 설정](https://firebase.google.com/docs/auth/android/google-signin)에 따라 패키지 `io.github.miinhho.study`와 출시용 서명 인증서 지문을 등록하고 Google 로그인을 활성화한다. 갱신한 Android 설정을 `firebase/google-services.json`에 저장한다. 설정 파일과 생성된 `android/app/src/release/res/values/firebase.xml`은 Git에서 제외된다. Android 앱에는 서비스 계정 키를 넣지 않는다.

로컬에서 운영용 앱을 빌드할 때는 저장소 루트에서 `.\android\configure-firebase.ps1 -OwnerUid '확인한 UID'`를 실행한 후 등록한 키로 서명한다. 앱은 로그인한 계정과 등록한 소유자가 일치할 때만 동기화한다.

[릴리스 설정](../../android/app/src/main/res/values/sync.xml)에 사용하는 값은 다음과 같다.

| 리소스 | 값 |
|---|---|
| `study_project_id` | Firebase 프로젝트 ID |
| `study_app_id` | Firebase에 등록한 Android 앱의 Google 앱 ID |
| `study_api_key` | Android 앱의 API 키 |
| `study_sender_id` | 클라우드 메시징 발신자 ID(프로젝트 번호) |
| `study_web_client_id` | 웹 애플리케이션 OAuth 클라이언트 ID |
| `study_owner_uid` | 소유자 Firebase Auth UID |

운영 앱은 소유자 인증 후 [동기화 신호](#새-실습-동기화-신호)를 구독한다. WorkManager는 약 한 시간마다 누락된 변경을 복구하며 실패하면 재시도 간격을 늘린다. [PC 저장 확인](../../contracts/README.md#수신-확인과-재전송)이 도착할 때까지 이벤트를 Room 전송 대기열에 보관한다.

## 운영 PC 연결

[Firebase Authentication에서 확인한 UID](#운영-연결을-준비할-때)를 사용하는 운영 전용 [규칙](../../firebase/firestore.rules) 사본을 준비한다. 데모 규칙의 `study-owner`는 로컬 테스트용으로 유지한다. 운영 규칙은 개인 계정만 허용하고, 규칙을 거치지 않는 서버 SDK는 전용 서비스 계정의 IAM 권한을 제한한다.

개인 Windows PC에서는 [서비스 계정 대리 인증](https://cloud.google.com/docs/authentication/use-service-account-impersonation)으로 단기 토큰을 받는다. Firebase CLI 로그인, 앱 로그인, GitHub 배포 계정은 각각 별도로 관리한다.

1. 운영 프로젝트에서 Service Account Credentials API를 켜고 `study-pc-sync` 서비스 계정을 만든다. 이 계정에만 본인 Google 계정을 `roles/iam.serviceAccountTokenCreator`로 추가한다.
2. 프로젝트에서 이 서비스 계정에 `roles/datastore.user`를 부여할 때 [DB 조건](https://cloud.google.com/firestore/docs/manage-databases)을 `resource.name=="projects/PROJECT_ID/databases/(default)"`로 한정한다. `PROJECT_ID`를 실제 값으로 바꾼다. 이 권한은 기본 DB의 모든 문서에 적용되므로 다른 사용자의 데이터를 함께 두지 않는다.
3. [Google Cloud CLI](https://cloud.google.com/sdk/docs/downloads-versioned-archives)를 설치한다. `gcloud`를 PATH에 추가한다. 별도 PowerShell에서 실행하고 브라우저에서 본인 Google 계정을 선택한다.

```powershell
$project = Read-Host 'Firebase 프로젝트 ID'
$env:CLOUDSDK_CONFIG = "$env:LOCALAPPDATA\LanguageStudy\gcloud"
gcloud auth application-default login --disable-quota-project --project=$project --impersonate-service-account="study-pc-sync@$project.iam.gserviceaccount.com"
if ($LASTEXITCODE) { throw 'Google 로그인 실패' }
```

이 폴더에 저장되는 인증 정보에는 사용자 갱신 토큰이 포함된다. 공유하거나 저장소에 복사하지 않는다. [Windows 자동 실행](backend.md#windows-자동-실행)은 이 폴더의 인증 대상이 해당 프로젝트 전용 계정인지 확인하고 자식 서비스에만 인증 경로를 지정한다. 만료되면 서비스를 중지하고 위 로그인 단계를 다시 실행한 후 시작한다. 사용을 끝내면 서비스를 제거하고 같은 PowerShell 설정으로 `gcloud auth application-default revoke`를 실행한다.

## 새 실습 동기화 신호

운영 프로젝트의 Firebase Cloud Messaging API를 켠다. 프로젝트에 [`cloudmessaging.messages.create`](https://cloud.google.com/iam/docs/roles-permissions/firebasecloudmessaging)만 포함한 맞춤 역할을 만들고 PC 전용 서비스 계정에 부여한다. 권한은 프로젝트 전체에 적용된다. PC는 공개 `sync` 주제에 `{"sync":"1"}`만 전송한다. 실습 본문과 사용자 식별자는 포함하지 않는다.

[Windows 자동 실행](backend.md#windows-자동-실행)의 `Install`에 `-Fcm`을 지정한다. 수동으로 Go 명령을 실행할 때는 해당 PowerShell 세션에 `$env:GOOGLE_APPLICATION_CREDENTIALS = "$env:LOCALAPPDATA\LanguageStudy\gcloud\application_default_credentials.json"`과 `$env:STUDY_FCM = '1'`을 설정한다. 데모 프로젝트와 에뮬레이터에서는 발송할 수 없다.

PC는 Firestore에 새 실습을 하나 이상 만든 전송 작업당 신호를 한 번 보낸다. Android 앱은 소유자와 동기화 대상을 확인한 뒤 주제를 구독한다. 신호를 받으면 화면 알림 없이 WorkManager에 동기화를 요청한다. 신호 전송이 실패해도 실습은 유지되고 앱 실행과 주기 동기화로 받을 수 있다.

**실제 발송을 확인할 때만** `backend`에서 `.\windows\Study.ps1 SendHint`를 실행한다. 새 실습을 만들거나 재전송하지 않고 구독자에게 신호 한 건을 보낸다. [FCM 응답의 메시지 ID](https://firebase.google.com/docs/cloud-messaging/send-topic-messages)가 있으면 FCM이 요청을 받았다는 뜻이다. 휴대폰이 실습을 받았는지는 Firestore에서 해당 문서의 `acked` 값을 확인한다. 이미 수신한 실습에서는 이 값이 바뀌지 않는다.

## 배포용 인증 정보

GitHub의 `firebase-distribution` 환경에 태그 `v*`만 허용하고 태그를 만들 수 있는 계정을 제한한다. 환경 Secret은 `FIREBASE_ANDROID_CONFIG_B64`(Android 설정 파일), `ANDROID_KEYSTORE_BASE64`(별칭 `language-study`인 키 저장소), `STORE_PASSWORD`, `TESTER_EMAIL`, `STUDY_OWNER_UID`다. 두 파일은 각각 Base64로 인코딩한다. 서명 키와 비밀번호의 원본은 별도 보관한다.

Google 인증은 [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)을 쓴다. `study-distribution` 풀의 `github` 공급자는 저장소와 소유자의 숫자 ID, release 이벤트, 태그, 환경, 배포 워크플로 경로를 모두 검사한다. 해당 저장소에만 `study-app-distribution` 서비스 계정의 `roles/iam.workloadIdentityUser`를 부여하고 계정에는 `roles/firebaseappdistro.admin`만 준다. PC 동기화 계정과 분리한다.

### 선택형 사용 분석

사용 분석을 제공하려면 GitHub의 `firebase-distribution` 환경에 `STUDY_POSTHOG_TOKEN`(PostHog 프로젝트 수집 토큰)과 `STUDY_POSTHOG_HOST`(`https://us.i.posthog.com`)를 등록한다. 수집 토큰은 배포 APK에 포함되므로 개인 API 키를 사용하지 않는다. 일반 빌드나 두 값이 올바르게 설정되지 않은 빌드에서는 분석을 사용할 수 없다.

사용 분석은 기본으로 꺼져 있으며 업데이트하면 기존 선택을 유지한다. **설정 → 사용 경험 개선 → 사용 분석 허용**을 켜고 [학습 흐름 확인 절차](../product/posthog.md)에 따라 한 실습 방문의 재생·뜻 노출·저장 결과를 대조한다. 오프라인 기록은 전송이 늦어질 수 있다. SDK를 바꿀 때는 실제 수신 속성과 전송 경로를 다시 확인한다.

## 개인 기기에 배포하기

GitHub에서 Release를 발행하면 초대한 테스터에게 앱이 전달된다. [배포 작업](../../.github/workflows/distribute.yml)은 테스트와 lint, Release 빌드 후 APK를 서명한다. 패키지와 버전, Firebase Android OAuth에 등록된 서명 지문을 대조한 뒤 지정한 테스터 한 명에게만 전달한다. 공개 릴리스에 APK를 첨부하지 않는다. 일반 푸시나 PR 머지만으로는 배포되지 않는다.

1. Firebase Console의 **Authentication → 사용자**에서 소유자 계정을 확인한다. GitHub 환경의 `STUDY_OWNER_UID`와 [운영 규칙 및 PC 서비스](#운영-pc-연결)에 같은 UID를 지정한다. 소유자가 지정되지 않은 빌드는 배포하지 않는다.
2. 현재 `main` 커밋에 `v0.1.0` 같은 새 태그를 만들고 릴리스를 발행한다. 초대받은 Google 계정으로 Firebase App Distribution에서 설치한다. 업데이트에는 같은 서명 키를 유지한다.
3. **학습 설정 → 자료와 학습 기록 → Google 로그인**을 누른다. 소유자 인증에 성공하면 실습과 학습 기록을 동기화한다. 이후 **동기화**를 눌러 다시 요청할 수 있다.

태그는 `v주.부.패치` 형식으로 각 숫자는 0~999이고 앞에 0을 덧붙이지 않는다. `versionCode`는 주 × 1,000,000 + 부 × 1,000 + 패치다. 더 높은 버전이 태그로 존재하거나 현재 main과 커밋이 다르면 배포하지 않는다. 실패한 릴리스를 재시도할 때는 해당 실행의 실패한 작업을 다시 실행한다.

### 오류와 의견 확인

개인 배포 작업은 `-PstudyDistribution=true`로 Release를 빌드한다. 이때만 Crashlytics 자동 보고와 App Distribution의 의견 작성 기능을 켠다. Analytics는 사용하지 않는다. 일반 빌드에서는 이 옵션을 생략한다. Google Play에 배포할 때는 전체 App Distribution SDK가 포함된 개인 배포판을 사용하지 않는다.

Firebase Console의 Crashlytics에서 버전별 크래시와 ANR을 확인한다. 자동 보고에는 예외 메시지가 포함될 수 있으므로 예외에 사용자 데이터나 인증 정보를 넣지 않는다. 앱이 별도로 보내는 비치명 오류에는 작업 종류와 오류 유형, 스택만 담는다. 같은 프로세스에서 반복되는 동일 유형은 한 번만 기록한다.

사용자가 보낸 의견은 App Distribution의 해당 릴리스에서 확인하거나 [PC 조회 도구](#앱에서-보낸-의견-조회)를 쓴다. 의견 작성에는 Firebase App Testers API가 필요하다. 앱의 학습 동기화와 테스터 로그인은 별개다.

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
