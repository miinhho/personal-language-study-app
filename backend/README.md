# PC에서 실습 준비하기

## 빌드와 DB 확인

Windows PowerShell에서 `backend`를 작업 폴더로 사용한다. 기존 DB를 업그레이드할 때는 먼저 [백업](RECOVERY.md)하고 기존 서비스를 종료한다. Go 버전은 [go.mod](go.mod)를 따르며 SQLite 빌드에는 64비트 C 컴파일러가 필요하다.

```powershell
$env:Path = "$HOME\scoop\apps\go\current\bin;C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = '1'
go build -o bin/study.exe ./cmd/server
if ($LASTEXITCODE) { throw '빌드 실패' }
.\bin\study.exe -db data/demo.sqlite -check
```

기본 DB는 `%APPDATA%\language-study\study.sqlite`다. 이 문서의 실험용 DB 경로는 `-db data/demo.sqlite`다. 생성과 전달 모두 같은 DB를 지정한다. 데모 프로젝트에서 `-sync`와 `-serve`를 실행할 때는 `-db`를 명시한다. 첫 실행은 디렉터리를 만들고 내장 Goose 마이그레이션을 적용한다. `-check`에서 복원 상태, 두 언어의 생성 설정, 미열람 수와 오늘 계획 진행 상황을 확인한다.

## 복원 후 생성 재개

[`-restore`로 복원한 DB](RECOVERY.md)는 생성을 멈춘 상태로 시작한다. 확인 전에는 `-daily`와 `-maintain`이 오류로 종료하며 Codex 호출은 발생하지 않는다. 복원 연습이라면 재개하지 않아도 된다.

1. 기존 PC 서비스를 종료하고 복원한 DB에 동기화를 연결한다. Android의 **학습 설정 → 새 실습**에서 영어와 일본어를 차례로 열어 **다시 보내기**를 누른다. 값을 바꿨다면 **저장**한다.
2. 동기화 후 복원한 경로로 `.\bin\study.exe -db $recovered -check`를 실행한다. `today`는 오늘 계획에 적용된 값이며, 계획을 세우기 전이라면 오늘 적용 가능한 값이다. `latest`는 PC가 받은 최신 하루 생성량과 미열람 상한이다. `default`는 아직 설정을 받지 못했다는 뜻이다.
3. 두 언어의 `latest`와 기기 값을 대조한다. 예를 들어 `today=3/21 latest=0/9`라면 오늘 계획은 3편으로 잡혀 있어도 기기에서 생성 중지를 요청했다. 기기 값과 다르면 동기화를 먼저 확인한다.
4. 아래 명령에 **기기에서 확인한 값**을 직접 입력한다. 영어 하루 3편·미열람 최대 21편이면 `3/21`, 일본어 생성 중지·미열람 최대 9편이면 `0/9`로 입력한다. 어느 한쪽이라도 PC의 최신 값과 다르면 생성 중단을 유지한다.

```powershell
$en = Read-Host '영어 하루 생성량/미열람 상한'
$ja = Read-Host '일본어 하루 생성량/미열람 상한'
.\bin\study.exe -db $recovered -resume-generation -confirm-en $en -confirm-ja $ja
if ($LASTEXITCODE) { throw '설정 대조 실패' }
.\bin\study.exe -db $recovered -check
```

