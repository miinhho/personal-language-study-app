# 일본어 활용형 색인

사전을 빌드하면 JMdict 원본과 함께 [JMdictDB](https://www.edrdg.org/~smg/)의 품사표와 활용표를 자동으로 준비한다. 활용형 테스트만 실행할 때는 `pipeline`에서 다음 명령을 사용한다.

```powershell
uv run --locked python -c "from study_pipeline.sources import JAPANESE_MORPHOLOGY, prepare; prepare(JAPANESE_MORPHOLOGY)"
uv run --locked python -m pytest -q tests/test_japanese_morphology.py tests/test_japanese_inflections.py tests/test_japanese_suru.py
```

CI는 두 표를 준비하고 SHA-256을 확인한다. 인터넷 연결이 없고 처음 실행하는 경우 합성표를 사용하는 리더 단위 테스트만 실행할 수 있다. 나머지 활용형 테스트는 표가 준비될 때까지 건너뛴다. 실제 사전 빌드에서 파일이 없거나 해시가 다르면 빌드를 중단한다.

## 표제어에서 활용형으로

1. [JMdict 가져오기](src/study_pipeline/japanese.py)에서 의미별로 허용된 표기와 독음만 짝짓는다. 원본의 의미 ID와 표기 순번을 보존한다.
2. [활용 처리](src/study_pipeline/morphology/japanese.py)에서 `kwpos.csv`로 품사 태그를 확인하고 `conjo.csv`의 활용형별 어간 절단 길이, 음운 변화, 어미를 적용한다. 예를 들어 같은 く로 끝나도 行く와 書く는 원본의 활용 분류가 달라 각각 行った와 書いた로 연결된다.
3. 회화 검색에는 평서·공손체, 과거·부정, て형, 조건형, 의지형, 희망·진행 표현을 색인한다. 일부 조건형 행이 대응하는 과거형과 맞지 않아 たら형은 해당 과거형 뒤에 ら를 붙여 만든다. 부정 조건형도 해당 부정형에서 도출한다.
4. 활용이 확인되지 않은 품사의 원문과 독음은 유지한다. 오단동사에서 파생한 가능형은 이미 등재된 독립 의미와 구별해 낮은 우선순위로 저장한다. 검색 결과의 활용 후보만으로 문장의 의미를 확정하지 않는다.

오단동사에서 파생한 [가능형의 활용](https://www.kyozai.jpf.go.jp/kyozai/material/BTS00063/ja/render.do)은 일단동사의 시제·공손·부정·て형과 [조건 표현](https://www.jpf.go.jp/j/project/japanese/teach/tsushin/grammar/201507.html)으로 한정한다. 예를 들어 読む에서 読めたら와 読みたい를 색인하고 読めたい는 파생하지 않는다. JMdict에 독립 어휘로 실린 일단동사는 별도로 처리한다. 開く의 가능형과 표기·독음이 겹치는 開ける에도 開けたい가 필요하기 때문이다. 원본의 품사만으로는 각 의미가 의지·희망 표현에 쓰일 수 있는지 알 수 없어 독립 어휘의 활용 후보에는 부자연스러운 조합도 남을 수 있다.

이미 진행형인 일단동사 표현에는 진행형을 거듭 붙이지 않는다. 축약형은 같은 의미에 대응하는 전체 독음이 있을 때만 판별한다. 독음을 비교할 때 가타카나와 히라가나를 대응시키고 색인 표기는 원문 그대로 둔다. 예를 들어 `付いている`와 `ツイてる`의 관계를 확인하되 `立てる`는 끝 글자만 보고 축약형으로 해석하지 않는다. 같은 소리라도 독립 동사인지 보조 동사인지 단정하기 어려운 경우에는 품사와 원문 표기를 우선한다.

## 원본과 이용 범위

활용표 입력은 Stuart McGraw의 JMdictDB [고정 버전 자료](https://gitlab.com/yamagoya/jmdictdb/-/tree/c9c82328d0ba5b15c496c4a32116da105be29e4c/jmdictdb/data)다. [프로젝트 고지](https://gitlab.com/yamagoya/jmdictdb/-/blob/c9c82328d0ba5b15c496c4a32116da105be29e4c/README.md)는 별도의 고지가 없는 소프트웨어에 GPL-2.0-or-later를 명시한다. 표의 별도 재배포 허용을 전제하지 않는다. 원본 표와 가공한 색인은 개인 PC에 두고 공개 저장소에 올리지 않는다. 각 입력의 URL과 해시는 [입력 목록](src/study_pipeline/sources.py)과 빌드한 DB의 `provenance`에서 확인할 수 있다.
