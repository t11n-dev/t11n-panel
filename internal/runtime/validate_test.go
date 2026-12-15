package runtime

import "testing"

func TestVersionValidation(t *testing.T) {
	cases := []struct {
		name string
		re   interface{ MatchString(string) bool }
		ok   []string
		bad  []string
	}{
		{"generic", genericVersion, []string{"22", "22.11.0", "lts", "1.23.4"}, []string{"", "--help", "-v", "1;rm", "a b", "../x", "$(id)"}},
		{"python", pythonVersion, []string{"3.12", "3.13.1"}, []string{"2.7", "3", "--x", "3.12;id"}},
		{"php", phpVersion, []string{"8.3", "7.4"}, []string{"8", "8.3.1", "-8.3", "8.3 "}},
		{"rust", rustVersion, []string{"stable", "nightly-2025-01-01", "1.83.0"}, []string{"--help", "stable;id", "2.0"}},
	}
	for _, c := range cases {
		for _, v := range c.ok {
			if !c.re.MatchString(v) {
				t.Errorf("%s: %q should be valid", c.name, v)
			}
		}
		for _, v := range c.bad {
			if c.re.MatchString(v) {
				t.Errorf("%s: %q should be rejected", c.name, v)
			}
		}
	}
}
