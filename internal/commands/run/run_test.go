package run

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/cirruslabs/gitlab-tart-executor/internal/gitlab"
	"github.com/cirruslabs/gitlab-tart-executor/internal/tart"
	"github.com/stretchr/testify/require"
)

func TestScriptWithRunnerCompatibility(t *testing.T) {
	for _, test := range []struct {
		name    string
		version *semver.Version
	}{
		{name: "old", version: semver.MustParse("18.9.1")},
		{name: "supported", version: semver.MustParse("18.10.0")},
		{name: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			env := gitlab.Env{JobID: "123"}
			require.NoError(t, tart.ExistingVM(env).SaveState(tart.VMState{GitLabRunnerVersion: test.version}))

			script := "gitlab-runner artifacts-uploader --timeout 15m --path 'artifact with spaces.zip'\nexit 0\n"
			reader := scriptWithRunnerCompatibility(tart.ExistingVM(env), strings.NewReader(script))
			data, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.Equal(t, gitlab.RunnerCompatibilityScript(test.version)+script, string(data))
		})
	}
}

func TestScriptWithRunnerCompatibilityUnavailableState(t *testing.T) {
	for _, name := range []string{"missing", "invalid"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			vm := tart.ExistingVM(gitlab.Env{JobID: "123"})
			if name == "invalid" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "gitlab-123-tart-state.json"), []byte("{"), 0600))
			}

			script := "gitlab-runner artifacts-uploader --timeout 15m\nexit 0\n"
			data, err := io.ReadAll(scriptWithRunnerCompatibility(vm, strings.NewReader(script)))
			require.NoError(t, err)
			require.Equal(t, script, string(data))
		})
	}
}
