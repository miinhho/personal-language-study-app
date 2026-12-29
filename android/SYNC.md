# Android 동기화

## 동기화 대상과 기존 데이터

첫 소유자 인증 후 실제 동기화를 시작할 때 Firebase 프로젝트와 UID를 Room DB에 함께 저장한다. 이후 두 값 중 하나라도 달라지면 수신과 전송을 모두 차단한다. 로컬 대화와 전송 대기는 유지된다. 설정에서 기존 프로젝트와 소유자를 확인한 뒤 같은 대상으로 다시 동기화한다. 새 대상에 기존 학습 기록을 자동 전송하지 않는다.

Room 버전 2는 기존 진행도에 완료 시각을 추가한다. 이전에 열어 본 실습도 직접 완료할 때까지 할 실습으로 남는다. 앱을 삭제하지 않고 업데이트한다. 새 완료 이벤트를 처리할 수 있도록 PC 백엔드를 먼저 교체한다.

## 기기를 바꿀 때

1. 이전 기기에서 PC를 켠 상태로 **학습 설정 → 자료와 학습 기록 → 동기화**를 누른다. PC 수신 대기나 오류가 남아 있다면 해소한 뒤 기존 기기에서 학습을 중단한다. 새 기기에서 결과를 확인할 때까지 기존 앱은 지우지 않는다.
2. 새 기기에서 같은 Google 계정으로 로그인한다. **실습을 열거나 설정을 전송하기 전에** 같은 화면에서 **PC에서 복원 → 복원 요청**을 누른다. 이미 자동 수신한 실습은 그대로 둬도 된다.
3. PC에서 평소처럼 학습 서비스를 실행한다. 앱이 응답을 기다리는 동안 네트워크가 끊겨도 다음 동기화에서 이어 받는다. PC 응답이 늦으면 동기화를 눌러 다시 확인할 수 있다. 대기 중에는 요청을 취소할 수 있고, 이 기기에 학습 기록을 만들면 요청은 취소된다.
4. 복원 후 영어와 일본어의 실습, 저장함, 단어장과 복습 일정, 학습 기록, 새 실습 설정을 확인한다. 이후 한 기기에서만 학습한다.

**어디까지 돌아오나?** PC가 보관한 실습과 수신한 이벤트가 기준이다. PC에 도착하지 않은 마지막 기록, 테마·재생 속도 같은 기기 환경, 인증 정보는 가져오지 않는다. 기존 학습 기록이 있는 기기에는 덮어쓰거나 합치지 않는다. PC가 비어 있거나 오래된 백업을 사용 중이면 먼저 [PC 복구 절차](../backend/RECOVERY.md)를 확인한다.

**복원할 수 없다고 표시되면** 이전 기기에서 전송이 끝났는지, PC가 최신 서비스와 동일한 계정의 DB를 쓰는지 점검한다. 요청이 만료됐다면 취소한 뒤 다시 요청한다. 독립적으로 학습한 여러 기기의 단어 ID나 폴더가 충돌하면 복원 전체가 취소된다. 이때 원본을 삭제하지 않는다. 순서 번호가 없는 과거 앱에서 기기 시각을 되돌렸거나 같은 시각에 여러 번 변경한 값은 당시 순서를 확정할 수 없다.

Room v3은 복원 단계와 새로 기록한 이벤트의 순서를 저장한다. 기존 기기의 v1·v2 DB는 앱 업데이트 시 그대로 이전한다. 평소 업데이트에는 복원 요청이 필요 없다.

## 새 실습 설정 다시 보내기

PC를 예전 백업으로 복원하면 이미 전송이 끝난 설정이 사라질 수 있다. 앱을 다시 설치하고 복원을 건너뛰면 기기에 기본값이 표시되지만 PC에는 이전 설정이 남아 있을 수 있다. **동기화**만 눌러서는 전송이 끝난 설정을 다시 보내지 않는다.

1. **학습 설정 → 새 실습**에서 영어 또는 일본어를 누른다.
2. 하루 생성 목표와 새 실습 한도를 확인한다. 이 기기에 표시된 값을 PC에도 적용하려면 **다시 보내기**를 누른다. 값이 다르면 원하는 값으로 고친 뒤 **저장**한다. 하루 목표를 0편으로 두면 생성을 일시정지한다.
3. 다른 언어도 복구하려면 같은 절차를 반복한다. 오프라인에서도 요청이 기기에 저장된다. 연결이 복구되면 **동기화**를 눌러 전송할 수 있다.

