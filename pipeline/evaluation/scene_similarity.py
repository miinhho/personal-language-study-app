"""Inspect local E5 scores for scene pairs. Run from pipeline with the project environment."""

import sys

from study_pipeline.encoder import Encoder

PAIRS = [
    (
        "카페에서 손님이 우유를 두유로 바꿔 달라고 부탁한다.",
        "카페에서 손님이 라테에 우유 대신 두유를 넣어 달라고 요청한다.",
    ),
    (
        "카페에서 손님이 우유를 두유로 바꿔 달라고 부탁한다.",
        "카페에서 손님이 주문한 음료가 나오지 않아 환불을 요청한다.",
    ),
    (
        "기차역에서 여행객이 막차 출발 시간을 묻는다.",
        "여행객이 기차역 직원에게 마지막 열차가 언제 출발하는지 물어본다.",
    ),
    (
        "기차역에서 여행객이 막차 출발 시간을 묻는다.",
        "기차역에서 여행객이 분실한 가방을 찾으려고 직원에게 도움을 요청한다.",
    ),
    (
        "병원에서 환자가 예약 시간을 바꾸려고 한다.",
        "환자가 병원 접수처에서 진료 예약을 다른 시간으로 옮겨 달라고 한다.",
    ),
    (
        "병원에서 환자가 예약 시간을 바꾸려고 한다.",
        "병원에서 환자가 약을 식후에 먹어야 하는지 묻는다.",
    ),
    (
        "친구에게 늦을 것 같다고 연락한다.",
        "친구에게 약속에 지각할 것 같다고 메시지를 보낸다.",
    ),
    (
        "친구에게 늦을 것 같다고 연락한다.",
        "친구에게 내일 만날 장소를 정하자고 메시지를 보낸다.",
    ),
    (
        "A customer asks the barista to use soy milk instead of dairy milk.",
        "A café customer requests a latte made with soy milk in place of regular milk.",
    ),
    (
        "A customer asks the barista to use soy milk instead of dairy milk.",
        "A café customer asks for a refund because their drink never arrived.",
    ),
    (
        "カフェで客が牛乳の代わりに豆乳を使ってほしいと頼む。",
        "カフェの客がラテを牛乳ではなく豆乳で作ってほしいと注文する。",
    ),
    (
        "カフェで客が牛乳の代わりに豆乳を使ってほしいと頼む。",
        "カフェで客が飲み物が届かないので返金を求める。",
    ),
    (
        "기차역에서 여행객이 막차 출발 시간을 묻는다.",
        "At the station, a traveler asks when the last train leaves.",
    ),
    (
        "기차역에서 여행객이 막차 출발 시간을 묻는다.",
        "駅で旅行者が終電の出発時刻を尋ねる。",
    ),
    (
        "호텔에서 투숙객이 예약을 취소해 달라고 한다.",
        "호텔에서 투숙객이 예약 날짜를 바꿔 달라고 한다.",
    ),
    (
        "식당에서 손님이 계산서를 달라고 한다.",
        "식당에서 손님이 계산서에 잘못 청구된 항목을 지워 달라고 한다.",
    ),
    (
        "친구가 모임에 올 수 있다고 답한다.",
        "친구가 모임에 올 수 없다고 답한다.",
    ),
    (
        "카페에서 손님이 커피를 따뜻하게 달라고 한다.",
        "카페에서 손님이 커피를 차갑게 달라고 한다.",
    ),
]


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    model = Encoder()
    texts = list(dict.fromkeys(text for pair in PAIRS for text in pair))
    vectors = model.embed(texts)
    by_text = dict(zip(texts, vectors, strict=True))
    for first, second in PAIRS:
        print(f"{float(by_text[first] @ by_text[second]):.4f}  {second}")


if __name__ == "__main__":
    main()
