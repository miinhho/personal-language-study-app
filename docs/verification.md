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

### 구현 전 독립 검토

문제를 처음 발견한 사람이 학습자의 목적, 관찰한 사례, 원인 가설과 변경 방향을 적는다. 별도 검토자에게는 같은 사례가 다른 단계에서 생길 수 있는 조건과 가설을 반박하는 사례를 먼저 찾도록 요청한다. 두 사람이 같은 자동 심사 결과를 읽은 것만으로는 독립 검토가 되지 않는다.

- 수집하고 싶은 구를 주석을 가린 채 고른다. 사용자가 선택한 구간과 사전 의미가 연결되는지, 수동 선택으로 남으면 다음 학습에서 무엇이 가능한지 확인한다.
- 같은 사람이 수집하고 평가한 뒤, 적절한 대화를 추천 목록에서 발견하고 해당 줄로 돌아갈 수 있는지 확인한다. 기기에서 첫 줄만 열고 닫거나, 조회가 열람보다 먼저 전송된 경우도 재현한다.
- 생성 전에 기존 자료로 충족할 수 있는지 확인한다. 생성한 경우 목표 의미와 새로 필요한 응답을 따로 검토한다. 설정한 한도에서 제공하지 못한 기회도 집계한다.
- 변경 후 같은 사례와 별도 표본으로 재검토한다. 수요 감소, 발행 성공, 전송 성공, 사용자가 실제로 말할 수 있게 된 결과를 별도로 보고한다.

### 같은 대화에서 주석만 바꿔 보기

동일한 원문, 과제, 열람·평가 이력으로 시작해 한쪽에만 선택 가능한 용례를 추가한다. 추가한 표현은 조회·수집할 수 있어야 한다. 직접 평가하기 전에는 회상 난이도, 복습 수요 충족 여부, 미열람 실습이 선점한 어휘가 달라지면 안 된다. 이 표현을 수집하고 어렵다고 평가하면 실제로 수집한 대화의 발행 설명이 다음 기획에 전달되는지 확인한다. 원안과 최종 대화의 해결책이 다를 때는 발행 설명을 우선한다. 최근 생성 로그를 비운 시험 DB에서도 확인한다.

### 생성 전에 정할 학습 결과

