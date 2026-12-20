package cmd

import (
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/sorolens/sorolens/cli/internal/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrackCommand_Flags(t *testing.T) {
	// Verify that the track command has the expected flags.
	trackCmd := trackCmd

	// Check that --alias flag exists
	aliasFlag := trackCmd.Flags().Lookup("alias")
	require.NotNil(t, aliasFlag, "track command should have --alias flag")

	// Check that --preset flag exists
	presetFlag := trackCmd.Flags().Lookup("preset")
	require.NotNil(t, presetFlag, "track command should have --preset flag")
	assert.Equal(t, "", presetFlag.DefValue, "--preset flag should have empty default")
}

func TestTrackCommand_UsageIncludesPresets(t *testing.T) {
	// Verify that the usage template includes the preset list.
	usageTemplate := usageTemplate()
	assert.Contains(t, usageTemplate, "Available presets:")
	assert.Contains(t, usageTemplate, "dex")
	assert.Contains(t, usageTemplate, "lending")
	assert.Contains(t, usageTemplate, "stablecoin")
}

func TestTrackCommand_PresetFlagRegistered(t *testing.T) {
	// Verify that --preset is a string flag.
	presetFlag := trackCmd.Flags().Lookup("preset")
	require.NotNil(t, presetFlag)
	assert.Equal(t, "string", presetFlag.Value.Type(), "--preset should be a string flag")
}

// Test that the track command requires exactly one argument.
func TestTrackCommand_Args(t *testing.T) {
	trackCmd := trackCmd

	// RunE should not be called with wrong number of args because Args: cobra.ExactArgs(1)
	// We just verify the command structure.
	assert.Equal(t, "track <contract-id>", trackCmd.Use)
	assert.Equal(t, "Register a contract for tracking", trackCmd.Short)
}

func TestRootCommand_WithTrack(t *testing.T) {
	command, _, err := rootCmd.Find([]string{"track"})
	require.NoError(t, err)
	assert.Same(t, trackCmd, command)
	assert.Same(t, rootCmd, trackCmd.Parent())
}

func trackErrorServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{
				"code":    "NOT_FOUND",
				"message": "contract not found",
			},
		})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestTrackCommandErrorNon2xx(t *testing.T) {
	useTempHome(t)
	t.Setenv("SOROLENS_API_KEY", "")
	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	rootCmd.SetArgs([]string{"track", contractID, "--api-url", trackErrorServer(t), "--output", "table"})
	_, err := captureOutput(t, func() error {
		return rootCmd.Execute()
	})
	require.EqualError(t, err, "NOT_FOUND: contract not found")
	var apiErr *client.SorolensError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.Status)
}

func TestTrackCommandErrorOutput(t *testing.T) {
	if os.Getenv("SOROLENS_TEST_TRACK_CLI") == "1" {
		os.Args = append([]string{"sorolens"}, flag.Args()...)
		Execute()
		return
	}

	useTempHome(t)
	t.Setenv("SOROLENS_API_KEY", "")
	server := trackErrorServer(t)
	check := func(want string, args ...string) {
		t.Helper()
		base := []string{
			"-test.run=^TestTrackCommandErrorOutput$", "--", "track",
			"CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "--api-url", server, "--output", "table",
		}
		cmd := exec.Command(os.Args[0], append(base, args...)...)
		cmd.Env = append(os.Environ(), "SOROLENS_TEST_TRACK_CLI=1")
		_, err := cmd.Output()
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		require.Equal(t, 1, exit.ExitCode())
		assert.Equal(t, want, string(exit.Stderr))
	}

	check("error: NOT_FOUND: contract not found\n")
	check("error: unknown preset type \"bogus\"\nRun sorolens track --help for available presets.\n", "--preset", "bogus")
}
