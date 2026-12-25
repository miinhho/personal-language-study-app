# 시스템 경계와 데이터 소유권

**설계 목표** — PC가 꺼져 있거나 네트워크가 끊겨도 이미 받은 자료로 학습할 수 있어야 한다. 모바일의 읽기와 기록 저장은 로컬에서 끝낸다.

## 원본과 전달

| 경계 | 책임 |
|---|---|
| PC · SQLite | 어휘 자료, 임베딩과 관계망, 상황, 실습 및 용례의 원본을 보관한다. 모바일에서 받은 사용자 기록은 개인화와 백업에 쓴다. |
| Android · Room | 수집 항목과 문맥 연결, 사용자 단어장, 진행 상태, 북마크, 기억 상태와 학습 이벤트의 원본을 관리한다. 필요한 실습과 어휘만 내려받는다. |
| Firebase | Firestore가 양방향 전달을 맡고 FCM은 동기화를 유도한다. 수신 확인한 데이터는 일정 기간 뒤 정리하고 PC SQLite는 따로 백업한다. |

## 한 번의 학습이 다음 실습에 반영되기까지

1. Python 파이프라인이 어휘를 정규화하고 의미별 이웃을 계산한다. 기존 관계는 SQLite에서 조회할 수 있게 준비한다.
2. PC의 Go 서비스는 학습 기록과 언어별 미열람 재고를 확인한다. 재고가 부족하면 Codex에 상황과 표현 후보를 조회할 도구를 제공한다. Codex는 대화를 생성하고 Go가 발화·번역·용례의 연결을 검증한 뒤 저장한다.
3. 실습을 받은 Android는 로컬 데이터만으로 추천, 표현 조회, 복습을 수행한다. 학습 기록은 PC로 돌려보내 다음 자료 생성에 반영한다. 개념과 집계 기준은 [DOMAIN.md](DOMAIN.md)에 둔다.

양쪽에서 로컬 변경과 Outbox 기록을 함께 저장한다. 수신 측은 이벤트 ID로 중복을 막고, 저장이 끝나야 ACK를 보낸다. Android는 앱 실행과 FCM 수신 시 WorkManager에 동기화를 예약하며 주기적으로 누락을 복구한다. 모바일 상시 리스너 없이 PC 서비스가 Firestore를 구독한다.

## 접근과 배포

모바일은 Firebase Auth의 개인 Google 계정을 사용하고 Firestore 규칙은 소유자 UID로 제한한다. PC 서비스는 전용 서비스 계정에 필요한 IAM 권한만 준다. 공개 모노레포에서 원본 데이터셋, 가공 결과, 개인 기록, 인증 정보와 서명 키는 제외한다.

## 구현 전 기술 메모

아래 항목은 해당 구현이 생기면 이 문서에서 제거한다. 채택한 기술은 빌드·설정 파일, 세부 동작은 코드와 테스트에서 확인한다.

| 영역 | 시작점 |
|---|---|
| Android | Kotlin, Compose, Navigation 3, Hilt. 단일 Gradle 모듈을 기능별로 구성한다. ViewModel과 StateFlow 기반 UDF, 필요할 때만 UseCase를 둔다. 설정은 DataStore와 Kotlin Serialization JSON, 음성은 Android TTS를 사용한다. STT는 제외한다. FSRS 계산은 순수 Kotlin으로 구현한다. |
| PC | Go, mattn/go-sqlite3, ironpark/acp-go와 Codex ACP 어댑터. Goose, 표준 time·slog와 Windows 작업 스케줄러를 우선 검토한다. |
| 데이터 | Python과 uv. 영어는 Open English WordNet, 일본어는 JMdict 중심으로 시작한다. multilingual-e5-small과 FAISS Top-50은 후보이며, 실제 구축 중 다의어 구분과 생성된 대화의 자연스러움을 확인한다. |
| 검증·배포 | Android는 JUnit, Compose UI Test, Turbine과 Fake를 우선 검토한다. GitHub Actions에서 빌드하고 Firebase App Distribution으로 배포한다. |
