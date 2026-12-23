package tart

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Masterminds/semver/v3"
)

// VMState carries guest information between separate custom executor processes.
type VMState struct {
	// A nil version means discovery failed; it must not be treated as an old runner.
	GitLabRunnerVersion *semver.Version `json:"gitlab_runner_version,omitempty"`
}

func (vm *VM) SaveState(state VMState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("failed to encode VM state: %w", err)
	}

	if err := os.WriteFile(vm.statePath(), data, 0600); err != nil {
		return fmt.Errorf("failed to save VM state: %w", err)
	}

	return nil
}

func (vm *VM) LoadState() (*VMState, error) {
	data, err := os.ReadFile(vm.statePath())
	if err != nil {
		return nil, fmt.Errorf("failed to read VM state: %w", err)
	}

	var state VMState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to decode VM state: %w", err)
	}

	return &state, nil
}

func (vm *VM) statePath() string {
	// Like the VM output log, this lives in GitLab Runner's per-job TMPDIR,
	// which Runner removes after the job finishes.
	return filepath.Join(os.TempDir(), fmt.Sprintf("%s-tart-state.json", vm.id))
}
