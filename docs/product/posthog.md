# PostHog로 학습 흐름의 불편 찾기

**Android 0.1.10**  [학습 규칙](DOMAIN.md) · [화면별 동작](screens.md) · [저장과 전달](../development/sync-redesign.md)

한 사람이 반복해서 쓰는 앱이다. 관찰 단위는 **한 번의 시도, 한 번의 학습 방문, 하루**다. 사용자 수나 총 터치 수가 늘었다는 이유로 개선을 판단하지 않는다. 특히 재생을 반복하거나 단어를 저장하지 않고 뜻만 확인하는 것도 정상적인 학습이다.

우선 **원하는 대사를 끝까지 들었는데 진행률이 빠지는가**, **원하는 뜻이 바로 보이는가**, **평가를 눌렀을 때 결과를 납득할 수 있는가**를 확인한다. 개인 배포 앱에서 **설정 → 사용 경험 개선 → 사용 분석 허용**을 켠 뒤의 행동만 관찰한다. 기본값은 꺼짐이다.

## 어디서 관찰할까

| 경계 | 관찰할 사실 | 놓치기 쉬운 차이 |
|---|---|---|
| [StudyApp][app] · [StudyNavigator][nav] | 최상단 화면과 실제 보이는 탭, 시트, 출발 지점 | Home 안에 두 탭이 있다. 표현 상세와 단어장 선택은 스택 바깥이다. 이전 화면 재사용, 동일 대사의 출처로 이동, 언어 변경에 따른 스택 재생성이 있다 |
| [ChatScreen][chat] · [DialoguePlayer][player] | 명시적 조작, 음성 엔진의 첫 진행 신호, 대사 종료, 진행 상태 | 요청, 소리 출력의 간접 증거, 한 대사를 끝까지 들음, 실습 완료는 모두 다르다 |
| [StudyWrites][writes] · [StudyRepository][repo] · [StudyViewModel][prefs] | Room 트랜잭션과 DataStore 편집 반환 결과 | 저장 요청 후 화면이 먼저 닫힐 수 있다. 예외 없이 반환해도 중복 또는 변경 없음일 수 있다 |
| [Sync][sync] · [Restore][restore] | 사용자가 본 대기·오류, 로컬 반영, PC 확인 | 자동 작업, 수동 요청, PC 확인은 일대일로 대응하지 않는다 |

기존 Room 이벤트를 복사하면 실패한 동작은 빠지고 복구한 이력은 새 행동으로 섞인다. 사용자가 조작한 경로와 그 작업의 결과에서만 분석 이벤트를 만든다. **학습 DB, 동기화 대기열, Firestore 규칙, PC 스키마에 분석용 필드를 추가하지 않는다.** 분석을 위해 추가 조회, PC 확인 요청, 과거 데이터 업로드를 하지 않는다.

## 공통 계약

- 이벤트명은 고정된 `snake_case`로 쓴다. 아래 표의 각 이름은 한 번의 관찰을 뜻한다. 속성은 명시한 값만 허용한다. 이름에 대사 번호, 언어, 버전, 콘텐츠를 붙이지 않는다.
- 공통 필드는 `schema_version=1`, `app_version`, `build_number`, `lang=en\|ja`, `screen`, `visit_id`, `event_id`다. 화면에서 시작된 작업은 최초 요청 시점의 화면과 언어를 사용한다. 사용자 조작과 무관한 백그라운드 작업은 제외한다. `screen`은 `practice_home / books_home / browse / chat / practice_search / book_search / folder / calendar / review / settings` 중 하나다. 시트는 상위 화면을 유지하고 `surface`로 구분한다.
- `visit_id`는 화면을 새로 열 때 만드는 임의값이다. 스택에 남아 있는 화면으로 돌아오면 유지하고 `screen_viewed.entry=return`을 보낸다. 홈 탭 전환은 새 방문이다. 대화 안에서 출처 링크로 이동하면 같은 방문의 새 탐색으로 본다. 회전·재구성은 새 방문에서 제외한다. 프로세스 복구는 새 방문에 `entry=restored`를 붙여 일반 진입과 나눈다.
- 시도별 임의 `attempt_id`는 요청부터 비동기 결과까지 유지한다. 검색의 한 결과 묶음, 한 표현 선택, 복습 카드 한 차례는 각각 `query_id`, `selection_id`, `turn_id`로 묶는다. 모두 앱 내부에서 새로 만든 무작위 값이다. 이 값은 분석 연결에만 쓰고 그래프 분류에 쓰지 않는다. 기존 학습·전송 ID를 재사용하지 않는다.
- 중복은 동일 `event_id`로 제거한다. 시도별 단계는 최초 한 번만 인정한다. `collection_result`에는 해당 `selection_id`도, 평가 요청과 결과에는 `turn_id`도 싣는다. 화면 복귀 전후는 `visit_id` 안의 `view_no`로 구분한다. 업로드 순서 대신 발생 시각과 시도 내 `step` 순서를 사용한다. 경과 시간은 단조 시계로 측정한다. 사용자 체류 시간은 백그라운드와 다른 화면에 가려진 구간을 뺀다. 시간은 100ms 단위로 반올림하고 10분 이상은 상한 표시한다. 목록 크기는 `0 / 1 / 2–5 / 6–20 / 21+`로 묶는다.
- Compose 본문, 목록 행 생성, Flow 재방출 자체에서 보내지 않는다. 최상단에서 실제 표시된 상태 전이와 명시적 동작을 사용한다. 항목 노출의 초기 기준은 면적 50% 이상이 500ms 유지되거나 그 전에 직접 선택한 경우다. 노출 여부 판단에 필요한 콘텐츠 키는 메모리에만 둔다.
- 저장 결과는 트랜잭션 **밖에서 반환 후** 보낸다. 현재 Unit 반환인 쓰기는 내부 판정값을 호출자까지 돌려주도록 구현해야 한다. `changed / unchanged / rejected / error`를 구분하고 원인을 알 수 없으면 `unknown`으로 둔다. 작업 취소나 미수신을 실패로 만들지 않는다. 원래 방문의 문맥을 캡처해야 다른 화면에 저장 결과가 귀속되지 않는다.

