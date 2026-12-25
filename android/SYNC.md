# Android 동기화

## PC에서 확인하기

저장소 루트에서 실행한다. [Firebase 규칙과 인증 테스트](../firebase/)에 필요한 환경은 해당 문서를 따른다. Android 테스트에는 JDK 21과 Android SDK를 사용한다.

```powershell
npm --prefix firebase ci
npm --prefix firebase test
Set-Location android
.\gradlew.bat testDebugUnitTest --tests '*ExchangeTest'
```

`ExchangeTest`는 [공유 실습 예시](../contracts/practice.json)를 Room에 저장한 직후 ACK 전송에 실패하거나 이벤트 전송 직후 응답을 잃는 상황을 재현한다. 첫 페이지에 잘못된 자료나 미확인 이벤트가 가득해도 다음 페이지로 진행하는지 검사한다.

Android Firebase SDK 통합 테스트는 별도의 빈 로컬 에뮬레이터를 사용하고 종료한다. 실행 중인 PC 서비스가 같은 에뮬레이터를 사용하지 않아야 한다. 테스트가 PC 역할도 맡는다. 아래 PowerShell 예시는 새 터미널에서 저장소 루트를 기준으로 실행한다. Firebase CLI가 PATH에서 JDK 25를 찾고 Gradle은 JAVA_HOME의 JDK 21을 사용한다.

```powershell
Set-Location firebase
$env:Path = "$HOME\scoop\apps\temurin25-jdk\current\bin;$env:Path"
$env:JAVA_HOME = "$HOME\scoop\apps\temurin21-jdk\current"
$env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk"
$env:STUDY_SDK_TEST = "1"
try {
    .\node_modules\.bin\firebase.cmd emulators:exec --project demo-study --only auth,firestore '..\android\gradlew.bat -p ..\android :app:testDebugUnitTest --rerun --max-workers=2 --tests *FirebaseEmulatorTest'
} finally {
    Remove-Item Env:STUDY_SDK_TEST
}
```

`FirebaseEmulatorTest`는 기본적으로 공유 예시를 사용한다. Robolectric에서 로컬 인증, Firestore 읽기, Room 저장, 실습 ACK, 열람·수집·복습 이벤트 업로드와 PC ACK 반영을 확인한다. `STUDY_PC_TEST=1`일 때만 저장소 루트의 `data/generated-practice.json`과 `data/generated-ja.json`을 읽고 Room 테스트의 합성 이벤트 파일을 갱신한다.

기본 실행은 Firestore의 로컬 관리용 REST API로 PC를 대신한다. [실제 사전과 영어·일본어 실습](../docs/verification.md)을 준비하고 [Go 서비스](../backend/README.md)를 빌드했다면 위 명령을 실행하기 전에 `$env:STUDY_PC_TEST = "1"`을 설정한다. 이 경우 테스트가 `backend/bin/study.exe`를 실행해 임시 SQLite로 실습을 가져오고 두 번 동기화한 뒤 두 언어의 미열람 재고가 각각 1에서 0으로 바뀌는지 검사한다. 실행 후 `Remove-Item Env:STUDY_PC_TEST`로 해제한다.

## 실기기에서 로컬 연결하기

1. PC에서 `npm --prefix firebase start`로 `demo-study`의 Auth, Firestore를 실행하고 PC 서비스도 같은 로컬 프로젝트로 시작한다.
2. USB 디버깅을 허용한 기기를 연결하고 `adb reverse tcp:9099 tcp:9099`, `adb reverse tcp:8080 tcp:8080`을 실행한다. WorkManager의 네트워크 연결 조건을 충족하도록 기기 네트워크를 켠다.
3. 디버그 앱(`io.github.miinhho.study.debug`)을 열고 설정의 동기화 상태를 확인한다. 이 빌드는 127.0.0.1에만 평문 연결을 허용하며 Auth 에뮬레이터에서만 `study-owner`로 인증한다. FCM 자동 등록은 꺼져 있다.
4. PC에서 실습을 전달하고, 앱에서 한 번 더 동기화하여 수신한다. PC 연결을 끊고 대화를 연 뒤 표현을 저장한다. 앱을 재시작해도 자료와 수집 항목이 남아 있어야 한다.
5. 연결을 복원하고 동기화한다. PC에서 해당 이벤트를 저장한 뒤 앱을 다시 동기화해 전송 대기열에서 제거한다. 재시도 시에도 실습과 활동 수가 늘면 안 된다.
6. 확인이 끝나면 `adb reverse --remove tcp:9099`와 `adb reverse --remove tcp:8080`으로 이번에 연결한 포트를 해제한다.

## 운영 연결을 준비할 때

릴리스 앱은 설정이 비어 있으면 로컬 학습만 제공한다. [Google 로그인 설정](https://firebase.google.com/docs/auth/android/google-signin)에 따라 패키지 `io.github.miinhho.study`와 출시용 서명 인증서 지문을 등록하고 Google 로그인을 활성화한다. 갱신한 Android 설정을 `firebase/google-services.json`에 저장한다. 설정 파일과 생성된 `android/app/src/release/res/values/firebase.xml`은 Git에서 제외된다. Android 앱에는 서비스 계정 키를 넣지 않는다.

1. 소유자 UID를 모른다면 저장소 루트에서 `.\android\configure-firebase.ps1`을 실행하고 서명한 릴리스 앱을 빌드해 설치한다. UID를 이미 안다면 3단계로 이동한다.
2. 학습 설정에서 동기화를 눌러 개인 Google 계정으로 로그인한다. 앱이 표시한 UID를 복사하고 Firebase Authentication의 사용자 목록에서 계정과 UID를 대조한다. 이 단계에서는 UID를 확인한 뒤 로그아웃하며 앱을 종료하면 화면에 표시한 UID는 사라진다. 소유자를 자동으로 지정하거나 학습 기록을 전송하지 않는다.
3. 저장소 루트에서 `.\android\configure-firebase.ps1 -OwnerUid '확인한 UID'`를 실행한다. 운영 Firestore 규칙과 PC 서비스의 소유자도 같은 UID로 제한한다. 로컬 테스트용 `study-owner`는 변경하지 않는다.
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

운영 앱은 소유자 인증 후 FCM의 `sync` 주제를 구독한다. 누구나 구독할 수 있으므로 알림용 데이터 메시지에는 동기화 신호만 보내고 개인 정보와 학습 자료는 포함하지 않는다. 수신 시점과 앱 시작 시 WorkManager가 동기화를 예약하고, 약 한 시간마다 누락된 변경을 복구한다. 전송에 실패하면 재시도 간격을 늘린다. Firestore에 이벤트를 올린 뒤에도 PC 저장 확인을 받기 전까지 Room 전송 대기열에 보관한다.
