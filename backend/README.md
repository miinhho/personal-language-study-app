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

## Codex로 매일 실습 생성

실제 생성과 모델 검토에는 로그인된 Codex와 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)가 필요하다. 신뢰하는 어댑터만 사용하고 계정 사용량과 전송 범위를 먼저 확인한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

Windows PowerShell의 `backend` 폴더에서 설치한다. Codex CLI는 해당 계정으로 로그인해 둔다.

```powershell
npm.cmd install --prefix ../data/tools/acp6 --ignore-scripts --omit=optional --no-audit --no-fund @agentclientprotocol/codex-acp@2.18.0
$env:CODEX_PATH = (Get-Command codex.exe).Source
$adapter = (Resolve-Path ../data/tools/acp6/node_modules/@agentclientprotocol/codex-acp/dist/index.js).Path
```

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. JS 어댑터에는 `node.exe`와 스크립트 절대 경로를 전달한다. 서비스는 임시 작업 폴더를 사용하고 Luna 모델과 읽기 전용 모드가 확인된 세션에서만 프롬프트를 보낸다. 권한 요청은 거부하고 사전 조회와 상황 후보 MCP 도구를 제공한다. 읽기 전용 모드가 어댑터 자체의 모든 도구나 사용자 설정을 격리하지는 않는다. 어댑터와 Codex 설정에 연결된 도구도 확인한다.

외부 모델에 보낼 수 있는 자료인지 먼저 확인한다. 작성자는 최근 상황, 분류별 열람과 어휘 노출 집계, 미열람 실습의 어휘와 사전 정보를 참고한다. 심사에는 대사, 번역, 읽기, 수집할 표현과 사전 정보가 포함된다. 직접 가져온 자료도 심사를 요청하거나 이후 실습의 참고 자료로 사용될 수 있다. 개인 DB와 백업은 공개하지 않는다.

### 오늘 분량 생성하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang en -daily -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -lang ja -daily -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -check
```

`-daily`는 해당 언어의 오늘 분량을 처리하고 종료한다. PC의 현지 날짜를 기준으로 첫 실행 때만 오늘 만들 수량을 정한다. 기본값은 하루 3편, 미열람 최대 21편이다. 이미 20편이 있다면 오늘은 한 편만 계획한다. 그 뒤 여러 편을 열어도 같은 날 다시 실행해서 새 분량을 늘릴 수 없다. PC가 꺼져 있던 날의 몫은 이월하지 않는다.

오늘 계획이 3편이면 심사를 통과해 저장과 전송 예약까지 끝난 실습이 3편이어야 완료된다. `2/3 published, 1 remaining`은 한 편이 더 필요하다는 뜻이다. 미완료로 중단되면 `-daily`는 실패 코드로 종료한다. `-check`로 현지 날짜의 진행 상황을 확인할 수 있다. 일시 중단이나 미열람 상한으로 처음부터 계획이 0편이면 정상 종료한다.

Android 설정 화면에서 영어와 일본어를 함께 확인하고 각 언어의 하루 수량(0~10편)과 미열람 상한(1~100편)을 조절한다. 하루 수량 0은 해당 언어의 생성을 멈춘다. 변경 사항은 `-sync` 또는 `-serve`로 PC에 전달한다. 변경일 다음 날부터 적용하며, 늦게 도착하면 이미 세운 계획을 유지한다. 상한을 낮춰도 기존 자료는 삭제하지 않는다.

한 편씩 작성하고 별도 세션에서 심사한다. 원고마다 형식·사전 연결 교정 한 번과 심사에 따른 편집 최대 두 번을 허용한다. 수정본도 독립 심사를 받는다. 원고 탈락 시 같은 과제로 새 장면을 작성한다. 두 원고가 연속 탈락한 과제는 남은 과제 뒤로 보내 다시 시도한다. 이미 발행한 실습은 그대로 둔다. [과제 선택과 검증 기준](../docs/ARCHITECTURE.md#pc의-실습-생산-과정)을 참고한다.

기존 DB를 업그레이드하기 전에 실행 중인 서비스를 종료하고 [백업](RECOVERY.md)한다. 마이그레이션 012는 이전 방식의 미완성 원고를 로컬 `archived_reviews`에 옮기고 기존 심사 중간 기록과 점유 기록을 정리한다. 보관한 원고는 자동 발행하지 않는다. 이미 발행한 실습과 사용자 학습 기록은 유지한다. 마이그레이션 014는 버려진 원고를 완료로 세던 진행 위치를 실제 발행 수에 맞춘다. 당일 남은 분량은 다음 실행에서 재개한다.

### 매일 자동 실행하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -maintain -- node.exe $adapter
```

`-maintain`은 평소 5분마다 오늘의 남은 작업을 확인하고, 오류가 발생하면 30분 뒤 재시도한다. 영어도 필요하면 다른 PowerShell 창에서 `-lang en`으로 실행한다. 동기화는 같은 DB를 지정한 별도 `-serve` 프로세스에서 실행한다. Windows 작업 스케줄러를 사용한다면 같은 로그인 계정으로 실행하고 `study.exe`의 절대 경로와 시작 위치 `backend`를 지정한다.

`-daily`와 `-maintain`은 언어별 일일 계획과 사용한 호출 수를 DB에 보관한다. 한도는 실행할 때 지정한다. 재시작 시 옵션을 생략하면 기본 한도를 적용하므로 별도 한도를 유지하려면 같은 옵션을 전달한다. 기본 호출 한도는 최초 계획 수량에 12를 곱한 값과 40 중 큰 값이다. `-daily-calls`로 2~200 사이에서 지정할 수 있다. 작성, 심사, 수정, 재심사에 각각 한 번을 쓰고 실패한 호출도 센다. 한도를 소진하면 미완료로 남고 자동 작업은 다음 현지 날짜까지 추가 호출을 멈춘다. 같은 날 한도를 높여 다시 실행하면 이미 사용한 횟수를 포함해 마지막 저장 지점에서 이어간다. 자정이 지나면 전날 부족분을 이월하지 않는다.

### 생성 기록 확인

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -quality-stats
```

단계별 통계는 DB에 남아 있는 기록만 집계한다. 심사(`reviewer`)의 승인(`accepted`), 수정 요청(`revisionRequests`, 0이면 생략), 반려(`rejected`)를 구분한다. 한 편이 수정 전후 두 번 심사될 수 있고 응답이 오기 전에 호출이 끊길 수도 있다. 실제 발행 편수, 심사 결과 수, 호출 횟수는 [각각 구분해 측정한다](../docs/verification.md#실제-생성-품질과-비용-확인).

운영 전환 시에는 테스트 DB와 분리하고 `FIRESTORE_EMULATOR_HOST`를 해제한 뒤 `-project`와 `-owner`를 지정한다. `demo-`로 시작하는 프로젝트에서만 소유자 기본값을 사용할 수 있다. PC는 Google Application Default Credentials를 사용한다. 실제 알림은 운영 프로젝트에서 `STUDY_FCM=1`로 켜며 공개 `sync` 토픽에 동기화 신호만 전송한다. 서비스 계정 키와 백업 파일은 저장소 밖에 둔다.
