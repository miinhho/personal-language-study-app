# Android 동기화

## 동기화 대상과 기존 데이터

첫 소유자 인증 후 실제 동기화를 시작할 때 Firebase 프로젝트와 UID를 Room DB에 함께 저장한다. 이후 두 값 중 하나라도 달라지면 수신과 전송을 모두 차단한다. 로컬 대화와 전송 대기는 유지된다. 설정에서 기존 프로젝트와 소유자를 확인한 뒤 같은 대상으로 다시 동기화한다. 새 대상에 기존 학습 기록을 자동 전송하지 않는다.

Room 스키마는 아직 배포하지 않은 개발 버전을 정리한 새 기준 버전 1이다. 설치 전에 연결된 각 기기에서 `adb shell pm list packages io.github.miinhho.study`로 기존 앱 설치 여부를 확인한다. 기존 개발 앱이나 DB가 있다면 먼저 해당 버전에서 학습 기록을 확인하고 보존 방법을 마련한다. 새 버전은 이전 개발 DB를 자동 삭제하거나 덮어쓰지 않으며, 호환되지 않는 DB는 열리지 않는다. 데이터를 확인하기 전 앱을 제거하거나 앱 데이터를 지우지 않는다.

## 새 실습 설정 다시 보내기

PC를 예전 백업으로 복원하면 이미 전송이 끝난 설정이 사라질 수 있다. 앱을 다시 설치하면 기기에 기본값이 표시되지만 PC에는 이전 설정이 남아 있을 수 있다. **동기화**만 눌러서는 전송이 끝난 설정을 다시 보내지 않는다.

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

[Firebase 자동 검증](../firebase/README.md#자동-검증)에서 `npm.cmd ci`와 규칙 검사를 마친 뒤 실행한다. Android Firebase SDK 통합 테스트는 빈 에뮬레이터를 실행하고 검사 후 종료한다. 실행 중인 PC 서비스가 같은 에뮬레이터를 사용하지 않아야 한다. 테스트가 PC 역할도 맡는다. 아래 PowerShell 예시는 새 터미널에서 저장소 루트를 기준으로 실행한다. Firebase CLI가 PATH에서 JDK 25를 찾고 Gradle은 JAVA_HOME의 JDK 21을 사용한다.

```powershell
Set-Location firebase
$env:Path = "$HOME\scoop\apps\temurin25-jdk\current\bin;$env:Path"
$env:JAVA_HOME = "$HOME\scoop\apps\temurin21-jdk\current"
$env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk"
$env:STUDY_SDK_TEST = "1"
$gradle = '..\android\gradlew.bat -p ..\android :app:testDebugUnitTest --rerun --max-workers=2 --tests *FirebaseEmulatorTest'
if ($env:STUDY_BULK_TEST -eq '1') {
    $gradle += ' --tests *HistoryLoadTest'
} elseif ($env:STUDY_PC_TEST -eq '1' -and $env:STUDY_LIVE_FIXTURE -ne '1') {
    $gradle += ' --tests *StudyRepositoryTest'
}
try {
    .\node_modules\.bin\firebase.cmd emulators:exec --project demo-study --only auth,firestore $gradle
    if ($LASTEXITCODE) { throw 'SDK 테스트 실패' }
} finally {
    Remove-Item Env:STUDY_SDK_TEST
}
```

`FirebaseEmulatorTest`는 공유 실습 예시를 사용한다. Robolectric에서 로컬 인증, Firestore 읽기, Room 저장, 실습 ACK, 열람·수집·복습 이벤트 업로드와 PC ACK 반영을 확인한다. 기본 실행은 로컬 관리용 REST API로 PC를 대신한다. 실제 Go 서비스와 연결하려면 [생성 자료 왕복 검증](../docs/verification.md#생성-데이터로-왕복-확인)을 따른다.

## 실기기에서 로컬 연결하기

1. [로컬 Firebase와 PC 서비스](../firebase/README.md#기기와-연결하기)를 시작한다.
2. USB 디버깅을 허용한 기기를 연결하고 `adb reverse tcp:9099 tcp:9099`, `adb reverse tcp:8080 tcp:8080`을 실행한다. WorkManager의 네트워크 연결 조건을 충족하도록 기기 네트워크를 켠다.
3. 디버그 앱(`io.github.miinhho.study.debug`)을 열고 설정의 동기화 상태를 확인한다. 이 빌드는 127.0.0.1에만 평문 연결을 허용하며 Auth 에뮬레이터에서만 `study-owner`로 인증한다. FCM 자동 등록은 꺼져 있다.
4. PC에서 실습을 전달하고, 앱에서 한 번 더 동기화하여 수신한다. PC 연결을 끊고 대화를 연 뒤 표현을 저장한다. 앱을 재시작해도 자료와 수집 항목이 남아 있어야 한다.
5. 연결을 복원하고 동기화한다. PC에서 해당 이벤트를 저장한 뒤 앱을 다시 동기화해 전송 대기열에서 제거한다. 재시도 시에도 실습과 활동 수가 늘면 안 된다.
6. 확인이 끝나면 `adb reverse --remove tcp:9099`와 `adb reverse --remove tcp:8080`으로 이번에 연결한 포트를 해제한다.

## 운영 연결을 준비할 때

릴리스 앱은 설정이 비어 있으면 로컬 학습만 제공한다. [Google 로그인 설정](https://firebase.google.com/docs/auth/android/google-signin)에 따라 패키지 `io.github.miinhho.study`와 출시용 서명 인증서 지문을 등록하고 Google 로그인을 활성화한다. 갱신한 Android 설정을 `firebase/google-services.json`에 저장한다. 설정 파일과 생성된 `android/app/src/release/res/values/firebase.xml`은 Git에서 제외된다. Android 앱에는 서비스 계정 키를 넣지 않는다.

1. 소유자 UID를 모른다면 저장소 루트에서 `.\android\configure-firebase.ps1`을 실행하고 서명한 릴리스 앱을 빌드해 설치한다. UID를 이미 안다면 3단계로 이동한다.
2. 학습 설정에서 동기화를 눌러 개인 Google 계정으로 로그인한다. 앱이 표시한 UID를 복사하고 Firebase Authentication의 사용자 목록에서 계정과 UID를 대조한다. 이 단계에서는 UID를 확인한 뒤 로그아웃하며 앱을 종료하면 화면에 표시한 UID는 사라진다. 소유자를 자동으로 지정하거나 학습 기록을 전송하지 않는다.
3. 저장소 루트에서 `.\android\configure-firebase.ps1 -OwnerUid '확인한 UID'`를 실행한다. [운영 규칙과 PC 서비스](../firebase/README.md#운영-pc-연결)의 소유자도 같은 UID로 제한한다.
4. 같은 키로 릴리스 앱을 다시 빌드해 설치하고 설정에서 소유자 계정으로 로그인한다. 다른 계정으로 로그인하면 동기화하지 않는다.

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
