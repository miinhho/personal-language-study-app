# PC에서 실습 준비하기

직접 쓴 대화가 있으면 [파일로 가져온다](#실습-파일-가져오기). 매일 새 대화를 받고 싶으면 [Codex 연결](#codex로-매일-실습-생성)을 준비한다. 두 방법 모두 같은 [사전](../dictionary/build.md)을 사용한다.

실습을 만들면 PC에 저장되고 전송을 기다린다. 휴대폰에서 받으려면 [로컬 연결](../development/firebase.md#기기와-연결하기)이나 [Windows 자동 실행](#windows-자동-실행)을 설정한다.

## 빌드와 DB 확인

[go.mod](../../backend/go.mod)에 맞는 Go와 SQLite 빌드용 64비트 C 컴파일러를 PATH에 추가한다. 아래는 GCC를 쓰는 Windows PowerShell 예시다. 이 문서의 명령은 `backend`에서 실행한다.

사용 중인 실행 파일을 교체할 때는 기존 버전으로 먼저 [백업](recovery.md)하고 서비스를 종료한다. **`-check`는 지정한 파일이 없으면 새 DB를 만든다.** 기존 기록을 확인하려면 먼저 `Resolve-Path`로 파일 위치를 확인한다.

```powershell
go version
gcc --version
$env:CGO_ENABLED = '1'
go build -o bin/study.exe ./cmd/server
if ($LASTEXITCODE) { throw '빌드 실패' }
.\bin\study.exe -db data/demo.sqlite -check
```

실습 생성·전달 예시는 데모 전용 `data/demo.sqlite`를 쓴다. 실습을 만들고 휴대폰으로 보낼 때, 그리고 백업할 때 같은 파일을 지정한다. `-db`를 생략하면 Windows에서 `%APPDATA%\language-study\study.sqlite`를 사용한다. 데모 프로젝트의 `-sync`와 `-serve`에는 `-db`가 필수다.

현재 스키마와 호환되지 않는 미배포 개발 DB는 원본을 보존하고 새 경로에서 시작한다.

| `-check` 표시 | 확인할 내용 |
|---|---|
| `generation recovery: no hold` | 복원에 따른 생성 차단이 없다. |
| `today=3/21 latest=0/9` | 오늘의 설정은 하루 3편·미열람 상한 21편이다. PC가 받은 설정 중 변경 시점이 가장 늦은 값은 생성 중지·상한 9편이다. 괄호 안은 변경일이고 `default`는 받은 설정이 없다는 뜻이다. |
| `unread` | PC가 열람을 확인하지 못한 편수다. 아직 전송 중인 실습도 포함된다. |
| `not started` | 오늘 계획이 아직 없다. `today`는 지금 시작하면 적용할 설정이다. |
| `2/3 published, 1 remaining, ACP calls=8, default limit=9` | 오늘 계획 3편 중 2편을 발행했다. 자동 생성에 8회를 썼고 기본 한도는 9회다. `-daily-calls`로 따로 정한 한도는 해당 실행에서만 `invocation limit`으로 표시한다. |

## 실습당 몇 개를 저장했는지 확인하기

Windows 자동 실행에 등록한 학습 DB에서 마지막으로 동기화된 기록을 읽는다. 서비스가 실행 중이어도 된다. 이 명령은 파일을 생성하거나 마이그레이션하지 않으며, 학습 원문이나 식별자를 출력하지 않는다.

```powershell
$db = (Get-Content "$env:LOCALAPPDATA/LanguageStudy/settings.json" -Raw | ConvertFrom-Json).database
.\bin\study.exe -db $db -lang en -learning-stats
.\bin\study.exe -db $db -lang ja -learning-stats
```

- `completedPractices`는 현재 완료 상태인 실습 수다. 완료를 취소하면 빠지고, 다시 열어 추가한 표현은 반영된다. 같은 카드를 한 실습의 여러 위치에서 담아도 한 번만 센다.
- `words`는 사전 단어, `chunks`는 구문, `manual`은 직접 선택한 표현이다. `expressions`는 이 셋의 합이고 `kanji`는 별도로 센다. `mean`은 저장이 없는 실습까지 포함한 평균이다. 완료한 실습이 없으면 `null`이다. `histogram`에서 `"0": 3`은 해당 종류를 하나도 저장하지 않은 실습이 3편이라는 뜻이다.
- `kanjiSources`는 한자를 저장한 원문 위치 수다. 단어를 저장하지 않고 한자만 담아도 포함한다. `kanjiSourcePairs`를 위치 수로 나누면 위치당 저장한 한자 수를 알 수 있다. 한자 후보가 보인 횟수는 이 DB에 없다.
- `allExpressionReviews`와 `allKanjiReviews`는 완료 여부와 무관하게 해당 언어의 전체 카드에서 집계한다. 단어와 문장 복습은 같은 기억 기록을 쓴다. `firstRatings`와 `repeatRatings`는 카드별 첫 평가와 이후 평가를 점수 1~4 순서로 센 배열이다. `meanSecondsToFirstRating`은 첫 수집부터 첫 평가까지의 평균 초다. 아직 복습하지 않았거나 기기 시각 차이로 음수가 나온 카드는 시간 계산에서 빼고 표본 수를 `timedFirst`에 표시한다.

## 사전에서 뜻 찾기

[사전 구축](../dictionary/build.md)을 마치면 기본 경로 `../pipeline/data/lexicon.sqlite`에서 조회할 수 있다. 다른 위치에 구축했다면 `-lexicon`으로 SQLite 파일을 지정한다. 사전은 읽기 전용이다.

```powershell
.\bin\study.exe -lang ja -lookup 急ぐ
.\bin\study.exe -lang ja -lookup 急いで
.\bin\study.exe -lang en -lookup bank -cue river
.\bin\study.exe -lang en -lookup run -offset 50
$senses = .\bin\study.exe -lang en -lookup train | ConvertFrom-Json
$senses | Format-Table id, lemma, partOfSpeech, gloss
.\bin\study.exe -lang en -related $senses[0].id
```

활용형은 원문에 나온 그대로 조회한다. 여러 표제어가 나오면 문장 속 품사와 뜻을 먼저 대조한다. `-cue`에는 같은 언어의 기본형이나 의미 ID를 넣어 후보 순서를 조정한다. 단서 벡터가 없으면 기존 순서를 유지한다. 한 번에 최대 50건을 반환하므로 다음 페이지는 `-offset`을 50씩 늘린다.

MCP의 `lookup`에서도 `offset`과 `cue`를 쓸 수 있다. 사전이 제공하는 품사는 `lookup`의 각 결과에서 `partOfSpeech`, `situations`의 대상 의미에서 `target.partOfSpeech`로 확인한다.

## 실습 파일 가져오기

[실습 계약](../../contracts/README.md#원문과-선택-범위)에 맞는 UTF-8 JSON 한 건을 준비한다. 예시는 저장소 루트의 `data/practice.json`을 읽는다. 계약 테스트 파일에 있는 ID는 실제 사전과 다를 수 있으므로 [사전 조회](#사전에서-뜻-찾기)로 확인한다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json
```

- 파일은 500,000바이트 이내다. 가져올 때 명령줄 옵션 `-lang`은 생략하고 파일의 `lang`에 `en` 또는 `ja`를 지정한다. `mine`으로 두 화자를 구별하고 총 2~20개 발화를 넣는다. 제목, 번역, 표현의 뜻은 한국어로 쓰고 일본어에는 가나 읽기를 넣는다.
- 일본어 실습은 [발화별 독음 범위](../../contracts/README.md#일본어-독음)와 전체 읽기를 함께 넣는다. 기존 파일처럼 모든 줄에 전체 읽기만 있으면 버전 1로 가져온다.
- 발화마다 `uses`를 넣고 용례가 없으면 `[]`로 둔다. 실습 전체에 실제 사전의 `sense`와 `lemma`를 쓰는 용례가 한 개 이상 필요하다. `uses`와 `chunks` 모두 원문의 UTF-16 시작·끝 위치를 지정한다.
- `id`와 `createdAt`은 생략하면 PC가 발급한다. **`id`를 생략하면 모든 `chunks[].sense`도 생략한다.** ID를 지정해도 구절의 의미 ID는 자동으로 채워진다. 직접 넣을 때는 [구절 ID 규격](../../contracts/README.md#원문과-선택-범위)과 정확히 일치해야 한다.

위 명령은 모델을 호출하지 않는다. 사전과 원문 범위를 확인한 뒤 실습과 전송 대기를 한 번에 저장한다. 직접 가져온 실습도 열기 전까지는 미열람 수에 포함된다. 오늘 자동으로 몇 편을 만들었는지 셀 때는 제외한다.

모델 심사를 원하면 [Codex 연결](#codex로-매일-실습-생성)을 설정한 뒤 처음부터 아래 명령을 쓴다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json -- node.exe $adapter
```

파일 검사 후 모델 심사를 한 번 요청한다. 원본을 그대로 승인한 경우에만 저장한다. 교정이 필요하면 파일을 직접 고쳐 다시 가져온다. 이 호출은 자동 생성의 `-daily-calls` 한도와 별도다. 이미 저장한 파일을 다시 심사하면 중복 거부 전에도 호출이 발생할 수 있다.

### 기존 대화에 단어 카드 추가하기

이전에 생성한 실습 JSON 한 편에 단어 카드를 추가할 때는 [Codex 연결](#codex로-매일-실습-생성)을 준비하고 기존 기기와 동기화하던 DB를 지정한다. ID와 발행 시각을 포함해 파일 내용이 PC에 저장된 원본과 같아야 한다.

```powershell
.\bin\study.exe -db data/demo.sqlite -import ..\data\practice.json -enrich -- node.exe $adapter
```

현재 분류에 속한 2~8개 발화가 대상이다. 이미 보강한 대화이거나 파일이 DB의 원본과 다르면 호출 전에 중단한다. 파일 검사 후 하루 생성 한도와 별개로 심사를 한 번만 요청한다. 새 카드가 없거나 기존 카드가 빠지거나 화자·원문이 바뀐 경우에는 저장하지 않는다. 추가하는 용례는 원문 범위와 사전의 표기·의미 ID를 확인한다.

보강본은 제목 끝에 ‘· 단어 보강’을 붙여 새 ID로 한 번만 발행한다. 원래 실습, 기존 수집 항목과 복습 기록은 그대로 유지된다. 같은 기기에 두 판을 모두 전송하면 별개의 실습으로 보인다. 빈 DB에서도 보강본만 만들 수 있지만 원본이 없는 DB로 기존 기기를 동기화하면 원래 실습의 학습 기록을 확인할 수 없다.

## 이전 실습에 학습 자료 보완하기

**기존 PC DB를 변경하고 이미 받은 실습도 다시 전송한다.** [백업](recovery.md)을 만든 뒤 서비스를 중지하고 PC 프로그램과 Android 앱을 0.3.0 이상으로 업데이트한다. 이전 백업을 사용할 때는 백업 원본을 보존하고 복원한 DB에서 작업한다. 처음 열 때 기존 전송 기록에서 실습 원본을 별도로 보관한다.

기본 뜻이 없는 단어 용례마다 사전과 문맥을 확인해 한국어 뜻을 준비한다. 아래처럼 UTF-8 JSON 배열로 저장한다. `id`는 실습 ID, `line`은 0부터 센 발화 번호, `start`는 발화 안의 UTF-16 시작 위치다. `sense`는 해당 `uses` 항목의 값을 그대로 쓴다. 기존 기본 뜻과 `chunks`는 입력에서 제외한다. 빠진 기본 뜻이 없으면 `[]`를 쓴다.

```json
[{"id":"ja-train","line":1,"start":0,"sense":"ja:hurry","baseMeaning":"서두르다"}]
```

```powershell
go run ./cmd/backfill -db data/demo.sqlite -lexicon ../pipeline/data/lexicon.sqlite -input ..\data\meanings.json
if ($LASTEXITCODE) { throw '학습 자료 보완 실패' }
```

누락이나 중복이 있으면 입력을 고쳐 다시 실행한다. 자료 보완과 전송 예약은 함께 저장되며 같은 입력으로 재실행해도 보완한 실습은 다시 예약하지 않는다. 실습 ID와 수집·복습 이력은 유지된다. [복구가 필요한 DB](#복원-후-생성-재개)는 먼저 복구 절차를 마친다. 서비스를 시작하고 휴대폰에서 동기화한 뒤 기존 실습의 단어를 열어 뜻을 확인한다.

## Codex로 매일 실습 생성

Codex로 대화를 쓰거나 심사하려면 Node.js, 로그인된 Codex와 [Codex ACP](https://github.com/agentclientprotocol/codex-acp)가 필요하다. 신뢰하는 어댑터만 사용하고 계정 사용량과 전송 범위를 먼저 확인한다. 사용 중인 계정에 비용이 발생할 수 있다. 에뮬레이터와 단위 테스트에는 이 단계가 필요 없다.

Windows PowerShell에서 `backend` 폴더로 이동한다. [Codex ACP](../../backend/acp/package-lock.json)와 함께 설치되는 CLI를 사용하므로 데스크톱 앱을 업데이트해도 실행 경로를 바꿀 필요가 없다. 기존에 선택 의존성을 제외하고 설치한 PC도 아래 명령으로 다시 설치한다. `npm ci`는 `acp/node_modules`를 다시 만들므로 해당 경로를 사용하는 자동 생성 서비스는 먼저 `.\windows\Study.ps1 Stop`으로 중지한다.

```powershell
npm.cmd ci --prefix acp --ignore-scripts --include=optional --no-audit --no-fund
if ($LASTEXITCODE) { throw 'ACP 설치 실패' }
node.exe .\acp\node_modules\@openai\codex\bin\codex.js --version
if ($LASTEXITCODE) { throw 'Codex CLI 실행 실패' }
$adapter = (Resolve-Path acp/node_modules/@agentclientprotocol/codex-acp/dist/index.js).Path
```

서비스를 실행할 계정으로 `node.exe .\acp\node_modules\@openai\codex\bin\codex.js login status`를 확인한다. 로그인이 필요하면 마지막 `status`를 빼고 실행한다. 기존 서비스는 [실행 파일 교체](#windows-자동-실행) 후 `.\windows\Study.ps1 Start`로 재개한다.

`--` 다음은 신뢰하는 로컬 어댑터 실행 파일과 인자다. JS 어댑터에는 `node.exe`와 스크립트 절대 경로를 전달한다. 서비스는 임시 작업 폴더를 사용하고 `gpt-6-luna` 모델과 읽기 전용 모드가 확인된 세션에서만 프롬프트를 보낸다. 권한 요청은 거부하고 사전 조회 MCP 도구를 제공한다. 읽기 전용 모드가 어댑터 자체의 모든 도구나 사용자 설정을 격리하지는 않는다. 어댑터와 Codex 설정에 연결된 도구도 확인한다.

외부 모델에 보낼 수 있는 자료인지 먼저 확인한다. 작성자는 최근 실습의 상황과 첫 발화, 학습자가 맡은 대사를 참고하고 사전을 조회할 수 있다. 자동 생성 심사에는 최근 상황, 원고 전체, 사전 정보와 PC가 발견한 오류가 포함된다. 직접 가져온 자료도 심사를 요청하거나 이후 실습의 참고 자료로 사용될 수 있다. 개인 DB와 백업은 공개하지 않는다.

### 처음 한 편만 시험하기

새 데모 DB에서 다음 명령을 실행하면 영어 대화 한 편을 쓰고 심사하기 위해 로그인한 계정으로 Codex를 최대 두 번 호출한다. 반려되거나 응답에 오류가 있으면 한 편도 발행되지 않을 수 있다.

```powershell
.\bin\study.exe -db data/demo.sqlite -lang en -daily -daily-calls 2 -- node.exe $adapter
.\bin\study.exe -db data/demo.sqlite -check
```

하루 목표가 기본 3편이면 한 편을 발행해도 생성 명령은 미완료로 끝난다. 다시 실행하기 전에 `published`와 `remaining`을 확인한다.

### 오늘 분량 생성하기

아래 명령은 영어와 일본어 대화를 만든다. 기본 설정에서 두 언어를 합쳐 하루 최대 18회 호출할 수 있다.

Android의 **학습 설정**에서 **EN** 또는 **JA**를 선택하고 **하루 목표**를 누른다. 하루 0~10편(기본 3편), 미열람 상한 1~100편(기본 21편)을 정한다. 0편은 생성 중지다. 설정을 바꾼 날의 다음 날부터 PC가 수신한 값을 새 계획에 반영한다. 최신 값을 적용하려면 생성 전에 동기화와 `-check`를 마친다.

```powershell
foreach ($lang in 'en','ja') {
    .\bin\study.exe -db data/demo.sqlite -lang $lang -daily -- node.exe $adapter
    if ($LASTEXITCODE) { Write-Warning "$lang 발행 상태와 오류를 확인하세요." }
}
.\bin\study.exe -db data/demo.sqlite -check
```

PC의 현지 날짜별로 첫 계획을 확정한다. 예를 들어 하루 3편·상한 21편에 이미 20편이 미열람이면 목표는 1편이다. 자리가 없으면 0편으로 정상 종료한다. [계획](../product/DOMAIN.md#하루-실습-수량)은 당일에 더 읽어도 늘지 않는다.

[독립 심사](../development/ARCHITECTURE.md#pc의-실습-생산-과정) 뒤 실습과 전송 대기가 함께 저장돼야 발행 1편으로 센다. `-daily`가 실패하면 해당 명령 직후의 `$LASTEXITCODE`와 `remaining`을 확인한다. 자정이 지나면 전날 미달분을 더 만들지 않는다.

### 매일 자동 실행하기

Windows에서는 [한 프로세스에서 동기화와 생성을 함께 실행](#windows-자동-실행)한다. 아래 명령은 동기화를 별도로 관리하는 단일 언어 작업이다. 같은 DB에 두 방식을 함께 실행할 수 없다.

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -maintain -- node.exe $adapter
```

영어는 별도 터미널에서 `-lang en`으로 실행한다. 새 터미널에서는 설치 단계를 반복할 필요 없이 `$adapter`만 다시 설정한다. 같은 언어의 생성 프로세스는 한 개만 둔다. 중지할 때는 Ctrl+C를 누른다. 당장 멈추려면 예약 작업도 중지한다. Android에서 하루 0편으로 바꾸는 설정은 익일부터 적용된다.

작업 스케줄러에서는 Codex에 로그인한 계정으로 실행한다. 시작 위치를 `backend`로 설정하고 실행 파일, DB, 사전과 어댑터 경로를 절대 경로로 지정한다. 대화형 셸의 변수는 예약 작업에 전달되지 않으므로 같은 환경을 구성한다.

### 호출 한도와 중단 복구

원고별 호출 횟수를 저장하지 않던 개발 버전에서 진행 중인 계획이 있으면 다음 PC 현지 날짜부터 새 버전을 사용한다. 이미 발행한 실습은 유지된다.

호출 1회는 앱에서 ACP 세션 하나를 시작하기 위한 예약이다. 세션 내부의 모델 추론 횟수, 도구 사용 횟수나 토큰 사용량은 이 한도에 포함하지 않는다.

기본 한도는 미열람 상한까지 반영한 **언어별 당일 계획**에 따라 정한다. 계획이 0편이면 호출하지 않는다. 한 편 이상이면 작성과 심사에 편당 2회, 실패에 대비해 편당 1회(최소 2회)를 더한다.

| 당일 계획 | 작성·심사 | 추가 여유 | 하루 최대 호출 |
|---|---:|---:|---:|
| 1편 | 2회 | 2회 | 4회 |
| 3편 | 6회 | 3회 | 9회 |
| 10편 | 20회 | 10회 | 30회 |

- 원고 하나에 작성과 심사를 합쳐 최대 3회, 각 단계는 최대 2회까지 호출한다. 심사자가 [수정할 항목](../development/ARCHITECTURE.md#심사에서-표현을-고칠-때)을 함께 반환하므로 교정에 별도 호출은 없다. 한 번만 남으면 저장된 초안의 심사에만 쓴다. 확정본의 발행을 재시도할 때는 모델을 호출하지 않는다.
- 일일 심사에서 `check_review`는 현재 초안의 임시 사본과 로컬 사전을 사용한다. 사본은 세션이 끝나면 삭제한다. 도구 사용은 같은 ACP 세션에 포함되며 모델의 토큰 사용량은 늘 수 있다.
- 한 과제에 대체 원고는 한 편까지 허용한다. [다른 과제를 먼저 처리](../development/ARCHITECTURE.md#pc의-실습-생산-과정)한 뒤 일일 한도가 남으면 대체 원고를 작성한다.
- `-daily-calls`를 `--` 앞에 지정하면 해당 실행의 일일 한도를 2~200회로 정할 수 있다. 원고와 과제의 한도는 그대로다. 호출 직전에 차감하므로 통신 실패도 횟수에 포함된다. 같은 날 8회를 쓴 뒤 한도를 10으로 다시 실행하면 최대 2회 더 시도할 수 있다.
- `-maintain`은 시작 즉시 확인하고 평소 5분마다 확인한다. 도구 실행 실패 시에는 종료한다. 모델 제공자 연결 실패가 연속되면 30분, 1시간, 이후 2시간 간격으로 재시도하되 다음 날 계획을 위해 자정까지만 기다린다. `-daily`는 원인을 해결한 뒤 같은 날짜·DB·언어로 다시 실행한다.

| 증상 | 조치 |
|---|---|
| `ACP tool execution failed` | 도구 실행에 실패했거나 작성 중 `study.lookup`, 심사 중 `study.check_review` 완료를 확인하지 못했다. Windows 서비스는 두 언어의 생성을 다음 날 또는 서비스 재시작까지 멈추고 동기화와 백업을 유지한다. [어댑터 설치와 로그인](#codex로-매일-실습-생성)을 확인하고 재시작한다. 이미 사용한 호출은 그대로 집계된다. |
| `daily ACP call limit reached` | 자동 실행은 다음 날짜까지 호출하지 않는다. 먼저 사용량과 미달 원인을 확인한다. 같은 날 계속하려면 기존 프로세스를 종료하고 한도를 늘려 다시 실행한다. |
| `all remaining assignments exhausted` | 미발행 과제마다 대체 기회까지 썼다. 일일 한도를 높여도 오늘은 추가 작성하지 않는다. [생성 기록](#생성-기록-확인)에서 실패 원인을 확인한다. |
| `generation provider failed` | ACP 실행 경로, 로그인 상태와 연결을 확인한다. 같은 날 재개하면 저장된 원고와 남은 호출 횟수를 사용한다. |
| `generation already in progress` | 같은 DB와 언어의 실행 작업을 확인한다. 강제 종료됐다면 마지막 저장 시점부터 최대 8분 동안 점유가 남을 수 있다. |
| `daily publication incomplete` 또는 `unread limit reached during publication` | 날짜, 남은 편수, 미열람 수를 확인한다. 계획 확정 후 수동 등록으로 자리가 찼으면 실습을 열고 PC에 동기화한 뒤 같은 날 재개한다. |
| `generation paused after restore` | 자동 실행도 종료된다. [복원 후 생성 재개](#복원-후-생성-재개)에서 언어별 설정을 대조한다. |

### 생성 기록 확인

```powershell
.\bin\study.exe -db data/demo.sqlite -lang ja -quality-stats
```

언어별로 최근 발행 기록 100건과 나머지 단계의 최근 출력 합계 500건을 별도로 보관한다. `publishedPractices`는 보관된 발행 기록과 일치하는 실습 수다. [일별 발행 편수와 호출 횟수](../development/generation-tests.md#실제-생성-품질과-비용-확인)는 따로 확인한다.

단계별 `response`는 언어별 최근 AI 호출 500건을 대상으로 한다. `calls`, `successes`, `errors`, `timeouts`는 호출, 성공, 오류, 시간 초과 건수다. `successRatePct`와 `timeoutRatePct`는 전체 호출 중 성공과 시간 초과의 비율(%)이다. `p50Ms`와 `p95Ms`는 성공한 호출의 중앙값과 95백분위수(ms)이며 성공이 없으면 null이다. ACP 세션 시작과 도구 실행을 포함하고 응답 검증과 발행은 제외한다. 응답이 반려돼도 호출 자체는 성공일 수 있다. 최근 500건의 기록은 PC에 보관한다. 일일 생성 중 새로 측정한 통계를 PostHog에서도 보려면 [PC 실습 생성 통계](../product/posthog.md#pc-실습-생성-통계)를 설정한다.

심사 결과(`reviewer`)에서 원본 승인(`accepted`), 교정(`corrected`), 반려(`rejected`), 잘못된 응답(`invalidResponses`)을 구분한다. 잘려서 저장된 출력(`truncated`)은 이 네 가지 집계에서 빠진다. `validJson`은 저장된 JSON 형식만 세므로 오류를 기록한 객체도 포함한다.

## Windows 자동 실행

[PC 빌드 환경](#빌드와-db-확인)을 준비하고 [운영 PC 인증](deployment.md#운영-pc-연결)을 마친다. 자동 생성에는 [사전과 Codex ACP](#codex로-매일-실습-생성)가 필요하다. 이미 구축한 사전은 그대로 둔다. PowerShell에서 `backend` 폴더로 이동한다.

**`-Generate`를 지정하면 시작 직후부터 Codex를 호출할 수 있다.** 생략하면 동기화와 백업만 한다. 모드를 바꾸려면 `Stop` 후 같은 대상에 `Install`을 다시 실행하고 `Start`한다. 앱의 하루 수량 변경은 다음 날부터 적용된다. 기본 하루 3편씩이면 작성과 심사에 언어별 최대 9세션을 쓴다. [편수별 한도와 재시도](#호출-한도와-중단-복구)를 참고한다.

```powershell
go build -ldflags '-H=windowsgui' -o bin/study-task.exe ./cmd/server
if ($LASTEXITCODE) { throw '백그라운드 서비스 빌드 실패' }
$project = Read-Host 'Firebase 프로젝트 ID'
$uid = Read-Host 'Firebase Authentication의 소유자 UID'
.\windows\Study.ps1 Install -Project $project -Owner $uid -Generate
.\windows\Study.ps1 Start
.\windows\Study.ps1 Status
```

[FCM 발송 권한](deployment.md#새-실습-동기화-신호)을 설정했다면 `Install`에 `-Fcm`을 추가한다. 최초 설치에서 생략하면 꺼져 있고 재설치에서 생략하면 기존 값을 유지한다. 끄려면 `-Fcm:$false`를 지정한다. 자동 생성도 계속 사용하려면 재설치할 때마다 `-Generate`를 함께 지정한다. `Status`의 `FCM enabled`는 저장된 설정이고, 시작 로그의 `FCM sync hints enabled`는 실행 중인 서비스가 해당 설정을 읽었다는 뜻이다.

기존 자동 생성 서비스가 `data/tools/acp6`를 사용한다면 [어댑터 설치](#codex로-매일-실습-생성) 후 `Stop`, 같은 프로젝트와 사용자로 `Install -Generate`, `Start`를 차례로 실행한다. `Status`에서 `launching sync and generation`을 확인한 뒤 이전 어댑터 폴더를 삭제한다.

프로그램만 교체할 때는 위의 빌드 명령을 실행한 뒤 `.\windows\Study.ps1 Update`를 실행한다. 저장된 어댑터 경로는 유지된다. 예전 시작프로그램 바로 가기가 있으면 로그인 작업으로 교체한다. 실행 중이었다면 자동으로 다시 시작한다.

### PC 사전 갱신

`Install -Generate`에 사용한 저장소의 `backend` 디렉터리에서 실행한다. [사전 원본과 uv 환경](../dictionary/build.md)을 먼저 준비한다. 위의 빌드 명령으로 `bin/study-task.exe`를 먼저 만든다. 새 실행 파일이 현재 사전을 읽지 못하면 `Update`는 설치를 거부한다. 이때는 새 형식의 `pipeline/data/lexicon.next.sqlite`를 준비한 뒤 실행한다. 실습을 생성하는 중에는 서비스 종료로 작업이 중단될 수 있으므로 생성을 마친 뒤 갱신한다.

```powershell
.\windows\Study.ps1 UpdateLexicon
```

후보가 없으면 서비스를 유지한 채 기존 자료로 후보를 만든다. 다운로드, 모델 추론, 전체 이웃 검색이 필요하면 중단한다. 후보를 빌드한 실행 파일로 조회해 문맥 순위를 확인한 뒤 원본을 백업한다. 교체하는 동안 서비스를 멈추고 로그인 시 자동 실행도 잠시 해제한다. 실행 파일이 바뀌면 학습 DB를 백업하고 실행 파일도 함께 교체한다. 사전 게시 직전에 원본과 입력 자료가 그대로인지 다시 검사한다.

교체 후 문맥 조회나 재시작에 실패하면 이전 실행 파일과 사전을 함께 복구한다. 원래 정지 상태였다면 시작하지 않는다.

- 갱신 중에는 기존 사전, 후보, 복구 사본을 함께 저장할 공간이 필요하다. `UpdateLexicon`은 문맥 조회와 기존 실행 상태 복원을 확인한 뒤 이번에 만든 사전과 실행 파일의 복구 사본을 삭제한다. 빌드 캐시와 학습 DB 백업은 별도로 관리한다.
- `lexicon.cleanup.json`이 남았다면 교체는 성공했고 파일 정리가 남아 있다. 이전 사본을 열고 있는 프로그램을 닫고 같은 명령을 다시 실행한다. 정리를 위해 서비스를 중단할 필요는 없다. 사본의 내용이 달라졌다면 삭제 전에 변경 원인을 확인한다.
- 중단됐다면 같은 명령을 다시 실행한다. `lexicon.update.json`에 기록된 파일과 일치하면 중단 시점에 맞춰 서비스 상태를 복구한다. 예상하지 못한 파일이 있으면 덮어쓰지 않는다.
- 입력 변경으로 `lexicon.next.sqlite` 게시가 거절되면 먼저 원본 사전과 서비스 상태를 확인한다. 갱신 작업이 끝나고 `lexicon.update.json`이 없을 때 기존 후보를 다른 경로로 옮긴 뒤 다시 실행한다. 빌드 잠금이 남았다면 [사전 갱신 안내](../dictionary/build.md)를 따른다.

### 서비스 상태와 관리

Windows 작업 스케줄러에서 `Language Study - 사용자 SID` 작업을 찾을 수 있다. 로그인하면 작업이 `%LOCALAPPDATA%\LanguageStudy\study.exe`를 직접 실행한다. PowerShell과 터미널을 열어 둘 필요가 없다. Windows가 1분마다 실행을 요청하되 이미 실행 중이면 건너뛴다. `Stop`으로 중지하면 다음 로그인이나 `Start`까지 실행하지 않는다.

사전과 ACP는 설치 시 기록한 절대 경로에서 읽으므로 저장소를 옮기면 다시 설정한다. 기본 DB는 `%APPDATA%\language-study\study.sqlite`다. 최초 설치 시 기존 DB를 발견하거나 이후 DB가 사라지면 중단한다. [복구 절차](recovery.md#서비스-전환)를 따른다.

| 상황 | `backend`에서 할 일 |
|---|---|
| 정상 여부 확인 | `.\windows\Study.ps1 Status`로 자동 시작, 예약 작업 실행 여부, DB 잠금, 마지막 백업, 최근 로그와 언어별 실적을 본다. `Firestore event sync ready`는 수신 대기열 조회 성공을 뜻한다. DB 잠금만으로 연결 성공을 판단할 수 없다. |
| PC가 꺼져 있었거나 네트워크가 끊김 | 로그인 후 수신을 재개하고 오늘 계획만 진행한다. 생성 직전 수신이 실패하면 1분 후 재확인한다. 비정상 종료되면 다음 1분 주기에 다시 시작한다. |
| 로그인 만료 또는 ACP 교체 | `.\windows\Study.ps1 Stop` 후 로그인과 번들 CLI 실행을 확인하고 `.\windows\Study.ps1 Start`로 경로와 인증을 다시 읽는다. 생성 도구가 없으면 동기화만 유지한다. |
| 수동 가져오기, 생성, 전달, 복원 확인 | 먼저 `.\windows\Study.ps1 Stop`으로 중지하고 끝나면 `Start`한다. 상시 실행 중에도 `-check`, `-quality-stats`, `-learning-stats`, `-backup`은 가능하다. |
| 버전 교체 | 위 명령으로 `bin/study-task.exe`를 다시 빌드한 뒤 `.\windows\Study.ps1 Update`를 실행한다. 실행 파일 변경 시 기존 버전으로 DB를 백업하고 [직전 프로그램 1개와 업데이트 전 DB 2개](recovery.md)를 보관한다. 실행 중이었다면 다시 시작한다. |
| 자동 실행 해제 | `.\windows\Study.ps1 Uninstall`로 중지하고 예약 작업과 설치한 프로그램을 제거한다. DB·백업·설정·인증은 유지된다. |

서비스 로그는 DB 옆의 `<DB>.log`와 이전 파일 `.log.1`에 최대 1 MiB씩 보관한다. 예약 작업이 실행 중이 아닌데 잠금이 남아 있으면 실행 중인 프로세스와 DB를 먼저 확인한다. 단독 실행한 `-run`은 `.\bin\study.exe -stop -db $path`로 종료한다. 잠금 파일은 종료 후에도 남으며 삭제할 필요가 없다.

## 복원 후 생성 재개

[`-restore`로 복원한 DB](recovery.md)는 생성을 멈춘 상태로 시작한다. 확인 전에는 `-daily`와 `-maintain`이 오류로 종료하며 Codex 호출은 발생하지 않는다. 복원 연습이라면 재개하지 않아도 된다.

이미 동기화 대상을 연결한 DB를 복원했다면 **일반 동기화보다 먼저** [PC 복구 절차](recovery.md)에 따라 `-recover-batches`를 마친다. `PC recovery pending`이 표시되면 기존 휴대폰과 대조가 끝나지 않은 상태다. 복구를 마쳐도 아래 생성 재개 확인은 별도로 필요하다.

1. [복구 확인과 서비스 전환](recovery.md#서비스-전환)을 마치고 복원한 경로 `$recovered`에서 동기화만 실행한다. Android의 **학습 설정**에서 EN과 JA를 차례로 선택해 [실습 설정을 다시 보낸다](sync.md#새-실습-설정-다시-보내기).
2. 동기화 후 `.\bin\study.exe -db $recovered -check`를 실행한다. 두 언어 모두 `latest`와 기기 값을 대조한다. `default`가 남거나 값이 다르면 먼저 동기화를 확인한다.
3. Windows 자동 실행 중이라면 `.\windows\Study.ps1 Stop`으로 중지한다. **기기에서 확인한 값**을 아래에 입력한다. 영어 하루 3편·미열람 상한 21편은 `3/21`, 일본어 생성 중지·상한 9편은 `0/9`다. 둘 중 하나라도 PC가 받은 값과 다르면 생성 중단을 유지한다.

```powershell
$en = Read-Host '영어 하루 생성량/미열람 상한'
$ja = Read-Host '일본어 하루 생성량/미열람 상한'
.\bin\study.exe -db $recovered -resume-generation -confirm-en $en -confirm-ja $ja
if ($LASTEXITCODE) { throw '설정 대조 실패' }
.\bin\study.exe -db $recovered -check
```

확인은 설정을 바꾸거나 실습을 만들지 않는다. 출력한 `Fresh plans may start after` 날짜가 **지난 뒤** 새 계획부터 시작한다. 확인일, 두 언어의 최신 변경일, 백업에 남은 마지막 계획일 중 가장 늦은 날이 기준이다. 그때까지 `-daily`는 유예 오류를 반환하고 `-maintain`은 다음 날짜를 기다린다. 기존 계획과 미완료 원고는 재실행하지 않는다.

## 전달과 백업

[배포 절차](deployment.md)를 마친 뒤 PC에서 `-sync`, `-serve` 또는 Windows 자동 실행(`-run`)으로 묶음 전송 지원을 알린다. 휴대폰에서 **동기화**를 누르면 기존 개별 이벤트를 먼저 전달한다. 수동으로 운영할 때는 PC의 `-sync`와 휴대폰의 **동기화**를 전송 대기가 사라질 때까지 번갈아 실행한다.

상시 서비스는 새 계획을 세우기 전에 미수신 기록을 확인한다. 묶음 번호가 빠졌거나 본문을 검증할 수 없으면 새 계획과 휴대폰 복원을 보류한다. 기존 휴대폰에서 다시 동기화하고, PC에 실습 원본이 없다면 [백업과 복원](recovery.md)을 확인한다. 전달 문서나 대기열을 직접 삭제하지 않는다.

- [에뮬레이터와 PC 연결](../development/firebase.md#기기와-연결하기)에서 데모 DB로 한 번 전달하거나 계속 수신한다. `-daily`와 `-maintain`은 생성만 담당한다.
- 운영 연결은 [개인 계정 연결 안내](deployment.md)를 따른다.
- [백업과 복원](recovery.md)은 전달 상태와 PC가 이미 받은 학습 기록을 포함한다.
