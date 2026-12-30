package staged

import "testing"

func TestValidSettingsPath(t *testing.T) {
	for _, path := range []string{
		".veerc.json",
		".config/vee/review settings.json",
		"apps/web/.veerc.json",
	} {
		if !ValidSettingsPath(path) {
			t.Errorf("rejected valid settings path %q", path)
		}
	}
	for _, path := range []string{
		"", ".", "..", "../outside.json", "/tmp/vee.json", `C:\vee.json`,
		"configs/../vee.json", "configs\\vee.json", "configs//vee.json", "configs/",
	} {
		if ValidSettingsPath(path) {
			t.Errorf("accepted invalid settings path %q", path)
		}
	}
}
