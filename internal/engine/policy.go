package engine

import "fmt"

// ExecutionMode selects one of the four ablation configurations (D14).
type ExecutionMode string

const (
	ModeNaive          ExecutionMode = "naive"
	ModeCheckpoint     ExecutionMode = "checkpoint"
	ModeAnchorUnfenced ExecutionMode = "anchor-unfenced"
	ModeAnchor         ExecutionMode = "anchor"
)

// ExecutionPolicy controls which durability mechanisms are active during execution.
// All comparison baselines use the exact same binary, workload, seed, and faults,
// differing strictly in these flags (D14).
type ExecutionPolicy struct {
	Mode          ExecutionMode
	Replay        bool
	Intent        bool
	DBFence       bool
	ResourceFence bool
}

// PolicyForMode returns the ExecutionPolicy for mode, defaulting empty string to ModeAnchor.
func PolicyForMode(mode string) (ExecutionPolicy, error) {
	if mode == "" {
		mode = string(ModeAnchor)
	}
	switch ExecutionMode(mode) {
	case ModeNaive:
		return ExecutionPolicy{Mode: ModeNaive, Replay: false, Intent: false, DBFence: false, ResourceFence: false}, nil
	case ModeCheckpoint:
		return ExecutionPolicy{Mode: ModeCheckpoint, Replay: true, Intent: false, DBFence: false, ResourceFence: false}, nil
	case ModeAnchorUnfenced:
		return ExecutionPolicy{Mode: ModeAnchorUnfenced, Replay: true, Intent: true, DBFence: false, ResourceFence: false}, nil
	case ModeAnchor:
		return ExecutionPolicy{Mode: ModeAnchor, Replay: true, Intent: true, DBFence: true, ResourceFence: true}, nil
	default:
		return ExecutionPolicy{}, fmt.Errorf("unknown execution mode %q (want naive, checkpoint, anchor-unfenced, or anchor)", mode)
	}
}
