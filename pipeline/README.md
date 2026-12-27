# PC 학습 사전 만들기

Windows에서 사전을 열고 있는 Go 서비스를 종료하고 이 디렉터리에서 실행한다.
Python 버전은 `.python-version`에 고정했다.

```powershell
uv sync --locked
uv run --locked python -m study_pipeline
```

Go 서비스의 `-lexicon`에 `pipeline/data/lexicon.sqlite`의 절대 경로를 넘긴다.
기존에 일부 어휘만 임베딩한 사전이 있어도 같은 명령을 사용한다.
첫 실행은 공개 사전과 모델을 내려받고 영어·일본어의 모든 의미를 CPU로 인코딩하므로 오래 걸린다.
기존 사전, 새 사전, 원본, 모델, 벡터 캐시와 SQLite 임시 파일이 함께 들어갈 공간을 확보한다.

## 중단 후 재시도와 사전 교체

- 같은 명령을 다시 실행하면 `data/encoder-cache.sqlite`에서 모델·토크나이저 해시, 입력 형식 버전과 입력 문자열이 일치하는 벡터를 재사용한다. 512건씩 저장하며 길이나 정규화 검사를 통과하지 못한 벡터는 다시 계산한다. 사전 가져오기와 이웃 검색은 다시 진행한다.
- 원본과 모델은 [sources.py](src/study_pipeline/sources.py)의 SHA-256과 매번 비교한다. 체크섬이 다르면 출처를 확인하고 해당 파일만 지운 뒤 다시 실행한다. 원격 파일이 사라지는 경우에 대비해 고정한 자료를 개인 백업에 보관한다.
- 임시 파일에 새 사전을 만든다. 원본에서 읽은 언어별 의미 수와 저장한 수를 비교하고 기존 ID의 언어·기본형·독음·풀이가 유지되는지 확인한다. 벡터 누락, 길이, 정규화, 이웃 수, 중복 표기, 언어와 참조 무결성을 검사한다. 언어당 16개 의미에서 저장된 이웃을 전체 벡터와의 직접 계산으로 대조한다. 모든 검사를 통과한 뒤 파일을 교체한다. 실패하면 기존 사전이 남는다.

Windows에서 서비스가 기존 사전을 열고 있어 교체가 거부되면 검증된 사전을
`data/lexicon-pending-<고유 ID>/next.sqlite`에 보존하고 오류에 경로를 표시한다.
서비스를 종료하고 다른 사전 빌드가 실행 중이지 않은지 확인한다. 오류에 표시된 경로를
`$saved`에 넣고, 이 디렉터리에서 기존 사전을 백업하며 교체한다.

```powershell
$saved = '오류에 표시된 검증된 파일의 절대 경로'
$target = Join-Path (Get-Location).Path 'data/lexicon.sqlite'
$backup = "$target.backup-$([guid]::NewGuid().ToString('N'))"
[System.IO.File]::Replace($saved, $target, $backup)
```

기존 사전이 없다면 `File.Replace` 대신 `[System.IO.File]::Move($saved, $target)`을 사용한다.
서비스를 다시 시작해 사전 조회를 확인한 뒤 백업 보관 여부를 결정한다.
교체 후 비어 있는 `lexicon-pending-<고유 ID>` 폴더를 정리한다.

## 의미와 관계

- 영어는 표제어와 의미를 구분하는 WordNet sense ID를 사용한다. 같은 synset 안에서는 동의어를, synset 사이에서는 상위어, 유사어와 추가 참조를 연결한다.
- 일본어는 JMdict 항목 번호, 의미 순번, 영문 풀이로 의미를 식별한다. 표기와 독음 제약을 적용하고 전문 분야를 풀이에 붙인다. 대체 표기는 `forms`에 유지한다. 참조 대상이 여러 의미로 해석되는 관계는 제외한다.
- 의미 ID는 고정한 자료를 다시 처리해도 같다. 사전 판본을 바꾸면 의미 순번이나 풀이가 바뀔 수 있다. 판본 변경 전에 기존 실습과 수집 항목의 ID 대응을 확인한다.
- 영어와 일본어를 따로 검색한다. 사전 관계의 점수는 1이고, `embedding` 관계의 점수는 코사인 유사도다. 유사한 문맥에 반의어도 나타날 수 있으므로 생성 시 의미와 용례를 확인한다.

