# 로컬 검증과 실기기 전환

## PC에서 다시 확인하기

변경한 경계에 맞는 검사를 고른다. 일반 검사는 실습을 생성하거나 운영 계정에 연결하지 않는다.

| 확인할 동작 | 실행 위치와 방법 |
|---|---|
| Android 저장, 화면 이동, 복습 | [Android 빌드 환경](../README.md#android-앱-빌드)을 준비하고 android에서 `.\gradlew.bat testDebugUnitTest` 실행. API 35의 Robolectric으로 Room과 전송 대역을 사용한다. |
| Go의 생성, 발행, 복구 | [Go 환경](../backend/README.md#빌드와-db-확인)을 준비하고 backend에서 `go test ./...` 실행. 경합을 점검할 때는 `-race`를 추가한다. |
| 표기, 의미와 후보 검색 | [파이프라인 테스트](../pipeline/README.md#테스트)와 [실제 자료 평가](../pipeline/README.md#실제-자료로-평가하기)를 구분한다. |
| 접근 규칙 | [Auth와 Firestore 규칙 검사](../firebase/README.md#자동-검증)에는 Android나 Go가 필요 없다. |
| 실제 전송 | [왕복 시험](#생성-데이터로-왕복-확인)에서만 Android SDK, Go, 로컬 Firebase를 함께 구동한다. |

### Android 화면과 전환

실습 홈 왕복 비용은 `android`에서 다음 명령으로 확인한다.

```powershell
.\gradlew.bat :app:testDebugUnitTest --tests '*NavigationTest.practiceRoundTrips' --tests '*ForegroundReadsTest'
```

`app/build/test-results/testDebugUnitTest/*NavigationTest.xml`의 표준 출력에서 단계별 학습 데이터 SELECT 횟수와 Compose 함수 실행 횟수를 확인한다. 실습 12편이 있는 홈에서 설정과 검색을 두 번씩 열고 돌아온다. 첫 설정의 생성 계획과 미열람 집계를 제외하면 변경 없는 왕복에서 추가 조회가 없어야 한다. 별도 Room 검사는 각 구독이 값을 돌려줄 때까지 기다려 이전 화면의 표시값과 실제 조회 결과를 구분한다.

Compose 기록에는 처음 구성할 때의 실행도 포함된다. 뒤로 가기로 홈을 다시 구성하는 경우와 검색어를 입력하는 동안 현재 화면을 재구성하는 경우를 구분한다. 이 숫자로 기기의 프레임 시간을 추정할 수는 없다.

1. `android`에서 `.\gradlew.bat :app:testDebugUnitTest --tests '*NavigationTest' --tests '*MotionTest'`를 실행한다. 검색 결과에서 해당 문장이 열리고, 대화 도중 설정에 다녀와도 읽던 위치가 유지돼야 한다. 모션은 테스트 시계로 진입과 복귀 도중의 화면 위치, 종료 시 남은 화면, 동작 줄이기를 확인한다.
2. Android Studio 또는 Prevue에서 `app/src/debug`의 변경 화면과 진입 화면을 함께 렌더링한다. [화면 동작](screens.md)과 [시안 03.5](wireframes/preview.html)를 기준으로 영어·일본어, 밝은 화면·어두운 화면에서 빈 목록과 긴 원문을 비교한다. 좁은 폭과 큰 글자에서도 제목·표현 선택·주요 버튼이 겹치거나 잘리지 않는지 본다.
3. 상태 전달 경계를 바꿨다면 아래 명령으로 같은 빌드 변형의 변경 전후 보고서를 비교한다. `*-composables.txt`에서 변경한 화면과 자식 함수의 매개변수 및 재구성 생략 가능 여부를 찾고 `*-classes.txt`에서 관련 타입을 확인한다. 실제로 어떤 상태를 어디서 읽고 새 객체를 만드는지 코드와 대조한다.

```powershell
# android 디렉터리
.\gradlew.bat -PstudyComposeReports '-Pkotlin.incremental=false' :app:compileReleaseKotlin --rerun
Get-ChildItem app/build/reports/compose -Recurse -Filter '*.txt'
```

여러 빌드 변형이 같은 보고서 파일을 덮어쓰므로 한 번에 한 변형만 실행하고 비교할 파일은 따로 보관한다. 컴파일러 보고서는 최초 구성 비용이나 실제 재구성 횟수를 측정하지 않는다. 테스트 시계로도 기기의 입력 지연이나 프레임 누락은 알 수 없다. 실기기 확인이 필요할 때는 [기기 데이터 보존 절차](../android/SYNC.md#동기화-대상과-기존-데이터)를 먼저 읽는다.

Android 로컬 테스트와 동기화 E2E는 같은 API 35 런타임을 사용한다. 첫 실행은 Gradle이 Maven Central에서 런타임을 받아 캐시하므로 네트워크가 필요하다. 오프라인 PC에 별도로 받은 JAR가 있으면 `ROBOLECTRIC_SDK_DIR`에 해당 파일이 있는 디렉터리를 지정한다. Robolectric 또는 테스트 API를 변경할 때는 `android/gradle/libs.versions.toml`의 `androidTestRuntime`도 함께 확인한다.

## PC 재고와 생성 품질

### 중단 복구와 재고 유지

`backend`에서 모의 어댑터로 장기 수요와 장애를 재현한다. 모델의 응답 시간과 생성 품질은 [실제 생성 시험](#실제-생성-품질과-비용-확인)에서 별도로 측정한다.

```powershell
$env:STUDY_SOAK_TEST = '1'
try {
    go test -count=1 -v ./cmd/server -run '^TestStockMaintenanceSoak$'
} finally {
    Remove-Item Env:STUDY_SOAK_TEST
}
```

- 기본값으로 미열람 20편에서 시작하면 오늘 계획은 한 편이다. 생성 후 실습을 여러 편 열고 같은 날 다시 실행해도 계획과 발행 편수가 늘어나지 않는지 확인한다. 미열람 21편에서 시작하면 당일 계획은 0편이다.
- Android에서 한 언어의 하루 수량을 0으로 바꾸고 동기화한다. 변경일의 계획은 유지되고 다음 날부터 해당 언어의 생성만 멈추는지 확인한다. 설정이 늦게 도착하거나 재전송돼도 이미 세운 계획은 유지돼야 한다.
- 초안 저장 직후 심사 연결을 끊고 같은 날 같은 DB에서 재개한다. 새 초안을 쓰지 않고 기존 원고를 심사해야 한다. 교정본을 확정한 뒤 전송 대기열 저장에 실패하면 발행 수가 그대로여야 한다. 재개 후 추가 호출 없이 교정본과 전송 대기 항목이 한 번씩만 저장되는지 확인한다.
- 사전과 맞지 않는 초안에 원본 승인 응답을 주거나 교정본에 틀린 원문 범위를 넣는다. 어느 쪽도 발행되면 안 된다.
- 3편 계획에서 첫 초안의 심사에만 두 번 연속 잘못된 JSON을 반환한다. 나머지 두 편을 먼저 발행한 뒤 첫 과제의 대체 원고가 발행되면 작성 4회와 심사 5회로 [기본 한도](../backend/README.md#호출-한도와-중단-복구)를 모두 쓴다. 같은 날 재시작해도 중복 발행이나 추가 호출이 없어야 한다.
- 한도를 충분히 높이고 같은 과제의 첫 원고와 대체 원고를 모두 반려한다. 해당 과제는 미발행으로 남고 재시작해도 세 번째 원고를 요청하지 않아야 한다.
- 일일 호출이 한 번만 남으면 새 원고를 작성하지 않아야 한다. 저장된 초안의 심사 기회가 남아 있다면 마지막 한 번으로 심사를 마칠 수 있어야 한다.
- 여러 날 중단했다가 재개해도 누락일의 몫을 더하지 않는지 확인한다. 언어별로 계획 대비 발행 비율과 학습 요청 중 바로 제공한 비율을 구분한다. 일일 계획을 전부 발행해도 수요가 더 많으면 재고가 소진될 수 있다.

### 실제 생성 품질과 비용 확인

[모의 어댑터 시험](#중단-복구와-재고-유지)과 보관한 응답으로 재현할 수 없는 문제만 실제 모델로 확인한다. 이 단계는 계정 사용량을 소모한다. [PC 서비스](../backend/README.md#codex로-매일-실습-생성)에서 Luna에 보낼 자료와 허용할 호출 수를 먼저 정한다. 한 편의 작성과 심사를 확인하려면 새 검증용 DB에서 한 언어만 골라 `-daily-calls 2`를 지정한다. 기본 계획 3편 중 1편만 발행하면 명령은 미완료로 끝난다. 원인이 드러나면 추가 호출을 멈춘다.

언어별로 실행 파일의 커밋, 사전 버전, 시작 미열람 수, 하루 수량, 미열람 상한과 호출 한도를 기록한다.

1. 최근 실습과의 반복을 확인하려면 이전 대화가 있는 검증용 DB를 사용한다. 생성 중 파일 가져오기는 중지한다. `-check` 결과를 남기고 같은 DB에서 실행 전후 `practices`의 언어별 ID를 비교해 새로 발행한 편수를 센다. `daily_plans`에서 해당 날짜의 과제 수와 발행 수(`published`)를 대조한다. `-check`의 미열람 수는 열어 본 만큼 줄어든다.
2. `generation_history`에서 같은 `run_id`의 작성 응답(`producer`)과 독립 심사(`reviewer`)를 연결한다. 원본 승인, 교정, 반려, 잘못된 응답과 중단을 구분한다. 발행 기록(`published_scene`)의 `practiceId`로 실습을 찾아 교정한 내용이 실제로 저장됐는지 확인한다. 대체 원고는 별도 시도로 센다.
3. `-daily`와 `-maintain`에서 사용한 일일 호출 수를 같은 DB, 언어, PC 현지 날짜별로 집계한다. 파일 가져오기 심사는 별도로 기록한다. 실패한 호출까지 합한 횟수를 실제 발행 편수로 나눠 한 편당 호출 수를 계산한다. 발행이 없으면 총호출 수와 실패 사유를 기록한다. 금액이나 토큰 사용량은 계정의 사용 기록에서 확인한다.
4. 발행 결과에서 순서대로 표본을 확보하고 승인 여부와 수정 이력을 숨긴다. 원문만 보고 화자별 의도, 앞서 공유한 사실, 새로 알게 된 정보와 대화의 결과를 적는다. 이후 제목·상황과 각 번역을 대조한다. 주체, 시점, 긍정과 부정, 일본어 독음, 사전 뜻과 구절 경계를 확인한다. 뜻이 달라지는 오류와 표현 취향을 구분한다.
5. 거절된 원고도 따로 검토해 유효한 대화가 탈락한 이유를 찾는다. 수정 전후의 같은 발화를 비교하고, 오류를 고친 뒤에는 재현에 쓴 대화와 새로 생성한 표본을 따로 평가한다. 직전 발행본과 첫 화자, 학습자 역할, 첫 발화의 목적을 비교한다. 수정할 때는 같은 원고에서 지적과 무관한 발화가 유지되는지 확인한다. 인용문 속 청자와 대화 참여자를 혼동한 경우, 분류 불일치를 편집으로 처리한 경우를 각각 기록한다.

### 일주일 연속 발행 시험

**실제 모델 사용량이 큰 선택 시험이다.** 42편을 모두 발행하려면 실패가 없어도 작성과 심사에 최소 84회 호출이 필요하다. 기본 테스트와 CI에서는 건너뛴다. 여러 날의 실제 생성 품질을 측정하기로 결정한 경우에만 [Codex 연결](../backend/README.md#codex로-매일-실습-생성)을 준비한 터미널에서 사전과 어댑터 경로를 확인하고 `backend`에서 실행한다.

```powershell
$env:STUDY_LIVE_LEXICON = (Resolve-Path ..\pipeline\data\lexicon.sqlite).Path
$env:STUDY_LIVE_ADAPTER = $adapter
$week = Join-Path (Split-Path $PWD) ("data\week-" + [guid]::NewGuid())
go test -v -count=1 -timeout 3h -run '^TestLivePublicationWeek$' ./cmd/server -args -live-week $week
```

시험 시계로 일주일을 진행하며 영어와 일본어를 각각 하루 3편씩 발행한다. 언어별 DB는 매일 다시 열고 실습은 계속 미열람 상태로 둔다. 7일째에는 각 21편이어야 한다. 매일 두 번째 실행은 ACP를 호출하거나 호출 예산을 줄여서는 안 된다. 새 시험에는 빈 경로를 지정한다. 중단된 시험은 코드와 사전이 그대로일 때에만 같은 경로에서 `-live-week` 대신 `-resume-live-week`로 재개한다. 이때 기존 누적 호출과 재개 후 추가 호출을 구분한다.

각 언어 디렉터리의 `week.sqlite`에서 다음 쿼리로 일별 목표와 비용을 대조한다. 호출 수는 일일 예산에서 차감한 ACP 요청 수이며 토큰 수와 다르다.

```sql
SELECT p.day, json_array_length(p.assignments) AS planned, p.published,
       coalesce(b.calls, 0) AS calls,
       round(1.0 * b.calls / nullif(p.published, 0), 2) AS calls_per_publication
FROM daily_plans p LEFT JOIN daily_call_budget b
  ON b.lang = p.lang AND b.day = p.day
ORDER BY p.day;
```

### 수집 범위 회귀 시험

검토용 디렉터리에 [실습 계약](../contracts/README.md) 형식의 발행 원문을 한 줄에 한 편씩 `raw.jsonl`로 저장한다. 실습 ID를 UTF-8로 SHA-256 해시한 소문자 16진수의 앞 10자리를 표본 번호로 쓴다. 검토자에게 표본 번호, 화자, 대사만 제공한다. 실습마다 양쪽 화자에게서 각각 하나 이상, 다른 상황에서도 쓸 수 있어 검토자가 미리 고른 표현을 같은 디렉터리의 `picks.jsonl`에 한 줄씩 기록한다. 아래 예시의 줄 번호는 0부터 센다.

```json
{"sample":"123456789a","line":1,"surface":"Could we move it to Friday?"}
```

저장소 루트에서 다음을 실행한다. 검토 자료는 공개 저장소에 넣지 않는다.

```powershell
$env:STUDY_COLLECTION_AUDIT = (Resolve-Path data/review).Path
Push-Location backend
try {
    go test ./internal/generator -run '^TestFrozenSelections$' -count=1 -v
    ..\android\gradlew.bat -p ..\android :app:testDebugUnitTest --tests "*SelectionAuditTest"
} finally {
    Pop-Location
    Remove-Item Env:STUDY_COLLECTION_AUDIT
}
```

Go 검사는 원문 범위의 정확한 일치를 센다. Android 검사는 같은 선택을 길게 눌러 저장할 때 준비된 카드가 열리는지 확인한다. 문장 끝의 종결 부호와 공백만 다르면 유일하게 대응하는 카드의 원래 범위를 사용한다. 두 결과를 따로 기록한다.

같은 줄에 같은 문구가 반복되면 대상을 추정하지 않고 오류를 낸다. 사전 용례와 문맥 구절 어느 쪽에도 정확한 범위가 없으면 시험이 실패한다. 누락된 범위가 독립적으로 수집할 만한 표현인지 검토하고, 범위가 일치해도 번역·품사·의미는 따로 확인한다.

## PC와 Android 사이에서 실습 전달하기

### 생성 데이터로 왕복 확인

PC에서 보낸 실습을 Android가 수신하고 수집·복습 결과가 다시 PC에 도착하는지 확인한다. 일반 테스트의 대역으로 검증할 수 없는 SDK 인증, 직렬화, 구독 복구와 실제 ACK를 다룬다. [접근 규칙](../firebase/README.md#자동-검증)은 별도로 확인한다.

[PC 실행 파일](../backend/README.md#빌드와-db-확인), [Android 빌드 환경](../README.md#android-앱-빌드), [Firebase CLI](../firebase/README.md#자동-검증)를 준비한다. 포트 8080과 9099를 다른 작업에서 사용 중이면 기다린다. 아래 명령은 저장소 루트의 새 PowerShell에서 실행한다.

**입력을 하나 고른다.**

- 공유 계약으로 연결을 처음 확인할 때는 아래 명령으로 임시 사전을 만든다. 원본 사전과 모델이 필요 없다.
- 실제 발행한 실습을 검사할 때는 임시 사전 대신 아래 [발행 기록](#발행-기록-사용)이나 [부하 시험](#실제-사전과-장기-기록으로-부하-확인)에서 환경 변수를 먼저 설정한다.

```powershell
$env:STUDY_TEST_LEXICON = Join-Path $env:TEMP ("study-" + [guid]::NewGuid() + ".sqlite")
$env:PYTHONPATH = (Resolve-Path pipeline/src).Path
python -X utf8 pipeline/tests/relay_fixture.py $env:STUDY_TEST_LEXICON
if ($LASTEXITCODE) { throw '임시 사전 생성 실패' }
```

**왕복 시험을 실행한다.** [Go 실행 환경](../backend/README.md#빌드와-db-확인)의 PATH와 CGO 설정을 같은 터미널에서 사용한다. 서버용 Java와 앱 빌드용 Java를 구분한다.

```powershell
$env:JAVA_HOME = "$HOME\scoop\apps\temurin21-jdk\current"
$env:Path = "$HOME\scoop\apps\temurin25-jdk\current\bin;$env:Path"
$env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk"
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

## Phase 5 체크리스트

1. 디버그 앱을 실기기에 설치해 [USB 로컬 연결](../android/SYNC.md#실기기에서-로컬-연결하기)을 확인한다. 영어·일본어 오프라인 음성을 설치하고 실제 문장 재생·반복·중단·재개를 듣는다. TTS 엔진에서 범위 정보를 주지 않으면 문장 처음부터 재개한다. 후리가나를 켜고 끌 때 각 한자 위의 읽기가 원문과 함께 줄바꿈되는지, 같은 단어를 누르면 같은 뜻이 나오는지 확인한다.
2. 시스템·라이트·다크를 전환하고 언어 변경과 재시작 뒤에도 선택한 테마가 유지되는지 확인한다. 상태 표시줄, 표지, 말풍선, 선택 영역과 달력 숫자의 대비를 점검한다. 글자 확대, TalkBack, 동작 줄이기, 선택 손잡이, 백그라운드 전환, 재부팅과 오프라인 학습 후 재전송을 확인한다. 기기의 시각대가 바뀌어도 수집 날짜가 유지되는지 확인한다.
3. 단어와 구절이 겹치는 실습을 PC에서 기기로 보낸다. 짧게 눌러 단어를 보고 같은 자리의 구절도 골라 각각 저장한다. 두 항목의 뜻과 원문 강조 범위를 단어장에서 대조한다. 언어별 생성 설정을 변경하고 PC로 동기화한 뒤 다음 날 계획에 반영되는지 확인한다.
4. 운영을 결정하면 개인 Firebase 프로젝트에 앱과 서명 지문을 등록한다. Google 로그인을 설정하고 소유자 UID를 규칙·앱·PC에 동일하게 지정한다. 전용 PC 서비스 계정의 접근 범위를 제한하고 테스트 데이터와 분리한다. [운영 앱 설정](../android/SYNC.md#운영-연결을-준비할-때)과 [운영 PC 설정](../firebase/README.md#운영-pc-연결)을 따른다.
5. 운영 규칙으로 다른 사용자의 접근이 차단되는지 확인하고 FCM 신호, 절전 모드 복구와 백업 복원을 시험한다. 앱 서명 키는 별도 보관하고 배포 여부는 그 후 결정한다.
