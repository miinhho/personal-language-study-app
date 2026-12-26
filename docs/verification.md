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