### 한 방문에서 두 대사를 선택한 예

아래는 가상의 순서다. A와 B는 서로 다른 시도다. A가 교체되고 B가 정상적으로 끝나면 진행 누락 검사 대상은 B 한 건뿐이다.

| 시도 | 이벤트 | 해석 |
|---|---|---|
| A | `playback_requested` → `playback_ended` | 시작 전에 다른 줄로 교체 |
| B | `playback_requested` → `playback_started` | range가 먼저 도착 |
| B | `playback_ended` → `progress_checked` | 새 줄 정상 종료. 플레이어와 저장은 정상인데 화면은 부분 표시라면 표시 경로를 조사한다 |

## 재생·뜻 확인·복습

### 대사 선택부터 기기 저장까지

[재생 버튼][bubble]과 [하단 조작부][controls]의 의도를 [플레이어][player]와 [저장 연결부][remember]까지 전달한다. 기존 `play`와 `repeat`는 듣기 시작에 대응한다. 완료 여부는 별도로 확인해야 한다.

| 이벤트 | 한 번 기록할 조건 | 필요한 속성 |
|---|---|---|
| `playback_requested` | 사용자가 재생을 요청하거나 멈춘 상태에서 반복을 시작한 순간 | `control=dialogue\|single\|repeat_start\|seek_play`, `accepted`, `previous=idle\|loading\|playing\|paused\|ended`, `already_finished`, `speed`, `same_line_retry` |
| `playback_started` | 해당 요청에서 첫 `markHeard`가 유효하게 실행됨 | `signal=start\|range\|done`, `start_ms`, `range_mode=dialogue\|single`, `loop_enabled` |
| `playback_ended` | 직접 요청한 **첫 대상 대사**가 끝나거나 그 전에 중단됨 | `reason=done\|pause\|replaced\|selection\|navigation\|background\|engine_interrupt\|tts_error\|unknown`, `started`, `first_finish`, `elapsed_ms` |
| `progress_checked` | 종료된 대사의 기존 위치 저장 작업이 반환됐거나 저장 불필요가 확정됨 | `control`, `expected_new`, `player_has_line`, `room_result=added\|present\|missing\|error\|unknown`, `indicator=full\|partial\|not_observed` |
| `playback_session_summary` | 대화 방문을 떠날 때 관찰한 구간 합계 | `segment_no`, `manual_starts`, `auto_advances`, `loop_cycles`, `unique_finished`, `total_lines`, `speed_changes`, `seeks`, `interruptions`, `auto_errors` |
| `practice_completion_result` | 사용자가 하단 완료 또는 취소를 요청하고 Room 처리가 끝남 | `action=complete\|undo`, `result`, `heard_fraction_bucket` |

**선택 재생 누락을 판별하는 규칙**

