package board

import (
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentBoard(t *testing.T) {
	dir := t.TempDir()
	const n = 8
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			agent := "reader-" + strconv.Itoa(i)
			for range 3 {
				result, err := Run(dir, []string{"add", agent})
				if err != nil {
					t.Error(err)
					return
				}
				id := strconv.FormatInt(result.(Task).ID, 10)
				for _, step := range [][2]string{{"claim", "in_progress"}, {"release", "open"}, {"claim", "in_progress"}, {"done", "done"}} {
					got, err := Run(dir, []string{step[0], id, agent})
					if err != nil || got.(Task).State != step[1] || (got.(Task).Owner == nil) != (step[1] == "open") {
						t.Error(step, got, err)
						return
					}
				}
				if _, err := Run(dir, []string{"post", "#breakthroughs", agent, "Frame " + id}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if got, err := Run(dir, []string{"list"}); err != nil || len(got.([]Task)) != n*3 {
		t.Fatal("tasks", got, err)
	}
	if got, err := Run(dir, []string{"read", "#breakthroughs"}); err != nil || len(got.([]Message)) != n*3 {
		t.Fatal("messages", got, err)
	}
	result, err := Run(dir, []string{"add", "shared"})
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(result.(Task).ID, 10)
	var winners atomic.Int32
	for i := range n {
		wg.Go(func() {
			_, err := Run(dir, []string{"claim", id, strconv.Itoa(i)})
			if err == nil {
				winners.Add(1)
			} else if !errors.Is(err, ErrUnavailable) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, err := Run(dir, []string{"release", id, "other"}); winners.Load() != 1 || !errors.Is(err, ErrUnavailable) {
		t.Fatal("ownership check failed", winners.Load(), err)
	}
}
