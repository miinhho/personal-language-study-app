# Android 앱

- 화면은 상태를 표시하고 이벤트를 전달한다. 화면을 떠난 뒤에도 유지할 기록은 Room에 저장하고 전송할 변경도 같은 트랜잭션에 넣는다. 화면 이동과 앱 재시작 뒤 실제로 읽히는 값으로 확인한다.
- 선택 범위는 사용자가 본 원문 기준이다. 레이아웃용 문자열로 저장 범위를 다시 계산하지 않는다. `android-cli` 스킬에 따라 Android CLI로 Compose 미리보기를 렌더링해 변경한 화면의 두 언어, 긴 문장, 빈 상태를 [디자인](../docs/product/DESIGN.md)과 시안에 대조한다. 예제 자료는 debug 또는 test에 둔다.
- android에서 `./gradlew :app:testDebugUnitTest --tests '*클래스명'`으로 관련 검사를 묶는다. Windows에서는 gradlew.bat을 쓴다. [SDK 왕복](../docs/operations/sync.md)은 동기화 경계를 바꿀 때, 전체 lint와 두 빌드 변형은 통합 시점에 실행한다. 같은 작업 트리에서 Gradle 작업을 겹쳐 실행하지 않는다.
