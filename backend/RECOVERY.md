# PC 학습 DB 백업과 복원

PC DB에는 실습 원문, 아직 전달하지 않은 실습, 전송 확인 상태와 PC가 수신한 학습 기록이 있다. 백업 시점 이후의 학습이나 기기에만 남은 기록은 복구할 수 없다. [사전](../pipeline/README.md)과 서명 키, 인증 설정은 별도로 보관한다.

## 실행 중인 DB 백업

PowerShell에서 `backend` 폴더로 이동한다. 예시의 `$live`는 [PC 서비스](README.md#빌드와-db-확인)의 기본 DB다. 서비스를 시작할 때 `-db`를 지정했다면 같은 경로로 바꾼다. 결과 파일에는 개인 학습 정보가 포함되므로 본인만 읽을 수 있는 로컬 NTFS 폴더를 사용한다.

```powershell
$live = Join-Path $env:APPDATA 'language-study\study.sqlite'
$folder = Join-Path $env:LOCALAPPDATA 'language-study\backups'
New-Item -ItemType Directory -Path $folder -Force | Out-Null
$backup = Join-Path $folder "study-$(Get-Date -Format yyyyMMdd-HHmmss).sqlite"
.\bin\study.exe -db $live -backup $backup
if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $backup)) { throw '백업 실패' }
```

SQLite가 WAL에 커밋된 변경까지 포함해 일관된 사본을 만든다. 서비스 실행 중 DB 파일만 탐색기로 복사하면 최근 기록이 빠질 수 있다. 백업 후 다른 저장 장치에도 사본을 보관한다.

## 새 경로에서 복구 확인

직접 만든 백업을 사용한다. 새 터미널에서는 `$backup`에 복원할 파일의 절대 경로를 지정한다. 아래 명령은 기본 DB를 건드리지 않는다.

```powershell
$recovered = Join-Path $env:APPDATA "language-study\recovered-$(Get-Date -Format yyyyMMdd-HHmmss).sqlite"
.\bin\study.exe -restore $backup -db $recovered
if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $recovered)) { throw '복원 실패' }
.\bin\study.exe -db $recovered -check
```

백업과 복원은 대상을 새로 만들며, 같은 이름의 DB나 WAL·SHM·저널 파일이 있으면 중단한다. 대상 폴더는 미리 만들어 두고 SQLite 사본과 작업 공간을 위한 여유 용량을 확보한다. 무결성과 외래 키를 검사한 뒤 하드 링크로 최종 파일을 만들므로 하드 링크를 지원하는 파일시스템이 필요하다. 프로세스를 강제 종료하면 대상 폴더에 `.study-snapshot-*` 임시 폴더가 남을 수 있다. 미완성 파일은 복원에 사용하지 않는다.

이전 버전은 복원한 사본에만 마이그레이션을 적용한다. 기존 생성 작업의 임시 점유 기록은 해제하고 전송 대기열은 유지한다. 현재 프로그램보다 새로운 버전의 DB에는 해당 버전을 지원하는 프로그램을 사용한다.

## 서비스 전환

1. 백업 시점과 언어별 미열람 수를 확인한다. 복원 연습만 할 때는 여기서 끝낸다.
2. 실제 전환 전에 기존 서비스를 중지하고 일일 생성 작업을 일시 중단한다. 기존 DB와 백업은 그대로 보관한다.
3. [서비스와 예약 작업](README.md#매일-자동-실행하기)의 모든 `-db` 인자를 같은 복원 경로로 변경한다. 동일 소유자에 두 DB를 동시에 연결하지 않는다.
4. 원래 프로젝트와 소유자 설정으로 서비스를 재개한다. 복원 시점의 미확인 실습은 다시 전송될 수 있다. 기기에서 실습과 학습 기록을 대조한다.

복원한 DB는 생성이 일시 중지된다. [복원 후 생성 재개](README.md#복원-후-생성-재개)에서 정책을 비교하고 명시적으로 재개한다. 생성은 PC 날짜 기준으로 빨라도 다음 날 시작한다.

## 새 기기에 미열람 실습 다시 보내기

PC가 수신한 학습 기록상 아직 열지 않은 실습 중, PC가 이전 기기의 수신 확인(ACK)을 저장한 실습을 다시 보낼 수 있다. 기기에만 남은 학습 기록은 PC가 알 수 없다. 가능하면 먼저 `-sync`로 이벤트를 수신하고 기기 기록과 대조한다. 백업 후 새 기기는 복구가 끝날 때까지 연결하지 않는다.

1. PC의 `-serve`, `-sync`와 같은 DB를 사용하는 생성 작업 및 예약 작업을 모두 중지한다. 복구 명령은 이 DB와 원격 전달함을 단독으로 사용해야 한다.
2. `backend`에서 기존 DB의 절대 경로, 기존 서비스와 동일한 프로젝트와 소유자를 명시한다. 아래 값은 실제 사용 중인 설정으로 바꾼다. 테스트는 [Firebase 데모](../firebase/README.md)를 사용한다.

```powershell
$live = '기존 DB의 절대 경로'
$project = '기존 프로젝트 ID'
$owner = '기존 소유자 UID'
.\bin\study.exe -db $live -project $project -owner $owner -redeliver-unread
if ($LASTEXITCODE -ne 0) { throw '재전송 준비 중 일부 항목이 실패했습니다' }
```

원격 본문이 로컬과 일치할 때만 ACK를 조건부로 해제한다. 원격 문서가 없으면 같은 ID와 본문으로 복원한다. 이미 대기 중인 동일 문서도 재시도할 수 있다. 다른 본문이나 잘못된 문서는 덮어쓰지 않는다. 항목별 실패가 있어도 완료된 항목은 유지된다. 오류 원인을 확인한 뒤 서비스를 중지한 상태에서 다시 실행할 수 있다.

3. 기존 설정으로 `-serve`를 재개하고 새 기기를 연결한다. 로컬 전송 대기는 새 기기의 ACK를 PC가 확인할 때까지 유지된다. 이미 새 기기가 수신한 항목에 명령을 다시 실행하면 또 해제될 수 있으므로 필요한 경우에만 실행한다.
4. 기기 수신과 학습 기록을 확인한 뒤 생성 작업을 재개한다. 새 기기에 자동 복원되지 않는 과거 열람 자료와 기기에만 남은 기록은 별도로 확인한다.
