# 영어 활용형을 사전 의미에 연결하는 방법

[사전 빌드](README.md) 시 [OEWN 가져오기](src/study_pipeline/english.py)가 표제어, 품사, 의미별 관계, 용례와 분야를 읽는다. 표제어와 의미 ID는 그대로 두고 활용형을 검색용 `forms`에 저장한다.

## 후보를 선택하는 기준

1. [SCOWL 가져오기](src/study_pipeline/morphology/scowl.py)는 SCOWL v2 원본 그룹에서 크기 70 이하의 일반 명사·동사·형용사·부사 활용표를 읽는다. 같은 그룹의 미국·영국 표기와 의미 표지를 구분한다. 소유격과 고어, 잘못된 표기로 표시된 후보는 제외한다. 예외 단어를 소스에 등록하지 않는다.
   SCOWL의 [표기 규약](https://github.com/en-wl/wordlist/blob/rel-2026.02.25/README.md#file-format)에서 `~:`가 붙은 대체형은 다른 뜻에 같은 철자의 우선 표기가 있으면 그 뜻에서만 사용한다. 단어 뒤의 `~`는 쓰임이 매우 제한된 명사 복수형을 나타낸다. 별도 의미의 동사 활용표가 기본 활용표의 일부만 중복 수록하면 충돌하지 않는 기본 활용형도 유지한다.
2. [영어 형태 처리](src/study_pipeline/morphology/english.py)는 해당 표제어·품사의 활용표가 없을 때 LemmInflect 사전과 OEWN의 등재형을 확인한다. 구동사는 첫 동사의 활용을 사용하며 OEWN이 제공한 구 전체 표기도 보존한다.
3. 의미에 따라 활용표가 여러 개라면 분야, 동의어, 상위어, 풀이와 예문에서 단서를 찾는다. 예를 들어 야구 분야에서 쓰인 `fly`에는 `flied`를, 비행을 나타내는 `fly`에는 `flew`를 연결한다. 파생·도구 관계가 동시에 같은 표제어의 사물 명사를 가리키면 LemmInflect의 규칙 과거형 예측을 활용표 선택에만 사용한다. 수단 관계(`by_means_of`)는 과정이나 양식을 가리킬 수도 있어 OEWN에 그 형태가 등재된 경우만 허용한다. 예측된 철자를 새 후보로 추가하지 않는다.
4. 문맥상 맞는 활용표를 찾지 못하면 표지가 없는 기본 활용표와 OEWN의 명시적 표기를 순서대로 확인한다. 여러 활용표가 여전히 경쟁하면 공통 표기만 남긴다.

형태 자료에는 모든 단어·뜻이 등재되어 있지 않다. SCOWL의 의미 표지와 OEWN 풀이가 같은 단어를 공유해도 실제 뜻이 다를 수 있다. 문맥에 맞는 뜻과 표현인지 확인하려면 발행 전 별도 심사가 필요하다.

## 재현과 평가

`pipeline` 디렉터리에서 실행한다. 단위 테스트는 직접 작성한 자료로 같은 철자의 다른 품사, 의미별 활용표, 구동사, 지역별 표기와 비정상 표기 제외를 검증한다.

```powershell
uv run --locked python -m pytest tests/test_english_inflections.py tests/test_english_antonyms.py
uv run --locked python -m evaluation.english_morphology --split dev
uv run --locked python -m evaluation.english_morphology --split test
```

평가 명령은 기존 `data/lexicon.sqlite`를 읽기 전용으로 연다. 다른 사전 파일을 비교하려면 명령에 해당 경로를 위치 인수로 추가한다. 첫 실행 시 지정한 평가용 말뭉치만 내려받고 매 실행 시 SHA-256을 확인한다. 평가용 문장을 사전에 추가하지 않는다.

- 표면형과 기본형이 모두 알파벳이고 소문자로 바꿔도 서로 다른 경우를 센다. 대상은 복수 명사, 활용 동사·조동사, 형용사·부사의 비교급과 최상급이다. CoNLL-U의 복합 토큰 범위와 빈 노드는 제외한다.
- `tokens`는 출현 횟수, `types`는 서로 다른 품사·표면형·기본형 조합 수다. 같은 품사의 기본형을 해당 표면형으로 찾으면 적중이다. 기본형이나 품사가 사전에 없는 경우도 분모에 포함한다.
- 이 지표는 조회 범위를 측정한다. 의미 선택의 정확도나 잘못 추가한 표기의 비율은 알 수 없다. 말뭉치의 오탈자, 축약형 조각, 사전에 없는 단어와 드문 복수형도 누락에 포함된다.

## 자료와 이용 조건

- [Open English Wordnet 2026](https://en-word.net/)은 Open English Wordnet Community가 배포하는 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 자료다.
- [SCOWL v2 2026.02.25](https://github.com/en-wl/wordlist/tree/rel-2026.02.25)의 `data/scowl-pre.txt`를 사용한다. Copyright 2000–2026 Kevin Atkinson. 원본과 가공 결과를 공개 저장소에 넣지 않는다. 배포하려면 [해당 판본의 저작권 고지와 이용 조건](https://github.com/en-wl/wordlist/blob/rel-2026.02.25/Copyright)을 확인하고 사용한 출처별 저작권 및 허가 문구를 포함한다.
- [LemmInflect 0.2.4](https://pypi.org/project/lemminflect/0.2.4/)는 NIH SPECIALIST Lexicon을 활용하는 MIT 라이선스 패키지다.
- [UD English EWT r2.16](https://github.com/UniversalDependencies/UD_English-EWT/tree/r2.16)은 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) 자료다. 개발 및 시험 분할은 평가에만 사용한다.
