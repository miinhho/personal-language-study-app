# 일본어의 원문 표기와 활용형 확인하기

[사전 빌드](../docs/dictionary/build.md)는 JMdict의 의미별 표기·독음과 [JMdictDB](https://www.edrdg.org/~smg/)의 활용 규칙을 함께 사용한다. 예를 들어 行く와 書く는 둘 다 く로 끝나지만 각각 行った와 書いた가 된다. [JMdict 입력](src/study_pipeline/japanese.py)에서 허용한 표기와 독음만 [형태 처리](src/study_pipeline/morphology/japanese.py)에 넘긴다.

## 한 표기에 여러 뜻이 나올 때

먼저 `forms.ordinal`로 근거를 확인한다. 한 표기에 여러 후보가 있을 수 있으므로 실제 발화 속 의미와 용법을 함께 확인한다.

|값|근거|확인할 사항|
|---|---|---|
|양수|JMdict 원본 표기와 독음|원본 의미 순번을 보존한다. 같은 한자라도 의미에 따라 독음이 다를 수 있다.|
|0|독음 별칭 또는 직접 활용|일반·공손체, 과거·부정, て형, 조건형, 의지·희망·진행 표현 등을 찾는다.|
|-1|오단동사에서 파생한 가능형|読む에서 読めたら를 찾는다. 読めたい를 読む에 연결하지 않는다.|
|-2|연용형|預け에서 預ける를 찾는다. さます가 있다는 이유로 さ를 覚ます에 연결하지 않는다.|

[가능형](https://www.kyozai.jpf.go.jp/kyozai/material/BTS00063/ja/render.do)은 시제·공손·부정·て형과 [조건 표현](https://www.jpf.go.jp/j/project/japanese/teach/tsushin/grammar/201507.html)을 색인한다. 같은 표기가 독립된 일단동사로도 등재되면 그 뜻의 직접 활용은 유지한다. 예를 들어 開けたい는 開ける에서 찾을 수 있고 開く에서 파생하지 않는다.

`kwpos.csv`에서 품사를 확인하고 `conjo.csv`의 활용형별 어간 절단 길이, 음운 변화, 어미를 적용한다. 일부 조건형 행이 대응하는 과거형과 맞지 않아 たら형은 해당 과거형에 ら를 붙여 만든다. 부정 조건형은 해당 부정형에서 도출한다. 이미 진행형인 표현에는 진행형을 거듭 붙이지 않는다. 축약형은 같은 의미에서 전체 독음을 확인할 수 있을 때만 판별한다.

## 검증하기

`pipeline`에서 실행한다. 활용형 테스트는 두 표가 없으면 일부 건너뛴다. 첫 명령으로 표를 준비하고 해시를 확인한다. 마지막 명령은 [사전 구축과 Go 빌드](../docs/dictionary/build.md#실제-자료로-평가하기)를 마친 뒤 실행한다.

```powershell
uv run --locked python -c "from study_pipeline.sources import JAPANESE_MORPHOLOGY, prepare; prepare(JAPANESE_MORPHOLOGY)"
uv run --locked python -m pytest -q tests/test_japanese_morphology.py tests/test_japanese_inflections.py tests/test_japanese_suru.py
uv run --locked python -X utf8 -m evaluation.check_lookup ../backend/bin/study.exe --strict
```

원본에 등재된 독립 어휘는 품사만으로 의지·희망 표현이 자연스러운지 판별하기 어렵다. 조회 후보는 실습 문맥과 함께 검토한다. 사전이 긴 표현 전체를 찾지 못해도 학습자는 원문 범위를 구절로 수집할 수 있다.

## 원본과 이용 범위

활용표 입력은 Stuart McGraw의 JMdictDB [고정 버전 자료](https://gitlab.com/yamagoya/jmdictdb/-/tree/c9c82328d0ba5b15c496c4a32116da105be29e4c/jmdictdb/data)다. [프로젝트 고지](https://gitlab.com/yamagoya/jmdictdb/-/blob/c9c82328d0ba5b15c496c4a32116da105be29e4c/README.md)는 별도의 고지가 없는 소프트웨어에 GPL-2.0-or-later를 명시한다. 표의 별도 재배포 허용을 전제하지 않는다. 원본 표와 가공한 색인은 개인 PC에 두고 공개 저장소에 올리지 않는다. 각 입력의 URL과 해시는 [입력 목록](src/study_pipeline/sources.py)과 빌드한 DB의 `provenance`에서 확인할 수 있다.