1. 같은 대사의 재생 중 버튼은 일시정지일 수 있다. 실제 `ChatAction`을 기준으로 분류한다. 같은 요청을 플레이어가 무시했다면 `accepted=false`로 종료한다. 멈춘 상태의 이전·다음은 위치 이동만 센다.
2. `playing=true`는 시작 증거가 아니다. 첫 range나 done이 start보다 먼저 올 수 있다. 속도 변경으로 TTS가 다시 시작해도 같은 시도다. 콜백은 실제로 들었다는 보장이 없으므로 기기의 음소거 여부까지 추론하지 않는다.
3. 전체 재생의 자동 다음 대사와 자동 반복은 요약 카운터에만 더한다. 반복 전환 시 원래 범위와 반복 여부를 분리한다. 사용자가 다시 다른 줄을 누르면 이전 시도에 `replaced`를 남긴다. 이전 TTS의 늦은 콜백은 새 시도에 붙이지 않는다.
4. 첫 완료는 해당 듣기 회차에서 `done` 직전 줄이 `finished`에 없었던 경우다. 다른 대사로 넘어가기 전에 그 줄을 검사한다. 재생을 처음부터 다시 시작할 때는 실제 첫 신호가 온 뒤 회차가 초기화된다. 같은 줄을 다시 들어도 완료 줄 수가 늘지 않는 게 정상이다.
5. [진행 표시][controls]는 완료 줄은 1, 현재 미완료 줄은 UTF-16 위치 비율, 나머지는 0으로 계산한다. 실제 화면에 반영된 대상 줄의 값과 플레이어 상태, Room에 저장한 `finishedLines`를 분리한다. 같은 위치에서 완료 집합만 변하면 Room에는 저장돼도 `position` 이벤트가 생기지 않는다. 기존 트랜잭션의 이전 값과 저장 대상 값을 반환해 판정한다. 화면이 먼저 닫히거나 표현 시트가 조작부를 대체하면 `not_observed`다. 디스크 재조회 검증은 테스트에서 한다.
6. 자동 진행 중 감지한 불일치도 `progress_checked`에 `control=auto`로 한 번 기록하되 수동 시도 분모에 섞지 않는다. `onRangeStart`마다 보내지 않는다. 요약은 구간 번호로 중복을 제거하고 프로세스 종료로 누락될 수 있으므로 정확한 시도 분모로 쓰지 않는다.

### 뜻 확인과 수집

[원문 조작][original] → [범위 판정][selection] → [표현 시트][sheet] → [저장 상태][target] → [수집][repo]을 따라간다.

| 이벤트 | 관찰 지점과 속성 |
|---|---|
| `expression_selected` | 유효한 글자 탭 또는 확정한 범위에 대해 `method=tap\|range\|whole_line\|alternative\|accessibility`, `match=usage\|chunk\|manual\|none`, `effect=new\|same\|none`을 기록한다. 같은 범위 재탭은 기존 선택을 유지한다. 스크롤, 공백, 드래그 중간값은 제외한다 |
| `expression_shown` | 새 시트가 실제 보일 때 `meaning_kind=lexical\|sentence_translation\|hidden_manual\|empty`, `meaning_visible`, `show_ms`를 기록한다. 저장 상태 확인 중에도 표시될 수 있다. 뜻이 화면 밖이면 처음 보이는 시점에 `meaning_exposed`를 한 번 추가한다. 표시 전 교체·종료는 미상이다 |
| `expression_ready` | 해당 선택에서 처음 확인 결과가 보일 때 `action=save\|add_example\|open\|retry`, `alternatives_bucket`, `ready_ms`를 남긴다. 재시도는 같은 선택의 새 시도다 |
| `expression_action` | 실제 누른 `action=save\|add_example\|open\|pick_folder\|retry`와 선택 시점의 `offered_action`을 보낸다. `accepted`와 `requires_collect`를 필수로 남긴다. 단어장 선택은 신규 표현일 때만 수집이 필요하다. 이전 선택에서 늦게 온 탭은 `accepted=false`다 |
| `collection_result` | 실제 collect 호출 후 `result=new_word\|new_example\|duplicate\|error`를 기록한다. 신규 단어 삽입과 출처 추가의 실제 결과를 사용한다 |
| `expression_closed` | `reason=dismiss\|back\|reselect\|playback\|navigate\|action\|unknown`, `visible_ms`를 남긴다. 새 `expression_selected`에 `prior_selection_id`와 `same_line_within_3s`를 붙인다. 직전 시트가 보인 뒤 3초 안에 같은 줄을 다시 골랐는지 로컬에서 판정한다 |

[표현 시트][sheet]는 수동 범위에 번역이 저장돼 있어도 문장 전체일 때만 문장 뜻을 보여 준다. 수동 일부 범위는 `hidden_manual`이다. 단어 탭에 단어 뜻이 보이지 않는 경우는 **뜻 누락 후보**다. 실제 누락 판정은 해당 생성 자료의 로컬 검토로 한다. 단순 조회 뒤 닫은 경우를 저장 실패로 세지 않는다. 기존 표현에서 단어장 선택만 하면 예문이 추가되지 않는다. 새 표현은 단어장 선택 전에 이미 저장될 수 있다. 선택을 바꾸거나 화면을 닫아도 이미 제출한 저장은 끝날 수 있다.

### 복습

[카드 순서와 완료][session] · [정답과 예문][prompt] · [읽기 도움][reviewexpression] · [발음][speech]

