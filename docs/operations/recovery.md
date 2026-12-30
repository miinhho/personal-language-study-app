# PC 학습 DB 백업과 복원

휴대폰만 교체할 때는 [새 기기에서 복원을 요청](sync.md#기기를-바꿀-때)한다. PC의 학습 DB를 복원할 때는 원본과 다른 경로에서 백업을 먼저 열어 보고, 기록을 확인한 뒤 서비스를 전환한다.

PC DB에는 실습 원문, 아직 전달하지 않은 실습, 전송 확인 상태와 PC가 수신한 학습 기록이 있다. 백업 파일만으로는 백업 시점 이후의 학습이나 기기에만 남은 기록을 복구할 수 없다. 프로젝트·소유자 연결 정보, 생성 설정, 일일 계획과 당시의 미완료 원고는 함께 복사된다. [사전](../dictionary/build.md)과 서명 키, 인증 설정은 별도로 보관한다.

## 실행 중인 DB 백업

Windows 상시 서비스는 현지 날짜가 바뀐 뒤 처음 실행할 때 `<DB>.backups\study-auto-YYYY-MM-DD.sqlite`를 만든다. 서비스가 계속 실행 중이면 최대 5분 간격으로 날짜를 확인한다. 실패하면 5분 뒤 재시도하고 정상적으로 백업한 최근 사본 7개를 보관한다. PC가 꺼져 있던 날은 건너뛰므로 최근 7일보다 더 오래된 사본이 남을 수 있다.

Windows에서 `Study.ps1 Update`로 실행 파일을 교체하면 교체 직전 DB를 `<DB>.before-yyyyMMdd-HHmmss-fff.sqlite`로 저장한다. 업데이트가 끝나면 원본 DB를 검사하고 정상적인 업데이트 사본을 최신 2개까지 보관한다. 직전 실행 파일과 시작 스크립트는 `%LOCALAPPDATA%\LanguageStudy\rollback.zip` 한 개에 함께 보관한다. 같은 실행 파일로 다시 업데이트하면 백업을 추가하지 않고 정리만 재시도한다.

수동 백업에는 위 두 파일 이름을 쓰지 않는다. 미래 시각의 파일, 손상된 사본, SQLite 보조 파일이 붙은 사본은 자동 정리와 보관 개수에서 제외한다. 디스크 고장에 대비하려면 다른 디스크에도 사본을 보관한다.

PowerShell에서 `backend` 폴더로 이동한다. 예시는 [PC 서비스 안내](backend.md#빌드와-db-확인)에서 만든 데모 DB를 사용한다. 개인 자료를 백업할 때는 첫 줄을 실제 서비스의 `-db` 경로로 바꾼다. `-db`를 생략했다면 `$env:APPDATA\language-study\study.sqlite`가 원본이다. 결과 파일에는 개인 학습 정보가 포함되므로 본인만 읽을 수 있는 로컬 NTFS 폴더를 사용한다.

```powershell
$live = (Resolve-Path -LiteralPath 'data\demo.sqlite' -ErrorAction Stop).Path
$folder = Join-Path $env:LOCALAPPDATA 'language-study\backups'
New-Item -ItemType Directory -Path $folder -Force -ErrorAction Stop | Out-Null
$backup = Join-Path $folder "study-$(Get-Date -Format yyyyMMdd-HHmmss).sqlite"
.\bin\study.exe -db $live -backup $backup
if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $backup)) { throw '백업 실패' }
```

SQLite가 WAL에 커밋된 변경까지 포함해 일관된 사본을 만든다. 서비스 실행 중 DB 파일만 탐색기로 복사하면 최근 기록이 빠질 수 있다. 백업 후 다른 저장 장치에도 사본을 보관한다.

## 새 경로에서 복구 확인

직접 만든 백업을 사용한다. **서비스가 백업 파일을 직접 열면 새 실습이 자동으로 생성될 수 있다.** 반드시 `-restore`로 별도의 작업용 DB를 만든다. 새 터미널에서는 `$backup`에 복원할 파일의 절대 경로를 지정한다. 아래 명령은 기본 DB를 건드리지 않는다.

```powershell
$backup = (Resolve-Path -LiteralPath $backup -ErrorAction Stop).Path
$destination = Join-Path $env:LOCALAPPDATA 'language-study\recovered'
New-Item -ItemType Directory -Path $destination -Force -ErrorAction Stop | Out-Null
$recovered = Join-Path $destination "recovered-$(Get-Date -Format yyyyMMdd-HHmmss).sqlite"
.\bin\study.exe -restore $backup -db $recovered
if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $recovered)) { throw '복원 실패' }
.\bin\study.exe -db $recovered -check
```

백업과 복원은 대상을 새로 만들며, 같은 이름의 DB나 WAL·SHM·저널 파일이 있으면 중단한다. 대상 폴더는 미리 만들어 두고 SQLite 사본과 작업 공간을 위한 여유 용량을 확보한다. 무결성과 외래 키를 검사한 뒤 하드 링크로 최종 파일을 만들므로 하드 링크를 지원하는 파일시스템이 필요하다. 프로세스를 강제 종료하면 대상 폴더에 `.study-snapshot-*` 임시 폴더가 남을 수 있다. 미완성 파일은 복원에 사용하지 않는다.

복원한 사본에서는 생성 작업의 임시 점유를 해제하고 전송 대기열은 유지한다. 최초 배포용 스키마와 호환되지 않는 개발 DB는 열지 않는다. 원본을 보존하고 새 경로를 지정한다.

## 서비스 전환

1. `-check`에서 `generation paused after restore`를 확인한다. 백업 시점과 언어별 생성 설정·미열람 수를 대조한다. 복원 연습만 할 때는 여기서 끝내고 동기화와 생성은 실행하지 않는다.
2. 실제 전환 전에 기존 서비스를 중지하고 일일 생성 작업을 일시 중단한다. 기존 DB와 백업은 그대로 보관한다. 연결 이력이 있는 백업은 **서비스 시작 전에** [기존 휴대폰과 대조](#기존-휴대폰과-대조)를 마친다.
3. [Windows 자동 실행](backend.md#windows-자동-실행)은 `.\windows\Study.ps1 Stop` 후 `.\windows\Study.ps1 Install -Project $project -Owner $uid -Database $recovered -Generate`로 전환하고 `.\windows\Study.ps1 Start`를 실행한다. 복원 보호가 적용돼 있어 설정을 대조할 때까지 동기화와 백업만 진행한다. 수동 작업은 모든 `-db` 인자를 같은 복원 경로로 변경한다. 동일 소유자에 두 DB를 동시에 연결하지 않는다.
4. 기존 서비스의 프로젝트와 소유자 설정을 유지한 채 동기화만 재개한다. 데모 DB를 복원하는 경우에만 [로컬 에뮬레이터](../development/firebase.md#기기와-연결하기)를 사용하고 예시의 `-db`에 `$recovered`를 지정한다. 백업 전에 이미 프로젝트와 소유자가 연결돼 있으면 다른 대상과의 연결은 거부된다. 복원 시점의 미확인 실습은 다시 전송될 수 있다. 기기에서 실습과 학습 기록을 대조한다.
5. [복원 후 생성 재개](backend.md#복원-후-생성-재개)에 따라 두 언어 설정을 기기에서 다시 보낸 뒤 PC에서 명시적으로 확인한다. Windows에서는 확인이 끝나면 `.\windows\Study.ps1 Start`로 재시작한다. 생성은 PC 날짜 기준으로 빨라도 다음 날 시작한다.

## 기존 휴대폰과 대조

복원한 PC에는 백업 뒤에 수신한 기록이 없을 수 있다. 일반 동기화와 새 기기 복원은 대조가 끝날 때까지 차단된다. 원래 프로젝트와 소유자를 지정하고 서비스가 중지된 상태에서 실행한다. 운영 Windows 설치에서는 PC 전용 인증 파일을 사용한다.

```powershell
$env:GOOGLE_APPLICATION_CREDENTIALS = "$env:LOCALAPPDATA\LanguageStudy\gcloud\application_default_credentials.json"
.\bin\study.exe -db $recovered -project $project -owner $uid -recover-batches
```

`waiting`이면 기존 휴대폰에서 동기화를 실행하고 같은 명령을 반복한다. 대조 중에는 앱이 동기화를 보류한다. PC는 전환 전 대기열을 먼저 받고, 휴대폰이 보관한 묶음 중 누락분을 순서대로 반영한다. `complete`가 나오면 서비스를 전환하고 같은 휴대폰에서 다시 동기화한다. 묶음 전송을 시작하지 않은 계정은 구형 기록의 누락분을 별도로 확인한다.

이전 요청이 다른 백업에 속하거나 휴대폰을 바꾼 뒤라면 우선 해당 휴대폰의 최신 PC 백업을 찾는다. 복구할 DB와 휴대폰을 확정한 뒤에만 위 명령에 `-replace-recovery`를 한 번 추가한다. 기존 임시 요청을 폐기하고 현재 설치의 첫 묶음부터 다시 요청한다. 이후에는 옵션을 뺀다. 설치 이전의 기록 ID 목록이 다르거나 필요한 실습 원문이 백업에 없으면 복구를 중단한다. 해당 자료가 있는 백업이 필요하다. 양쪽의 로컬 사본을 동시에 잃으면 Firestore에서 전체 기록을 복구할 수 없다.

## 새 기기에 학습 기록 전체 보내기

휴대폰만 교체한다면 PC의 DB와 서비스를 그대로 사용한다. [이전 기기를 동기화한 뒤 새 기기에서 요청](sync.md#기기를-바꿀-때)하면 상시 서비스가 전달한다. PC에서 직접 동기화하는 환경에서는 요청이 올라온 다음 `-sync`를 실행한다. PC 백업 복구 명령인 `-restore`를 실행할 필요는 없다.

전체 복원을 지원하는 서비스와 [소유자 규칙](../development/firebase.md#전달-기록과-복구)을 먼저 적용하고 앱을 업데이트한다. 이전 PC 프로그램은 새 이벤트의 순서 필드를 인식하지 못한다.

## 새 기기에 미열람 실습 다시 보내기

PC가 수신한 학습 기록상 아직 열지 않은 실습 중, PC가 이전 기기의 수신 확인(ACK)을 저장한 실습을 다시 보낼 수 있다. 기기에만 남은 학습 기록은 PC가 알 수 없다. 가능하면 먼저 `-sync`로 이벤트를 수신하고 기기 기록과 대조한다. 동기화한 뒤 백업을 만든다. 재전송 준비가 끝날 때까지 새 기기는 연결하지 않는다.

1. PC의 `-serve`, `-sync`와 같은 DB를 사용하는 생성 작업 및 예약 작업을 모두 중지한다. 복구 명령은 이 DB와 원격 전달함을 단독으로 사용해야 한다.
2. `backend`에서 기존 DB의 절대 경로, 기존 서비스와 동일한 프로젝트와 소유자를 명시한다. 아래 값은 실제 사용 중인 설정으로 바꾼다. 테스트는 [Firebase 데모](../development/firebase.md)를 사용한다.

```powershell
$live = '기존 DB의 절대 경로'
$project = '기존 프로젝트 ID'
$owner = '기존 소유자 UID'
.\bin\study.exe -db $live -project $project -owner $owner -redeliver-unread
if ($LASTEXITCODE -ne 0) { throw '재전송 준비 중 일부 항목이 실패했습니다' }
```

`requeued`는 PC에서 다시 전송 대기로 바뀐 건수다. 원격 문서가 없으면 같은 ID와 본문으로 복원하고(`restored`), 본문이 로컬과 일치하면 ACK를 해제하거나(`released`) 이미 대기 중인 문서를 확인한다(`already_pending`). 다른 본문이나 잘못된 문서는 덮어쓰지 않는다. 항목별 실패가 있어도 완료된 항목은 유지된다. 오류 원인을 확인한 뒤 서비스를 중지한 상태에서 다시 실행할 수 있다.

3. 기존 설정으로 `-serve`를 재개하고 새 기기를 연결한다. 로컬 전송 대기는 새 기기의 ACK를 PC가 확인할 때까지 유지된다. 이미 새 기기가 수신한 항목에 명령을 다시 실행하면 또 해제될 수 있으므로 필요한 경우에만 실행한다.
4. 기기 수신과 학습 기록을 확인한 뒤 생성 작업을 재개한다. 새 기기에 자동 복원되지 않는 과거 열람 자료와 기기에만 남은 기록은 별도로 확인한다.