다시 보낸 날의 다음 날부터 PC가 동기화 후 처음 세우는 계획에 반영한다. 이미 확정한 계획은 바뀌지 않는다. 새 실습이 한도에 가까우면 목표보다 적게 생성할 수 있다.

## PC에서 확인하기

먼저 [Android 빌드 환경](../README.md#android-앱-빌드)을 준비한다.

### 로컬 저장과 재시도

외부 서비스 없이 재시도만 확인하려면 `android` 폴더에서 실행한다.

```powershell
.\gradlew.bat testDebugUnitTest --tests '*ExchangeTest'
```

`ExchangeTest`는 [공유 실습 예시](../contracts/practice.json)를 Room에 저장한 직후 ACK 전송에 실패하거나 이벤트 전송 직후 응답을 잃는 상황을 재현한다. 첫 페이지에 잘못된 자료나 미확인 이벤트가 가득해도 다음 페이지로 진행하는지 검사한다.

### Firebase SDK 실행

실제 SDK로 송수신을 확인할 때는 [PC와 Android 왕복 시험](../docs/verification.md#생성-데이터로-왕복-확인)을 실행한다. `src/e2e`는 이때만 포함된다. 기본 JVM 테스트는 Firebase, PC 서비스, 개인 학습 자료 없이 실행된다.

## 실기기에서 로컬 연결하기

1. [로컬 Firebase와 PC 서비스](../firebase/README.md#기기와-연결하기)를 시작한다.
2. USB 디버깅을 허용한 기기를 연결하고 `adb reverse tcp:9099 tcp:9099`, `adb reverse tcp:8080 tcp:8080`을 실행한다. WorkManager의 네트워크 연결 조건을 충족하도록 기기 네트워크를 켠다.
3. 디버그 앱(`io.github.miinhho.study.debug`)을 열고 설정의 동기화 상태를 확인한다. 이 빌드는 127.0.0.1에만 평문 연결을 허용하며 Auth 에뮬레이터에서만 `study-owner`로 인증한다. FCM 자동 등록은 꺼져 있다.
4. PC에서 실습을 전달하고, 앱에서 한 번 더 동기화하여 수신한다. PC 연결을 끊고 대화를 연 뒤 표현을 저장한다. 앱을 재시작해도 자료와 수집 항목이 남아 있어야 한다.
5. 연결을 복원하고 동기화한다. PC에서 해당 이벤트를 저장한 뒤 앱을 다시 동기화해 전송 대기열에서 제거한다. 재시도 시에도 실습과 활동 수가 늘면 안 된다.
6. 확인이 끝나면 `adb reverse --remove tcp:9099`와 `adb reverse --remove tcp:8080`으로 이번에 연결한 포트를 해제한다.

## 개인 기기에 배포하기

GitHub에서 현재 `main` 커밋으로 `v0.1.0` 같은 새 태그를 만들고 Release를 발행한다. [배포 작업](../.github/workflows/distribute.yml)은 테스트와 lint, Release 빌드 후 APK를 서명한다. 패키지와 버전, Firebase Android OAuth에 등록된 서명 지문을 대조한 뒤 지정한 테스터 한 명에게만 전달한다. 공개 릴리스에 APK를 첨부하지 않는다. 일반 푸시나 PR 머지만으로는 배포되지 않는다.

1. Firebase Console의 **Authentication → 사용자**에서 소유자 계정을 확인한다. GitHub 환경의 `STUDY_OWNER_UID`와 [운영 규칙 및 PC 서비스](../firebase/README.md#운영-pc-연결)에 같은 UID를 지정한다. 소유자가 지정되지 않은 빌드는 배포하지 않는다.
2. 새 버전의 릴리스를 발행하고 초대받은 Google 계정으로 Firebase App Distribution에서 설치한다. 업데이트에는 같은 서명 키를 유지한다.
3. **학습 설정 → 자료와 학습 기록 → Google 로그인**을 누른다. 소유자 인증에 성공하면 실습과 학습 기록을 동기화한다. 이후 **동기화**를 눌러 다시 요청할 수 있다.

태그는 `v주.부.패치` 형식으로 각 숫자는 0~999이고 앞에 0을 덧붙이지 않는다. `versionCode`는 주 × 1,000,000 + 부 × 1,000 + 패치다. 더 높은 버전이 태그로 존재하거나 현재 main과 커밋이 다르면 배포하지 않는다. 실패한 릴리스를 재시도할 때는 해당 실행의 실패한 작업을 다시 실행한다.

### 오류와 의견 확인

개인 배포 작업은 `-PstudyDistribution=true`로 Release를 빌드한다. 이때만 Crashlytics 자동 보고와 App Distribution의 의견 작성 기능을 켠다. Analytics는 사용하지 않는다. 일반 빌드에서는 이 옵션을 생략한다. Google Play에 배포할 때는 전체 App Distribution SDK가 포함된 개인 배포판을 사용하지 않는다.

Firebase Console의 Crashlytics에서 버전별 크래시와 ANR을 확인한다. 자동 보고에는 예외 메시지가 포함될 수 있으므로 예외에 사용자 데이터나 인증 정보를 넣지 않는다. 앱이 별도로 보내는 비치명 오류에는 작업 종류와 오류 유형, 스택만 담는다. 같은 프로세스에서 반복되는 동일 유형은 한 번만 기록한다.

사용자가 보낸 의견은 App Distribution의 해당 릴리스에서 확인하거나 [PC 조회 도구](../firebase/README.md)를 쓴다. 의견 작성에는 Firebase App Testers API가 필요하다. 앱의 학습 동기화와 테스터 로그인은 별개다.

### 배포 환경을 복구할 때

GitHub의 `firebase-distribution` 환경에 태그 `v*`만 허용하고 태그를 만들 수 있는 계정을 제한한다. 환경 Secret은 `FIREBASE_ANDROID_CONFIG_B64`(Android 설정 파일), `ANDROID_KEYSTORE_BASE64`(별칭 `language-study`인 키 저장소), `STORE_PASSWORD`, `TESTER_EMAIL`, `STUDY_OWNER_UID`다. 두 파일은 각각 Base64로 인코딩한다. 서명 키와 비밀번호의 원본은 별도 보관한다.

Google 인증은 [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)을 쓴다. `study-distribution` 풀의 `github` 공급자는 저장소와 소유자의 숫자 ID, release 이벤트, 태그, 환경, 배포 워크플로 경로를 모두 검사한다. 해당 저장소에만 `study-app-distribution` 서비스 계정의 `roles/iam.workloadIdentityUser`를 부여하고 계정에는 `roles/firebaseappdistro.admin`만 준다. PC 동기화 계정과 분리한다.

## 운영 연결을 준비할 때

릴리스 앱은 설정이 비어 있으면 로컬 학습만 제공한다. [Google 로그인 설정](https://firebase.google.com/docs/auth/android/google-signin)에 따라 패키지 `io.github.miinhho.study`와 출시용 서명 인증서 지문을 등록하고 Google 로그인을 활성화한다. 갱신한 Android 설정을 `firebase/google-services.json`에 저장한다. 설정 파일과 생성된 `android/app/src/release/res/values/firebase.xml`은 Git에서 제외된다. Android 앱에는 서비스 계정 키를 넣지 않는다.

로컬에서 운영용 앱을 빌드할 때는 저장소 루트에서 `.\android\configure-firebase.ps1 -OwnerUid '확인한 UID'`를 실행한 후 등록한 키로 서명한다. 앱은 로그인한 계정과 등록한 소유자가 일치할 때만 동기화한다.

[릴리스 설정](app/src/main/res/values/sync.xml)에 사용하는 값은 다음과 같다.

| 리소스 | 값 |
|---|---|
| `study_project_id` | Firebase 프로젝트 ID |
| `study_app_id` | Firebase에 등록한 Android 앱의 Google 앱 ID |
| `study_api_key` | Android 앱의 API 키 |
| `study_sender_id` | 클라우드 메시징 발신자 ID(프로젝트 번호) |
| `study_web_client_id` | 웹 애플리케이션 OAuth 클라이언트 ID |
| `study_owner_uid` | 소유자 Firebase Auth UID |

운영 앱은 소유자 인증 후 [동기화 신호](../firebase/README.md#운영-pc-연결)를 구독한다. WorkManager는 약 한 시간마다 누락된 변경을 복구하며 실패하면 재시도 간격을 늘린다. [PC 저장 확인](../contracts/README.md#수신-확인과-재전송)이 도착할 때까지 이벤트를 Room 전송 대기열에 보관한다.