| 이벤트 | 관찰 지점과 속성 |
|---|---|
| `review_started` | 진입 후 첫 유효 상태에 `scope=all\|folder`, `initial_queue_bucket`, `initial_state=card\|empty`를 기록한다 |
| `review_card_shown` | 카드 차례가 바뀔 때 한 번. `phase=new\|learning_1\|learning_2\|review\|relearning`, `seen_in_visit`, `answer_restored`를 보낸다. 내부 wordId와 lastReview 조합은 로컬 중복 판정에만 사용한다 |
| `review_answer_shown` | 사용자의 공개 요청 후 정답이 실제 표시됐을 때 `via=card\|button`, `think_ms`, `render_ms`를 남긴다. 저장 상태로 복원된 정답은 제외한다 |
| `review_help_used` | `kind=reading_hint\|kanji\|pronunciation\|original\|learner_example`, `side=prompt\|answer`를 보낸다. 발음은 별도 종료 결과 `done\|stopped\|error\|unknown`를 같은 차례에 연결한다. 현재 발음 started와 range는 비어 있으므로 시작 성공률을 추산하지 않는다 |
| `grade_requested` · `grade_result` | 버튼마다 새 시도. `answer_visible_ms`와 [평가 반환값][repo] `saved\|stale\|not_due\|error`를 구분한다. 직접 평가 등급, 기억 파라미터, 일정은 보내지 않는다 |
| `review_ended` | `reason=queue_empty\|initial_empty\|back\|unknown`, `saved_count`, `completed_count`, `remaining_bucket`를 남긴다. 예문을 보러 대화로 이동하면 복습을 일시 중단하고 같은 스택으로 돌아오면 이어 간다 |

`SAVED` 뒤에도 학습 단계가 남을 수 있다. [ReviewSession][session]이 계산한 completed 증가와 대기열 소진을 별도로 본다. 폴더에서 빠져 카드가 사라진 경우에는 학습 완료를 부여하지 않는다. 정답이 표시된 채 돌아온 경우 다시 공개할 필요가 없다.

## 탐색부터 설정까지

목록에 있는 항목과 실제로 본 항목을 구분한다. 검색은 입력한 글자 대신 결과가 표시된 시점과 결과 선택 여부로 판단한다.