활용형은 표제어와 의미를 찾기 위한 검색 단서다. [영어 활용형](ENGLISH.md)은 OEWN의 표기와 SCOWL의 품사별 활용 자료를 사용하고 자료가 부족한 경우 LemmInflect의 사전에서 후보를 얻는다. [일본어 활용형](JAPANESE.md)은 JMdict의 품사와 JMdictDB의 활용표를 사용한다.
명사의 수와 동사 활용을 의미별로 완전히 판별할 수는 없다. 표면형과 의미가 확인된 단어에만 사전 ID를 연결한다. 사전 밖의 자연스러운 표현도 대화 문맥과 함께 구절로 수집할 수 있다.
다국어 E5에 기본형과 영문 풀이를 함께 넣고 토큰 128개까지 인코딩한다. 일본어에서 기본형과 풀이가 모두 같은 의미가 여러 개면 독음과 사전에 있는 용법 단서도 함께 넣는다.
패딩을 제외한 평균 벡터를 정규화해 의미마다 384차원 little-endian float32로 보관한다.
FAISS IndexFlatIP로 같은 언어의 전체 벡터를 정확 검색한다. 자기 표기와 중복 표기를 제외하고
서로 다른 기본형을 20개까지 저장한다. 중복으로 후보가 부족한 행만 검색 범위를 넓힌다.
질의를 나눠 처리하므로 모든 쌍의 점수를 동시에 보관하지 않는다. 계산량은 언어별 의미 수의 제곱에 비례한다.
[PC 서비스](../backend/README.md)가 문맥 단서와 후보 의미의 벡터를 직접 비교하므로 저장된 이웃 밖의 단서도 쓸 수 있다.

## 실제 자료로 평가하기

사전을 만든 뒤 [Go 서비스](../backend/README.md)를 빌드해 실행 파일 경로를 지정한다.

```powershell
uv run --locked python -X utf8 -m evaluation.quality
uv run --locked python -X utf8 -m evaluation.check_lookup ../backend/bin/study.exe --strict
```

두 명령 모두 `--lexicon 경로`로 평가할 SQLite 파일 하나를 지정할 수 있다. 첫 명령은 모든 임베딩 관계 점수를 벡터 내적으로 검산한다. 언어별 16개 표본은 더 나은 이웃이 빠졌는지 전수 검색하고, 별도의 질의로 FAISS와 NumPy의 검색 점수를 비교한다.
영어와 일본어 각각 다의어에 두 단서를 번갈아 주고, 기대한 뜻이 비교 대상보다 높은 점수를 받는지 본다.
두 번째 명령은 실제 Go 검색 결과 전체에서 기대한 뜻의 순위를 확인한다.
`--strict`는 기존 48건에서 단서가 있을 때 언어별 평균 역순위가 개선되는지 검사한다.
두 평가 모두 별도로 고른 24건의 결과도 보고한다. 이 작은 평가만으로 대화의 자연스러움을 판단할 수 없다.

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

활용 자료의 고정 판본과 이용 조건은 [영어](ENGLISH.md) 및 [일본어](JAPANESE.md) 안내에서 확인한다.

- [Open English Wordnet 2026](https://en-word.net/)은 Open English Wordnet Community가 Princeton WordNet을 바탕으로 만든 자료다. [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)에 따라 의미별로 정규화하고 관계를 추출한다.
- [JMdict](https://www.edrdg.org/jmdict/j_jmdict.html) © James William Breen 및 Electronic Dictionary Research and Development Group. [jmdict-simplified](https://github.com/scriptin/jmdict-simplified)의 2026-12-21 영어판을 사용해 표기·독음과 의미를 연결한다. [EDRDG 이용 조건](https://www.edrdg.org/edrdg/licence.html)과 [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/)이 적용된다. 가공 자료를 배포하려면 출처 표시, 문서 및 라이선스 제공과 동일조건변경허락 요건을 확인한다.
- [intfloat/multilingual-e5-small](https://huggingface.co/intfloat/multilingual-e5-small)은 MIT 라이선스다. 고정한 ONNX 모델을 로컬 CPU에서 실행한다.

사전 원본, 모델, 임베딩과 생성 결과를 공개 저장소에 올리지 않는다.
