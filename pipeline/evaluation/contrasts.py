"""Two independently chosen context cues per ambiguous expression.

The short English keywords select one sense in the pinned dictionaries.
These selectors identify the expected dictionary entries before ranking.
Both cues must be tested, so a fixed
preference for one sense can get at most half of a pair right.
"""

# term, first sense keyword, first cue, second sense keyword, second cue
PAIRS = {
    "en": [
        ("platform", "railway", "railway station", "computer", "computing system"),
        ("bank", "deposits", "money", "sloping land", "river"),
        ("train", "public transport", "railway", "supervise", "teach"),
        ("book", "reserve", "reservation", "written work", "read"),
        ("run", "compete in a race", "race", "projects", "manage"),
        ("spring", "season", "season", "ground water", "water"),
        ("charge", "battery", "battery", "demand payment", "price"),
        ("order", "superior", "command", "served", "meal"),
        ("take off", "ground", "airplane", "clothes", "shirt"),
        ("break down", "operating", "engine", "emotions", "cry"),
        ("card", "dishes", "menu", "small pieces", "game"),
        ("fast", "tempo", "music", "abstaining", "food"),
    ],
    "ja": [
        ("起きる", "wake up", "寝る", "occur", "事故"),
        ("向かう", "head towards", "歩く", "confront", "反対"),
        ("走る", "dash", "競走", "road", "道路"),
        ("払う", "money", "お金", "dust off", "掃除"),
        ("早い", "earlier", "時間", "rapid", "速度"),
        ("家", "family; household", "家族", "residence", "住宅"),
        ("掛ける", "a call", "電話", "take a seat", "椅子"),
        ("聞く", "music", "音楽", "enquire", "質問"),
        ("引く", "cold", "風邪", "tug", "綱"),
        ("運転", "driving", "自動車", "machine", "機械"),
        ("乗り換える", "trains", "電車", "company", "会社"),
        ("間に合う", "in time", "終電", "enough", "十分"),
    ],
}

# Frozen after choosing the model and neighborhood size, before inspecting
# these rankings. Keep this split descriptive and separate from thresholds.
HELD_OUT = {
    "en": [
        ("watch", "timepiece", "clock", "attentively", "television"),
        ("date", "day of the month", "calendar", "fruit", "fruit"),
        ("fire", "terminate", "job", "something burning", "smoke"),
        ("drive", "computer science", "computer", "journey in", "road"),
        ("light", "physical weight", "weight", "source of illumination", "lamp"),
        ("park", "recreational", "garden", "maneuver", "car"),
    ],
    "ja": [
        ("着く", "arrive", "駅", "to sit", "席"),
        ("見る", "watch", "映画", "look after", "子供"),
        ("開く", "bloom", "花", "for business", "店"),
        ("降りる", "mountain", "山", "alight", "バス"),
        ("取る", "lunch", "昼食", "reserve", "予約"),
        ("出る", "in print", "新聞", "to attend", "会議"),
    ],
}
