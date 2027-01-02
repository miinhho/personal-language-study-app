# 영어 표기와 의미 연결 확인하기

[사전 빌드](../docs/dictionary/build.md)에서 Open English Wordnet(OEWN) 표제어와 의미 ID를 유지하고, 활용형을 찾을 수 있도록 `forms`에 검색 후보를 추가한다. 예를 들어 `flew`를 검색하면 비행을 뜻하는 `fly`가 나와야 한다. 야구에서 뜬공을 친다는 뜻에는 `flied`가 대응한다.

## 후보가 잘못 연결될 때

1. [SCOWL 입력](src/study_pipeline/morphology/scowl.py)에서 표제어와 품사, 지역, 의미 표지를 확인한다. 크기 70 이하의 일반 명사·동사·형용사·부사에서 계속행을 원래 항목에 합친다. `#` 뒤의 메모와 그 안에 제안된 철자는 제외한다. [표기 규약](https://github.com/en-wl/wordlist/blob/rel-2026.02.25/README.md#file-format)의 `~:` 대체형이 다른 뜻의 기본 표기와 겹치면 기본 표기를 우선한다.
2. [OEWN 입력](src/study_pipeline/english.py)에서 해당 의미의 풀이, 예문, 동의어, 상위어, 분야를 확인한다. [형태 처리](src/study_pipeline/morphology/english.py)는 이 단서로 활용표를 고른다. 도구에서 유래한 동사는 도구 관계와 파생 관계를 함께 확인하고 LemmInflect의 규칙 과거형 예측을 등재된 후보 중 하나를 고르는 데만 쓴다.
3. 문맥으로 활용표를 고르기 어려우면 표지가 없는 기본 활용표와 OEWN 등재형을 순서대로 살핀다. 여러 후보가 계속 경쟁하면 공통 표기를 남긴다. 명사는 해당 의미의 OEWN 예문에 직접 등장하고 같은 표제어의 SCOWL 명사 활용표에 있는 표기도 유지한다. 예를 들어 바퀴의 타이어를 가리키는 뜻은 `tires`로도 찾을 수 있다. 활용표가 없는 경우 LemmInflect 사전과 OEWN에서 호환되는 표기를 찾는다. 구동사는 첫 동사를 활용하고 구 전체의 등재형도 보존한다.

## 검증하기

`pipeline`에서 실행한다. 실제 자료 평가는 사전 구축 때 받은 `data/oewn.xml.gz`와 평가용 UD English Web Treebank를 사용한다. UD 자료는 첫 실행 때 해당 분할만 내려받는다. 현재 사전 대신 별도 사전을 검사하려면 평가 명령 끝에 파일 경로를 덧붙인다.

```powershell
uv run --locked python -m pytest tests/test_english_inflections.py tests/test_english_antonyms.py tests/test_english_morphology_evaluation.py
uv run --locked python -m evaluation.english_morphology --split dev
uv run --locked python -m evaluation.english_morphology --split test
```

결과의 두 분모를 구분한다.

- **표제어와 품사의 회수율**은 UD의 복수 명사, 활용 동사·조동사, 형용사·부사의 비교급과 최상급을 대상으로 한다. 알파벳으로만 된 표면형과 기본형이 소문자로 바꿔도 다를 때만 센다. 복합 토큰 범위와 빈 노드는 제외한다. `tokens`는 출현 횟수, `types`는 품사·표면형·기본형 조합 수다. 사전에 없는 단어도 분모에 포함한다. 같은 품사의 기본형이 한 번이라도 연결되면 적중이다.
- **의미별 연결**은 별도로 선정한 동사의 의미 ID를 원본 OEWN과 비교한다. 예를 들어 `went`는 `go`의 모든 동사 의미에 연결되어야 한다. `lie`의 과거형은 거짓말한다는 뜻에 `lied`, 눕는다는 뜻에 `lay`가 대응한다. 필요한 연결 중 빠진 수와 금지한 연결 중 잘못 포함된 수를 각각 표시한다. 의미 ID나 품사가 달라지거나 잘못된 연결이 하나라도 있으면 명령이 실패한다.

이 두 결과만으로 대화에서 어떤 의미가 맞는지 확정할 수 없다. [실제 Go 검색 평가](../docs/dictionary/build.md#실제-자료로-평가하기)에서 문맥 단서를 넣었을 때의 순위를 확인한다.

## 자료와 이용 조건

- [Open English Wordnet 2026](https://en-word.net/)은 Open English Wordnet Community가 배포하는 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 자료다.
- [SCOWL v2 2026.02.25](https://github.com/en-wl/wordlist/tree/rel-2026.02.25)의 `data/scowl-pre.txt`를 사용한다. Copyright 2000–2026 Kevin Atkinson. 원본과 가공 결과를 공개 저장소에 넣지 않는다. 배포하려면 [해당 판본의 저작권 고지와 이용 조건](https://github.com/en-wl/wordlist/blob/rel-2026.02.25/Copyright)을 확인하고 사용한 출처별 저작권 및 허가 문구를 포함한다.
- [LemmInflect 0.2.4](https://pypi.org/project/lemminflect/0.2.4/)는 NIH SPECIALIST Lexicon을 활용하는 MIT 라이선스 패키지다.
- [UD English EWT r2.16](https://github.com/UniversalDependencies/UD_English-EWT/tree/r2.16)은 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) 자료다. 개발 및 시험 분할은 평가에만 사용한다.
