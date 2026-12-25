# PC 학습 사전 만들기

Windows에서 Go 서비스가 사전을 열고 있으면 종료한 뒤 이 디렉터리에서 실행한다.
첫 실행에만 공개 사전과 모델을 내려받는다. Python 버전은 `.python-version`에 고정했다.

```powershell
uv sync --locked
uv run --locked python lexicon.py
uv run --locked python neighbors.py --vocabulary everyday.txt
uv run --locked python quality.py
```

Go 서비스의 `-lexicon`에 `pipeline/data/lexicon.sqlite`의 절대 경로를 넘긴다.
`lexicon.py`는 임시 파일을 만들어 참조 무결성을 확인한 뒤 사전 전체를 교체한다.
재구축하면 이전 임베딩도 사라지므로 이어서 `neighbors.py`를 실행한다.
원본과 모델은 `data/`에 남고 [sources.py](sources.py)의 SHA-256과 매번 비교한다.
체크섬이 맞지 않으면 출처를 확인하고 해당 파일만 지운 뒤 다시 실행한다.
원격 배포 파일이 없어지는 경우에 대비해 고정한 파일을 개인 백업에 보관한다.

## 의미와 관계

- 영어는 표제어와 의미를 구분하는 WordNet sense ID를 사용한다. 같은 synset 안에서는 동의어를, synset 사이에서는 상위어, 유사어와 추가 참조를 연결한다.
- 일본어는 JMdict 항목 번호, 의미 순번, 영문 풀이로 의미를 식별한다. 표기와 독음 제약을 적용하고 전문 분야를 풀이에 붙인다. 대체 표기는 `forms`에 유지한다. 참조 대상이 여러 의미로 해석되는 관계는 제외한다.
- 의미 ID는 고정한 자료를 다시 처리해도 같다. 사전 판본을 바꾸면 의미 순번이나 풀이가 바뀔 수 있다. 판본 변경 전에 기존 실습과 수집 항목의 ID 대응을 확인한다.
- 영어와 일본어를 따로 검색한다. 사전 관계의 점수는 1이고, `embedding` 관계의 점수는 코사인 유사도다. 유사한 문맥에 반의어도 나타날 수 있으므로 생성 시 의미와 용례를 확인한다.

## 유사 표현의 범위와 품질

[everyday.txt](everyday.txt)는 직접 작성한 일상 대화용 기본형 목록이다.
관심 있는 표현을 한 줄에 하나씩 UTF-8 파일에 추가한 뒤 `--vocabulary`에 지정한다.
일본어는 대체 표기로도 해당 표기에 허용된 의미를 찾는다.
목록과 일치한 의미에서 사전 관계를 한 단계 더 따라가 후보에 넣는다.
모든 사전 조회와 기존 관계는 목록 밖에서도 사용할 수 있다.
`neighbors.py`를 다시 실행하면 기존 임베딩과 모델 관계를 새 범위로 교체한다.
중간에 실패하면 해당 트랜잭션을 되돌린다.

다국어 E5에 기본형과 영문 풀이를 함께 넣고 토큰 128개까지 인코딩한다.
패딩을 제외한 평균 벡터를 정규화해 384차원 little-endian float32로 보관한다.
FAISS IndexFlatIP로 정규화한 벡터의 내적을 검색한다. 같은 철자와 중복 후보를
제외하고 서로 다른 기본형을 기본 3개까지 저장한다. 다의어가 상위 후보를 모두
차지하지 않도록 언어별로 의미가 많은 기본형의 의미 수를 합산해 검색 범위를 정한다.
`-k 50`으로 늘릴 수 있지만 좁은 범위에서는
엉뚱한 표현이 섞인다. 실측에서 전철 관련 후보 뒤에 차 음료가 따라오는 경우가 있었다.

`uv run --locked python neighbors.py --all`은 사전 전체를 대상으로 한다.
각 언어별 정확 검색의 연산량은 의미 수의 제곱에 비례하고 벡터와 색인을 메모리에 함께 둔다.
일상 목록으로 먼저 검증한 뒤 충분한 메모리와 디스크를 확보해 실행한다.
`quality.py`는 같은 언어 안에서 의미마다 저장된 이웃 수가 일정하고 중복 표기가 없는지 확인한다.
기존 사전에서 `Incomplete or duplicate`가 나오면 `neighbors.py --vocabulary everyday.txt`를 다시 실행한다.
기본 목록 기준으로 철자만으로는 구별할 수 없는 영어·일본어 문맥 여섯 쌍을 비교한다.
전체 벡터 점수와 저장된 상위 후보의 결과를 각각 출력한다. 언어당 최대 4,096개 벡터에서
128건의 FAISS 상위 50개 점수를 NumPy 직접 계산과 비교한다. 이 측정만으로 대화의 자연스러움을 판단할 수 없다.

## 테스트

```powershell
uv run --locked ruff check
uv run --locked ruff format --check
uv run --locked python -m pytest
```

CI는 직접 작성한 작은 입력으로 테스트하며 사전과 모델을 배포하지 않는다.

## 출처와 라이선스

- [Open English Wordnet 2026](https://en-word.net/)은 Open English Wordnet Community가 Princeton WordNet을 바탕으로 만든 자료다. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)에 따라 의미별로 정규화하고 관계를 추출한다.
- [JMdict](https://www.edrdg.org/jmdict/j_jmdict.html) © James William Breen 및 Electronic Dictionary Research and Development Group. [jmdict-simplified](https://github.com/scriptin/jmdict-simplified)의 2026-12-21 영어판을 사용해 표기·독음과 의미를 연결한다. [EDRDG 이용 조건](https://www.edrdg.org/edrdg/licence.html)과 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/)이 적용된다. 가공 자료를 배포하려면 출처 표시, 문서 및 라이선스 제공과 동일조건변경허락 요건을 확인한다.
- [intfloat/multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small)은 MIT 라이선스다. 고정한 ONNX 모델을 로컬 CPU에서 실행한다.

사전 원본, 모델, 임베딩과 생성 결과를 공개 저장소에 올리지 않는다.
