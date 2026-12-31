# 문서 안내

## 앱 사용

- [설치하고 첫 대화 받기](guide/start.md)
- [내 대사를 가리고 연습하기](guide/study.md) · [표현 저장](guide/study.md#단어와-구절을-따로-담기) · [복습](guide/study.md#얼마나-잘-떠올렸는지-평가하기)

## 개인 계정과 학습 기록 관리

| 하고 싶은 일 | 안내 |
|---|---|
| 내 계정으로 계속 공부하기 | [Firebase 연결과 앱 배포](operations/deployment.md) · [Windows 로그인 시 자동 실행](operations/backend.md#windows-자동-실행) |
| 대화 준비하기 | [파일로 가져오기](operations/backend.md#실습-파일-가져오기) · [Codex로 생성하기](operations/backend.md#codex로-매일-실습-생성) |
| 새 대화가 오지 않을 때 | [PC에 남은 실습 확인](operations/backend.md#빌드와-db-확인) · [생성 설정 다시 보내기](operations/sync.md#새-실습-설정-다시-보내기) |
| 휴대폰 교체하기 | [이전 휴대폰에서 동기화하고 새 기기에서 복원하기](operations/sync.md#기기를-바꿀-때) |
| PC를 교체하거나 DB를 잃어버렸을 때 | [백업과 복원](operations/recovery.md) · [자동 생성 재개](operations/backend.md#복원-후-생성-재개) |

## 제품과 화면 설계

- [PostHog로 학습 흐름과 불편한 지점 확인하기](product/posthog.md)
- [학습 목표](product/project-brief.md) · [실습 추천과 복습 규칙](product/DOMAIN.md)
- [화면별 동작](product/screens.md) · [디자인 규칙](product/DESIGN.md) · [화면 시안](product/wireframes/preview.html)

## 개발과 테스트

- [데이터 저장 위치와 처리 과정](development/ARCHITECTURE.md) · [전송 계약과 예시](../contracts/README.md)
- [변경한 기능에 맞는 테스트](development/verification.md) · [로컬 Firebase 연결](development/firebase.md)
- [실습 생성과 심사 결과 확인](development/generation-tests.md)

## 사전과 검색

- [사전 만들기와 갱신](dictionary/build.md) · [영어 활용형](../pipeline/ENGLISH.md) · [일본어 활용형](../pipeline/JAPANESE.md)
- [검색 속도와 정확도 비교](dictionary/vector-search.md) · [두 장면의 유사도 비교](dictionary/scene-similarity.md)
