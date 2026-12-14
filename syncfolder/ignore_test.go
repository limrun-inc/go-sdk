package syncfolder

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestIgnoreMatchesTypeScriptFixtures(t *testing.T) {
	var fixture struct {
		Files map[string]string `json:"files"`
		Cases []struct {
			Options struct {
				XcodeDefaults                   bool  `json:"xcodeDefaults"`
				NestedGitignore                 *bool `json:"nestedGitignore"`
				IncludePrefixes, IgnoreSuffixes []string
			}
			Paths []struct {
				Path    string
				Ignored bool
			}
		}
	}
	data, err := os.ReadFile("testdata/ignore.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for name, content := range fixture.Files {
		p := filepath.Join(root, name)
		if err = os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, fixtureCase := range fixture.Cases {
		options := fixtureCase.Options
		fn, err := CreateIgnore(root, IgnoreOptions{BasisCacheDir: filepath.Join(root, ".cache"), XcodeDefaults: options.XcodeDefaults, NestedGitignore: options.NestedGitignore, Include: func(p string) bool {
			for _, prefix := range options.IncludePrefixes {
				if strings.HasPrefix(p, prefix) {
					return true
				}
			}
			return false
		}, Additional: func(p string) bool {
			for _, suffix := range options.IgnoreSuffixes {
				if strings.HasSuffix(p, suffix) {
					return true
				}
			}
			return false
		}})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range fixtureCase.Paths {
			if got := fn(item.Path); got != item.Ignored {
				t.Errorf("options=%+v path=%q ignored=%v, TS=%v", options, item.Path, got, item.Ignored)
			}
		}
	}
}

// An unanchored ignore regex like '.build' also matches 'android/build.gradle.kts', because '.' matches '/'.
func TestIgnoreWarnsOnceWhenAdditionalDropsTrackedFile(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"android/build.gradle.kts", "android/app/build.gradle.kts", "android/local.properties"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		command := exec.Command("git", args...)
		command.Dir = root
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	var warnings []string
	pattern := regexp.MustCompile(`.build`)
	fn, err := CreateIgnore(root, IgnoreOptions{
		BasisCacheDir:   filepath.Join(t.TempDir(), "cache"),
		Additional:      pattern.MatchString,
		BuiltinExcludes: func(p string) bool { return strings.HasSuffix(p, "local.properties") },
		Log: func(level, msg string) {
			if level == "warn" {
				warnings = append(warnings, msg)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !fn(".build/out.o") || len(warnings) != 0 {
		t.Fatalf("untracked drop: warnings=%v", warnings)
	}
	if !fn("android/local.properties") || len(warnings) != 0 {
		t.Fatalf("builtin exclude: warnings=%v", warnings)
	}
	if !fn("android/build.gradle.kts") || !fn("android/app/build.gradle.kts") {
		t.Fatal("expected --ignore to drop both build.gradle.kts files")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `'android/build.gradle.kts', which is tracked in git`) {
		t.Fatalf("warnings=%v", warnings)
	}
}