| 영역과 코드 | 이벤트와 조건 | 판단과 실험 |
|---|---|---|
| [앱과 탭][app] · [로딩][state] | `screen_viewed`에 `from`, `entry=launch\|tab\|forward\|return\|restored\|language`. `screen_ready`에 각 `view_no`의 최초 `state=content\|empty\|error`, `load_ms`. 실패 뒤 정상 표시는 `recovered=true`로 추가 기록 | 탭 복귀와 최초 진입의 지연을 분리한다. 느린 화면은 캐시된 내용 유지나 로딩 안내를 검토한다 |
| [실습 홈][home] · [추천 카드][carousel] | `practice_offer_seen`에 `placement=continue\|highlight\|spotlight`, `rank_bucket`. `practice_opened`는 실제 대화 내용이 보일 때 출발 위치, 기존 진행 여부, `target=default\|specific_line`를 기록한다. 노출과 열기는 임시 `offer_id`로 연결한다 | 같은 언어·위치별 노출 대비 열기와 첫 재생·조회까지 함께 본다. 초기 스크롤 복원·목록 재정렬을 손으로 넘긴 것으로 세지 않는다 |
| [전체·상황별 목록][browse] · [빈 화면][empty] | `browse_changed`에 `scope=all\|category`, `filter=pending\|completed\|saved`, `order=default\|newest\|name`, 결과 수 구간. `empty_state_seen`에 `reason=waiting\|no_category_items\|all_done\|no_completed\|no_saved`. `empty_action`에 설정 직행 또는 탭 변경 | 현재 선택과 일치하는 페이지가 보일 때 확정한다. 기본순은 탭별 의미가 다르다. 미수신과 모두 완료를 갈라 안내와 다음 행동을 바꾼다 |
| [실습 검색][ps] · [단어장 검색][bs] | `search_results_shown`에 `scope=practice\|books`, `state=results\|zero\|no_data`, 결과 수 구간, `render_ms`. `search_result_opened`에 `kind=practice\|line\|word\|folder`, 순위 구간. `search_ended`에 `reason=open\|edit\|clear\|back\|unknown` | 비어 있지 않은 결과가 있어도 곧바로 재검색하면 대사 미리보기나 결과 정렬을 검토한다. 0건이 많으면 언어별 검색 처리와 입력 안내를 확인한다 |
| [대화][chat] · [말풍선][bubble] | `masked_line_revealed`는 가려진 내 대사를 직접 공개했을 때만. `bookmark_result`는 목록·검색·대화의 출발 화면과 저장·해제 결과. `completion_control_seen`은 하단 버튼이 보일 때 `action=complete\|undo`별로 방문당 한 번 | 완료 버튼에 도달한 사람과 아예 못 본 경우를 구분한다. 가려진 대사 공개 후 재생을 살펴 힌트 배치나 가림 설정을 검토한다 |
| [단어장 홈][books] · [목록][folder] | `folder_viewed`에 전체·사용자 폴더, 정렬, 비어 있음. `folder_action_result`에 `create\|delete\|add_member\|remove_member`, 진입면, 결과. 폴더 생성과 동시에 첫 표현을 담으면 `with_word=true` 한 건 | 선택 즉시 소속이 바뀐다. 완료·닫기는 저장 성공이 아니다. 삭제 확인 뒤 바로 돌아가도 DB 결과를 기다린다. `reversed_within_3s`는 같은 폴더·표현 조합의 반대 변경이 3초 내 저장됐는지 기기에서 판단한다. 되돌린 비율로 체크 표시 개선을 검토한다 |
| [표현 상세][word] · 단어장 선택 | `word_surface_viewed`에 `surface=detail\|picker\|folder_choices`, `origin=chat\|folder\|search\|calendar\|detail`. `source_followed`에 `origin=word\|review\|calendar`, `target=original\|example\|practice` | 저장 후 단어장 선택까지 어디서 끊기는지 본다. 대화의 저장 안내에서 연 경우도 대화 진입으로 센다. 원문을 열 때 상세 시트는 먼저 닫힌다. 이 정상 닫힘과 상위 목록으로의 복귀를 구분한다 |
| [수집 기록][calendar] · [월 이동][month] | `history_selected`에 `via=day\|month_prev\|month_next\|today`, `age=today\|week\|older`, 기록 유무. `history_opened`에 이동 대상 종류 | 월 이동이 자동 선택한 1일과 직접 선택한 날을 나눈다. 기록이 있는 날짜를 골랐는데 반복해서 월만 오가면 날짜 표시와 바로가기를 검토한다 |
| [표시 설정][display] · [언어와 테마][prefs] | `preference_result`에 `key=language\|theme\|translation\|furigana\|mask\|speed\|reduce_motion`, 변경 출발점, 저장 결과, 같은 방문 내 되돌림 여부 | 언어별 옵션과 앱 공통 테마를 분리한다. 대화에서 설정으로 갔다가 같은 대화로 돌아오는 경로가 잦으면 빠른 조작을 검토한다. 접근성 설정값은 보내지 않는다 |
| [새 실습 설정][generation] | `generation_submission`에 `target_lang`, `changed_daily`, `changed_limit`, `result=cancelled\|saved\|resent\|error` | 화면 언어와 대상 언어가 다를 수 있다. 같은 값 재전송을 수정 실패로 보지 않는다. 로컬 저장 뒤 오늘 계획이 바뀐 것으로 표시하지 않는다 |
| [동기화 설정][options] · [서비스][sync] | `sync_action`에 `connect\|manual`, 누르기 전 단계, `entry=empty_shortcut\|settings`. `sync_status_seen`은 열린 설정에서 실제 보인 단계가 바뀔 때만 기록한다. 대기·전송·전체 확인·로그인·거부·시간 초과·재시도를 구분한다 | `SENT`, `WAITING_FOR_PC`, `SYNCED`는 다른 상태다. 수동 조작 후 같은 대기 상태에서 다시 누르는지 본다. `sign_in_result`는 인증 호출의 `success\|cancelled\|no_account\|failed`를 구분한다. 상태 표시만으로 취소를 추정하지 않는다. FCM·주기 작업·시작 예약·백오프를 수동 시도로 세지 않는다 |
| [새 기기 복원][restoreui] | `restore_action`에 확인·요청·수동 취소, `restore_state_seen`에 가능·대기·적용 중·적용됨·확인 완료·빈 백업·불완전·취소. `restore_cancelled`는 대기 중 실제 취소 전이에서만 `manual\|first_local_event` | 대상이 아닌 기기에는 버튼이 숨겨진다. 첫 로컬 기록으로 인한 자동 취소가 보이면 첫 실습을 열기 전 안내를 개선한다. PC 백업 복구와 기기 교체를 구분한다 |
| [의견 보내기][feedback] · [외부 편집기][activity] · [자료 출처][options] | `feedback_action`에 `dialog\|cancel\|handoff\|launch_error`. `source_link_action`은 외부 출처 열기 요청만 기록한다 | 비공개 배포 빌드에 한해 의견 작성 진입을 해석한다. Firebase 편집기 호출 성공으로 제출 건수를 추산하지 않는다. 첨부 여부·의견·이미지·URL은 제외한다 |

**검색 기준**  [입력 처리][terms]는 양끝 공백 제거 후 같은 입력을 건너뛰고 150ms 기다린다. 키 입력이나 IME 완료를 검색 수로 쓰지 않는다. 현재 입력과 일치하는 결과가 500ms 유지되거나 먼저 선택됐을 때 한 건이다. 빈 검색어로 전체 목록을 보는 경우는 검색 분모에서 뺀다. 북마크 변경, 같은 입력의 Room 갱신, 로딩 상태도 다시 세지 않는다. 첫 선택으로 한 검색 시도를 종료하되 뒤로 돌아와 다른 결과를 열면 같은 검색의 후속 선택으로 표시한다. 전환율은 검색당 최대 한 번이다.

