package domain

import "testing"

func TestValidCommandName(t *testing.T) {
	valid := []string{"grep", "find", "reporter", "_private", "gcc-13", "tar.xz", "a"}
	for _, name := range valid {
		if !ValidCommandName(name) {
			t.Errorf("ValidCommandName(%q) = false, want true", name)
		}
	}
	invalid := []string{"", "-v", "./grep", "/bin/grep", "grep;", "x|y", "a b", "gr\tp"}
	for _, name := range invalid {
		if ValidCommandName(name) {
			t.Errorf("ValidCommandName(%q) = true, want false", name)
		}
	}
}
