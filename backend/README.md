# PC 학습 서비스

Windows PowerShell에서 `backend`를 작업 폴더로 사용한다. Go 버전은 [go.mod](go.mod)를 따르며 SQLite 빌드에는 64비트 C 컴파일러가 필요하다.

```powershell
$env:Path = "$HOME\scoop\apps\go\current\bin;C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = '1'
go test ./...
go vet ./...
go build -o bin/study.exe ./cmd/server
.\bin\study.exe -check
```

기본 DB는 `%APPDATA%\language-study\study.sqlite`다. 로컬 실험에는 모든 명령에 같은 `-db data/demo.sqlite`를 추가한다. 첫 실행은 디렉터리를 만들고 내장 Goose 마이그레이션을 적용한다. `-check`가 표시하는 재고는 전송 여부와 무관하게 대화를 한 번도 열지 않은 실습 수다.

## 사전 조회와 오프라인 가져오기

[파이프라인](../pipeline/)으로 사전을 구축한 뒤 실행한다. 다른 위치에 구축했다면 `-lexicon`으로 SQLite 파일을 지정한다. 사전은 읽기 전용이다.

```powershell
.\bin\study.exe -lang ja -lookup 急ぐ
.\bin\study.exe -lang ja -lookup 急いで
.\bin\study.exe -lang en -lookup bank -cue river
.\bin\study.exe -lang en -lookup run -offset 50
$senses = .\bin\study.exe -lang en -lookup train | ConvertFrom-Json
$senses | Format-Table id, gloss
.\bin\study.exe -lang en -related $senses[0].id
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json
```

한 번에 최대 50건을 반환한다. 다음 페이지는 `-offset`을 50씩 늘린다. `-cue`에는 같은 언어의 기본형이나 의미 ID를 넣는다. 단서 벡터가 없으면 기존 순서를 유지한다. MCP의 `lookup`에서도 `offset`과 `cue`를 쓸 수 있다.

