package domain

import "testing"

func TestIsBidiControl(t *testing.T) {
	bidi := []rune{
		0x061c,
		0x200e, 0x200f,
		0x202a, 0x202b, 0x202c, 0x202d, 0x202e,
		0x2066, 0x2067, 0x2068, 0x2069,
	}
	for _, r := range bidi {
		if !IsBidiControl(r) {
			t.Errorf("IsBidiControl(%U) = false, want true", r)
		}
	}
	plain := []rune{
		'a', ' ', '-', 0x061b, 0x061d, 0x200b, 0x200d, 0x2010,
		0x2029, 0x202f, 0x2065, 0x206a, 0xfeff, 0x05d0, 0x0627,
	}
	for _, r := range plain {
		if IsBidiControl(r) {
			t.Errorf("IsBidiControl(%U) = true, want false", r)
		}
	}
}
