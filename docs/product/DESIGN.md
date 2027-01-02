---
version: alpha
name: 언어 공부
description: 영어와 일본어 대화에서 표현을 골라 담고 원문으로 복습하는 Android 앱
colors:
  white: "#FFFFFF"
  en:
    background: "#FCFCFB"
    ink: "#1E2630"
    muted: "#606C78"
    primary: "#245894"
    mine: "#E4EDF8"
    on-mine: "#17385E"
    partner: "#EEF0F3"
    selection: "#C7D9EC"
    panel: "#F0F5FA"
    divider: "#E5E8E9"
    heat-1: "#DAE7F6"
    heat-2: "#A7C7E9"
    heat-3: "#6297CC"
  ja:
    background: "#FDFBF8"
    ink: "#302723"
    muted: "#736963"
    primary: "#A3422C"
    mine: "#F8E4DC"
    on-mine: "#6A3025"
    partner: "#F0EEEB"
    selection: "#EDCDBD"
    panel: "#FAF0E9"
    divider: "#EEE6E1"
    heat-1: "#F6DFD0"
    heat-2: "#EDB89D"
    heat-3: "#D9825E"
  en-dark:
    background: "#10151C"
    ink: "#E4EAF2"
    muted: "#B8C4D2"
    primary: "#9BCBFF"
    on-primary: "#082E52"
    mine: "#193D61"
    on-mine: "#D7EBFF"
    partner: "#25313D"
    selection: "#345D80"
    panel: "#1C242E"
    divider: "#3A495A"
  ja-dark:
    background: "#191412"
    ink: "#F5E8E1"
    muted: "#D2C0B9"
    primary: "#FFB39B"
    on-primary: "#541E10"
    mine: "#642F21"
    on-mine: "#FFDFD5"
    partner: "#372D29"
    selection: "#854732"
    panel: "#2A211E"
    divider: "#53413B"
typography:
  page:
    fontFamily: Noto Sans KR
    fontSize: 29px
    fontWeight: 700
    lineHeight: 38px
    letterSpacing: -0.55px
  cover:
    fontFamily: Noto Sans KR
    fontSize: 23px
    fontWeight: 700
    lineHeight: 31px
    letterSpacing: -0.45px
  body:
    fontFamily: Noto Sans KR
    fontSize: 16px
    lineHeight: 25px
    letterSpacing: 0px
  supporting:
    fontFamily: Noto Sans KR
    fontSize: 14px
    lineHeight: 22px
    letterSpacing: 0px
  dialogue-en:
    fontFamily: Noto Sans
    fontSize: 18px
    fontWeight: 500
    lineHeight: 28px
  dialogue-ja:
    fontFamily: Noto Sans JP
    fontSize: 18px
    fontWeight: 500
    lineHeight: 28px
  dialogue-ja-ruby:
    fontFamily: Noto Sans JP
    fontSize: 18px
    fontWeight: 500
    lineHeight: 37px
  translation:
    fontFamily: Noto Sans KR
    fontSize: 13px
    lineHeight: 21px
  review-en:
    fontFamily: Noto Sans
    fontSize: 34px
    fontWeight: 700
    lineHeight: 51px
  review-ja:
    fontFamily: Noto Sans JP
    fontSize: 34px
    fontWeight: 700
    lineHeight: 51px
spacing:
  heat-gap: 4px
  translation-gap: 5px
  category-gap: 10px
  item-gap: 12px
  bubble-inline: 15px
  bubble-block: 13px
  chat-gutter: 17px
  gutter: 21px
  sheet-gutter: 22px
rounded:
  speaker: 5px
  action: 15px
  category: 17px
  bubble: 19px
  cover: 23px
  sheet: 26px
motion:
  navigate:
    duration: 280ms
  complete:
    duration: 1000ms
    timingFunction: linear
  reduced:
    duration: 0ms
