package gitlab

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
	"golang.org/x/crypto/ssh"
)

var ErrRunnerVersion = errors.New("failed to determine GitLab Runner version")

func QueryRunnerVersion(client *ssh.Client, shell string) (*semver.Version, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("%w: create SSH session: %w", ErrRunnerVersion, err)
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer

	session.Stdin = strings.NewReader("gitlab-runner --version\n")
	session.Stdout = &stdout
	session.Stderr = &stderr

	// Use the job's shell so login profiles and PATH resolve the same runner.
	if shell != "" {
		err = session.Start(shell)
	} else {
		err = session.Shell()
	}
	if err != nil {
		return nil, fmt.Errorf("%w: start shell: %w", ErrRunnerVersion, err)
	}

	if err := session.Wait(); err != nil {
		return nil, fmt.Errorf("%w: query failed: %w (stderr: %q)",
			ErrRunnerVersion, err, strings.TrimSpace(stderr.String()))
	}

	return parseRunnerVersion(stdout.String())
}

func parseRunnerVersion(output string) (*semver.Version, error) {
	for line := range strings.SplitSeq(output, "\n") {
		rawVersion, ok := strings.CutPrefix(strings.TrimSpace(line), "Version:")
		if !ok {
			continue
		}

		rawVersion = strings.TrimSpace(rawVersion)

		// Runner development builds can use Debian-style prerelease separators.
		version, err := semver.NewVersion(strings.Replace(rawVersion, "~", "-", 1))
		if err != nil {
			return nil, fmt.Errorf("%w: invalid version %q: %w", ErrRunnerVersion, rawVersion, err)
		}

		return version, nil
	}

	return nil, fmt.Errorf("%w: Version field is missing", ErrRunnerVersion)
}
