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

`practice.json`은 직접 준비한 [실습 계약](../contracts/) 형식의 UTF-8 JSON 한 건이다. 파일 크기는 500,000바이트 이내이며 두 화자가 2~20번 발화한다. ID와 생성 시각을 생략하면 PC가 발급한다. 제목·번역·문맥상 의미는 한국어로, 일본어 발화에는 가나 읽기를 넣는다. `uses`에 사전의 의미 ID와 기본형을 함께 넣는다. 원문 범위, 언어, 사전 연결과 대화 중복을 검사하고 SQLite와 전송 대기열에 한 번에 반영한다. 뜻의 문맥 적합성과 대화의 자연스러움은 사람이 추가로 검토한다.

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

관심 분류는 최근에 선택한 서로 다른 실습 최대 24편에서 집계한다. 최근 평가가 어려웠던 의미부터, 같은 우선순위에서는 대화에서 접한 지 오래된 의미부터 다시 연습한다. 미열람 실습에 해당 의미가 이전과 다른 상황으로 등장하면 이미 준비된 것으로 본다. 제목이나 분류만 바꾼 같은 상황은 복습용으로 인정하지 않는다. 상황 설명에서 문장 부호와 띄어쓰기 차이는 무시한다. 같은 상황을 다른 말로 쓴 경우는 사람이 확인해야 한다. 같은 DB에서 같은 언어를 동시에 보충하면 한 작업만 생성 요청을 보낸다. 비정상 종료로 잠금이 남으면 최대 5분 후 다시 시도한다.

실제 생성은 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)를 설치하고 로그인한 뒤 사용량과 전송 범위를 확인하고 실행한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

```powershell
.\bin\study.exe -lang en -target 5 -- C:\Tools\codex-acp.exe
.\bin\study.exe -lang ja -target 5 -- C:\Tools\codex-acp.exe
```

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. 실제 설치 위치를 쓴다. JS 어댑터는 `node.exe`와 스크립트 절대 경로를 전달한다. 어댑터의 작업 폴더는 별도의 임시 경로다. 서비스는 읽기 전용 세션에 사전 조회와 상황 후보 MCP 도구를 제공하고 권한 요청은 거부한다. 모델은 사전에서 표제어와 의미 ID, 풀이, 품사, 용법, 예문과 관련 표현을 조회할 수 있다.

호출 전에 직접 가져온 실습에 개인적인 내용이 있는지 확인한다. 프롬프트에는 해당 언어의 최근 제목 최대 12개와 관심 분류, 기존 분류별 미열람 수 최대 24개가 들어간다. 복습 대상이 있으면 의미 ID와 기본형, 이전 상황 설명 최대 3개를 함께 보낸다. 제목과 상황 설명은 각각 첫 100자까지 전달한다.

목표 수량은 언어별 1~50개다. 생성한 대화에는 발화 4~8개와 한국어 상황 설명이 필요하다. 부족한 수만큼만 호출하고 실패 시 해당 실행을 멈춘다. 유효한 결과는 한 편씩 저장되어 다음 실행에서 이어진다. Windows 작업 스케줄러에서는 실행 프로그램에 `study.exe`의 절대 경로, 시작 위치에 `backend`의 절대 경로를 설정한다. 로그인 시 `-serve`를 시작하고 생성은 별도 일정으로 등록한다. 같은 생성 작업은 중복 실행하지 않는다. 각 작업에 동일한 DB 경로와 사용자 환경을 설정한다.

운영 전환 시에는 테스트 DB와 분리하고 `FIRESTORE_EMULATOR_HOST`를 해제한 뒤 `-project`와 `-owner`를 지정한다. `demo-`로 시작하는 프로젝트에서만 소유자 기본값을 사용할 수 있다. PC는 Google Application Default Credentials를 사용한다. 실제 알림은 운영 프로젝트에서 `STUDY_FCM=1`로 켜며 공개 `sync` 토픽에 동기화 신호만 전송한다. 서비스 계정 키와 백업 파일은 저장소 밖에 둔다.
