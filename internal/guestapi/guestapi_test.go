package guestapi

import "testing"

func TestPathsBase(t *testing.T) {
	for _, tc := range []struct {
		paths Paths
		path  string
		want  string
	}{
		{POSIX, "app", "app"},
		{POSIX, "/Users/limrun/work/app/", "app"},
		{POSIX, "~/app", "app"},
		{POSIX, "/", ""},
		{POSIX, "", ""},
		// A POSIX guest reads a backslash as part of a name.
		{POSIX, `dir\app`, `dir\app`},
		{Windows, `C:\work\app\`, "app"},
		{Windows, `~\app`, "app"},
		{Windows, "C:/work/app", "app"},
		{Windows, `\\server\share\app`, "app"},
		{Windows, `C:\`, ""},
		{Windows, "D:", ""},
		{Windows, "D:app", "app"},
		{Windows, `~\`, "~"},
		{Windows, "", ""},
	} {
		if got := tc.paths.Base(tc.path); got != tc.want {
			t.Errorf("Base(%q) on %v = %q, want %q", tc.path, tc.paths, got, tc.want)
		}
	}
}
