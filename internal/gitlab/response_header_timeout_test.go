package gitlab

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/require"
)

func TestRunnerCompatibilityResponseHeaderTimeout(t *testing.T) {
	for _, shell := range []string{"sh", "bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			for _, test := range []struct {
				name      string
				script    string
				arguments []string
			}{
				{
					name: "separate value",
					script: `gitlab-runner artifacts-uploader --response-header-timeout 5m ` +
						`--path 'file with spaces'`,
					arguments: []string{"artifacts-uploader", "--path", "file with spaces"},
				},
				{
					name: "equals value and upload timeout",
					script: `gitlab-runner artifacts-uploader --timeout=15m ` +
						`--response-header-timeout=5m --path artifact.zip`,
					arguments: []string{"artifacts-uploader", "--path", "artifact.zip"},
				},
				{
					name: "repeated and empty values",
					script: `gitlab-runner artifacts-uploader --response-header-timeout '' ` +
						`--response-header-timeout=1m --timeout 15m --response-header-timeout 2m --untracked`,
					arguments: []string{"artifacts-uploader", "--untracked"},
				},
				{
					name: "flag-like value",
					script: `gitlab-runner artifacts-uploader --name --response-header-timeout ` +
						`--path --response-header-timeout=1m --response-header-timeout 5m`,
					arguments: []string{
						"artifacts-uploader", "--name", "--response-header-timeout",
						"--path", "--response-header-timeout=1m",
					},
				},
				{
					name:      "option terminator",
					script:    `gitlab-runner artifacts-uploader -- --response-header-timeout 5m`,
					arguments: []string{"artifacts-uploader", "--", "--response-header-timeout", "5m"},
				},
				{
					name:      "positional arguments",
					script:    `gitlab-runner artifacts-uploader positional --response-header-timeout 5m`,
					arguments: []string{"artifacts-uploader", "positional", "--response-header-timeout", "5m"},
				},
				{
					name:      "similar flag",
					script:    `gitlab-runner artifacts-uploader --response-header-timeout-extra=1m`,
					arguments: []string{"artifacts-uploader", "--response-header-timeout-extra=1m"},
				},
				{
					name:      "other subcommand",
					script:    `gitlab-runner artifacts-downloader --response-header-timeout 5m`,
					arguments: []string{"artifacts-downloader", "--response-header-timeout", "5m"},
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

func TestRunnerCompatibilityResponseHeaderTimeoutSupported(t *testing.T) {
	for _, test := range []struct {
		name    string
		version *semver.Version
	}{
		{name: "boundary", version: semver.MustParse("18.10.0")},
		{name: "newer", version: semver.MustParse("19.0.0")},
		{name: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := runCompatibleRunner(t, "sh", test.version,
				`gitlab-runner artifacts-uploader --response-header-timeout=5m --path artifact.zip`, "0")
			require.NoError(t, result.err)
			require.Equal(t, []string{
				"artifacts-uploader", "--response-header-timeout=5m", "--path", "artifact.zip",
			}, result.arguments)
		})
	}
}