재개 확인 명령은 설정을 변경하거나 실습을 만들지 않는다. 확인한 PC 날짜가 지난 뒤부터 [자동 실행](#매일-자동-실행하기)을 다시 사용할 수 있다. 기기의 변경 날짜나 복원된 계획에 더 늦은 날짜가 있다면 그 날짜까지 기다린다. 백업에 남은 당일 계획과 미완료 원고는 재실행하지 않는다.

## 사전에서 뜻 찾기

[사전 구축](../pipeline/README.md)을 마치면 기본 경로 `../pipeline/data/lexicon.sqlite`에서 조회할 수 있다. 다른 위치에 구축했다면 `-lexicon`으로 SQLite 파일을 지정한다. 사전은 읽기 전용이다.

```powershell
.\bin\study.exe -lang ja -lookup 急ぐ
.\bin\study.exe -lang ja -lookup 急いで
.\bin\study.exe -lang en -lookup bank -cue river
.\bin\study.exe -lang en -lookup run -offset 50
$senses = .\bin\study.exe -lang en -lookup train | ConvertFrom-Json
$senses | Format-Table id, gloss
.\bin\study.exe -lang en -related $senses[0].id
```

한 번에 최대 50건을 반환한다. 다음 페이지는 `-offset`을 50씩 늘린다. `-cue`에는 같은 언어의 기본형이나 의미 ID를 넣는다. 단서 벡터가 없으면 기존 순서를 유지한다. MCP의 `lookup`에서도 `offset`과 `cue`를 쓸 수 있다.

## 실습 파일 가져오기

[실습 계약](../contracts/README.md#원문과-선택-범위)에 맞는 UTF-8 JSON 한 건을 준비한다. 계약 테스트용 예시는 실제 사전 ID와 다를 수 있다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json
```

파일 크기는 500,000바이트 이내이며 두 화자가 2~20번 발화한다. ID와 생성 시각을 생략하면 PC가 발급한다. 제목·번역·문맥상 의미는 한국어로, 일본어 발화에는 가나 읽기를 넣는다. `uses`에 사전의 의미 ID와 기본형을 함께 넣는다. 원문 범위, 언어, 사전 연결과 대화 중복을 검사하고 SQLite와 전송 대기열에 한 번에 반영한다. 독립 심사도 받으려면 [Codex 연결](#codex로-매일-실습-생성)을 설정한 뒤 처음 가져올 때 다음 명령을 쓴다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json -- node.exe $adapter
```

어댑터를 생략하면 모델은 호출하지 않는다. 어댑터를 지정하면 한 번 심사하고, 승인받지 못하면 저장하지 않는다. 가져오기는 원문을 자동으로 고치지 않는다.

## Codex로 매일 실습 생성

실제 생성과 모델 검토에는 Node.js, 로그인된 Codex와 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)가 필요하다. 신뢰하는 어댑터만 사용하고 계정 사용량과 전송 범위를 먼저 확인한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

Windows PowerShell의 `backend` 폴더에서 설치한다. Codex CLI는 해당 계정으로 로그인해 둔다.

```powershell
npm.cmd install --prefix ../data/tools/acp6 --ignore-scripts --omit=optional --no-audit --no-fund @agentclientprotocol/codex-acp@2.18.0
$env:CODEX_PATH = (Get-Command codex.exe).Source
$adapter = (Resolve-Path ../data/tools/acp6/node_modules/@agentclientprotocol/codex-acp/dist/index.js).Path
```

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. JS 어댑터에는 `node.exe`와 스크립트 절대 경로를 전달한다. 서비스는 임시 작업 폴더를 사용하고 `gpt-6-luna` 모델과 읽기 전용 모드가 확인된 세션에서만 프롬프트를 보낸다. 권한 요청은 거부하고 사전 조회 MCP 도구를 제공한다. 읽기 전용 모드가 어댑터 자체의 모든 도구나 사용자 설정을 격리하지는 않는다. 어댑터와 Codex 설정에 연결된 도구도 확인한다.

외부 모델에 보낼 수 있는 자료인지 먼저 확인한다. 작성자는 최근 상황과 대화의 첫 발화, 분류별 열람과 어휘 노출 집계, 미열람 실습의 어휘와 사전 정보를 참고한다. 심사에는 대사, 번역, 읽기, 수집할 표현과 사전 정보가 포함된다. 직접 가져온 자료도 심사를 요청하거나 이후 실습의 참고 자료로 사용될 수 있다. 개인 DB와 백업은 공개하지 않는다.

### 오늘 분량 생성하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang en -daily -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -lang ja -daily -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -check
```

[하루 실습 수량](../docs/DOMAIN.md#하루-실습-수량)은 PC 현지 날짜별로 확정한다. `2/3 published, 1 remaining`이면 한 편이 남았다. `-daily`는 [심사를 통과해 발행한 편수](../docs/ARCHITECTURE.md#pc의-실습-생산-과정)가 계획에 못 미치면 실패 코드로 끝난다. 처음부터 0편을 계획한 날은 정상 종료한다.

### 매일 자동 실행하기

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -maintain -- node.exe $adapter
```

`-maintain`은 평소 5분마다 오늘의 남은 작업을 확인하고, 오류가 발생하면 30분 뒤 재시도한다. 영어도 필요하면 다른 PowerShell 창에서 `-lang en`으로 실행한다. 동기화는 같은 DB를 지정한 별도 `-serve` 프로세스에서 실행한다. Windows 작업 스케줄러를 사용한다면 같은 로그인 계정으로 실행하고 `study.exe`의 절대 경로와 시작 위치 `backend`를 지정한다.

### 호출 한도와 중단 복구

- 자동 생성은 수정이 없어도 작성·전체 심사·원문 대화 심사에 편당 최소 3회가 든다. 기본 일일 한도는 `max(40, 계획 편수 × 12)`회다. 작성·편집·심사 등 모델을 호출할 때마다 한 번씩 차감하고 실패한 호출도 센다. PC가 직접 적용한 카드 뜻 교정은 호출을 쓰지 않으며 뒤따르는 독립 재심사는 한 번 차감한다. `-daily-calls`로 2~200 사이를 지정할 수 있다.
- DB에는 언어별 사용 횟수와 미완료 작업이 남는다. 한도는 실행 옵션이므로 재시작할 때도 같은 값을 지정한다. 중단된 작업은 같은 날 같은 DB와 언어로 실행하면 마지막 저장 지점에서 이어진다.
- 한도를 모두 쓰면 자동 실행은 다음 날짜까지 추가 호출을 멈춘다. 사용량을 확인하고 같은 날 한도를 늘려 재개할 수 있다. 이미 사용한 횟수도 차감된다.

### 생성 기록 확인

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -quality-stats
```

단계별 통계는 DB에 남아 있는 기록만 집계한다. 전체 심사(`reviewer`)와 원문 대화 심사(`coherence`) 각각의 승인(`accepted`), 수정 요청(`revisionRequests`, 0이면 생략), 반려(`rejected`)를 구분한다. 같은 원고가 여러 번 심사될 수 있고 응답이 오기 전에 호출이 끊길 수도 있다. 실제 발행 편수, 심사 결과 수, 호출 횟수는 [각각 구분해 측정한다](../docs/verification.md#실제-생성-품질과-비용-확인).

## 전달과 백업

- [에뮬레이터와 PC 연결](../firebase/README.md#기기와-연결하기)에서 같은 DB로 한 번 전달하거나 계속 수신한다. 생성 프로세스는 전달을 담당하지 않는다.
- 운영 연결은 [Phase 5 체크리스트](../docs/verification.md#phase-5-체크리스트)를 따른다.
- [백업과 복원](RECOVERY.md)은 전달 상태와 PC가 이미 받은 학습 기록을 포함한다.
