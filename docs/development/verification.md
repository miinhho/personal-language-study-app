# 변경한 기능에 맞는 테스트 고르기

기본 검사에는 개인 계정이나 실제 학습 기록이 필요 없다. [CI 설정](../../.github/workflows)에서 자동으로 실행하는 항목을 확인할 수 있다.

| 확인할 동작 | 실행 위치와 방법 |
|---|---|
| Android 저장, 화면 이동, 복습 | [Android 빌드 환경](../guide/start.md#android-앱-빌드)을 준비하고 android에서 `.\gradlew.bat testDebugUnitTest` 실행. API 35의 Robolectric으로 Room과 전송 대역을 사용한다. |
| Go의 생성, 발행, 복구 | [Go 환경](../operations/backend.md#빌드와-db-확인)을 준비하고 backend에서 `go test ./...` 실행. 경합을 점검할 때는 `-race`를 추가한다. |
| 표기, 의미와 후보 검색 | [파이프라인 테스트](../dictionary/build.md#테스트)와 [실제 자료 평가](../dictionary/build.md#실제-자료로-평가하기)를 구분한다. |
| 접근 규칙 | [Auth와 Firestore 규칙 검사](firebase.md#자동-검증)에는 Android나 Go가 필요 없다. |
| 생성 중단과 재시도 | [모의 시험](generation-tests.md)으로 호출 한도와 중복 발행 여부를 확인한다. |
| 실제 전송 | [왕복 시험](#생성-데이터로-왕복-확인)에서만 Android SDK, Go, 로컬 Firebase를 함께 구동한다. |

## Android 화면과 전환

통합 전에는 `android`에서 `.\gradlew.bat testDebugUnitTest lintDebug assembleRelease`를 실행한다. 로컬 Release APK에는 서명이 없다. 같은 작업 폴더에서 여러 Gradle 빌드를 동시에 실행하면 생성 파일이 충돌할 수 있다.

`android`에서 다음 명령을 실행해 실습 홈으로 돌아올 때 같은 데이터를 다시 읽는지 확인한다.

```powershell
.\gradlew.bat :app:testDebugUnitTest --tests '*NavigationTest.practiceRoundTrips' --tests '*ForegroundReadsTest'
```

`app/build/test-results/testDebugUnitTest/*NavigationTest.xml`의 표준 출력에서 단계별 학습 데이터 SELECT 횟수와 Compose 함수 실행 횟수를 확인한다. 실습 12편이 있는 홈에서 설정과 검색을 두 번씩 열고 돌아온다. 설정을 처음 열면 생성 계획과 읽지 않은 실습 수를 조회한다. 데이터가 그대로라면 설정과 검색을 다시 열어도 SELECT 횟수가 늘지 않아야 한다. 별도 Room 검사는 각 구독이 값을 돌려줄 때까지 기다려 이전 화면의 표시값과 실제 조회 결과를 구분한다.

Compose 기록에는 처음 구성할 때의 실행도 포함된다. 뒤로 가기로 홈을 다시 구성하는 경우와 검색어를 입력하는 동안 현재 화면을 재구성하는 경우를 구분한다. 이 숫자로 기기의 프레임 시간을 추정할 수는 없다.

1. `android`에서 `.\gradlew.bat :app:testDebugUnitTest --tests '*NavigationTest' --tests '*MotionTest'`를 실행한다. 검색 결과에서 해당 문장이 열리고, 대화 도중 설정에 다녀와도 읽던 위치가 유지돼야 한다. 모션은 테스트 시계로 진입과 복귀 도중의 화면 위치, 종료 시 남은 화면, 동작 줄이기를 확인한다.
2. Android Studio 또는 Prevue에서 `app/src/debug`의 변경 화면과 진입 화면을 함께 렌더링한다. [화면 동작](../product/screens.md)과 [화면 시안](../product/wireframes/preview.html)을 기준으로 영어·일본어, 밝은 화면·어두운 화면에서 빈 목록과 긴 원문을 비교한다. 좁은 폭과 큰 글자에서도 제목·표현 선택·주요 버튼이 겹치거나 잘리지 않는지 본다.
3. 상태 전달 경계를 바꿨다면 아래 명령으로 같은 빌드 변형의 변경 전후 보고서를 비교한다. `*-composables.txt`에서 변경한 화면과 자식 함수의 매개변수 및 재구성 생략 가능 여부를 찾고 `*-classes.txt`에서 관련 타입을 확인한다. 실제로 어떤 상태를 어디서 읽고 새 객체를 만드는지 코드와 대조한다.

```powershell
# android 디렉터리
.\gradlew.bat -PstudyComposeReports '-Pkotlin.incremental=false' :app:compileReleaseKotlin --rerun
Get-ChildItem app/build/reports/compose -Recurse -Filter '*.txt'
```

여러 빌드 변형이 같은 보고서 파일을 덮어쓰므로 한 번에 한 변형만 실행하고 비교할 파일은 따로 보관한다. 컴파일러 보고서는 최초 구성 비용이나 실제 재구성 횟수를 측정하지 않는다. 테스트 시계로도 기기의 입력 지연이나 프레임 누락은 알 수 없다. 실기기 확인이 필요할 때는 [기기 데이터 보존 절차](../operations/sync.md#동기화-대상과-기존-데이터)를 먼저 읽는다.

Android 로컬 테스트와 동기화 E2E는 같은 API 35 런타임을 사용한다. 첫 실행은 Gradle이 Maven Central에서 런타임을 받아 캐시하므로 네트워크가 필요하다. 오프라인 PC에 별도로 받은 JAR가 있으면 `ROBOLECTRIC_SDK_DIR`에 해당 파일이 있는 디렉터리를 지정한다. Robolectric 또는 테스트 API를 변경할 때는 `android/gradle/libs.versions.toml`의 `androidTestRuntime`도 함께 확인한다.

## PC와 Android 사이에서 실습 전달하기

### 생성 데이터로 왕복 확인

PC에서 보낸 실습을 Android가 수신하고 수집·복습 결과가 다시 PC에 도착하는지 확인한다. 일반 테스트의 대역으로 검증할 수 없는 SDK 인증, 직렬화, 구독 복구와 실제 ACK를 다룬다. [접근 규칙](firebase.md#자동-검증)은 별도로 확인한다.

[PC 실행 파일](../operations/backend.md#빌드와-db-확인), [Android 빌드 환경](../guide/start.md#android-앱-빌드), [Firebase CLI](firebase.md#로컬-실행-준비)를 준비한다. 포트 8080과 9099를 다른 작업에서 사용 중이면 기다린다. 아래 명령은 저장소 루트의 새 PowerShell에서 실행한다.

**입력을 하나 고른다.**

- 공유 계약으로 연결을 처음 확인할 때는 아래 명령으로 임시 사전을 만든다. 원본 사전과 모델이 필요 없다.
- 실제 발행한 실습을 검사할 때는 임시 사전 대신 아래 [발행 기록](#발행-기록-사용)이나 [부하 시험](#실제-사전과-장기-기록으로-부하-확인)에서 환경 변수를 먼저 설정한다.

```powershell
$env:STUDY_TEST_LEXICON = Join-Path $env:TEMP ("study-" + [guid]::NewGuid() + ".sqlite")
$env:PYTHONPATH = (Resolve-Path pipeline/src).Path
python -X utf8 pipeline/tests/relay_fixture.py $env:STUDY_TEST_LEXICON
if ($LASTEXITCODE) { throw '임시 사전 생성 실패' }
```

**왕복 시험을 실행한다.** [Go 실행 환경](../operations/backend.md#빌드와-db-확인)의 PATH와 CGO 설정을 같은 터미널에서 사용한다. `java -version`으로 Firebase가 쓸 JDK 25를 확인한다. Gradle이 쓸 JDK 21은 `JAVA_HOME`에 지정하고 Android SDK 위치는 [빌드 설정](../guide/start.md#android-앱-빌드)을 따른다.

```powershell
$env:CGO_ENABLED = '1'
Push-Location firebase
try {
    $test = 'go -C ../backend test -tags=e2e -count=1 -run TestEmulator ./internal/relay && ..\android\gradlew.bat -p ..\android -PstudyE2E :app:testDebugUnitTest'
    .\node_modules\.bin\firebase.cmd emulators:exec --project demo-study --only auth,firestore $test
    if ($LASTEXITCODE) { throw '전달 시험 실패' }
} finally {
    Pop-Location
}
```

공유 계약으로 시험했다면 이번에 만든 임시 파일만 삭제한다. 실제 사전으로 시험할 때는 보존한다. Go는 연결과 ACK가 끊긴 뒤 복구하는지 확인한다. Android는 수신 후 실습 수, 양 언어의 원문과 용례, 단어장 소속 변경, 평가와 전송 대기열을 검사한다. PC가 같은 기록을 다시 받아도 미열람 수와 학습 기록이 늘지 않아야 한다.

### 발행 기록 사용

기존 실습의 `outbox.payload`를 영어와 일본어 각각 한 편 이상 UTF-8 JSONL로 저장한다. 실습마다 한 줄씩 쓰고 ID가 겹치지 않도록 한다. 두 언어 모두 사전 용례와 구절을 포함해야 한다. 사용한 사전과 새 결과 디렉터리를 지정하고 위 왕복 시험을 실행한다.

```powershell
$env:STUDY_TEST_LEXICON = (Resolve-Path pipeline/data/lexicon.sqlite).Path
$env:STUDY_LIVE_FIXTURE = '1'
$env:STUDY_LIVE_FIXTURE_PATH = (Resolve-Path data/deliver.jsonl).Path
$env:STUDY_LIVE_RETURN_DIR = Join-Path $PWD ("data/round-" + [guid]::NewGuid())
```

영어는 하루 0편·상한 9편, 일본어는 하루 4편·상한 15편으로 설정한 뒤 영어만 다시 3편으로 변경한다. 결과 디렉터리의 `study.sqlite`에서 설정과 수집·평가, ACK 기록을 확인할 수 있다.

### 실제 사전과 장기 기록으로 부하 확인

합성 자료로 한 페이지를 넘는 전달과 730일 학습 이력을 점검한다. 모델을 호출하지 않는다. 아래 명령은 기존 내용이 다를 경우 `data/bulk45.jsonl`을 덮어쓰지 않는다. 준비 후 위 왕복 시험을 실행한다.

```powershell
$env:STUDY_TEST_LEXICON = (Resolve-Path pipeline/data/lexicon.sqlite).Path
$env:STUDY_LOOKUP_DB = $env:STUDY_TEST_LEXICON
$env:STUDY_BULK_TEST = '1'
go -C backend test -count=1 -run '^TestBulkPractices$' ./internal/importer
if ($LASTEXITCODE) { throw '부하 시험 자료 생성 실패' }
$env:STUDY_HISTORY_TEST = '1'
.\android\gradlew.bat -p android :app:testDebugUnitTest --tests '*HistoryLoadTest'
```

## 실기기에서 확인하기

[USB로 디버그 앱을 연결](../operations/sync.md#실기기에서-로컬-연결하기)한 뒤 바꾼 기능에 맞춰 확인한다.

| 기능 | 확인 방법 |
|---|---|
| 음성 재생 | 영어·일본어 오프라인 음성을 설치하고 반복, 중단, 재개를 들어 본다. TTS 엔진이 범위를 알려 주지 않으면 문장 처음부터 재개한다. |
| 표현 선택 | 단어와 구절이 겹치는 문장을 보낸다. 같은 자리를 눌러 단어와 구절을 각각 저장하고 단어장에서 뜻과 강조 범위를 비교한다. 후리가나를 켜고 꺼도 같은 단어가 선택되고 독음은 한자와 함께 줄바꿈돼야 한다. |
| 화면과 접근성 | 시스템·라이트·다크 설정이 언어 변경과 재시작 후에도 유지되는지 확인한다. 상태 표시줄, 표지, 말풍선, 선택 영역과 달력 숫자의 대비를 살핀다. 글자 확대와 TalkBack, 동작 줄이기를 켜고 선택 손잡이를 조작해 본다. |
| 기록 보존 | 오프라인에서 공부하고 앱을 백그라운드로 보낸 뒤 기기를 재부팅한다. 다시 연결하면 기록이 전송되고 시간대를 바꿔도 수집 날짜가 유지돼야 한다. |
| 생성 설정 | 언어별 수량을 바꾸고 PC와 동기화한다. 다음 날 계획에 새 값이 반영되는지 확인한다. |

개인 프로젝트에 연결할 때는 [계정 설정과 배포](../operations/deployment.md)를 따른다.

## 프로젝트 스킬 복원

PowerShell 7에서 저장소 루트의 [스킬 복원 스크립트](../../tools/restore-skills.ps1)를 실행하면 고정된 버전의 프로젝트 스킬 7개를 복원할 수 있다. 전역 설정은 바꾸지 않는다.

```powershell
pwsh -File .\tools\restore-skills.ps1
```
