from study_pipeline.kanji import rows


def test_merged_forms_preserve_each_korean_gloss_and_the_shinjitai_itself():
    hanja = "변:弁:고깔 변\n변:辨:분별할 변\n변:辯:말잘할 변\n변:辯:말잘할 변"
    result = list(
        rows(
            hanja,
            "弁\t辨 辯",
            "5F01\tベン わきまえる ハン わける",
            "5F01\tKANMURI WAKERU WAKIMAERU",
            "5F01\tBEN HEN",
        )
    )
    assert result == [
        "弁\t辨 분별할 변 · 辯 말잘할 변 · 고깔 변\tわきまえる わける\tベン\tハン\n",
        "辨\t분별할 변\n",
        "辯\t말잘할 변\n",
    ]


def test_ranges_and_missing_fields_do_not_shift_readings():
    assert list(rows("", "", "3430..3431\tシン\n20BB7\tよい", "", "")) == [
        "㐰\t\t\t\tシン\n",
        "㐱\t\t\t\tシン\n",
        "𠮷\t\t\t\tよい\n",
    ]


def test_katakana_alone_cannot_distinguish_kun_from_on():
    kana = "62ED\tショク シキ ぬぐう ふく ぬぐい\n7C73\tベイ マイ メ メートル こめ よね"
    kun = "62ED\tNUGUU FUKU\n7C73\tKOME YONE MEETORU"
    on = "62ED\tSHIKI SHOKU\n7C73\tBEI MAI ME"
    assert list(rows("", "", kana, kun, on)) == [
        "拭\t\tぬぐう ふく\tショク シキ\tぬぐい\n",
        "米\t\tメートル こめ よね\tベイ マイ メ\n",
    ]


def test_conflicting_evidence_remains_unclassified():
    assert list(rows("", "", "3430\tシン", "3430\tSHIN", "3430\tSHIN")) == ["㐰\t\t\t\tシン\n"]


def test_sokuon_and_small_vowels_match_only_the_full_reading():
    kana = "4E09\tみっつ\n5168\tまったく\n544E\tフィート\n592B\tおっと\n5C02\tもっぱら\n65E9\tサッ\n6B32\tほっする"
    kun = "4E09\tMITSU\n5168\tMATTAKU\n544E\tFIITO\n592B\tOTTO\n5C02\tMOPPARA\n65E9\tSA\n6B32\tHOSSURU"
    assert list(rows("", "", kana, kun, "65E9\tSATSU")) == [
        "三\t\t\t\tみっつ\n",
        "全\t\tまったく\n",
        "呎\t\tフィート\n",
        "夫\t\tおっと\n",
        "専\t\tもっぱら\n",
        "早\t\t\t\tサッ\n",
        "欲\t\tほっする\n",
    ]
