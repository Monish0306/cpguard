package epochlog

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Monish0306/cpguard/internal/pipeline"
)

func TestCreateConcurrentCallsAllowOneRollout(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "epochs.db"))

	const callers = 20
	type result struct {
		err error
	}
	results := make(chan result, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := l.Create([]byte(fmt.Sprintf("config-%d", i)))
			results <- result{err: err}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	successes, busy := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
		case errors.Is(result.err, ErrBusy):
			busy++
		default:
			t.Errorf("Create returned unexpected error: %v", result.err)
		}
	}
	if successes != 1 || busy != callers-1 {
		t.Fatalf("got %d successes and %d busy errors, want 1 and %d", successes, busy, callers-1)
	}

	current, err := l.InFlight()
	if err != nil || current == nil || current.State != pipeline.Pending {
		t.Fatalf("in-flight epoch = %v, %v; want a pending epoch", current, err)
	}
}
