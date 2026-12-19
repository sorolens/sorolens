package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// setBuildMetadata overrides the injected build metadata for one test.
func setBuildMetadata(t *testing.T, version, gitSHA, builtAt string) {
	t.Helper()
	oldVersion, oldSHA, oldBuiltAt := Version, GitSHA, BuiltAt
	t.Cleanup(func() { Version, GitSHA, BuiltAt = oldVersion, oldSHA, oldBuiltAt })
	Version, GitSHA, BuiltAt = version, gitSHA, builtAt
}

func runVersion(t *testing.T, args ...string) string {
	t.Helper()
	rootCmd.SetArgs(args)
	out, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	if err != nil {
		t.Fatalf("version command: %v", err)
	}
	return out
}

func TestVersionCommandBannerUnchanged(t *testing.T) {
	setBuildMetadata(t, "v1.2.3", "abc1234", "2026-01-02T15:04:05Z")

	out := runVersion(t, "version")
	if got, want := strings.TrimSpace(out), "sorolens v1.2.3"; got != want {
		t.Errorf("version banner: got %q, want %q", got, want)
	}
}

func TestVersionCommandJSON(t *testing.T) {
	setBuildMetadata(t, "v1.2.3", "abc1234", "2026-01-02T15:04:05Z")

	out := runVersion(t, "version", "--json")

	var got versionInfo
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	want := versionInfo{Version: "v1.2.3", GitSHA: "abc1234", BuiltAt: "2026-01-02T15:04:05Z"}
	if got != want {
		t.Errorf("version json: got %+v, want %+v", got, want)
	}
}

func TestVersionCommandJSONWithoutMetadata(t *testing.T) {
	setBuildMetadata(t, "", "", "")

	out := runVersion(t, "version", "--json")

	var got map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil {
		t.Fatalf("invalid json output: %v\nOutput: %s", err, out)
	}
	for _, key := range []string{"version", "git_sha", "built_at"} {
		if got[key] != "dev" {
			t.Errorf("%s: got %v, want dev", key, got[key])
		}
	}
}
