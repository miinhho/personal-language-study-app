package review

import "testing"

func TestContradictoryOrIncompleteDecisions(t *testing.T) {
	for _, raw := range []string{
		`{"decision":"approve","draft":{}}`,
		`{"decision":"approve","reason":"translation is wrong"}`,
		`{"decision":"reject","reason":" "}`,
		`{"decision":"correct","reason":"wrong sense"}`,
		`{"decision":"approve","decision":"reject"}`,
		`{"decision":"approve","unresolved":["missing turn"]}`,
		`{"decision":"correct","draft":{"lines":[{"text":"Hi."}]},"reason":"reading"}`,
		`{}`,
	} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
