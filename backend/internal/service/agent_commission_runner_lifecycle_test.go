package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type blockingCommissionSettings struct {
	AgentCommissionSettings
	entered  chan struct{}
	canceled chan struct{}
	release  chan struct{}
	calls    atomic.Int32
}

func (s *blockingCommissionSettings) IsAgentCommissionEnabled(ctx context.Context) bool {
	if s.calls.Add(1) == 1 {
		close(s.entered)
	}
	<-ctx.Done()
	select {
	case <-s.canceled:
	default:
		close(s.canceled)
	}
	<-s.release
	return false
}

func TestAgentCommissionRunnerStopCancelsAndJoins(t *testing.T) {
	settings := &blockingCommissionSettings{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	runner := NewAgentCommissionRunner(NewAgentCommissionService(nil, settings), time.Hour, 10)
	runner.Start(context.Background())
	select {
	case <-settings.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(settings.release) }); runner.Stop() })
	stopped := make(chan struct{})
	go func() { runner.Stop(); close(stopped) }()
	select {
	case <-settings.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not cancel the in-flight job")
	}
	select {
	case <-stopped:
		t.Fatal("Stop returned before the job exited")
	default:
	}
	releaseOnce.Do(func() { close(settings.release) })
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not join the completed job")
	}
	runner.Start(context.Background())
	runner.Stop()
	require.EqualValues(t, 1, settings.calls.Load(), "stopped runner must not restart")
}

func TestAgentCommissionRunnerConcurrentStartAndStop(t *testing.T) {
	settings := &blockingCommissionSettings{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	runner := NewAgentCommissionRunner(NewAgentCommissionService(nil, settings), time.Hour, 10)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); runner.Start(context.Background()) }()
	}
	wg.Wait()
	select {
	case <-settings.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}
	close(settings.release)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); runner.Stop() }()
	}
	wg.Wait()
	require.EqualValues(t, 1, settings.calls.Load())

	beforeStart := NewAgentCommissionRunner(NewAgentCommissionService(nil, settings), time.Hour, 10)
	beforeStart.Stop()
	beforeStart.Start(context.Background())
	beforeStart.Stop()
	require.EqualValues(t, 1, settings.calls.Load(), "Stop before Start must prevent all work")
}

func TestAgentCommissionRunnerCanceledContextSkipsWork(t *testing.T) {
	settings := &blockingCommissionSettings{entered: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	runner := NewAgentCommissionRunner(NewAgentCommissionService(nil, settings), time.Hour, 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner.Start(ctx)
	runner.Stop()
	runner.RunOnce(ctx)
	require.Zero(t, settings.calls.Load())
}
