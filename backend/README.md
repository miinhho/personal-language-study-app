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

어댑터를 생략하면 구조와 사전 연결만 검사한다. 어댑터를 지정하면 파일 전체를 한 번 독립 심사한다. 심사에 실패하거나 승인을 받지 못하면 저장하지 않는다. 가져오기에서는 원문을 자동으로 고치지 않는다. `$adapter` 설정은 아래를 따른다.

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

실제 생성과 모델 검토에는 로그인된 Codex와 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)가 필요하다. 신뢰하는 어댑터만 사용하고 계정 사용량과 전송 범위를 먼저 확인한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

Windows PowerShell의 `backend` 폴더에서 설치한다. Codex CLI는 해당 계정으로 로그인해 둔다.

```powershell
npm.cmd install --prefix ../data/tools/acp6 --ignore-scripts --omit=optional --no-audit --no-fund @agentclientprotocol/codex-acp@2.18.0
$env:CODEX_PATH = (Get-Command codex.exe).Source
$adapter = (Resolve-Path ../data/tools/acp6/node_modules/@agentclientprotocol/codex-acp/dist/index.js).Path
```

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. JS 어댑터에는 `node.exe`와 스크립트 절대 경로를 전달한다. 서비스는 임시 작업 폴더를 사용하고 Luna 모델과 읽기 전용 모드가 확인된 세션에서만 프롬프트를 보낸다. 권한 요청은 거부하고 사전 조회와 상황 후보 MCP 도구를 제공한다. 읽기 전용 모드가 어댑터 자체의 모든 도구나 사용자 설정을 격리하지는 않는다. 어댑터와 Codex 설정에 연결된 도구도 확인한다.

외부 모델에 보낼 수 있는 자료인지 먼저 확인한다. 생성에는 학습 활동과 자기 평가 집계, 분류별 관심과 최근 상황, 미열람 실습의 어휘, 복습할 의미와 사전 정보가 쓰인다. 심사에는 대사, 번역, 읽기, 수집할 표현과 사전 정보가 포함된다. 직접 가져온 자료도 심사를 요청하거나 이후 실습의 참고 자료로 사용될 수 있다. 개인 DB와 백업은 공개하지 않는다.

### 한 번 보충하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang en -target 5 -batch 3 -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -lang ja -target 5 -batch 3 -- node.exe $adapter
```

위 명령의 `-target 5`는 해당 언어의 미열람 목표를 다섯 편으로 설정한다. 이미 세 편이 있으면 두 편이 필요하다. 목표는 1~50편이다. `-batch`는 한 번에 계획할 서로 다른 과제의 상한이다. 기본값은 1이고 1~5 사이로 지정한다.

PC가 학습 이력과 재고를 보고 과제를 정한다. 한 편씩 작성하고 별도 세션에서 심사한다. 수정이 필요하면 작성자에게 사유를 돌려보내 한 번만 고치고 다시 독립 심사한다. 중단 없이 처음에 통과하면 두 번, 형식 오류를 고쳐 첫 심사를 통과하면 세 번, 심사 후 수정과 재심사까지 거치면 네 번 모델을 호출한다. 거절된 원고는 폐기한다. 승인되지 않은 실습은 미열람 수에 들어가지 않는다. [과제 선택과 검증 기준](../docs/ARCHITECTURE.md#pc의-실습-생산-과정)을 참고한다.

중단 후 같은 DB와 언어로 다시 실행하면 진행 중인 한 편의 마지막 저장 지점에서 이어간다. 아직 시작하지 않은 과제는 다시 계획한다. 같은 DB에서 같은 언어를 동시에 보충하지 않는다. 비정상 종료로 점유 기록이 남으면 최대 16분 후 다시 시도한다.

기존 DB를 업그레이드하기 전에 실행 중인 서비스를 종료하고 [백업](RECOVERY.md)한다. 마이그레이션 012는 이전 방식의 미완성 원고를 로컬 `archived_reviews`에 옮기고 기존 심사 중간 기록과 점유 기록을 정리한다. 보관한 원고는 자동 발행하지 않는다. 이미 발행한 실습과 사용자 학습 기록은 유지한다.

### 미열람 실습을 미리 보충하기

첫 학습 전에 사용할 언어의 재고를 채운다. 위에서 설정한 PowerShell 환경과 `$adapter`를 사용해 `backend`에서 유지 프로세스를 시작한다. 아래는 일본어 예시다. 영어도 필요하면 별도 PowerShell 창에서 `-lang en`으로 실행한다.

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -maintain 28 -low 21 -batch 3 -daily-calls 40 -- node.exe $adapter
```

다른 PowerShell 창에서 같은 DB의 재고를 확인한다.

```powershell
.\bin\study.exe -db data/demo.sqlite -check
```

위 설정에서는 5분마다 재고를 확인한다. 미열람 수가 21편 이하로 내려가면 28편까지 채운다. 보충 중 중단되면 재시작 후에도 목표까지 계속 채운다. 오류가 발생하면 30분 뒤 재시도한다.

재고가 보충선보다 높아도 목표에 빈자리가 있으면 30분마다 우선 복습 수요를 확인한다. 우선 보충에 실패하면 같은 프로세스에서는 6시간 후 다시 확인한다. 목표에 도달하면 기존 실습을 유지하고 다음 빈자리를 기다린다.

`-daily-calls`는 자동 보충의 DB별·언어별 UTC 일일 호출 한도다. 기본값은 40이고 범위는 5~200이다. 작성, 심사, 수정, 재심사는 각각 한 번씩 차감하며 실패한 호출도 포함한다. 재시작해도 사용량은 유지되고 UTC 날짜가 바뀌면 새 한도가 적용된다. 한도에 도달하거나 심사가 계속 실패하면 목표를 채우지 못할 수 있다. 수동 `-target`과 `-import`에는 이 한도가 적용되지 않는다.

### 생성 기록 확인

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -quality-stats
```

단계별 통계는 DB에 남아 있는 기록만 집계한다. 한 편이 수정 전후 두 번 심사될 수 있고 응답이 오기 전에 호출이 끊길 수도 있다. 실제 발행 편수, 심사 결과 수, 호출 횟수는 [각각 구분해 측정한다](../docs/verification.md#실제-생성-품질과-비용-확인).

자동 보충은 명시적으로 실행해야 한다. 동기화용 `-serve`는 별도 프로세스에서 같은 DB를 사용한다. Windows 작업 스케줄러에 등록할 경우 `study.exe`의 절대 경로와 시작 위치 `backend`, 같은 사용자 로그인 환경을 지정한다. 동일 언어의 유지 프로세스를 중복으로 실행하지 않는다.

운영 전환 시에는 테스트 DB와 분리하고 `FIRESTORE_EMULATOR_HOST`를 해제한 뒤 `-project`와 `-owner`를 지정한다. `demo-`로 시작하는 프로젝트에서만 소유자 기본값을 사용할 수 있다. PC는 Google Application Default Credentials를 사용한다. 실제 알림은 운영 프로젝트에서 `STUDY_FCM=1`로 켜며 공개 `sync` 토픽에 동기화 신호만 전송한다. 서비스 계정 키와 백업 파일은 저장소 밖에 둔다.
