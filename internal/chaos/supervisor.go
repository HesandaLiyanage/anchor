package chaos

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// Supervisor manages a pool of real anchor-worker OS processes and injects faults.
type Supervisor struct {
	workerBin   string
	workerCount int
	baseEnv     []string
	logger      *slog.Logger

	mu      sync.Mutex
	workers []*exec.Cmd
	restarts int
}

// NewSupervisor constructs a worker process supervisor.
func NewSupervisor(workerBin string, workerCount int, baseEnv []string, logger *slog.Logger) *Supervisor {
	if logger == nil {
		logger = slog.Default()
	}
	return &Supervisor{
		workerBin:   workerBin,
		workerCount: workerCount,
		baseEnv:     baseEnv,
		logger:      logger,
		workers:     make([]*exec.Cmd, workerCount),
	}
}

// Start launches all workerCount worker processes.
func (s *Supervisor) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := 0; i < s.workerCount; i++ {
		cmd, err := s.spawnLocked(i)
		if err != nil {
			return err
		}
		s.workers[i] = cmd
	}
	return nil
}

// RunFaults executes the given Schedule until ctx is cancelled or all events fire,
// returning the count of faults actually injected.
func (s *Supervisor) RunFaults(ctx context.Context, sched Schedule) int {
	injected := 0
	for _, ev := range sched.Events {
		select {
		case <-ctx.Done():
			return injected
		case <-time.After(ev.Delay):
		}

		if s.inject(ev) {
			injected++
		}
	}
	return injected
}

func (s *Supervisor) inject(ev FaultEvent) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ev.WorkerIndex < 0 || ev.WorkerIndex >= len(s.workers) {
		return false
	}
	cmd := s.workers[ev.WorkerIndex]
	if cmd == nil || cmd.Process == nil {
		return false
	}

	switch ev.Kind {
	case FaultKill:
		if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
			return false
		}
		_, _ = cmd.Process.Wait()

		replacement, err := s.spawnLocked(ev.WorkerIndex)
		if err != nil {
			s.logger.Error("respawn worker failed", "slot", ev.WorkerIndex, "error", err)
			s.workers[ev.WorkerIndex] = nil
			return true
		}
		s.workers[ev.WorkerIndex] = replacement
		return true

	case FaultFreeze:
		if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
			return false
		}
		proc := cmd.Process
		dur := ev.FreezeDuration
		go func() {
			time.Sleep(dur)
			_ = proc.Signal(syscall.SIGCONT)
		}()
		return true
	}
	return false
}

// Stop terminates all supervised worker processes.
func (s *Supervisor) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, cmd := range s.workers {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Signal(syscall.SIGKILL)
			_, _ = cmd.Process.Wait()
			s.workers[i] = nil
		}
	}
}

func (s *Supervisor) spawnLocked(slot int) (*exec.Cmd, error) {
	s.restarts++
	workerID := fmt.Sprintf("chaos-worker-%d-%d", slot+1, s.restarts)

	cmd := exec.Command(s.workerBin)
	env := make([]string, 0, len(s.baseEnv)+1)
	env = append(env, s.baseEnv...)
	env = append(env, "ANCHOR_WORKER_ID="+workerID)
	cmd.Env = env

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start worker %s: %w", workerID, err)
	}
	return cmd, nil
}