components:
  selection-en:
    backgroundColor: "{colors.en.selection}"
    typography: "{typography.dialogue-en}"
  example-translation-en:
    backgroundColor: "{colors.en.panel}"
    textColor: "{colors.en.muted}"
  day-en-0:
    backgroundColor: "{colors.en.divider}"
    textColor: "{colors.en.ink}"
  day-en-1:
    backgroundColor: "{colors.en.heat-1}"
    textColor: "{colors.en.ink}"
  day-en-2:
    backgroundColor: "{colors.en.heat-2}"
    textColor: "{colors.en.ink}"
  day-en-3:
    backgroundColor: "{colors.en.heat-3}"
    textColor: "{colors.en.ink}"
  day-en-4:
    backgroundColor: "{colors.en.primary}"
    textColor: "{colors.white}"
  selection-ja:
    backgroundColor: "{colors.ja.selection}"
    typography: "{typography.dialogue-ja}"
  example-translation-ja:
    backgroundColor: "{colors.ja.panel}"
    textColor: "{colors.ja.muted}"
  day-ja-0:
    backgroundColor: "{colors.ja.divider}"
    textColor: "{colors.ja.ink}"
  day-ja-1:
    backgroundColor: "{colors.ja.heat-1}"
    textColor: "{colors.ja.ink}"
  day-ja-2:
    backgroundColor: "{colors.ja.heat-2}"
    textColor: "{colors.ja.ink}"
  day-ja-3:
    backgroundColor: "{colors.ja.heat-3}"
    textColor: "{colors.ja.ink}"
  day-ja-4:
    backgroundColor: "{colors.ja.primary}"
    textColor: "{colors.white}"
  save-en:
    backgroundColor: "{colors.en.primary}"
    textColor: "{colors.white}"
    rounded: "{rounded.action}"
  save-ja:
    backgroundColor: "{colors.ja.primary}"
    textColor: "{colors.white}"
    rounded: "{rounded.action}"
  bubble-mine-en:
    backgroundColor: "{colors.en.mine}"
    textColor: "{colors.en.on-mine}"
    typography: "{typography.dialogue-en}"
  bubble-mine-ja:
    backgroundColor: "{colors.ja.mine}"
    textColor: "{colors.ja.on-mine}"
    typography: "{typography.dialogue-ja}"
  bubble-partner-en:
    backgroundColor: "{colors.en.partner}"
    textColor: "{colors.en.ink}"
    typography: "{typography.dialogue-en}"
  bubble-partner-ja:
    backgroundColor: "{colors.ja.partner}"
    textColor: "{colors.ja.ink}"
    typography: "{typography.dialogue-ja}"
  review-en:
    backgroundColor: "{colors.en.background}"
    textColor: "{colors.en.ink}"
    typography: "{typography.review-en}"
  review-ja:
    backgroundColor: "{colors.ja.background}"
    textColor: "{colors.ja.ink}"
    typography: "{typography.review-ja}"
---

## Overview

실습에서는 한 장면을 고르고, 대화에서는 한 발화를 읽고, 복습에서는 표현 하나를 떠올린다. 각 화면에서 이 대상이 먼저 보이게 한다. 작은 화면에서 공간이 부족해도 원문과 주요 버튼이 보이도록 한다.