`practice.json`은 직접 준비한 [실습 계약](../contracts/) 형식의 UTF-8 JSON 한 건이다. 파일 크기는 500,000바이트 이내이며 두 화자가 2~20번 발화한다. ID와 생성 시각을 생략하면 PC가 발급한다. 제목·번역·문맥상 의미는 한국어로, 일본어 발화에는 가나 읽기를 넣는다. `uses`에 사전의 의미 ID와 기본형을 함께 넣는다. 원문 범위, 언어, 사전 연결과 대화 중복을 검사하고 SQLite와 전송 대기열에 한 번에 반영한다. 문맥과 자연스러움은 사람이 검토하거나 아래 Codex 연결을 설정한 뒤 독립 검토를 요청할 수 있다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json -- node.exe $adapter
```

어댑터를 생략하면 구조와 사전 연결만 검사한다. 어댑터를 지정하면 검토가 실패하거나 거절된 실습은 저장하지 않는다. `$adapter` 설정은 아래를 따른다.

## 로컬 동기화와 백업

[Firebase 에뮬레이터](../firebase/)를 시작한다. 한 번 동기화하려면 `-sync`, 계속 수신하고 재시도하려면 `-serve`를 사용한다. 기본 프로젝트는 `demo-study`, 소유자는 `study-owner`다.

```powershell
$env:FIRESTORE_EMULATOR_HOST = '127.0.0.1:8080'
.\bin\study.exe -db data/demo.sqlite -sync
.\bin\study.exe -db data/demo.sqlite -serve
```

상시 실행은 Ctrl+C로 종료한다. ACK가 확인된 전송 문서는 7일 후 정리 대상이 된다. PC 데이터는 별도로 백업한다. 실행 중에도 `-backup`은 WAL에 기록된 내용까지 포함한 SQLite 사본을 만든다. 원본 DB가 없거나 비어 있으면 중단한다. 대상 폴더를 미리 만들고 접근 권한을 제한한다.

```powershell
.\bin\study.exe -db data/demo.sqlite -backup "data/backup-$(Get-Date -Format yyyyMMdd-HHmmss).sqlite"
```

복구할 때는 [백업과 복원 절차](RECOVERY.md)에 따라 새 경로로 복원한 뒤 재고를 확인한다.

## Codex로 실습 재고 보충

관심 분류는 최근에 선택한 서로 다른 실습 최대 24편에서 집계한다. 최근 복습 평가가 1(다시) 또는 2(어려움)인 의미와 복습 시점이 된 의미와 아직 평가하지 않은 수집 의미를 대상으로 한다. 어려웠던 의미부터, 같은 우선순위에서는 대화에서 접한 지 오래된 의미부터 다시 연습한다. 같은 의미를 다른 상황에서 학습자가 직접 말하는 미열람 실습이 있으면 이미 준비된 것으로 본다. 그 실습을 열어도 같은 수집·평가 기록에 대한 추가 보충은 요청하지 않는다. 처음 수집한 시점, 방향별 최신 다시·어려움 평가, 보통·쉬움 평가의 복습 시점 도래를 기준으로 각 의미의 새 수요를 판단한다. 여러 신호가 겹치면 최신 시점 이후의 한 기회로 함께 충족한다. 기존 대화를 다시 재생해도 새 대화로 세지 않는다. 제목이나 분류만 바꾼 같은 상황은 복습용으로 인정하지 않는다. 상황 설명에서 문장 부호와 띄어쓰기 차이는 무시한다. 말만 바꾼 같은 상황은 검토 세션에서 비교한다. 이 판정은 틀릴 수 있다. 같은 DB에서 같은 언어를 동시에 보충하면 한 작업만 생성 요청을 보낸다. 비정상 종료로 예약이 남으면 최대 10분 후 다시 시도한다.

실제 생성과 모델 검토에는 로그인된 Codex와 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)가 필요하다. 신뢰하는 어댑터만 사용하고 계정 사용량과 전송 범위를 먼저 확인한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

Windows PowerShell의 `backend` 폴더에서 설치한다. Codex CLI는 해당 계정으로 로그인해 둔다.

```powershell
npm.cmd install --prefix ../data/tools/acp6 --ignore-scripts --omit=optional --no-audit --no-fund @agentclientprotocol/codex-acp@2.18.0
$env:CODEX_PATH = (Get-Command codex.exe).Source
$env:STUDY_SCENE_PYTHON = (Resolve-Path ../pipeline/.venv/Scripts/python.exe).Path
$adapter = (Resolve-Path ../data/tools/acp6/node_modules/@agentclientprotocol/codex-acp/dist/index.js).Path
```

```powershell
.\bin\study.exe -db data/demo.sqlite -lang en -target 5 -batch 3 -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -lang ja -target 5 -batch 3 -- node.exe $adapter
```

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. JS 어댑터에는 `node.exe`와 스크립트 절대 경로를 전달한다. 서비스는 임시 작업 폴더를 사용하고 Luna 모델과 읽기 전용 모드가 확인된 세션에서만 프롬프트를 보낸다. 권한 요청은 거부하고 사전 조회와 상황 후보 MCP 도구를 제공한다. 읽기 전용 모드가 어댑터 자체의 모든 도구나 사용자 설정을 격리하지는 않는다. 어댑터와 Codex 설정에 연결된 도구도 확인한다.

호출 전에 직접 가져온 실습에 개인적인 내용이 있는지 확인한다. 프롬프트에는 해당 언어의 최근 제목 최대 12개와 관심 분류, 기존 분류별 미열람 수 최대 24개가 들어간다. 새 실습끼리 같은 표현에 쏠리는 것을 줄이기 위해 최근 미열람 실습 50편에서 사전 기본형 최대 50개도 보낸다. 복습 대상은 중복 여부보다 우선한다. 복습 대상이 있으면 의미 ID와 기본형, 이전 상황 설명 최대 12개를 함께 보낸다. 최근 제목과 복습 상황은 각각 앞 100자까지 사용한다. 최근 실습 100편에서 요청한 분류마다 최대 4개의 상황을 앞 120자까지 보내 비슷한 장면을 피한다.

### 학습 계획과 승인 기준

`-target`은 언어별 미열람 목표 수량 1~50편이다. `-batch`는 한 번에 요청할 수량 1~5편이며 기본값은 1이다. 지정된 의미를 복습할 때는 한 편씩 생성한다.

1. PC가 열람한 발화의 용례와 조회·수집 기록, 방향별 최근 자기 평가, 분류별 활동을 집계한다. 이미 받은 자료라도 열어 보지 않았다면 아는 표현으로 세지 않는다. 사전의 동의어·반의어와 벡터 이웃에서 학습한 의미와 미열람 의미를 제외한 후보를 제시한다. 이력이 없으면 상황에 맞는 일상 표현을 사전에서 고른다.
2. 계획 세션이 목적, 두 화자의 역할, 장소와 진행 단계, 말투, 난이도, 대화 기능과 문법을 정한다. 실습마다 번호를 붙이고, 지정한 표제어의 의미·품사·사용역을 사전에서 가져온다. 생성 세션은 번호별 발화와 용례만 작성한다. PC가 `pending_reviews`에 원본과 계획을 보관한다. PC는 원문 범위, 표기와 의미 ID, 학습 목표, 분류와 중복을 확인한다.
3. 원문 편집과 어휘 검토를 별도 세션에서 병렬로 실행한다. 편집자는 대화 순서대로 화자와 발화를 읽고 배정된 분류를 확인한 뒤 제목과 상황을 작성한다. 계획의 줄거리나 의도한 결말은 제공하지 않는다. 어휘 검토자는 번역, 독음, 용례와 사전 뜻을 비교한다. 번역·독음·한국어 뜻만 고치면 되는 초안은 모아서 한 번에 교정한다. 각 수정안을 원문과 대조하고 유효한 것만 모아 사전 심사를 다시 받는다. 원문이나 의미 ID를 바꿔야 하면 교체한다.
4. 최종 심사에는 앞선 판정을 전달하지 않는다. 화자, 자연스러움, 번역, 상황과 학습 목표를 검토한다. 형식이 잘못된 최종 응답은 호출 여유가 있으면 앞선 답을 보여 주지 않고 최종 심사만 한 번 더 요청한다. 정상적인 거절 판정은 그대로 따른다. 통과한 실습과 발행된 계획, 전송 대기열이 한 트랜잭션으로 저장된다. 중단 후에는 보관된 초안과 최신 사전·이력으로 검토 입력을 다시 만든다. 새 형식의 초안은 입력이 정확히 같은 초기 편집·어휘 심사만 재사용하고 최종 판정은 새로 받는다. 완료된 묶음의 재개용 기록은 삭제한다. 이전 버전에서 보류한 초안은 기존에 없던 계획을 만들어 붙이지 않는다.

`STUDY_SCENE_PYTHON`은 위처럼 신뢰하는 파이프라인 가상환경의 절대 경로로 지정한다. 설정하면 로컬 E5로 분류를 가로질러 과거 목표를 검색해 최근 실습 설명 100편과 보관 중인 발행 계획에서 계획별로 가까운 장면 세 개까지 찾아 편집과 최종 심사에 제공한다. 유사도만으로 거절하지 않는다. 미설정 시 분류별 최근 상황과 복습 이력을 사용한다. [실측 예시](../pipeline/evaluation/scene_similarity.md)를 참고한다.

원문에서 학습할 표현은 인용한 구간의 시작점과 지정한 사전 의미로 찾는다. 구절 전체가 등록된 형태가 아니면 같은 시작점에서 일치하는 가장 긴 등록형을 대조한다. 문장과 의미 ID는 바꾸지 않는다. 영단어 중간이나 일본어 동사 활용 도중에 끊긴 범위는 거절한다. 이 처리는 새 생성 경로에만 적용하고 파일로 가져온 원문의 범위는 그대로 검증한다. 일본어 조건형도 조회할 수 있도록 [파이프라인](../pipeline/README.md)으로 최신 사전을 구축한다.

### 미열람 실습을 미리 보충하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -maintain 28 -low 21 -batch 3 -daily-calls 40 -- node.exe $adapter
```

