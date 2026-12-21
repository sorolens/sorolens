package cmd

import (
	"encoding/json"
	"runtime"
	"runtime/debug"
	"testing"
)

// withBuild sets the injected build variables and the embedded build info
// for one test, restoring them afterwards.
func withBuild(t *testing.T, version, commit, date string, bi *debug.BuildInfo) {
	t.Helper()
	oldV, oldC, oldD, oldRead := Version, Commit, BuildDate, readBuildInfo
	t.Cleanup(func() { Version, Commit, BuildDate, readBuildInfo = oldV, oldC, oldD, oldRead })
	Version, Commit, BuildDate = version, commit, date
	readBuildInfo = func() (*debug.BuildInfo, bool) { return bi, bi != nil }
}

func runVersionCmd(t *testing.T, args ...string) string {
	t.Helper()
	useTempHome(t)
	rootCmd.SetArgs(append([]string{"version"}, args...))
	out, err := captureOutput(t, rootCmd.Execute)
	if err != nil {
		t.Fatalf("version %v: %v\n%s", args, err, out)
	}
	return out
}

func TestVersionBannerUnchanged(t *testing.T) {
	withBuild(t, "dev", "", "", nil)
	if got := runVersionCmd(t); got != "sorolens dev\n" {
		t.Fatalf("banner = %q, want %q", got, "sorolens dev\n")
	}
	withBuild(t, "v1.2.3", "abc1234", "2026-12-01T00:00:00Z", nil)
	if got := runVersionCmd(t); got != "sorolens v1.2.3\n" {
		t.Fatalf("banner = %q, want %q", got, "sorolens v1.2.3\n")
	}
}

func decodeVersion(t *testing.T, out string) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, out)
	}
	for _, k := range []string{"version", "commit", "build_date", "dirty", "go_version", "os", "arch"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing key %q in %s", k, out)
		}
	}
	return got
}

func TestVersionJSONWithMissingMetadata(t *testing.T) {
	// A plain local build: nothing injected and no embedded build info.
	withBuild(t, "dev", "", "", nil)
	out := runVersionCmd(t, "--json")
	got := decodeVersion(t, out)
	if got["version"] != "dev" || got["commit"] != "" || got["build_date"] != "" || got["dirty"] != false {
		t.Errorf("unexpected metadata: %s", out)
	}
	if got["go_version"] != runtime.Version() || got["os"] != runtime.GOOS || got["arch"] != runtime.GOARCH {
		t.Errorf("unexpected runtime fields: %s", out)
	}
	for _, b := range []byte(out) {
		if b == 0x1b {
			t.Fatalf("JSON output contains ANSI escape codes: %q", out)
		}
	}
}

func TestVersionJSONFallsBackToVCSStamp(t *testing.T) {
	withBuild(t, "dev", "", "", &debug.BuildInfo{
		GoVersion: "go1.99.0",
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef"},
			{Key: "vcs.time", Value: "2026-12-20T10:00:00Z"},
			{Key: "vcs.modified", Value: "true"},
		},
	})
	got := decodeVersion(t, runVersionCmd(t, "--json"))
	if got["commit"] != "0123456789abcdef" || got["build_date"] != "2026-12-20T10:00:00Z" ||
		got["dirty"] != true || got["go_version"] != "go1.99.0" {
		t.Errorf("VCS fallback not used: %v", got)
	}
}

func TestVersionJSONPrefersInjectedValues(t *testing.T) {
	withBuild(t, "v1.2.3", "abc1234", "2026-12-01T00:00:00Z", &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "ffffffff"},
			{Key: "vcs.time", Value: "2020-01-01T00:00:00Z"},
		},
	})
	got := decodeVersion(t, runVersionCmd(t, "--output", "json"))
	if got["version"] != "v1.2.3" || got["commit"] != "abc1234" || got["build_date"] != "2026-12-01T00:00:00Z" {
		t.Errorf("injected values not preferred: %v", got)
	}
}
