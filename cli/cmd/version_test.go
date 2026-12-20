package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func setBuildMetadata(t *testing.T, version, gitSHA, builtAt string) {
	t.Helper()
	oldVersion, oldSHA, oldBuiltAt := Version, GitSHA, BuiltAt
	t.Cleanup(func() { Version, GitSHA, BuiltAt = oldVersion, oldSHA, oldBuiltAt })
	Version, GitSHA, BuiltAt = version, gitSHA, builtAt
}

func runVersion(t *testing.T, args ...string) string {
	t.Helper()
	useTempHome(t)
	t.Setenv("SOROLENS_OUTPUT", "")
	t.Setenv("SOROLENS_OUTPUT_FORMAT", "")
	rootCmd.SetArgs(append([]string{"version"}, args...))
	t.Cleanup(func() { rootCmd.SetArgs(nil) })
	out, err := captureOutput(t, rootCmd.Execute)
	if err != nil {
		t.Fatalf("version command: %v", err)
	}
	return out
}

func TestVersionCommandBannerUnchanged(t *testing.T) {
	setBuildMetadata(t, "v1.2.3", "abc1234", "2026-01-02T15:04:05Z")

	out := runVersion(t)
	if got, want := strings.TrimSpace(out), "sorolens v1.2.3"; got != want {
		t.Errorf("version banner: got %q, want %q", got, want)
	}
}

func TestVersionCommandJSON(t *testing.T) {
	setBuildMetadata(t, "v1.2.3", "abc1234", "2026-01-02T15:04:05Z")

	out := runVersion(t, "--json")

	var got versionInfo
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	want := versionInfo{Version: "v1.2.3", GitSHA: "abc1234", BuiltAt: "2026-01-02T15:04:05Z"}
	if got != want {
		t.Errorf("version json: got %+v, want %+v", got, want)
	}
}

func TestVersionCommandQuery(t *testing.T) {
	setBuildMetadata(t, "v1.2.3", "abc1234", "")

	out := runVersion(t, "--output", "jsonl", "--query", ".git_sha")
	if got := strings.TrimSpace(out); got != `"abc1234"` {
		t.Errorf("git_sha query returned %q", got)
	}
}

func TestVersionCommandJSONWithoutMetadata(t *testing.T) {
	setBuildMetadata(t, "", "", "  ")

	if got := strings.TrimSpace(runVersion(t)); got != "sorolens dev" {
		t.Errorf("version banner: got %q, want sorolens dev", got)
	}
	out := runVersion(t, "--json")

	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	for _, key := range []string{"version", "git_sha", "built_at"} {
		if got[key] != "dev" {
			t.Errorf("%s: got %v, want dev", key, got[key])
		}
	}
}
