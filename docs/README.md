# 개인 언어 공부 앱 사용 안내

## 앱을 처음 쓴다면

[앱 실행하기](start.md)에서 화면을 미리 보거나 기기에 첫 대화를 받아 보세요. 대화를 들으면서 [단어나 구절을 골라 저장](screens.md#원문에서-담기)하고, 나중에 [단어장에서 복습](screens.md#복습)할 수 있습니다.

## 내 기기에서 계속 공부하려면

| 하고 싶은 일 | 읽을 곳 |
|---|---|
| 내 계정으로 앱과 PC 연결하기 | [개인 계정으로 전환하기](deployment.md) · [앱 배포](deployment.md#개인-기기에-배포하기) |
| PC에서 대화 준비하기 | [사전 만들기](dictionary.md) · [파일 가져오기](backend.md#실습-파일-가져오기) · [매일 생성하기](backend.md#codex로-매일-실습-생성) |
| 로그인할 때 PC 서비스 시작하기 | [Windows 자동 실행](backend.md#windows-자동-실행) |
| 새 대화가 오지 않는 이유 찾기 | [오늘 생성할 편수](DOMAIN.md#하루-실습-수량) · [PC 상태 확인](backend.md#빌드와-db-확인) · [전송과 재시도](firebase.md#전달-기록과-복구) |
| 휴대폰 교체하기 | [이전 기기 동기화와 새 기기 복원](sync.md#기기를-바꿀-때) |
| PC를 바꾸거나 DB를 잃어버렸을 때 | [백업과 복구](recovery.md) · [생성 재개](backend.md#복원-후-생성-재개) |

## 앱을 수정할 때

- [제품 원칙](project-brief.md)과 [학습 규칙](DOMAIN.md)에서 실습 추천, 수집 기록, 복습 일정이 어떤 동작에 따라 달라지는지 확인하세요.
- [화면 동작](screens.md)과 [디자인](DESIGN.md)은 대화 재생, 표현 선택, 화면 전환과 표시 방법을 다룹니다.
- [시스템 구조](ARCHITECTURE.md)에서 각 데이터를 보관하는 곳을 찾고, [전송 계약과 예시](../contracts/README.md)에서 Android와 PC가 주고받는 값을 확인하세요.
- [변경별 테스트](verification.md)에서 필요한 검사만 고르세요. [실습 생성과 심사 평가](generation-tests.md), [사전 검색 평가](dictionary.md#실제-자료로-평가하기), [벡터 검색 속도 비교](vector-search.md), [장면 유사도 비교](scene-similarity.md)는 각각 별도로 실행합니다.
