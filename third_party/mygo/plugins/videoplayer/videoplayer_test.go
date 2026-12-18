package videoplayer

import (
	"slices"
	"sync"
	"testing"
)

// TestQueueKeepsOrder checks that calls reach the native code in the order
// they were made: Play and then Pause leaves a video paused.
func TestQueueKeepsOrder(t *testing.T) {
	var q queue
	var all sync.WaitGroup
	var got, want []int
	for i := range 200 {
		want = append(want, i)
		all.Add(1)
		q.add(func() {
			defer all.Done()
			got = append(got, i) // one at a time: the race detector tells otherwise
		})
	}
	all.Wait()
	if !slices.Equal(got, want) {
		t.Errorf("ran in the order %v", got)
	}
}
