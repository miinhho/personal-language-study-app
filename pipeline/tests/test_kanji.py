import pytest

from study_pipeline.kanji import japanese_readings, rows


def test_merged_forms_preserve_each_korean_gloss_and_the_shinjitai_itself():
    hanja = "변:弁:고깔 변\n변:辨:분별할 변\n변:辯:말잘할 변\n변:辯:말잘할 변"
    result = list(rows(hanja, "弁\t辨 辯", "5F01\tベン わきまえる ハン わける"))
    assert result == [
        "弁\t辨 분별할 변 · 辯 말잘할 변 · 고깔 변\tわきまえる わける\tベン ハン\n",
        "辨\t분별할 변\n",
        "辯\t말잘할 변\n",
    ]


def test_ranges_and_missing_fields_do_not_shift_readings():
    assert list(rows("", "", "3430..3431\tシン\n20BB7\tよい")) == [
        "㐰\t\t\tシン\n",
        "㐱\t\t\tシン\n",
        "𠮷\t\tよい\n",
    ]


def test_unknown_reading_format_prevents_silent_loss():
    with pytest.raises(ValueError, match="Unclassified"):
        japanese_readings("3430\tshin")
