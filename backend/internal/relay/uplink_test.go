package relay

import (
	"errors"
	"testing"

	"github.com/miinhho/personal-language-study-app/backend/internal/delivery"
)

func TestUplinkPartSize(t *testing.T) {
	const size = 256 << 10
	for _, tc := range []struct {
		length int
		last   bool
		valid  bool
	}{
		{size - 1, false, false},
		{size, false, true},
		{size + 1, false, false},
		{0, true, false},
		{1, true, true},
		{size, true, true},
		{size + 1, true, false},
	} {
		part, err := readUplinkPart(map[string]any{"data": make([]byte, tc.length)}, tc.last)
		if tc.valid {
			if err != nil || len(part) != tc.length {
				t.Errorf("size=%d last=%t: got %d bytes, err=%v", tc.length, tc.last, len(part), err)
			}
		} else if !errors.Is(err, delivery.ErrInvalidEvent) {
			t.Errorf("size=%d last=%t: got %d bytes, err=%v", tc.length, tc.last, len(part), err)
		}
	}
}
