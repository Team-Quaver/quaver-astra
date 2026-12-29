package editor

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSelectSmallerBatchHistory(t *testing.T) {
	// Select Smaller must take only the newest record of each surviving
	// selection. Select Larger may merge selections, and old or reordered
	// records must stay in the history.
	rng := rand.New(rand.NewPCG(42, 0))
	for _, size := range []int{1, 72, 127, 128, 129, 512} {
		for _, order := range []string{"same", "reverse", "mixed", "missing"} {
			t.Run(order+"/"+strconv.Itoa(size), func(t *testing.T) {
				for range 20 {
					ids := rng.Perm(size)
					sels := make([]sel, size)
					var history []sel
					for i := range sels {
						sels[i] = sel{anchor: 10*i + 1, head: 10*i + 5, id: ids[i] + 1, goal: float32(i % 5)}
						if i%2 == 0 {
							sels[i].anchor, sels[i].head = sels[i].head, sels[i].anchor
						}
						history = append(history, sel{anchor: 10*i + 2, head: 10*i + 3, id: ids[i] + 1})
					}
					last := slices.Clone(history)
					for i := range last {
						last[i].anchor, last[i].head = 10*i+4, 10*i+4
					}
					switch order {
					case "reverse":
						slices.Reverse(last)
					case "mixed":
						rng.Shuffle(len(last), func(i, j int) { last[i], last[j] = last[j], last[i] })
						for i := 0; i < len(last); i += 3 {
							last[i].id += 2 * size
						}
					case "missing":
						for i := range history {
							history[i].id += 2 * size
						}
						for i := range last {
							last[i].id += 2 * size
						}
					}
					history = append(history, last...)
					ed := editor{sels: slices.Clone(sels), larged: slices.Clone(history), keepScrollX: true}
					for step := range 3 {
						ed.reveal, ed.keepScrollX = revealCenter, true
						want := slices.Clone(sels)
						changed := false
						for i := range want {
							for j := len(history) - 1; j >= 0; j-- {
								if history[j].id == want[i].id {
									want[i].anchor, want[i].head = history[j].anchor, history[j].head
									history = slices.Delete(history, j, j+1)
									changed = true
									break
								}
							}
						}
						if changed {
							sels = mergeSels(want)
						}
						if got := ed.selectSmaller(); got != changed || !slices.Equal(ed.sels, sels) || !slices.Equal(ed.larged, history) {
							t.Fatalf("step %d: restored selections or remaining history differ", step)
						}
						wantReveal, wantScroll := revealCenter, true
						if changed {
							wantReveal, wantScroll = revealFit, false
						}
						if ed.reveal != wantReveal || ed.keepScrollX != wantScroll {
							t.Fatalf("step %d: unexpected reveal or scroll state", step)
						}
					}
				}
			})
		}
	}
}

func TestSelectSmallerManyCarets(t *testing.T) {
	const n = 256
	st := &State{Buffer: NewBuffer(strings.Repeat("hello world\n", n))}
	var carets, words []Selection
	for i := range n {
		off := i * len("hello world\n")
		carets = append(carets, Selection{off + 2, off + 2})
		words = append(words, Selection{off, off + 5})
	}
	st.SetSelections(carets...)
	if !st.Run(SelectLarger) || !slices.Equal(st.Selections(), words) {
		t.Fatal("Select Larger did not expand the words")
	}
	if !st.Run(SelectSmaller) || !slices.Equal(st.Selections(), carets) || st.Selection() != carets[len(carets)-1] {
		t.Fatal("Select Smaller did not restore all carets and the primary selection")
	}
	if st.Run(SelectSmaller) || !slices.Equal(st.Selections(), carets) {
		t.Fatal("restoring an empty history changed the selections")
	}
}

// Growing two carets in each word merges them and leaves the older
// selection IDs in the history. Shrinking restores the surviving IDs only.
func TestSelectSmallerMergedCarets(t *testing.T) {
	const n = 256
	st := &State{Buffer: NewBuffer(strings.Repeat("hello world\n", n))}
	var carets, words, surviving []Selection
	for i := range n {
		off := i * len("hello world\n")
		carets = append(carets, Selection{off + 1, off + 1}, Selection{off + 3, off + 3})
		words = append(words, Selection{off, off + 5})
		surviving = append(surviving, carets[len(carets)-1])
	}
	st.SetSelections(carets...)
	if !st.Run(SelectLarger) || !slices.Equal(st.Selections(), words) {
		t.Fatal("Select Larger did not merge the selections")
	}
	if !st.Run(SelectSmaller) || !slices.Equal(st.Selections(), surviving) || st.Selection() != surviving[n-1] {
		t.Fatal("Select Smaller did not restore the surviving carets")
	}
	if st.Run(SelectSmaller) || !slices.Equal(st.Selections(), surviving) {
		t.Fatal("unmatched history changed the selections")
	}
}