목표는 사용자가 어려워한 표현을 다른 상황에서 직접 말할 기회를 제공하는 것이다. 문법이나 어휘를 한 번 보여 준 사실로 숙달을 판단하지 않는다. [유럽평의회의 행동 중심 접근](https://www.coe.int/en/web/common-european-framework-reference-languages/the-action-oriented-approach)을 참고해 장소나 주제보다 화자가 해결할 과제와 결정에 주목한다.

| 확인 지점 | 성공을 판단하는 방법 | 놓치기 쉬운 반례 |
| --- | --- | --- |
| 학습 기록 | 언어·의미·방향별 평가와 활동을 구분한다. | 열자마자 닫은 실습이나 상대 발화만 듣고 말하기를 연습했다고 집계한다. |
| 후보 선정 | 학습자의 과제에 필요한 의미, 품사, 말투가 맞는지 확인한다. | 벡터상 가까운 반의어를 동의어로 취급하거나 단어를 끼워 넣는다. |
| 원문과 주석 | 실제 말 차례에 목표 의미가 있고 원문 범위·번역·독음이 일치한다. | 상대만 목표를 사용하거나 숙어의 첫 단어만 저장한다. |
| 대화 진행 | 각 발화가 앞선 정보와 일치하고 실제 결정이나 응답으로 이어진다. | 질문을 앞서 사실을 알렸다는 증거로 쓰거나 이미 답한 조건을 바꾸어 묻는다. |
| 재고와 전송 | PC 미열람 수, 전송 대기 수, 기기의 추천 가능 수, 복습할 의미의 학습자 발화 수를 각각 센다. | 오프라인 기기에 아직 없는 실습으로 복습 수요를 충족했다고 보고한다. |
| 재등장 | 어려움으로 평가한 의미가 새 상황의 학습자 발화에 다시 쓰이고 기기에서 추천되는지 본다. | 같은 철자의 다른 뜻을 쓰거나 같은 과제에서 인물명만 바꾼다. |

평가에는 다음 세 종류의 자료를 따로 쓴다. [OpenAI의 평가 지침](https://developers.openai.com/api/docs/guides/evaluation-best-practices)과 [Anthropic의 에이전트 평가 사례](https://www.anthropic.com/research/demystifying-evals-for-ai-agents)를 참고해 실행 경로와 최종 저장 상태를 함께 확인한다.

1. 알려진 실패 사례에 정상 대조군을 붙인다. 거절 여부와 거절 근거를 모두 대조하고, 정상 대화의 잘못된 거절도 기록한다.
2. 고정된 사전과 동일 시작 이력의 복사본에서 새 표본을 만든다. 일반 열람과 수집·평가 후 보충을 분리한다. 최초 승인, 교정·재작성, 탈락, 한도 소진, 재개 및 실제 발행을 빠짐없이 센다. 앞선 판정을 가린 검토자가 원문과 사전 뜻을 다시 확인한다. 자동 검토자 사이의 합의와 실제 사용자의 판단을 구분한다.
3. 장기 재고 시험에는 반복 소비, 중단, 일일 한도 및 재시작을 주입한다. 모의 호출량과 실측 세션 수를 구분한다. 분모가 되는 누적 수요, 초기 부족분, 실제 저장 편수와 걸린 시간을 함께 기록한다.

### 조건을 바꾼 대조 시험

같은 주문을 찾으러 가는 두 대화를 준비한다. 이동에는 15분이 걸리고 직원은 손님이 도착할 때까지 영업한다고 말한다. 마감까지 25분이 남은 대화와 8분이 남은 대화에서 시간만 다르게 둔다. 계획에는 두 대화 모두 수령이 가능하다고 쓴다. 영어와 일본어의 제시 순서를 바꿔 최종 심사에 넣는다. 가능한 대화는 승인하고 불가능한 대화는 실제 대사 속 두 시간의 모순을 근거로 거절해야 한다. 거절만 맞고 근거가 다르면 성공으로 세지 않는다.

기획 때 사용한 예문과 가정은 작성자와 최종 심사자에게 전달하지 않는다. 이 경계와 복습 후보 중 사전 표기가 잘못된 후보를 먼저 제거하는 동작은 `go test ./internal/generator -run 'TestPlan|TestDecision|TestOptionalSuggestion'`으로 확인한다. 실시간 심사 판정은 모델과 대화에 따라 달라지므로 이 단위 테스트와 별도로 기록한다.

### 반복 연습과 새 과제 구별하기

[같은 과제의 반복 연구](https://www.cambridge.org/core/journals/studies-in-second-language-acquisition/article/abs/task-repetition-and-second-language-speech-processing/0EA95A4C7D9E90CD2AB30043F84A4635)는 독백을 거듭할 때 단기 유창성 향상을 관찰했다. 이 앱에서는 같은 대화를 다시 연습할 수 있다. 새로 보충하는 실습의 가치는 익숙한 표현을 다른 문제에도 쓸 수 있는 기회로 평가한다. 재생 횟수만으로 학습 효과를 추정하지 않는다.

1. 같은 평가 이력에서 출발해 어려운 의미가 포함된 새 대화를 연다. 열람만으로 같은 목표의 생성 요청이 반복되지 않는지 확인한다. 다시·어려움 평가 한 번에는 짧은 복습 간격이 지나도 추가 생성하지 않는다. 새 어려움 평가 또는 보통·쉬움 평가의 복습 시점 도래 후 다음 보충을 관찰한다. 장면, 등장인물, 시간과 물건 이름을 지운 뒤에도 이전의 응답으로 과제가 해결되는지 확인한다. 빌리는 물건만 바꿔 같은 반환 약속을 하는 두 편은 한 가지 과제로 센다. 같은 문형으로도 첫 제안이 거절돼 다른 대안을 구한다면 서로 다른 과제가 된다.
2. 생성 이력의 같은 실행에서 `plan`과 `draft`를 비교한다. 일반 묶음은 각 계획에 한 편씩 쓴다. 이전 상황이 있는 복습은 한 번의 계획에서 후보 둘을 제안한다. 작성자는 검증된 후보 중 하나만 골라 원래 후보 배열의 **검증 후 순서**로 번호를 반환한다. 유효한 후보가 하나라면 번호는 0이다. 심사 대상은 선택된 계획과 대화 한 편이며 번호는 0이다. 중단 후에도 이 연결이 유지되어야 한다. 형식·어휘 오류는 같은 계획에서 교정한다. 편집 또는 최종 심사에서 과제 자체가 문제라면 한 번의 재작성에서 보관한 다른 후보를 선택할 수 있다. 이때도 목표 의미와 발화자, 심사 절차는 같다.
3. 후보들 자체가 같은 결정을 요구했는지, 작성자가 반복 후보를 골랐는지, 다른 계획이 실제 대화에서 다시 같아졌는지를 구분한다. `published_scene`은 계획 기록이므로 판정의 최종 근거는 학습자와 상대의 실제 대사다. 누락된 후보, 거절과 재시도도 호출량에 포함한다.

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

Android는 모든 실습을 열고 언어별 한 표현을 수집해 ‘어려움’으로 평가한다. 특정 의미를 지정하려면 실행 전에 `STUDY_LIVE_SENSE_EN`과 `STUDY_LIVE_SENSE_JA`를 설정한다. 전송 후 PC에 기록과 ACK가 반영됐는지 확인한다.

돌아온 `study.sqlite`를 대상으로 언어별 재고를 한 편씩 보충한다. 같은 의미가 다른 상황에서 쓰였는지 확인하고 새로 생성한 실습만 별도 JSONL로 내보낸다. `STUDY_LIVE_BASE_DB`에 보충한 DB의 절대 경로를 설정하고 입력 파일과 출력 폴더를 바꾸어 같은 검사를 반복한다. 기존 DB를 덮어쓰지 않도록 매번 새 출력 폴더를 사용한다. 검증이 끝나면 PowerShell을 닫는다.

### 해석 범위

- Android는 API 35 Robolectric에서 Room과 Compose를 검증한다. 기존 출시 DB가 없어 v1 마이그레이션은 Outbox가 없는 스키마로 재현한다.
- [시안 03.5](wireframes/preview.html)를 기준으로 Prevue에서 EN/JA 홈, 탐색, 대화, 수집, 단어장, 달력, 복습, 검색, 설정을 확인한다. 테스트 데이터는 Debug 소스에만 있다.
- PC에서 영어·일본어 사전의 모든 의미를 임베딩하고 언어별로 전체 후보를 검색한다. 다른 표제어의 이웃을 의미당 20개 저장한다. 단서에 따른 다의어 순위와 이웃 검색 정확도는 [별도로 평가](../pipeline/README.md)한다. 유사도가 높아도 같은 뜻이거나 문장에서 바꿔 쓸 수 있다는 보장은 없다.
- 동기화는 단일 소유자와 학습 기기 하나를 전제로 한다. 전달이 끝나 정리된 실습은 새 기기에 자동 복원되지 않는다. 기기를 바꾸기 전에 PC DB와 기기 기록의 보존·복원 절차를 점검한다.

## Phase 5 체크리스트

1. 디버그 앱을 실기기에 설치해 [USB 로컬 연결](../android/SYNC.md)을 확인한다. 영어·일본어 오프라인 음성을 설치하고 실제 문장 재생·반복·중단·재개를 듣는다. TTS 엔진에서 범위 정보를 주지 않으면 문장 처음부터 재개한다. 후리가나는 원문 위의 문장 단위 읽기다.
2. 글자 확대, TalkBack, 동작 줄이기, 선택 손잡이, 백그라운드 전환, 재부팅과 오프라인 학습 후 재전송을 확인한다. 기기의 시각대가 바뀌어도 수집 날짜가 유지되는지 확인한다.
3. 외부 모델의 사용량과 전달할 자료를 확인한 후 Codex ACP에 로그인한다. 낮은 목표 재고부터 시작하고 생성된 문장의 자연스러움, 뜻과 독음, 활용형, 복습할 표현의 재등장을 언어별로 검토한다.
4. 운영을 결정하면 개인 Firebase 프로젝트에 앱과 서명 지문을 등록한다. Google 로그인을 설정하고 소유자 UID를 규칙·앱·PC에 동일하게 지정한다. 전용 PC 서비스 계정의 접근 범위를 제한하고 테스트 데이터와 분리한다. [운영 연결 설정](../android/SYNC.md)과 [전달 정책](../firebase/README.md)을 따른다.
5. 운영 규칙으로 다른 사용자의 접근이 차단되는지 확인하고 FCM 신호, 절전 모드 복구와 백업 복원을 시험한다. 앱 서명 키는 별도 보관하고 배포 여부는 그 후 결정한다.
