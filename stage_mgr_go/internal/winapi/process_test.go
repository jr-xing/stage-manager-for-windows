//go:build windows

package winapi

import "testing"

func TestIconFile(t *testing.T) {
	for in, want := range map[string]string{
		"": "",
		`C:\User Data\Profile 1\Google Profile.ico,0`: `C:\User Data\Profile 1\Google Profile.ico`,
		`C:\a, b\Edge Profile.ICO,0`:                  `C:\a, b\Edge Profile.ICO`,
		`C:\app\icon.ico`:                             `C:\app\icon.ico`,
		`C:\app\app.exe,0`:                            "",
		`@C:\app\app.dll,-101`:                        "",
	} {
		if got := iconFile(in); got != want {
			t.Errorf("iconFile(%q) = %q, want %q", in, got, want)
		}
	}
}
