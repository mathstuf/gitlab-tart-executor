package gitlab

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/require"
)

func TestRunnerCompatibilityTimeout(t *testing.T) {
	for _, shell := range []string{"sh", "bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			for _, test := range []struct {
				name      string
				script    string
				arguments []string
			}{
				{
					name:      "separate value",
					script:    `gitlab-runner artifacts-uploader --timeout 15m --path 'file with spaces'`,
					arguments: []string{"artifacts-uploader", "--path", "file with spaces"},
				},
				{
					name:      "equals value",
					script:    `gitlab-runner artifacts-uploader --path artifact.zip --timeout=15m`,
					arguments: []string{"artifacts-uploader", "--path", "artifact.zip"},
				},
				{
					name:      "repeated and empty values",
					script:    `gitlab-runner artifacts-uploader --timeout '' --timeout=1m --timeout 2m --untracked`,
					arguments: []string{"artifacts-uploader", "--untracked"},
				},
				{
					name:      "quoted arguments",
					script:    `"gitlab-runner" "artifacts-uploader" "--timeout" "15m" "--name" 'a "quoted" $name' "--path" ""`,
					arguments: []string{"artifacts-uploader", "--name", `a "quoted" $name`, "--path", ""},
				},
				{
					name:      "eval subshell",
					script:    `set -eu; : | (eval '"gitlab-runner" "artifacts-uploader" "--timeout" "15m" "--path" "*.zip"')`,
					arguments: []string{"artifacts-uploader", "--path", "*.zip"},
				},
				{
					name:      "flag-like value",
					script:    `gitlab-runner artifacts-uploader --name --timeout --path --timeout=1m --timeout 2m`,
					arguments: []string{"artifacts-uploader", "--name", "--timeout", "--path", "--timeout=1m"},
				},
				{
					name:      "option terminator",
					script:    `gitlab-runner artifacts-uploader -- --timeout 1m`,
					arguments: []string{"artifacts-uploader", "--", "--timeout", "1m"},
				},
				{
					name:      "positional arguments",
					script:    `gitlab-runner artifacts-uploader positional --timeout 1m`,
					arguments: []string{"artifacts-uploader", "positional", "--timeout", "1m"},
				},
				{
					name:      "similar flag",
					script:    `gitlab-runner artifacts-uploader --timeout-extra=1m --timeout 2m`,
					arguments: []string{"artifacts-uploader", "--timeout-extra=1m"},
				},
				{
					name:      "cache archiver",
					script:    `gitlab-runner cache-archiver --timeout 10 --path cache`,
					arguments: []string{"cache-archiver", "--timeout", "10", "--path", "cache"},
				},
				{
					name:      "cache extractor",
					script:    `gitlab-runner cache-extractor --timeout=10`,
					arguments: []string{"cache-extractor", "--timeout=10"},
				},
				{
					name:      "version",
					script:    `gitlab-runner --version`,
					arguments: []string{"--version"},
				},
				{
					name:      "changed directory",
					script:    `cd /; gitlab-runner artifacts-uploader --timeout 15m --path artifact.zip`,
					arguments: []string{"artifacts-uploader", "--path", "artifact.zip"},
				},
			} {
				t.Run(test.name, func(t *testing.T) {
					result := runCompatibleRunner(t, shell, semver.MustParse("18.9.1"), test.script, "0")
					require.NoError(t, result.err)
					require.Equal(t, test.arguments, result.arguments)
					require.Equal(t, "runner stdout\n", result.stdout)
					require.Equal(t, "runner stderr\n", result.stderr)
				})
			}
		})
	}
}

func TestRunnerCompatibilityVersionBoundary(t *testing.T) {
	for _, test := range []struct {
		name    string
		version *semver.Version
		filter  bool
	}{
		{name: "older major", version: semver.MustParse("17.11.0"), filter: true},
		{name: "older minor", version: semver.MustParse("18.9.9"), filter: true},
		{name: "boundary", version: semver.MustParse("18.10.0")},
		{name: "newer minor", version: semver.MustParse("18.11.0")},
		{name: "newer major", version: semver.MustParse("19.0.0")},
		{name: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			prefix := RunnerCompatibilityScript(test.version)
			require.Equal(t, test.filter, prefix != "")

			result := runCompatibleRunner(t, "sh", test.version,
				`gitlab-runner artifacts-uploader --timeout 15m --path artifact.zip`, "0")
			require.NoError(t, result.err)
			expected := []string{"artifacts-uploader", "--timeout", "15m", "--path", "artifact.zip"}
			if test.filter {
				expected = []string{"artifacts-uploader", "--path", "artifact.zip"}
			}
			require.Equal(t, expected, result.arguments)
		})
	}
}

func TestRunnerCompatibilityExitStatus(t *testing.T) {
	result := runCompatibleRunner(t, "sh", semver.MustParse("18.9.1"),
		`gitlab-runner artifacts-uploader --timeout 15m --path artifact.zip`, "23")

	var exitError *exec.ExitError
	if !errors.As(result.err, &exitError) {
		t.Fatalf("unexpected error: %v", result.err)
	}
	require.Equal(t, 23, exitError.ExitCode())
	require.EqualError(t, result.err, "exit status 23")
	require.Equal(t, []string{"artifacts-uploader", "--path", "artifact.zip"}, result.arguments)
	require.Equal(t, "runner stdout\n", result.stdout)
	require.Equal(t, "runner stderr\n", result.stderr)
}

type compatibleRunnerResult struct {
	arguments []string
	stdout    string
	stderr    string
	err       error
}

func runCompatibleRunner(
	t *testing.T,
	shell string,
	version *semver.Version,
	script string,
	exitStatus string,
) compatibleRunnerResult {
	t.Helper()

	shellPath, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s is not installed", shell)
	}

	dir := t.TempDir()
	binDir := filepath.Join(dir, "runner 'tools")
	require.NoError(t, os.Mkdir(binDir, 0700))
	capture := filepath.Join(dir, "arguments")

	runner := `#!/bin/sh
for argument do
	printf '%s\000' "$argument"
done > "$TART_COMPAT_CAPTURE"
printf 'runner stdout\n'
printf 'runner stderr\n' >&2
exit "$TART_COMPAT_EXIT_STATUS"
`
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "gitlab-runner"), []byte(runner), 0700))

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), shellPath)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TMPDIR="+dir,
		"TART_COMPAT_CAPTURE="+capture,
		"TART_COMPAT_EXIT_STATUS="+exitStatus,
	)
	cmd.Stdin = strings.NewReader(RunnerCompatibilityScript(version) + script + "\n")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	data, err := os.ReadFile(capture)
	require.NoError(t, err, "shell error: %v; stderr: %s", runErr, stderr.String())

	var arguments []string
	if len(data) > 0 {
		arguments = strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	}

	return compatibleRunnerResult{
		arguments: arguments,
		stdout:    stdout.String(),
		stderr:    stderr.String(),
		err:       runErr,
	}
}
