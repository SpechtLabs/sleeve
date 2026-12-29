package cli

import "testing"

func TestUserAgent(t *testing.T) {
	for version, want := range map[string]string{
		"0.1.5": "sleeve/0.1.5 ( https://github.com/SpechtLabs/sleeve )", "v0.1.5": "sleeve/0.1.5 ( https://github.com/SpechtLabs/sleeve )",
		"": "sleeve/dev ( https://github.com/SpechtLabs/sleeve )", "(devel)": "sleeve/dev ( https://github.com/SpechtLabs/sleeve )",
	} {
		if got := userAgent(version); got != want {
			t.Errorf("%q: %q", version, got)
		}
	}
}
