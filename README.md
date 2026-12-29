# 개인 언어 공부 앱

영어와 일본어 대화에서 내 대사를 듣고 따라 한다. 다시 쓰고 싶은 표현을 누르면 뜻을 보고 원문과 함께 저장할 수 있다. 받은 대화, 단어장과 복습은 PC가 꺼져 있거나 네트워크가 끊겨도 사용할 수 있다.

## 처음 실행하기

Windows PowerShell에서 각 안내의 시작 폴더를 확인한다. 아래 경로는 Scoop과 Android Studio의 기본 설치 예시다. 앱은 빈 DB로 시작한다. 화면 확인과 로컬 테스트에는 실제 Firebase 계정이나 모델 호출이 필요 없다.

### Android 앱 빌드

Android SDK 37.0과 JDK 21을 설치한 뒤 저장소 루트에서 실행한다.

```powershell
$env:JAVA_HOME = "$HOME\scoop\apps\temurin21-jdk\current"
$env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk"
Set-Location android
.\gradlew.bat --max-workers=4 assembleDebug
```

APK는 `android/app/build/outputs/apk/`에 생긴다. 통합 전에는 같은 폴더에서 `.\gradlew.bat testDebugUnitTest lintDebug assembleRelease`를 실행한다. 로컬 Release APK는 서명하지 않는다. 개인 기기에는 [Firebase App Distribution으로 배포](android/SYNC.md#개인-기기에-배포하기)한다. 같은 폴더에서 여러 Gradle 빌드를 동시에 실행하면 생성 파일이 충돌할 수 있다.

첫 Android 빌드는 [libhangul의 한자 훈음](https://github.com/libhangul/libhangul/tree/7aa71a1477093f8e26598e702bb74a08d880bf51/data/hanja)과 [OpenCC의 일본 신자체 대응표](https://github.com/BYVoid/OpenCC/tree/85cd9bb77114a9457f16e9cfddc2cb2cce7d96d9/data/dictionary)를 받아 SHA-256을 확인하고 `android/.gradle/kanji`에 캐시한다. 이후 오프라인 빌드와 앱 내 조회가 가능하다. 일본어 복습에서 한자가 있는 표현을 누르면 **자료 출처**에서 라이선스를 볼 수 있다.

Android Studio에서 `android/`를 열고 Debug 변형을 선택한다. [미리보기와 화면별 상태](android/app/src/debug/java/io/github/miinhho/study)는 Compose Preview 또는 Prevue에서 [시안 03.5](docs/wireframes/preview.html)와 비교할 수 있다. 미리보기 데이터는 사용자 DB에 넣지 않는다.

### 첫 대화 받기

1. **사전 준비** — PC에서 uv로 [영어·일본어 사전](pipeline/README.md)을 구축한다. 첫 실행은 원본과 모델을 내려받고 전체 의미를 임베딩한다. [출처와 라이선스](pipeline/README.md#출처와-라이선스)를 확인한다.
2. **실습 준비** — [PC 서비스](backend/README.md)를 빌드한다. 사전에 맞는 [실습 파일을 가져오거나](backend/README.md#실습-파일-가져오기) 계정 사용량을 확인한 뒤 [Codex로 생성](backend/README.md#codex로-매일-실습-생성)한다. 이후 동기화에도 같은 DB를 사용한다.
3. **전달** — [로컬 Firebase와 PC 서비스](firebase/README.md#기기와-연결하기)를 실행한다. [USB로 연결한 디버그 앱](android/SYNC.md#실기기에서-로컬-연결하기)에서 동기화하면 실습 탭에 대화가 나타난다. 실기기 없이 전달을 확인하려면 [SDK 통합 테스트](android/SYNC.md#firebase-sdk-실행)를 사용한다.

개인 학습 기록과 백업, 원본 사전과 가공본, Firebase 설정과 인증 정보, 앱 서명 키는 공개 저장소에 넣지 않는다.

## 개발과 운영

| 할 일 | 안내 |
|---|---|
| 빌드, 테스트, 생성 품질과 장기 재고 확인 | [검증 안내](docs/verification.md) · [CI](.github/workflows) |
| 운영 계정 연결과 기기 확인 | [Phase 5 체크리스트](docs/verification.md#phase-5-체크리스트) |
| PC 학습 기록 보관과 복원 | [백업과 복원](backend/RECOVERY.md) |
| 제품이나 화면 변경 | [제품 원칙](docs/project-brief.md) · [화면 동작](docs/screens.md) · [디자인](docs/DESIGN.md) · [학습 규칙](docs/DOMAIN.md) |
| 생성·전송 방식 변경 | [시스템 구조](docs/ARCHITECTURE.md) · [전송 계약](contracts/README.md) |

선택 사항으로 PowerShell 7에서 저장소 루트의 [스킬 복원 스크립트](tools/restore-skills.ps1)를 실행하면 고정된 버전의 프로젝트 스킬 7개를 복원할 수 있다. 전역 설정은 바꾸지 않는다.

```powershell
pwsh -File .\tools\restore-skills.ps1
```
