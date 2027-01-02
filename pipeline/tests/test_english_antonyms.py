import sqlite3
from contextlib import closing
from io import BytesIO

from study_pipeline.english import english
from study_pipeline.lexicon import SCHEMA, key


def test_antonyms_link_only_the_authored_senses():
    with closing(sqlite3.connect(":memory:")) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(SCHEMA)
        english(
            db,
            BytesIO(b"""
            <Lexicon>
              <LexicalEntry><Lemma writtenForm="open"/>
                <Sense id="open1" synset="a">
                  <SenseRelation relType="antonym" target="close1"/>
                  <SenseRelation relType="antonym" target="missing"/>
                  <SenseRelation relType="derivation" target="close2"/>
                </Sense>
                <Sense id="open2" synset="b"/>
              </LexicalEntry>
              <LexicalEntry><Lemma writtenForm="unclosed"/>
                <Sense id="other" synset="a"/>
              </LexicalEntry>
              <LexicalEntry><Lemma writtenForm="close"/>
                <Sense id="close1" synset="c">
                  <SenseRelation relType="antonym" target="open1"/>
                </Sense>
                <Sense id="close2" synset="d"/>
              </LexicalEntry>
              <Synset id="a"><Definition>accessible</Definition></Synset>
              <Synset id="b"><Definition>begin</Definition></Synset>
              <Synset id="c"><Definition>shut</Definition></Synset>
              <Synset id="d"><Definition>near</Definition></Synset>
            </Lexicon>"""),
        )
        assert set(
            db.execute("""SELECT src.public_id,dst.public_id FROM relations r
            JOIN senses src ON src.id=r.source JOIN senses dst ON dst.id=r.target
            JOIN relation_kinds k ON k.id=r.kind WHERE k.name='antonym'""")
        ) == {
            (key("en", "open1"), key("en", "close1")),
            (key("en", "close1"), key("en", "open1")),
        }
        assert not db.execute("PRAGMA foreign_key_check").fetchall()
