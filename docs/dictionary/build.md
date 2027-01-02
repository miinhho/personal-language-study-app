# PC 학습 사전 만들기

실습을 가져오거나 생성할 때 PC는 대화 속 표현을 사전의 뜻과 연결한다. 이미 `pipeline/data/lexicon.sqlite`가 있다면 [PC에서 뜻을 조회](../operations/backend.md#사전에서-뜻-찾기)해 본다. 다른 경로에 보관한 사전은 `-lexicon`에 절대 경로를 지정한다.

## 처음 만들 때

[Python 버전](../../pipeline/.python-version)에 맞춰 uv로 환경을 준비한다. 첫 실행은 [공개 사전과 모델](#출처와-라이선스)을 내려받아 모든 뜻을 CPU에서 인코딩한다. 원본, 모델, 벡터 캐시, 사전과 SQLite 임시 파일을 함께 둘 공간이 필요하다. 갱신할 때는 기존 사본과 새 사본이 모두 들어갈 공간을 확보한다.

명령은 저장소의 `pipeline` 폴더에서 실행한다. Windows 서비스에서 사용 중인 사전은 [PC 사전 갱신](../operations/backend.md#pc-사전-갱신) 절차로 교체한다.

```powershell
uv sync --locked
uv run --locked python -m study_pipeline
```

완료되면 `data/lexicon.sqlite`가 생긴다.

## 기존 사전 갱신

사전을 만들 때 각 뜻을 벡터로 바꾼 뒤, 벡터가 가장 비슷한 다른 기본형을 최대 20개까지 찾아 저장한다. 이 목록을 ‘이웃’이라고 부른다.

같은 명령을 다시 실행하면 프로그램이 이전에 사전을 만들 때 남긴 기록과 현재 테이블을 비교한다.
입력과 처리 규칙이 같으면 파일을 교체하지 않는다. 사전 내용이 기록과 다르면 덮어쓰지 않고 중단한다.
변경된 언어만 원본을 다시 읽는다. 활성 사전의 사본에서 공개 의미 ID로 새 자료와 기존 행을 연결한다. 활용형만 바뀌면 표기나 순서가 달라진 행만 갱신하고 임베딩과 이웃은 유지한다.
언어별 공개 ID, 임베딩 입력, 모델 또는 검색 조건이 달라지면 해당 언어의 이웃을 다시 계산한다. 기존 사전에서 모델과 입력이 일치하는 벡터를 가져오고 나머지만 인코딩한다. 일본어에서는 동형어가 추가되면 기존 의미도 독음과 용법이 입력에 새로 포함되어 다시 계산될 수 있다.

처음 사전을 만들거나 한 언어라도 이웃 전체를 다시 계산하면 검증 전에 후보 사전에서 [SQLite의 VACUUM](https://www.sqlite.org/lang_vacuum.html)을 한 번 실행한다. 파일을 재구성할 때 후보 크기의 최대 두 배까지 추가 공간이 필요할 수 있다. 활용형만 갱신하거나 검증된 후보를 다시 게시할 때는 이 단계를 건너뛴다.

기존 Float32 기반 이웃을 처음 갱신할 때는 두 언어의 이웃을 다시 계산한다. Windows 서비스에서 사용 중이라면 먼저 `uv run --locked python -m study_pipeline --stage data/lexicon.next.sqlite`로 후보를 만들고 [PC 사전 갱신](../operations/backend.md#pc-사전-갱신)을 실행한다.

다운로드와 새 벡터 계산, 전체 이웃 검색을 피하려면 `--reuse-only`를 쓴다. 두 언어를 모두 확인할 때는 첫 명령을, 일본어만 다시 처리할 때는 두 번째 명령을 실행한다.

```powershell
uv run --locked python -m study_pipeline --reuse-only
uv run --locked python -m study_pipeline --language ja --reuse-only
```

- 현재 스키마와 구축 기록이 있어야 갱신할 수 있다. 구형 사전은 별도 백업으로 보존한다. 잘못된 경로, 손상된 파일 또는 계산이 필요한 변경을 만나면 `--reuse-only`가 중단된다.
- 두 번째 명령은 일본어 원본을 다시 처리한다. 영어는 `--language en`을 사용한다. 반대 언어나 공통 입력도 바뀌었다면 언어 옵션을 빼야 한다. 새 계산을 허용하려면 `--reuse-only`를 뺀다.
- 원본과 모델을 읽기 전에 [고정 SHA-256](../../pipeline/src/study_pipeline/sources.py)과 대조한다. 불일치하면 출처를 확인하고 해당 파일만 다시 준비한다. 고정 판본은 개인 백업에 보관한다.

## 중단 후 재시도와 사전 교체

새로 계산한 벡터는 `data/lexicon.sqlite.encoding.sqlite`에 최대 512건씩 저장한다. 중단 후 같은 명령을 실행하면 모델과 입력이 일치하고 체크섬이 유효한 벡터부터 재사용한다. 원본 처리와 이웃 검색은 반복될 수 있다.
임시 파일은 사전 교체가 끝나면 삭제한다. `--stage`로 후보만 만들면 파일을 유지하며, Windows에서는 문맥 조회와 서비스 상태 복원까지 확인한 뒤 정리한다. 이후 다른 빌드가 내용을 변경한 파일은 삭제하지 않는다.
서비스 없이 직접 게시한 뒤 임시 파일 삭제만 실패했다면 `uv run --locked python -m study_pipeline --finish`로 정리를 재시도한다. Windows 서비스가 관리하는 사전은 `UpdateLexicon`을 다시 실행한다.
동시에 하나만 구축할 수 있다. 강제 종료로 `data/lexicon.sqlite.building`이 남으면 먼저 진행 중인 구축 작업이 없는지 확인한 뒤 빈 잠금 폴더를 지운다.

임시 사전에서 언어별 의미 수, 기존 의미 ID·언어·기본형·독음·풀이 보존, 참조 무결성과 벡터 길이·정규화를 검사한다.
기본형 중복과 언어별 이웃 수를 확인한다. 이웃을 새로 계산할 때는 언어당 최대 16개 의미를 골라 전체 벡터 검색으로 검산한다.
검사를 통과한 뒤 기존 파일을 교체한다. Windows에서 서비스가 사전을 열고 있어 교체가 거부되면 오류에 표시된 검증 파일을 유지한다.
서비스를 닫고 다음 명령의 경로를 오류에 표시된 경로로 바꿔 실행한다.

```powershell
uv run --locked python -m study_pipeline --publish 'data/lexicon-pending-고유번호/next.sqlite'
```

대기 중 기존 사전이나 구축 입력이 바뀌면 게시가 거부된다. 이 경우 새로 갱신한다.
교체 후 비어 있는 `lexicon-pending-*` 폴더를 정리한다.

## 의미와 관계

- 영어는 표제어와 의미를 구분하는 WordNet sense ID를 사용한다. 같은 synset 안에서는 동의어를, synset 사이에서는 상위어, 유사어와 추가 참조를 연결한다.
- 일본어는 JMdict 항목 번호, 의미 순번, 영문 풀이로 의미를 식별한다. 표기와 독음 제약을 적용하고 전문 분야를 풀이에 붙인다. 대체 표기는 `forms`에 유지한다. 참조 대상이 여러 의미로 해석되는 관계는 제외한다.
- 의미 ID는 고정한 자료를 다시 처리해도 같다. 사전 판본을 바꾸면 의미 순번이나 풀이가 바뀔 수 있다. 판본 변경 전에 기존 실습과 수집 항목의 ID 대응을 확인한다.
- 영어와 일본어를 따로 검색한다. 사전 관계의 점수는 1이고, `embedding` 관계의 점수는 코사인 유사도다. 유사한 문맥에 반의어도 나타날 수 있으므로 생성 시 의미와 용례를 확인한다.

활용형은 표제어와 의미를 찾기 위한 검색 단서다. [영어 활용형](../../pipeline/ENGLISH.md)은 OEWN의 표기와 SCOWL의 품사별 활용 자료를 사용하고 자료가 부족한 경우 LemmInflect의 사전에서 후보를 얻는다. [일본어 활용형](../../pipeline/JAPANESE.md)은 JMdict의 품사와 JMdictDB의 활용표를 사용한다.
명사의 수와 동사 활용을 의미별로 완전히 판별할 수는 없다. 표면형과 의미가 확인된 단어에만 사전 ID를 연결한다. 사전 밖의 자연스러운 표현도 대화 문맥과 함께 구절로 수집할 수 있다.
다국어 E5에 기본형과 영문 풀이를 함께 넣고 토큰 128개까지 인코딩한다. 일본어에서 기본형과 풀이가 모두 같은 의미가 여러 개면 독음과 사전에 있는 용법 단서도 함께 넣는다.
패딩을 제외한 평균 벡터를 정규화해 384차원 little-endian Float16으로 저장한다. 이웃 검색과 Go 문맥 검색은 저장된 벡터를 Float32로 읽고 단위 길이로 맞춘 뒤 점수를 계산한다.
사전 내부의 정수 키는 파일마다 달라질 수 있다. 학습 기록과 조회 결과에는 `senses.public_id`를 쓴다. 사전 출처의 관계는 점수 1로, 벡터 이웃은 검색 시점의 유사도로 기록한다. `relations.score_scaled`를 16777216.0으로 나누면 원래 점수를 얻는다. 점수가 같은 경우 공개 ID와 관계 이름 순으로 정렬한다.
FAISS IndexFlatIP로 같은 언어의 전체 벡터를 정확 검색한다. 자기 표기와 중복 표기를 제외하고
서로 다른 기본형을 20개까지 저장한다. 중복으로 후보가 부족한 행만 검색 범위를 넓힌다.
질의를 나눠 처리하므로 모든 쌍의 점수를 동시에 보관하지 않는다. 계산량은 언어별 의미 수의 제곱에 비례한다.
[PC 서비스](../operations/backend.md)가 문맥 단서와 후보 의미의 벡터를 직접 비교하므로 저장된 이웃 밖의 단서도 쓸 수 있다.

## 실제 자료로 평가하기

사전을 만든 뒤 [Go 서비스](../operations/backend.md)를 빌드해 실행 파일 경로를 지정한다.

```powershell
uv run --locked python -X utf8 -m evaluation.quality
uv run --locked python -X utf8 -m evaluation.check_lookup ../backend/bin/study.exe --strict
```

두 명령 모두 `--lexicon 경로`로 평가할 SQLite 파일 하나를 지정할 수 있다. 첫 명령은 저장 과정의 반올림 오차를 허용해 모든 임베딩 관계 점수를 벡터 내적으로 검산한다. 언어별 16개 표본은 더 나은 이웃이 빠졌는지 전수 검색하고, 별도의 질의로 FAISS와 NumPy의 검색 점수를 비교한다.
영어와 일본어 각각 다의어에 두 단서를 번갈아 주고, 기대한 뜻이 비교 대상보다 높은 점수를 받는지 본다.
두 번째 명령은 실제 Go 검색 결과 전체에서 기대한 뜻의 순위를 확인한다.
같은 SQLite 파일에서 후보 ID·표제어·풀이·독음을 직접 조회해 두 검색 결과와 대조한다. 단서가 있으면 후보별 벡터 내적과 동점 순서도 검증한다.
`--strict`는 기본 48건과 별도 선정한 24건을 나눠, 두 집합 모두 각 언어에서 단서가 있을 때 평균 역순위가 개선돼야 통과한다. 구 사전의 형태 오류가 남아 있는지도 실제 Go 조회로 확인한다. 이 표본은 검색 회귀를 검출하는 용도다. 대화의 자연스러움이나 전체 사전의 의미 선택 정확도를 나타내지 않는다.

입력과 검색 방식의 영향을 구분하려면 같은 디렉터리에서 다음 명령을 실행한다.

```powershell
uv run --locked python -m benchmarks.inputs
$env:OPENBLAS_NUM_THREADS = "1"
uv run --locked python -m benchmarks.search --queries 256 --batch 32 --k 20
```

첫 검사는 표제어만, 풀이만, 두 항목을 함께 인코딩한 경우를 같은 의미 쌍에서 비교한다.
두 번째 검사는 각 언어의 전체 벡터에서 고정 표본을 질의한다. 자기 자신을 제외한 상위 20개 의미를 기준으로 NumPy와 FAISS의 정확 검색 및 HNSW 근사 검색을 비교한다. 이 수치는 중복 표제어를 제외한 최종 관계망의 품질과 구분한다.

## 테스트

```powershell
uv run --locked ruff check
uv run --locked ruff format --check
uv run --locked python -m pytest
```

CI는 작은 사전 예시와 고정한 활용 자료로 테스트한다. 사전과 모델을 배포하지 않는다.

## 출처와 라이선스

활용 자료의 고정 판본과 이용 조건은 [영어](../../pipeline/ENGLISH.md) 및 [일본어](../../pipeline/JAPANESE.md) 안내에서 확인한다.

- [Open English Wordnet 2026](https://en-word.net/)은 Open English Wordnet Community가 Princeton WordNet을 바탕으로 만든 자료다. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)에 따라 의미별로 정규화하고 관계를 추출한다.
- [JMdict](https://www.edrdg.org/jmdict/j_jmdict.html) © James William Breen 및 Electronic Dictionary Research and Development Group. [jmdict-simplified](https://github.com/scriptin/jmdict-simplified)의 2026-12-21 영어판을 사용해 표기·독음과 의미를 연결한다. [EDRDG 이용 조건](https://www.edrdg.org/edrdg/licence.html)과 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/)이 적용된다. 가공 자료를 배포하려면 출처 표시, 문서 및 라이선스 제공과 동일조건변경허락 요건을 확인한다.
- [intfloat/multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small)은 MIT 라이선스다. 고정한 ONNX 모델을 로컬 CPU에서 실행한다.

사전 원본, 모델, 임베딩과 생성 결과를 공개 저장소에 올리지 않는다.
