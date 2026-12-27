# 로컬 검증과 실기기 전환

## PC에서 다시 확인하기

빌드 환경은 [시작 안내](../README.md)를 따른다. 동일한 체크아웃에서는 Gradle 작업을 한 번에 하나씩 실행한다.

| 확인할 동작 | 실행 방법 |
|---|---|
| Android 로컬 저장, 복습, 화면 전환 | `android`에서 `.\gradlew.bat testDebugUnitTest`. Firebase SDK 테스트는 아래 연결 환경에서 실행한다. |
| 빌드와 정적 검사 | `android`에서 `.\gradlew.bat assembleDebug assembleRelease lintDebug` |
| 실습 검증, 재고, 백업과 ACP | [PC 서비스](../backend/README.md)의 Go 검사. ACP 테스트 프로세스는 외부 모델을 사용하지 않는다. |
| 어휘와 의미 관계 | [사전 구축](../pipeline/README.md) 후 `uv run --locked python -m evaluation.quality`와 테스트 실행 |
| 인증과 전달 | [Firebase 테스트](../firebase/README.md)와 [Android SDK 테스트](../android/SYNC.md)를 순서대로 실행 |

### 실제 생성 품질과 비용 확인

[PC 서비스](../backend/README.md#codex로-매일-실습-생성)에서 Luna 사용량과 전송할 자료를 확인한 뒤 검증 전용 DB로 실행한다. 영어와 일본어를 구분하고 실행 파일의 커밋, 사전 버전, 시작 미열람 수, 하루 수량, 미열람 상한과 호출 한도를 기록한다. 외부 모델을 사용하지 않는 재고 시험은 다음 절에 있다.

1. 빈 DB에서 시작한 경우와 어휘 노출·열람 이력이 있는 경우를 나눠 본다. 생성 중 파일 가져오기는 중지한다. 같은 DB에서 실행 전후 `practices`의 언어별 ID를 비교해 새로 발행한 편수를 센다. `daily_plans`에서 해당 날짜의 과제 수와 발행 수(`published`)를 대조한다. `-check`의 미열람 수는 열어 본 만큼 줄어든다.
2. `generation_history`에서 같은 `run_id`의 작성 응답(`producer`)과 심사 응답(`reviewer`)을 연결한다. 첫 승인, 수정 후 승인, 거절, 미완료를 구분한다. 형식 오류로 심사 전에 수정한 경우도 확인한다. 대체 원고를 시도했으면 최초 원고와 구분해 기록한다.
3. `-daily`와 `-maintain`에서 사용한 일일 호출 수를 같은 DB, 언어, PC 현지 날짜별로 집계한다. 파일 가져오기 심사는 별도로 기록한다. 실패한 호출까지 합한 횟수를 실제 발행 편수로 나눠 한 편당 호출 수를 계산한다. 발행이 없으면 총호출 수와 실패 사유를 기록한다. 금액이나 토큰 사용량은 계정의 사용 기록에서 확인한다.
4. 발행 결과에서 순서대로 표본을 확보하고 승인 여부와 수정 이력을 숨긴다. 원문만 보고 화자별 의도, 앞서 공유한 사실, 새로 알게 된 정보와 대화의 결과를 적는다. 이후 제목·상황과 각 번역을 대조한다. 주체, 시점, 긍정과 부정, 일본어 독음, 사전 뜻과 구절 경계를 확인한다. 뜻이 달라지는 오류와 표현 취향을 구분한다.
5. 거절된 원고도 따로 검토해 유효한 대화가 탈락한 이유를 찾는다. 수정 전후의 같은 발화를 비교하고, 오류를 고친 뒤에는 재현에 쓴 대화와 새로 생성한 표본을 따로 평가한다. 자동 심사의 승인율만으로 품질을 판단하지 않는다.

#### 일주일 연속 발행 시험

`backend`에서 별도 디렉터리를 지정해 실행한다. 기본 테스트와 CI는 실행하지 않는다. 이 명령은 인증된 Codex ACP Luna 사용량을 소모한다. 아래 두 경로는 로컬 설치에 맞춘다.

```powershell
$env:STUDY_LIVE_LEXICON = (Resolve-Path ..\pipeline\data\lexicon.sqlite).Path
$env:STUDY_LIVE_ADAPTER = (Resolve-Path ..\data\tools\acp6\node_modules\@agentclientprotocol\codex-acp\dist\index.js).Path
$week = Join-Path (Resolve-Path ..\data) ("week-" + [guid]::NewGuid())
go test -v -count=1 -timeout 3h -run '^TestLivePublicationWeek$' ./cmd/server -args -live-week $week
```

시험 시계로 일주일을 진행하며 영어와 일본어를 각각 하루 3편씩 발행한다. 언어별 DB는 매일 다시 열고 실습은 계속 미열람 상태로 둔다. 7일째에는 각 21편이어야 한다. 매일 두 번째 실행은 ACP를 호출하거나 호출 예산을 줄여서는 안 된다. 중단된 시험은 같은 경로에서 재개할 수 있다. 새 버전 검증에는 빈 경로를 사용한다.

각 언어 디렉터리의 `week.sqlite`에서 다음 쿼리로 일별 목표와 비용을 대조한다. 호출 수는 일일 예산에서 차감한 ACP 요청 수이며 토큰 수와 다르다.

```sql
SELECT p.day, json_array_length(p.assignments) AS planned, p.published,
       coalesce(b.calls, 0) AS calls,
       round(1.0 * b.calls / nullif(p.published, 0), 2) AS calls_per_publication
FROM daily_plans p LEFT JOIN daily_call_budget b
  ON b.lang = p.lang AND b.utc_day = p.day
ORDER BY p.day;
```

### 중단 복구와 재고 유지

`backend`에서 모의 어댑터로 장기 수요와 장애를 재현한다. 실제 모델의 응답 시간과 생성 품질은 위 절차로 별도 측정한다.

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
- 작성 직후와 수정 요청 직후 각각 중단하고 같은 날 같은 DB에서 재개한다. 마지막 저장 지점부터 이어가며 이미 발행한 실습과 전송 대기열의 ID가 중복되지 않는지 확인한다. 반려가 이어지면 다른 과제를 먼저 처리하고 남은 과제로 돌아오는지 확인한다. 호출 한도를 소진하면 미완료 상태와 남은 수량을 확인하고 같은 날 한도를 늘려 재개한다.
- 여러 날 중단했다가 재개해도 누락일의 몫을 더하지 않는지 확인한다. 언어별로 계획 대비 발행 비율과 학습 요청 중 바로 제공한 비율을 구분한다. 일일 계획을 전부 발행해도 수요가 더 많으면 재고가 소진될 수 있다.

### 수집 범위 회귀 시험

검토용 디렉터리에 [실습 계약](../contracts/) 형식의 발행 원문을 한 줄에 한 편씩 `raw.jsonl`로 저장한다. 실습 ID를 UTF-8로 SHA-256 해시한 소문자 16진수의 앞 10자리를 표본 번호로 쓴다. 검토자에게 표본 번호, 화자, 대사만 제공한다. 검토자가 미리 고른 범위를 같은 디렉터리의 `picks.jsonl`에 한 줄씩 기록한다. 아래 예시의 줄 번호는 0부터 센다.

```json
{"sample":"123456789a","line":1,"surface":"Could we move it to Friday?"}
```

저장소 루트에서 다음을 실행한다. 검토 자료는 공개 저장소에 넣지 않는다.

```powershell
$env:STUDY_COLLECTION_AUDIT = (Resolve-Path data/review).Path
Push-Location backend
try {
    go test ./internal/generator -run '^TestFrozenSelections$' -count=1 -v
} finally {
    Pop-Location
    Remove-Item Env:STUDY_COLLECTION_AUDIT
}
```

같은 줄에 같은 문구가 반복되면 대상을 추정하지 않고 오류를 낸다. 사전 용례와 문맥 구절 어느 쪽에도 정확한 범위가 없으면 시험이 실패한다. 누락된 범위가 독립적으로 수집할 만한 표현인지 검토하고, 범위가 일치해도 번역·품사·의미는 따로 확인한다.

### 생성 데이터로 왕복 확인

1. 실제 사전에서 의미를 조회해 영어·일본어 대화를 준비한다. UTF-8 JSON 파일을 각각 저장소 루트의 `data/generated-practice.json`, `data/generated-ja.json`에 둔다. 두 파일에 고유 ID와 생성 시각을 포함한다. 직접 준비하거나 ACP에서 생성한 뒤 PC 서비스의 `-import`로 별도 빈 DB에 넣어 의미 연결을 검증한다.
2. Go 서비스를 빌드하고 `$env:STUDY_PC_TEST = "1"`로 설정한다. [Android SDK 테스트 명령](../android/SYNC.md)에서 `--tests *FirebaseEmulatorTest`를 빼고 전체 테스트를 실행한다. 실제 Go 실행 파일이 임시 SQLite에 저장한 두 대화를 Android SDK가 받는다. Room 테스트가 별도로 쓴 `data/generated-events.json`에는 영어 대화 열람부터 복습까지의 합성 기록이 들어간다. 해당 경로는 테스트 전용으로 사용한다. 실행 후 `Remove-Item Env:STUDY_PC_TEST`로 해제한다.
3. 에뮬레이터가 종료되면 `$env:STUDY_GENERATED = "1"`을 설정하고 `firebase`에서 `npm test`를 실행한다. 이후 이 환경 변수를 제거한다.
4. 대화가 재전송되어도 한 번만 저장되고, ACK 전에 연결이 끊어져도 로컬 변경이 남는지 확인한다. 별도의 Go 연결 복구 테스트에서는 모바일 요청을 인증된 REST 클라이언트로 재현한다.

### 실제 사전과 장기 기록으로 부하 확인

[사전 구축](../pipeline/README.md)을 마친 후 저장소 루트의 새 PowerShell에서 실행한다. Go, GCC, JDK와 Android SDK를 설정하고 `firebase`에서 `npm ci`를 먼저 실행한다. 이 검사는 테스트용 `data/bulk45.jsonl`을 덮어쓴다.

```powershell
$env:STUDY_LOOKUP_DB = (Resolve-Path pipeline/data/lexicon.sqlite).Path
$env:STUDY_CUE_DB = $env:STUDY_LOOKUP_DB
$env:STUDY_BULK_TEST = "1"
$env:STUDY_HISTORY_TEST = "1"
$env:STUDY_SDK_TEST = "1"
$env:STUDY_PC_TEST = "1"
Set-Location backend
go test -count=1 ./...
if ($LASTEXITCODE) { throw "Go tests failed" }
go build -o bin/study.exe ./cmd/server
if ($LASTEXITCODE) { throw "Go build failed" }
Set-Location ../firebase
.\node_modules\.bin\firebase.cmd emulators:exec --project demo-study --only auth,firestore '..\android\gradlew.bat -p ..\android :app:testDebugUnitTest'
```

실제 사전 의미에 연결한 영어·일본어 실습 각 72편을 여러 번에 걸쳐 전달하고 ACK 전 재수신과 학습 기록 반영을 확인한다. 대화는 테스트용으로 작성한 상황을 변형해 만들며 외부 모델을 호출하지 않는다. 별도 Room 검사에서는 730일치 합성 기록을 읽고 새 기록을 추가한다. 최초 조회는 전체 기록을 읽으므로 실기기에서 초기 로딩과 메모리도 확인한다. 끝나면 테스트용 PowerShell을 닫는다.

### 실제 생성 자료의 왕복 확인

[PC 생성 절차](../backend/README.md)에 따라 비공개 검증용 DB에 실습을 만든다. 학습자가 말할 차례, 번역, 읽기, 용례와 사전 뜻을 대조한다. 승인할 영어·일본어 실습을 각각 한 편 이상 골라 PC DB의 `outbox.payload` 원문을 한 줄에 하나씩 UTF-8 JSONL 파일로 저장한다. 합성 자료 검사와 별도 세션에서 진행한다.

```powershell
# 저장소 루트에서 시작한다. 위 절차에서 빌드한 PC 실행 파일과 사전이 필요하다.
$env:STUDY_SDK_TEST = "1"
$env:STUDY_PC_TEST = "1"
$env:STUDY_BULK_TEST = "0"
$env:STUDY_LIVE_FIXTURE = "1"
$env:STUDY_LIVE_FIXTURE_PATH = (Resolve-Path data/deliver.jsonl).Path
$env:STUDY_LIVE_RETURN_DIR = Join-Path $PWD data/first-round
Set-Location firebase
.\node_modules\.bin\firebase.cmd emulators:exec --project demo-study --only auth,firestore '..\android\gradlew.bat -p ..\android :app:testDebugUnitTest --tests "*FirebaseEmulatorTest"'
```

Android는 모든 실습을 열고 언어별 사전 표현과 구절을 수집해 ‘어려움’으로 평가한다. 특정 의미를 지정하려면 실행 전에 `STUDY_LIVE_SENSE_EN`과 `STUDY_LIVE_SENSE_JA`를 설정한다. 영어 생성량을 0편, 일본어를 4편으로 바꿔 전송한 뒤 영어를 다시 3편으로 설정한다. PC에서 두 언어의 설정과 학습 기록, ACK를 확인한다.

돌아온 `study.sqlite`로 언어별 `-daily`를 실행한다. 오늘 계획을 이미 완료한 경우에는 다음 날 실행한다. 새로 발행한 실습만 별도 JSONL로 내보낸다. `STUDY_LIVE_BASE_DB`에 해당 DB의 절대 경로를 설정하고 입력 파일과 출력 폴더를 바꾸어 같은 검사를 반복한다. 기존 DB를 덮어쓰지 않도록 매번 새 출력 폴더를 사용한다. 검증이 끝나면 PowerShell을 닫는다.

### 해석 범위

- Android는 API 35 Robolectric에서 Room과 Compose를 검증한다. 기존 출시 DB가 없어 v1 마이그레이션은 Outbox가 없는 스키마로 재현한다.
- [시안 03.5](wireframes/preview.html)를 기준으로 Prevue에서 EN/JA 홈, 탐색, 대화, 수집, 단어장, 달력, 복습, 검색, 설정을 확인한다. 테스트 데이터는 Debug 소스에만 있다.
- PC에서 영어·일본어 사전의 모든 의미를 임베딩하고 언어별로 전체 후보를 검색한다. 다른 표제어의 이웃을 의미당 20개 저장한다. 단서에 따른 다의어 순위와 이웃 검색 정확도는 [별도로 평가](../pipeline/README.md)한다. 유사도가 높아도 같은 뜻이거나 문장에서 바꿔 쓸 수 있다는 보장은 없다.
- 동기화는 단일 소유자와 학습 기기 하나를 전제로 한다. 전달이 끝나 정리된 실습은 새 기기에 자동 복원되지 않는다. 기기를 바꾸기 전에 PC DB와 기기 기록의 보존·복원 절차를 점검한다.

## Phase 5 체크리스트

1. 디버그 앱을 실기기에 설치해 [USB 로컬 연결](../android/SYNC.md)을 확인한다. 영어·일본어 오프라인 음성을 설치하고 실제 문장 재생·반복·중단·재개를 듣는다. TTS 엔진에서 범위 정보를 주지 않으면 문장 처음부터 재개한다. 후리가나는 원문 위의 문장 단위 읽기다.
2. 글자 확대, TalkBack, 동작 줄이기, 선택 손잡이, 백그라운드 전환, 재부팅과 오프라인 학습 후 재전송을 확인한다. 기기의 시각대가 바뀌어도 수집 날짜가 유지되는지 확인한다.
3. PC에서 준비한 실습을 기기로 보내고 수집할 표현이 원문에서 정확히 선택되는지 확인한다. 언어별 생성 설정을 변경하고 PC로 동기화한 뒤 다음 날 계획에 반영되는지 확인한다.
4. 운영을 결정하면 개인 Firebase 프로젝트에 앱과 서명 지문을 등록한다. Google 로그인을 설정하고 소유자 UID를 규칙·앱·PC에 동일하게 지정한다. 전용 PC 서비스 계정의 접근 범위를 제한하고 테스트 데이터와 분리한다. [운영 연결 설정](../android/SYNC.md)과 [전달 정책](../firebase/README.md)을 따른다.
5. 운영 규칙으로 다른 사용자의 접근이 차단되는지 확인하고 FCM 신호, 절전 모드 복구와 백업 복원을 시험한다. 앱 서명 키는 별도 보관하고 배포 여부는 그 후 결정한다.
