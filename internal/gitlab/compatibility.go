package gitlab

import (
	_ "embed"

	"github.com/Masterminds/semver/v3"
)

//go:embed runner-compatibility.sh
var runnerCompatibilityScript string

// RunnerCompatibilityScript installs guest-side forwarding for known CLI
// differences without rewriting the shell-escaped arguments in job scripts.
func RunnerCompatibilityScript(version *semver.Version) string {
	if version == nil || !version.LessThan(semver.MustParse("18.10.0")) {
		return ""
	}

	return runnerCompatibilityScript
}