재고가 보충선보다 높아도 빈자리가 있으면 30분마다 복습 수요를 확인한다. 사용자가 어렵게 평가했거나 복습할 시점이 된 표현을 새 상황에서 직접 말할 대화가 없으면 한 편만 우선 준비한다. 목표 수량에 도달한 경우 기존 대화를 삭제하지 않고 다음 빈자리를 기다린다. 우선 보충 실패 시 같은 프로세스에서 6시간 후 수요를 다시 확인한다. 이 간격은 프로세스 재시작 시 초기화된다.

위 설정은 5분마다 재고를 확인하고 21편 이하에서 28편까지 보충한다. 오류가 발생하면 30분 뒤 재시도한다. 일부만 채운 뒤 재시작해도 보충 상태를 유지한다. `-daily-calls`는 자동 보충의 DB별·언어별 UTC 일일 호출 한도다. 기본값은 40이고 범위는 5~200이다. 재시작해도 사용량이 유지된다. 새 묶음은 기본 5회, 기존 계획으로 다시 쓰는 묶음은 4회, 작성된 초안의 심사는 3회를 확보한 뒤 시작한다. 한도가 5회면 추가 교정은 다음 UTC 날짜로 넘어갈 수 있다. 교정 대상이 있으면 묶음당 교정과 재검토에 2회, 최종 응답 형식 오류 재시도에는 1회가 더 든다. 승인된 대화는 바로 저장한다. 재작성 가능한 항목은 기존 계획에 거절 사유를 연결해 한 번만 다시 쓰고 심사한다. `selection.rewriteOf`에 최초 실행 ID를 남긴다. 심사 응답의 일부만 잘못된 경우 번호가 명확하면 해당 항목만 재심사한다. 재심사 범위를 기록한 `release_scope`는 모델 호출이 아니다. 일반 실습을 대체할 때는 방금 거절된 분류의 우선순위를 낮추고 실패한 의미를 추천 후보에서 뺀다. 특정 복습 의미가 지정되면 한 편만 만들며, 사전에서 사라진 의미가 있어도 수집 기록은 유지하고 다른 후보를 확인한다. 실패한 호출도 차감한다. 수동 `-target`은 이 한도에 포함되지 않는다.