## 첫 대시보드와 개선 결정

대시보드의 여덟 표는 최근 28일간의 앱 버전과 언어별 결과를 보여 준다. `product=study_android`, `environment=production`, `schema_version=1`만 포함하므로 검증용 이벤트는 제외된다. 아래 질문별로 **분자와 분모**를 확인하고 필요하면 같은 시도의 이벤트를 시간순으로 살펴본다. 이벤트 건수 추이는 보조 자료다. 단계 연결은 같은 사용자의 다음 이벤트가 아닌 동일한 시도 키와 단계 순서로 계산한다. 하나의 방문에서 여러 번 시도할 수 있다.

| 확인할 질문 | 계산 방법 | 발견하면 먼저 할 일 |
|---|---|---|
| 선택한 대사의 진행이 빠졌나 | `control=single`이고 수락된 시도에서 `reason=done`과 `first_finish=true`인 종료 중 플레이어 누락, 표시 불일치, Room 누락을 각각 해당 관찰 가능 건수로 나눈다. 관찰 불가 건수도 따로 보인다 | 한 건이라도 재현 테스트를 만든다. 플레이어 정상·표시만 누락이면 렌더링, 저장만 누락이면 위치 저장 경로를 먼저 본다 |
| 재생을 다시 누르는 이유는 뭔가 | 수락된 직접 요청 중 시작 전 오류 비율, 시작 지연 중앙값과 상위 10% 경계, 시작 전 2초 안에 같은 줄 재요청 비율. 사용자 중단과 응답 미상은 별도 표시 | 반복 모드와 정상 재청취를 제외하고 로딩 피드백이나 버튼 상태를 검토한다. 시작 전 재요청 여부는 로컬에서 `same_line_retry`로 만든다 |
| 탭한 단어의 뜻을 찾았나 | 단어 탭으로 새로 표시된 시트 중 `meaning_kind`가 `lexical`이 아닌 비율, 뜻이 있으나 노출 증거가 없는 비율, 3초 내 같은 줄을 다시 선택한 비율을 언어·매칭 종류별로 비교한다. 문장 전체 버튼과 수동 범위는 제외한다 | 일본어 특정 매칭에서만 높으면 사전 범위와 원문 좌표, 양쪽 모두 높으면 선택 영역과 겹치는 표현 안내를 점검한다 |
| 저장을 의도한 결과가 남았나 | `accepted=true`이고 `requires_collect=true`인 시도 중 신규 단어·추가 예문·중복·오류·미상 비율을 각각 표시한다 | 신규 저장과 기존 예문 추가를 나눠 버튼 문구와 저장 후 안내를 실험한다. 뜻만 본 세션의 저장률은 목표에서 뺀다 |
| 복습 흐름이 어디서 끊기나 | 첫 카드가 있던 방문 중 첫 평가 저장 비율, 정답 표시 후 평가까지 시간, `stale`·`not_due` 비율, 대기열 소진과 직접 뒤로 가기 비율을 시작량별로 비교한다 | 평가 직후 동일 카드 재등장은 학습 단계와 함께 본다. 실제 저장 실패와 다음 복습 단계 안내 부족을 구별한다 |
| 다음 행동을 찾기 어려운가 | 같은 검색의 결과 선택률, 완료 가능 버튼이 보인 방문 중 실제 완료 저장 비율, PC 대기가 표시된 구간 중 상태가 바뀌기 전 수동 요청이 있었던 비율을 각각 독립 지표로 본다 | 빈 상태의 안내, 완료 버튼 위치, PC 대기 문구 중 증거가 있는 한 가지를 변경한다 |

2초·3초와 노출 시간은 첫 관찰을 위한 가설이다. 1주간 기준선을 만들고 **버전·언어·진입 경로가 비슷한 방문**을 비교한다. 표본이 적으면 비율 순위 대신 개별 흐름을 검토한다. 하루의 반복 학습이 전체를 지배하는지도 날짜별로 확인한다. 늦게 들어온 오프라인 기록은 발생일로 재집계한다. 세션이 끝나지 않았거나 결과가 누락됐으면 미상으로 두고, 미상 비중이 달라진 버전은 개선으로 판정하지 않는다.

예를 들어 선택 재생에서만 시작 지연과 재요청이 함께 늘었다면 해당 시도의 순서를 먼저 확인한다. 로딩 표시 한 가지를 바꾼 뒤 재요청 비율과 시작 지연을 다시 보고, 정상 재청취·시작 실패·진행 누락이 악화되지 않았는지 확인한다. 의도는 직접 피드백으로 확인한다. 학습 횟수나 사용 시간 증가 자체를 목표로 삼지 않는다.

