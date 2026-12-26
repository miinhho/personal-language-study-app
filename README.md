# 개인 언어 공부 앱

영어와 일본어 대화를 듣고, 다시 쓰고 싶은 표현을 원문과 함께 모은다. 문장을 탭하면 재생을 멈추고 뜻을 보여준다. 저장한 표현은 상황이 다른 대화에서도 같은 기억 상태를 공유한다. 이미 받은 대화와 복습 기록은 PC와 네트워크가 없어도 사용할 수 있다.

- [Android](android/)는 실습 탐색, 기기 TTS, 수집, 단어장, FSRS-6 복습과 달력을 제공한다.
- [PC 서비스](backend/README.md)는 언어별 하루 분량을 계획하고 한 편씩 작성해 독립 심사를 거쳐 발행한다.
- [어휘 파이프라인](pipeline/README.md)은 영어·일본어 사전을 의미별로 나누고 유사 표현을 연결한다.
- [동기화](firebase/README.md)는 PC와 모바일 사이에서 [버전이 있는 메시지](contracts/README.md)를 전달한다.

## Windows에서 시작하기

PowerShell에서 저장소 루트를 기준으로 실행한다. Android SDK 37.0과 JDK 21, Go 1.27.1, UCRT64 GCC, uv를 사용한다. Firebase 로컬 테스트에는 Node.js 24 이상과 JDK 25를 사용한다. 각 명령 묶음은 새 터미널에서 시작한다.

### 앱 빌드와 화면 확인

```powershell
$env:JAVA_HOME = "$HOME\scoop\apps\temurin21-jdk\current"
$env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk"
Set-Location android
.\gradlew.bat --max-workers=4 testDebugUnitTest lintDebug assembleDebug assembleRelease
```

APK는 `android/app/build/outputs/apk/`에 생긴다. Release는 서명하지 않는다. Android Studio에서 `android/`를 열고 Debug 변형을 고른다. [디버그 미리보기](android/app/src/debug/java/io/github/miinhho/study)는 Compose Preview와 Prevue에서 확인할 수 있다. 실제 앱은 빈 DB로 시작한다. 검색과 설정은 두 탭에서 열 수 있다. 첫 실습을 받으려면 아래 순서를 따른다.

### PC에서 자료 준비하기

```powershell
$env:Path = "$HOME\.local\bin;$HOME\scoop\apps\go\current\bin;C:\msys64\ucrt64\bin;$env:Path"
$env:CGO_ENABLED = "1"
Set-Location pipeline
uv sync --locked
uv run --locked python -m study_pipeline
Set-Location ..\backend
go build -o bin/study.exe ./cmd/server
.\bin\study.exe -db data/demo.sqlite -check
```

[실습 가져오기 또는 생성](backend/README.md)으로 실습을 넣고 같은 DB 경로로 재고를 확인한다. 기본 설정은 언어별 하루 3편, 미열람 최대 21편이다. Android에서 수량을 바꾸면 변경일 다음 날부터 PC가 동기화 후 처음 세우는 계획에 반영한다. 실제 모델 사용은 별도로 설정한다. 원본과 가공된 어휘, 개인 기록은 배포하지 않는다. [데이터 출처와 라이선스](pipeline/README.md#출처와-라이선스)를 확인한다.

### 로컬 동기화

1. [로컬 테스트](firebase/README.md)로 인증과 보안 규칙을 확인한 뒤 같은 환경에서 `npm start`로 에뮬레이터를 켠다.
2. 위 PC 서비스 터미널에서 `$env:FIRESTORE_EMULATOR_HOST = '127.0.0.1:8080'`을 설정하고 `.\bin\study.exe -db data/demo.sqlite -serve`를 실행한다.
3. [Android 연결 안내](android/SYNC.md)에 따라 SDK 통합 테스트 또는 기기 연결을 진행한다. 통합 테스트를 실행할 때는 PC 서비스가 같은 에뮬레이터를 사용하지 않도록 한다.

## 개발과 운영

[제품 목표](docs/project-brief.md) · [구조](docs/ARCHITECTURE.md) · [도메인](docs/DOMAIN.md) · [화면 설계](docs/DESIGN.md) · [시안 03.5](docs/wireframes/preview.html)

각 구성 요소의 검사 명령은 [CI](.github/workflows)에 있다. Android는 Android Studio Kotlin 기본 포맷과 Lint, Go는 gofmt와 vet, Python은 Ruff와 pytest를 사용한다. Windows에서 같은 Android 디렉터리를 대상으로 여러 빌드를 동시에 실행하면 생성 파일이 충돌할 수 있다.

운영 연결과 실기기 확인은 [Phase 5 체크리스트](docs/verification.md)를 따른다.
