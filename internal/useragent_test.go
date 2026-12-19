package internal

import "testing"

func TestUserAgent(t *testing.T) {
	for prefix, want := range map[string]string{
		"":             "Limrun/Go " + PackageVersion,
		" my-app/1.0 ": "my-app/1.0 Limrun/Go " + PackageVersion,
	} {
		if got := UserAgent(prefix); got != want {
			t.Errorf("UserAgent(%q) = %q, want %q", prefix, got, want)
		}
	}
}