## 수집과 보관

1. **전송 전**에는 가짜 수집기로 이벤트 순서와 금지 속성을 검사한다. 앱 설정에서 행동 분석을 명시적으로 켠 개인 배포 빌드에만 연결한다. 설정이 없거나 사용자가 끄면 초기화와 전송을 중단한다. 끌 때 미전송 분석 큐와 식별 상태를 정리하고 다시 켜기 전 행동을 소급하지 않는다. 학습 기록과는 독립적이다.
2. **전송**에는 [PostHog Android SDK](https://posthog.com/docs/libraries/android)의 오프라인 큐를 사용하되 네트워크를 기다리는 동작을 UI와 DB 트랜잭션에 두지 않는다. 오류나 큐 초과 시 분석 손실을 허용한다. 분석 실패를 학습 실패로 알리거나 별도 재전송 대기열에 넣지 않는다.
3. **이벤트 속성**은 [허용 목록](../../android/app/src/main/java/io/github/miinhho/study/analytics/Allowed.kt)으로 제한한다. 화면 녹화는 별도로 켜야 한다. 기존 사용 분석을 켜 둔 상태에서 업데이트해도 녹화는 꺼져 있다.
4. **식별과 보존**은 Firebase 로그인과 연결하지 않는다. 설치 단위로 생성된 임의 식별자도 가명 데이터로 취급한다. 계정 프로필 생성을 요구하지 않는다. 미국 PostHog 프로젝트의 이벤트 보존 기간은 기본 12개월이다. 앱에서 꺼도 이미 보낸 기록은 삭제되지 않는다. 다시 켜면 새 식별자와 화면 순번으로 시작하며 해당 화면의 진입 사유는 `opt_in`이다.

분석 이벤트에서 제외하는 항목은 원문·번역·뜻·예문·입력값·검색어·폴더명·음성·피드백·스크린샷, 이메일·UID·토큰, 학습 객체와 전송 문서의 ID, 경로·URL·예외 문자열이다. 텍스트를 해시해서 보내지도 않는다. 서버의 IP 기반 위치 정보 추가도 끄고 수신 결과를 확인한다. SDK가 자동으로 추가하는 기기·위치·화면 속성까지 실제 전송 본문으로 검사한다. 허용되지 않은 필드는 제거하고 제거 여부를 확인할 수 없으면 전송을 보류한다.

### 화면 녹화로 행동 확인하기

**설정 → 사용 경험 개선 → 사용 분석 허용**을 켠 뒤 **화면 녹화 허용**을 켠다. PostHog의 Session Replay에서 같은 `$session_id`의 이벤트와 화면을 함께 본다. 예를 들어 대사 재생 요청이 연속으로 들어왔다면 첫 요청 직후 버튼과 진행 표시가 어떻게 바뀌었는지 확인한다.

- 녹화를 허용한 세션의 표본 비율은 100%다. SDK가 프로젝트 설정을 받아야 녹화를 시작한다. 오프라인 시작, 앱 강제 종료, 전송 실패로 일부 구간이 없을 수 있다.
- 앱 화면과 터치를 미국 PostHog로 전송한다. 대화·뜻·검색어·단어장 이름 등 화면에 표시된 내용이 보인다. 비밀번호 보호는 유지하고 기기 로그, 소리, 네트워크 헤더와 본문은 수집하지 않는다.
- 녹화만 끄면 대기 중인 녹화를 지우고 일반 분석은 계속한다. 다시 켜면 새 세션으로 시작한다. 사용 분석을 끄면 둘 다 중지한다. 이미 전송된 녹화에는 프로젝트의 녹화 보존 설정이 적용된다.

### 배포 전 점검 항목

| 재현할 조건 | 기대하는 관찰 |
|---|---|
| 3번 → 1번 → 다시 3번을 선택 재생 | 정상 종료 3건, 새 줄 완료 2건. 앞선 줄이 자동으로 완료되지 않는다. 다시 열어도 기기에서 두 줄이 유지된다 |
| 시작 전 속도 변경, range 우선, done 우선, 자동 20회 반복 | 수동 시도당 시작은 최대 1건. 반복 횟수는 요약으로 남고 일반 반복마다 네트워크 이벤트가 늘지 않는다 |
| 선택 직후 다른 줄로 이동, 앱 일시정지, TTS 실패 | 교체·백그라운드·엔진 오류가 구별된다. 이전 콜백이 새 시도를 완료시키지 않는다 |
| 뜻만 조회, 수동 일부 범위, 기존 표현에서 폴더만 변경, 저장 중 뒤로 가기 | 단어 뜻 표시 여부가 실제 시트와 일치한다. 앞 세 경우에 새 수집을 만들지 않는다. 늦은 저장 결과는 요청한 방문에 한 번만 남는다 |
| IME 조합과 검색 결과 북마크 변경, 언어 전환, 회전 | 중간 결과·중복 노출이 없다. 새 언어에 이전 언어의 검색 결과를 연결하지 않는다 |
| 같은 평가 두 번, 아직 복습 불가, 예문 왕복, 카드 없는 복습 | 실제 저장 횟수, 거절 사유, 복귀한 차례와 빈 시작이 구별된다 |
| 오프라인 학습 후 재연결, 백업 재생, 수집 해제, 분석 장애 | 과거 학습이 새 행동으로 전송되지 않는다. 해제 뒤 분석 요청은 0건이다. 동일 동작의 Room 결과와 Firestore 읽기·쓰기 수가 분석 비활성 기준과 같다 |

[app]: ../../android/app/src/main/java/io/github/miinhho/study/StudyApp.kt
[nav]: ../../android/app/src/main/java/io/github/miinhho/study/navigation/StudyNavigator.kt
[chat]: ../../android/app/src/main/java/io/github/miinhho/study/chat/ChatScreen.kt
[player]: ../../android/app/src/main/java/io/github/miinhho/study/chat/DialoguePlayer.kt
[writes]: ../../android/app/src/main/java/io/github/miinhho/study/StudyWrites.kt
[repo]: ../../android/app/src/main/java/io/github/miinhho/study/data/StudyRepository.kt
[prefs]: ../../android/app/src/main/java/io/github/miinhho/study/StudyViewModel.kt
[sync]: ../../android/app/src/main/java/io/github/miinhho/study/sync/Sync.kt
[restore]: ../../android/app/src/main/java/io/github/miinhho/study/sync/Restore.kt
[bubble]: ../../android/app/src/main/java/io/github/miinhho/study/chat/DialogueBubble.kt
[controls]: ../../android/app/src/main/java/io/github/miinhho/study/chat/PlaybackControls.kt
[remember]: ../../android/app/src/main/java/io/github/miinhho/study/chat/RememberDialoguePlayer.kt
[original]: ../../android/app/src/main/java/io/github/miinhho/study/chat/OriginalText.kt
[selection]: ../../android/app/src/main/java/io/github/miinhho/study/chat/Selection.kt
[sheet]: ../../android/app/src/main/java/io/github/miinhho/study/chat/ExpressionSheet.kt
[target]: ../../android/app/src/main/java/io/github/miinhho/study/chat/ExpressionSelection.kt
[session]: ../../android/app/src/main/java/io/github/miinhho/study/review/ReviewSession.kt
[prompt]: ../../android/app/src/main/java/io/github/miinhho/study/review/ReviewPrompt.kt
[reviewexpression]: ../../android/app/src/main/java/io/github/miinhho/study/review/ReviewExpression.kt
[speech]: ../../android/app/src/main/java/io/github/miinhho/study/review/PronunciationButton.kt
[state]: ../../android/app/src/main/java/io/github/miinhho/study/ScreenState.kt
[home]: ../../android/app/src/main/java/io/github/miinhho/study/practice/PracticeScreen.kt
[carousel]: ../../android/app/src/main/java/io/github/miinhho/study/practice/PracticeCarousel.kt
[browse]: ../../android/app/src/main/java/io/github/miinhho/study/practice/BrowseRoute.kt
[empty]: ../../android/app/src/main/java/io/github/miinhho/study/practice/PracticeEmpty.kt
[ps]: ../../android/app/src/main/java/io/github/miinhho/study/practice/PracticeSearchViewModel.kt
[bs]: ../../android/app/src/main/java/io/github/miinhho/study/books/BookSearchViewModel.kt
[books]: ../../android/app/src/main/java/io/github/miinhho/study/books/BooksScreen.kt
[folder]: ../../android/app/src/main/java/io/github/miinhho/study/books/FolderScreen.kt
[word]: ../../android/app/src/main/java/io/github/miinhho/study/books/WordSheet.kt
[calendar]: ../../android/app/src/main/java/io/github/miinhho/study/books/CalendarScreen.kt
[month]: ../../android/app/src/main/java/io/github/miinhho/study/books/MonthGrid.kt
[display]: ../../android/app/src/main/java/io/github/miinhho/study/settings/DisplayOptions.kt
[generation]: ../../android/app/src/main/java/io/github/miinhho/study/settings/GenerationOptions.kt
[options]: ../../android/app/src/main/java/io/github/miinhho/study/settings/SyncAndSources.kt
[restoreui]: ../../android/app/src/main/java/io/github/miinhho/study/settings/RestoreOptions.kt
[feedback]: ../../android/app/src/main/java/io/github/miinhho/study/ui/FeedbackButton.kt
[activity]: ../../android/app/src/main/java/io/github/miinhho/study/MainActivity.kt
[terms]: ../../android/app/src/main/java/io/github/miinhho/study/search/SearchTerms.kt