언어별 하루 1~3편의 수요와 최장 9일 장애를 모사한 130일 시험에서 목표 8편·하한 3편은 520건 중 443건을 충족했고 목표 28편·하한 21편은 516건을 충족했다. 후자의 4건은 최초 보충 전 수요다. 이 시험은 모의 응답으로 재고 정책을 비교한다. 실제 모델의 품질과 비용은 별도로 측정한다.

```powershell
$env:STUDY_SOAK_TEST = '1'
go test -count=1 -v ./cmd/server -run TestStockMaintenanceSoak
Remove-Item Env:STUDY_SOAK_TEST
.\bin\study.exe -db data/demo.sqlite -lang ja -quality-stats
```

생성 효율을 비교할 때는 각 실행의 시작과 끝에서 같은 언어의 통계를 저장한다. 다음 값은 DB에 남아 있는 범위의 누계다.

| 확인할 내용 | 기준 |
| --- | --- |
| 생성량 | `draft.draftItems`는 응답 안의 초안 수다. 셀 수 없는 응답은 `draftCountMissing`에 따로 센다. |
| 검토 결과 | `selection.requestedCount`와 `readyCount`는 교체분을 포함한 검토 요청 수와 저장 후보 수다. 저장 전 재고가 바뀌면 실제 발행량과 다를 수 있다. |
| 발행량 | `published_scene.publishedPractices`는 발행 기록의 실습 ID와 실제 실습을 대조한 고유 편수다. ID가 없는 이전 기록은 제외한다. |
| 호출량 | `plan`, `draft`, `editor`, `lexical`, `correction`, `release`의 `outputs` 합계는 기록된 응답 수다. 응답 없이 끊긴 호출까지 포함하려면 실행 로그와 일일 예산을 대조한다. |

보존 범위를 넘기면 앞선 값이 사라지므로 두 누계의 차이로 장기 비용을 계산하지 않는다. 열람으로 재고에서 빠진 실습도 발행량에 포함된다.

통계는 보존 중인 단계별 출력과 명시적인 승인·거절 건수를 센다. 재검토한 판정도 포함하므로 고유 실습 수와 다르다. 개인 DB에는 언어별 최근 출력 500건과 발행 계획 100건을 보관한다. 각 출력은 최대 256 KiB이며 잘린 출력은 판정 집계에서 제외한다. 학습 내용과 심사 사유가 포함된 DB와 백업을 공개하지 않는다. 심사가 계속 거절되거나 호출 한도를 다 쓰면 재고가 소진될 수 있다.

자동 보충은 명시적으로 실행해야 한다. 동기화용 `-serve`는 별도 프로세스에서 같은 DB를 사용한다. Windows 작업 스케줄러에 등록할 경우 `study.exe`의 절대 경로와 시작 위치 `backend`, 같은 사용자 로그인 환경을 지정한다. 동일 언어의 유지 프로세스를 중복으로 실행하지 않는다.

운영 전환 시에는 테스트 DB와 분리하고 `FIRESTORE_EMULATOR_HOST`를 해제한 뒤 `-project`와 `-owner`를 지정한다. `demo-`로 시작하는 프로젝트에서만 소유자 기본값을 사용할 수 있다. PC는 Google Application Default Credentials를 사용한다. 실제 알림은 운영 프로젝트에서 `STUDY_FCM=1`로 켜며 공개 `sync` 토픽에 동기화 신호만 전송한다. 서비스 계정 키와 백업 파일은 저장소 밖에 둔다.
