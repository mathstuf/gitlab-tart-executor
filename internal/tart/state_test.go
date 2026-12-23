package tart_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/cirruslabs/gitlab-tart-executor/internal/gitlab"
	"github.com/cirruslabs/gitlab-tart-executor/internal/tart"
	"github.com/stretchr/testify/require"
)

func TestVMStateRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name    string
		version *semver.Version
		json    string
	}{
		{name: "release", version: semver.MustParse("18.9.1"), json: `{"gitlab_runner_version":"18.9.1"}`},
		{name: "prerelease", version: semver.MustParse("18.10.0-rc.1"), json: `{"gitlab_runner_version":"18.10.0-rc.1"}`},
		{name: "unknown", json: `{}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)

			env := gitlab.Env{JobID: "123"}
			vm := tart.ExistingVM(env)
			require.NoError(t, vm.SaveState(tart.VMState{GitLabRunnerVersion: test.version}))

			path := filepath.Join(dir, "gitlab-123-tart-state.json")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.JSONEq(t, test.json, string(data))

			info, err := os.Stat(path)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0600), info.Mode().Perm())

			// Each executor stage constructs a fresh VM handle.
			state, err := tart.ExistingVM(env).LoadState()
			require.NoError(t, err)
			if test.version == nil {
				require.Nil(t, state.GitLabRunnerVersion)
			} else {
				require.Equal(t, test.version.String(), state.GitLabRunnerVersion.String())
			}
		})
	}
}

func TestVMStateIsJobScoped(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	first := tart.ExistingVM(gitlab.Env{JobID: "123"})
	second := tart.ExistingVM(gitlab.Env{JobID: "456"})
	require.NoError(t, first.SaveState(tart.VMState{GitLabRunnerVersion: semver.MustParse("18.9.1")}))
	require.NoError(t, second.SaveState(tart.VMState{GitLabRunnerVersion: semver.MustParse("18.10.0")}))

	state, err := first.LoadState()
	require.NoError(t, err)
	require.Equal(t, "18.9.1", state.GitLabRunnerVersion.String())

	state, err = second.LoadState()
	require.NoError(t, err)
	require.Equal(t, "18.10.0", state.GitLabRunnerVersion.String())
}

func TestVMStateUnknownOverwritesVersion(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	vm := tart.ExistingVM(gitlab.Env{JobID: "123"})

	require.NoError(t, vm.SaveState(tart.VMState{GitLabRunnerVersion: semver.MustParse("18.9.1")}))
	require.NoError(t, vm.SaveState(tart.VMState{}))

	state, err := vm.LoadState()
	require.NoError(t, err)
	require.Nil(t, state.GitLabRunnerVersion)
}

func TestLoadVMStateMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	vm := tart.ExistingVM(gitlab.Env{JobID: "123"})

	state, err := vm.LoadState()
	require.Nil(t, state)
	require.ErrorIs(t, err, os.ErrNotExist)

	var pathError *os.PathError
	if !errors.As(err, &pathError) {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Equal(t, "open", pathError.Op)
	require.Equal(t, filepath.Join(dir, "gitlab-123-tart-state.json"), pathError.Path)
	require.ErrorIs(t, pathError.Err, os.ErrNotExist)
}

func TestLoadVMStateInvalid(t *testing.T) {
	for _, test := range []struct {
		name string
		data string
	}{
		{name: "invalid JSON", data: "{"},
		{name: "invalid version", data: `{"gitlab_runner_version":"unknown"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			path := filepath.Join(dir, "gitlab-123-tart-state.json")
			require.NoError(t, os.WriteFile(path, []byte(test.data), 0600))

			state, err := tart.ExistingVM(gitlab.Env{JobID: "123"}).LoadState()
			require.Nil(t, state)
			require.ErrorContains(t, err, "failed to decode VM state:")
		})
	}
}

func TestSaveVMStateMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMPDIR", dir)
	vm := tart.ExistingVM(gitlab.Env{JobID: "123"})

	err := vm.SaveState(tart.VMState{})
	require.ErrorIs(t, err, os.ErrNotExist)

	var pathError *os.PathError
	if !errors.As(err, &pathError) {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Equal(t, "open", pathError.Op)
	require.Equal(t, filepath.Join(dir, "gitlab-123-tart-state.json"), pathError.Path)
	require.ErrorIs(t, pathError.Err, os.ErrNotExist)
}
