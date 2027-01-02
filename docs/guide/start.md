# 앱 실행하기

앱을 처음 열면 실습 목록이 비어 있습니다. 화면만 둘러보려면 [시안 파일](../product/wireframes/preview.html)을 내려받아 브라우저에서 열거나 Android Studio에서 `android/`를 열고 Debug 변형의 [Compose Preview](../../android/app/src/debug/java/io/github/miinhho/study)를 확인하세요. 미리보기의 대화는 앱에 저장되지 않습니다.

기존 사용자는 휴대폰과 PC를 동기화하고 [PC 백업](../operations/recovery.md)을 만드세요. [기존 설치 업데이트](../operations/deployment.md#기존-설치-업데이트) 순서에 따라 Firestore 규칙과 PC 서비스를 먼저 업데이트한 뒤 같은 서명의 앱을 덮어 설치합니다. **앱을 삭제하거나 데이터를 지우지 마세요.** 휴대폰을 바꾼 경우에는 새 기기에서 학습하기 전에 [PC에서 복원](../operations/sync.md#기기를-바꿀-때)을 요청하세요.

## Android 앱 빌드

[앱 설정](../../android/app/build.gradle.kts)에 맞춰 Android SDK 37.0과 JDK 21을 준비하세요. Android Studio의 SDK Manager에 표시된 SDK 경로를 `ANDROID_HOME` 또는 `android/local.properties`의 `sdk.dir`에 지정합니다. 터미널에서 빌드할 때는 `JAVA_HOME`을 JDK 설치 폴더로 설정하세요.

첫 빌드에는 인터넷 연결이 필요합니다. 저장소 루트에서 Windows PowerShell을 열고 다음 명령을 실행하세요.

```powershell
Set-Location android
.\gradlew.bat assembleDebug
```

`android/app/build/outputs/apk/debug/`에 APK가 생깁니다. Android 8.0(API 26) 이상 기기에 설치하거나 Android Studio에서 Debug 앱을 실행하세요. 이 빌드는 로컬 Firebase 에뮬레이터에 연결합니다.

## 첫 대화 받기

저장소에 들어 있는 영어 **막차에 늦을 것 같아**와 일본어 **약속 장소 공유**를 휴대폰으로 보내 봅니다. 예문에 맞춘 작은 사전을 쓰므로 전체 사전을 만들거나 Codex에 로그인할 필요가 없습니다. 실제 Firebase 계정도 쓰지 않습니다.

### PC에 예문 두 편 넣기

[PC 서비스 빌드](../operations/backend.md#빌드와-db-확인)를 마치고 `backend` 폴더에서 실행하세요. [프로젝트에서 사용하는 Python](../../pipeline/.python-version)이 필요합니다. `data/demo.sqlite`는 로컬 시험 전용입니다. PC는 첫 연결을 시도할 때 프로젝트와 소유자를 DB에 기록하므로 개인 학습 DB를 쓰지 마세요.

```powershell
$env:PYTHONPATH = (Resolve-Path ../pipeline/src).Path
python -X utf8 ../pipeline/tests/relay_fixture.py data/demo-lexicon.sqlite
if ($LASTEXITCODE) { throw '예문용 사전 생성 실패' }
.\bin\study.exe -db data/demo.sqlite -lexicon data/demo-lexicon.sqlite -import ../contracts/practice.json
.\bin\study.exe -db data/demo.sqlite -lexicon data/demo-lexicon.sqlite -import ../contracts/practice-ja-v2.json
.\bin\study.exe -db data/demo.sqlite -check
```

빈 DB에서 시작했다면 `en unread: 1`과 `ja unread: 1`이 표시됩니다. 사전 생성과 각 파일 가져오기는 처음 한 번만 실행하세요. 사전 파일이 이미 있으면 생성 명령은 덮어쓰지 않고 멈춥니다.

### 휴대폰으로 보내기

1. [Firebase CLI 설치](../development/firebase.md#로컬-실행-준비)를 마치고 [에뮬레이터와 PC 서비스](../development/firebase.md#기기와-연결하기)를 실행합니다. 두 프로그램은 전송이 끝날 때까지 켜 두세요.
2. [USB 연결](../operations/sync.md#실기기에서-로컬-연결하기) 후 디버그 앱의 **학습 설정 → 자료와 학습 기록 → 동기화**를 누릅니다. 실습 탭에서 EN과 JA를 번갈아 선택해 각 대화를 확인하세요.
3. **막차에 늦을 것 같아**를 열고 “Can we make it?”에서 **make it**을 누릅니다. ‘제시간에 도착하다’라는 뜻을 확인한 뒤 [make it 저장](study.md#단어와-구절을-따로-담기)을 누르세요. USB를 분리해도 단어장에서 이 문장을 다시 볼 수 있습니다.

## 내 대화로 공부하기

예문용 사전에는 두 대화에 필요한 뜻만 있습니다. 직접 쓴 대화를 [파일로 가져오거나](../operations/backend.md#실습-파일-가져오기) [Codex로 생성](../operations/backend.md#codex로-매일-실습-생성)하려면 [전체 사전](../dictionary/build.md)을 준비하세요. Codex에 대화 작성이나 심사를 요청할 때마다 계정 사용량이 차감됩니다. [개인 계정을 연결](../operations/deployment.md)할 때는 예문용 DB와 별도로 학습 DB를 만드세요.

기기 없이 전송 기능만 확인할 때는 [임시 사전으로 왕복 시험](../development/verification.md#생성-데이터로-왕복-확인)을 실행하세요. 이 시험은 설치한 앱에 대화를 넣지 않습니다.

## 한자 자료와 이용 조건

앱에는 [libhangul의 한자 훈음](https://github.com/libhangul/libhangul/tree/7aa71a1477093f8e26598e702bb74a08d880bf51/data/hanja), [OpenCC의 일본 신자체 대응표](https://github.com/BYVoid/OpenCC/tree/85cd9bb77114a9457f16e9cfddc2cb2cce7d96d9/data/dictionary), [Unicode 17.0.0 Unihan의 일본어 읽기 kJapanese](https://github.com/unicode-org/unicodetools/blob/243a758f24ad7d9a900235c580d3ac97de8668e8/unicodetools/data/ucd/17.0.0/Unihan/kJapanese.txt)가 포함됩니다. 훈독과 음독은 같은 판본의 `kJapaneseKun`과 `kJapaneseOn`으로 구분하고, 한쪽으로 확정할 수 없는 읽기도 함께 제공합니다. 한자 자료는 빌드할 때나 조회할 때 따로 내려받지 않습니다.

한자 자료를 갱신하려면 `pipeline`에서 `uv run --locked python -m study_pipeline.kanji`를 실행하세요. 원본과 이용 조건 파일을 `pipeline/data`에 받아 SHA-256을 확인한 뒤 `android/app/src/main/assets`의 `kanji.tsv`와 `kanji-notices.txt`를 다시 만듭니다.

오른쪽 위 톱니바퀴를 누르고 **학습 설정 → 앱 정보**로 내려가세요. **앱 버전**에 버전과 빌드 번호가 표시됩니다. **어휘 자료 출처**에서 사전과 한자 자료의 이용 조건을, **오픈소스 라이선스**에서 빌드할 때 자동으로 생성한 라이브러리 고지를 볼 수 있습니다.