[화면 시안](wireframes/preview.html)은 화면 위계와 분위기의 기준이다. 상태별 동작과 설정 범위는 [화면 명세](screens.md), 실제 구현값은 [Material 3 기반 Compose 테마](../../android/app/src/main/java/io/github/miinhho/study/ui/Theme.kt)와 아래 구성 요소에서 확인한다. [DESIGN.md 규격](https://github.com/google-labs-code/design.md/blob/main/docs/spec.md)의 `px` 숫자를 Compose에서 레이아웃은 `dp`, 글자 크기·행간·자간은 `sp`로 읽는다. 기기의 화면 밀도와 글자 확대 설정을 적용한다.

## Colors

라이트 모드에서 영어는 파란색, 일본어는 적갈색을 쓴다. 다크 모드에서는 각각 짙은 남색과 갈색 바탕에 밝은 파란색과 살구색을 쓴다. 구성 요소의 기본 배색은 라이트 기준이다. 다크에서는 같은 역할의 `en-dark` 또는 `ja-dark` 색을 적용하고 강조색 위의 글자와 아이콘에는 `on-primary`를 쓴다. 언어 선택에는 항상 EN 또는 JA를 함께 표시한다. `primary`는 선택한 언어, 재생, 수집, 복습처럼 현재 할 수 있는 행동을 알린다. 본문은 `ink`, 보조 설명은 `muted`, 반복 행의 경계는 `divider`다.

내 발화에는 `mine`과 `on-mine`을 짝지어 쓰고 상대 발화에는 `partner`와 `ink`를 쓴다. 일본어 내 발화의 작은 후리가나도 `on-mine`을 쓴다. 선택한 구간에만 `selection` 배경을 넣어 원문에서 읽던 위치가 보이게 한다.

## Typography

한국어 안내와 번역은 Noto Sans KR, 영어 표현은 Noto Sans, 일본어 표현과 한자는 Noto Sans JP를 쓴다. 원문과 기본형에는 해당 언어를 지정한다. 일본어 대화에서 후리가나가 있는 발화는 행간을 37sp로 넓힌다. 한자나 숫자 묶음의 바로 위에 9sp로 읽기를 가운데 정렬하고, 가나만 있는 부분은 그대로 둔다. 번역은 원문보다 작게 같은 말풍선에 놓는다.

표지의 한국어 제목은 단어 단위로 줄바꿈하고 세 줄을 넘으면 줄인다. 접근성 이름에는 전체 제목을 남긴다. 대화 본문과 복습 예문은 잘라내지 않는다.

## Layout

시스템 영역 안에서 한 열로 읽는다. 목록 양옆은 21dp, 대화는 17dp, 수집 시트와 복습은 22dp를 비운다. 표지끼리와 발화끼리는 각각 12dp를 띄우고, 한 발화 안에서 번역은 원문 바로 아래 5dp 간격으로 둔다.

실습 캐러셀은 첫 카드의 왼쪽과 마지막 카드의 오른쪽을 본문 여백(21dp)에 맞춘다. 중간 카드는 가운데에 놓고 양옆 카드의 가장자리를 보여 준다. 한 장이면 본문 너비를 채운다.

상황별 실습은 두 열로 배치한다. 마지막 줄에 분류가 하나만 남으면 두 열을 모두 채운다. 실습 목록과 단어장 목록은 한 열이다. 큰 글씨에서 평가 버튼 네 개가 좁아지면 두 열로 나눈다.

## Elevation & Depth

첫 추천과 전체 표현 행은 옅은 면으로 구분한다. 반복 목록은 같은 바탕에 여백과 구분선을 쓴다. 수집 시트만 대화 위로 올라온 경계를 12dp 그림자로 드러낸다. 시트 안에서 뜻과 예문은 스크롤되고 저장 버튼은 아래쪽에 고정한다.

## Shapes

모서리 반경은 표지가 23dp, 분류 카드가 17dp다. 말풍선은 화자가 있는 쪽의 위 모서리만 5dp로 줄이고 나머지는 19dp로 둔다. 시트 위 모서리는 26dp, 담기 버튼은 15dp다. 중앙 재생 버튼은 원형이다.

## Motion

상세 화면은 280ms 동안 오른쪽에서 들어오고 이전 화면은 너비의 20%만큼 왼쪽으로 물러난다. 뒤로 갈 때는 반대로 이동한다. 하단 탭은 제자리에서 바뀐다. 재생 중인 문장이 가려졌을 때만 부드럽게 이동한다. 복습 완료 시 1초 동안 카드가 모이고 체크가 그려진다. 동작 줄이기를 켜면 전환과 완료 효과 없이 결과를 보여 주고 필요한 스크롤은 즉시 수행한다.

## Voice & Content Strategy

한국어 안내는 지금 할 수 있는 행동을 짧게 말한다. ‘이 예문도 담기’와 ‘저장한 표현 보기’를 구분한다. 문장 번역은 원문 바로 아래에 두고, 일부만 선택한 경우 그 구간에 대응하는 뜻만 보여 준다. 요청을 저장한 상태와 PC에 반영된 상태를 구분한다.

## Components

- [실습 표지](../../android/app/src/main/java/io/github/miinhho/study/practice/PracticeScreen.kt)는 왼쪽에 분류·제목·시작 화살표, 오른쪽 아래에 [활동별 고정 그림](../../contracts/category-covers.json)을 둔다. 언어별 색을 적용하고 모르는 분류는 말풍선으로 나타낸다.
- [대화](../../android/app/src/main/java/io/github/miinhho/study/chat/ChatContent.kt)는 왼쪽 상대방과 오른쪽 내 역할을 정렬과 색으로 구별한다. 현재 재생 중인 발화에만 파형과 가는 윤곽을 쓴다.
- [최근 수집과 달력](../../android/app/src/main/java/io/github/miinhho/study/books/CalendarScreen.kt)은 수집 0~4건을 다섯 단계로 표시하고 4건 이상은 같은 색을 쓴다. 수집량이 많을수록 라이트에서는 진해지고 다크에서는 밝아진다. 어두운 칸에는 흰 숫자, 밝은 칸에는 검은 숫자를 놓는다. 선택은 테두리, 오늘은 밑줄, 수집 없이 공부한 날은 점으로 구분한다.
- [단어 목록](../../android/app/src/main/java/io/github/miinhho/study/ui/WordRow.kt)에는 표현과 읽기를 왼쪽에, 뜻을 오른쪽에 둔다. [표현 상세](../../android/app/src/main/java/io/github/miinhho/study/expression/ExpressionDetail.kt)는 기본형·읽기·뜻을 위에서부터 가운데 정렬한다. 예문에서 선택 구간을 강조하고 그 아래에 한자를 둔다. 글자를 열어 보는 동작과 북마크로 저장하는 동작을 구분한다.
- [한자 상세](../../android/app/src/main/java/io/github/miinhho/study/kanji/KanjiScreens.kt)는 글자 아래에 훈음을 두고 분류별로 읽기를 나열한다. 한자 복습의 정답도 같은 순서로 표시한다.
- [복습](../../android/app/src/main/java/io/github/miinhho/study/review/ReviewScreen.kt)은 표현을 가운데 크게 놓는다. 일본어는 기본형 위에 16sp 후리가나 자리를 미리 두어 읽기를 켜도 표현이 움직이지 않게 한다. 정답을 펼치면 뜻과 실제 발화가 이어지고, 예문 안의 해당 구간을 굵게 표시하고 언어별 강조색을 쓴다.

## Do's and Don'ts

- 색이 없어도 탭 이름, 발화 위치, 날짜와 건수로 상태를 알 수 있게 한다.
- 평소 원문에 단어 경계나 점선을 그리지 않는다. 강조를 위해 원문 문자열을 변경하지 않는다.
- 연속 일수나 목표 달성 배너를 추가하지 않는다. 실습 한 문장만 듣고 나가도 된다.
- 글자 확대 시 시트의 닫기와 담기, 평가 버튼, 상세 달력 진입을 확인한다. 동작 완료를 기다려야 누를 수 있는 버튼은 두지 않는다.

## 학습 흐름 검토

- 화면을 연 이유에 맞춰 먼저 보일 내용과 다음 행동을 정한다. 처음 방문했을 때, 기록이 쌓였을 때, 오늘 할 일이 끝났을 때 각각 무엇을 할 수 있는지 본다.
- 같은 행동은 진입점이 달라도 위치와 결과를 일치시킨다. 대화와 교재에서는 짧게 뜻을 확인하고 원래 문장으로 돌아간다. 단어장에서는 여러 용례를 비교한다. 복습에서는 답을 확인한 뒤 상세를 다녀와도 평가할 카드가 유지돼야 한다.
- 조작을 설명하는 문장, 제목을 되풀이하는 부제, 같은 상태를 표시하는 장식을 덜어 낸다. 반복해서 쓰는 조작에는 익숙한 아이콘과 식별 가능한 선택 상태를 쓴다. 결과가 예상과 다르거나 복구가 어려운 행동은 영향을 구체적으로 알린다.
- 실습과 복습의 리듬을 지킨다. 표시 옵션을 바꿔도 듣던 위치와 학습 대상이 바뀌지 않아야 한다. 문제를 푸는 동안 뜻이나 읽기가 다른 영역에서 먼저 보이지 않는지 확인한다.
