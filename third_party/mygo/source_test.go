//go:build !js

package mygo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

type sourceService struct {
	started chan struct{}
}

// The tests share one bound service: binding a second under the same name
// panics, and -count runs them again in the same process.
var (
	srcOnce sync.Once
	srcSvc  = &sourceService{}
)

func sourceServiceFor(t *testing.T) *sourceService {
	t.Helper()
	srcOnce.Do(func() { BindAs("srcTest", srcSvc) })
	srcSvc.started = nil
	return srcSvc
}

func (s *sourceService) TakeOne(ctx context.Context, src *Source[string]) (string, error) {
	if s.started != nil {
		close(s.started)
	}
	return src.Recv()
}

func (s *sourceService) Collect(ctx context.Context, src *Source[string]) (string, error) {
	if s.started != nil {
		close(s.started)
	}
	var out []string
	for v, err := range src.Values() {
		if err != nil {
			return "", err
		}
		out = append(out, v)
	}
	return strings.Join(out, ","), nil
}

// Save is the documented upload: it returns the error Values yields,
// which must be none for a source the page closed.
func (s *sourceService) Save(ctx context.Context, src *Source[[]byte]) (int, error) {
	if s.started != nil {
		close(s.started)
	}
	var buf bytes.Buffer
	for chunk, err := range src.Values() {
		if err != nil {
			return 0, err
		}
		buf.Write(chunk)
	}
	return buf.Len(), nil
}

func (s *sourceService) CloseEarly(ctx context.Context, src *Source[string]) error {
	if s.started != nil {
		close(s.started)
	}
	src.Close()
	_, err := src.Recv()
	return err
}

// sourceWindowSetup gives the window a page context and keeps its outbox
// from flushing, so a test reads what the call queued. It is a trusted
// page: its calls and sources are in.
func sourceWindowSetup(w *Window) {
	w.resetPage()
	w.trusted = true
	w.outMu.Lock()
	w.flushing = true
	w.outMu.Unlock()
}

// sourceOutbox reads the messages the window queued.
func sourceOutbox(w *Window) string {
	w.outMu.Lock()
	defer w.outMu.Unlock()
	var b []byte
	for _, m := range w.outbox {
		b = m.appendTo(b)
	}
	return string(b)
}

// startSourceCall runs a call on its own goroutine; the channel closes
// when it ends.
func startSourceCall(w *Window, raw string) chan struct{} {
	done := make(chan struct{})
	go func() {
		handleCall(w, w.pageContext(), raw, true)
		close(done)
	}()
	return done
}

func TestSourceEndToEnd(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"a"}`)
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"b"}`)
	w.handleMessage(`{"t":"src-push","c":7,"k":"stale","p":"wrong"}`)
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the call to end", done)
	out := sourceOutbox(w)
	if !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"v":"a,b"`) {
		t.Errorf("outbox = %q, want the reply a,b", out)
	}
	// The source closed with the method: a later value reaches nothing.
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"late"}`)
	w.mu.Lock()
	n := 0
	if st, _ := w.sourceStates.(*sourceStore); st != nil {
		n = len(st.sources)
	}
	w.mu.Unlock()
	if n != 0 {
		t.Errorf("sources left after the call: %d", n)
	}
}

// A clean upload resolves in the page: Values ends at the page's close
// without yielding io.EOF, so a method returning what it yields succeeds.
func TestSourceCleanUploadResolves(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Save","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"aGVsbG8="}`) // "hello"
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"IQ=="}`)     // "!"
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the call to end", done)
	out := sourceOutbox(w)
	if !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"v":6`) {
		t.Errorf("outbox = %q, want the reply 6", out)
	}
}

func TestSourceEndedBeforeTheCall(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	w.sourceMessage(7, "tok", nil, true)
	wait.For(t, "the call to end", startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`))
	out := sourceOutbox(w)
	if !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"v":""`) {
		t.Errorf("outbox = %q, want an empty result", out)
	}
}

func TestSourceValuesBeforeTheCall(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	// The page's values can arrive before the call's goroutine makes its
	// source: they wait for it, in order.
	w.sourceMessage(7, "tok", []byte(`"a"`), false)
	w.sourceMessage(7, "tok", []byte(`"b"`), false)
	w.sourceMessage(7, "tok", nil, true)
	wait.For(t, "the call to end", startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`))
	out := sourceOutbox(w)
	if !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"v":"a,b"`) {
		t.Errorf("outbox = %q, want the reply a,b", out)
	}
}

func TestSourceInvalidArgument(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	wait.For(t, "the call to end", startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[0]}`))
	if out := sourceOutbox(w); !strings.Contains(out, "not a Source") {
		t.Errorf("outbox = %q, want the invalid-argument error", out)
	}
}

func TestSourceCloseByGo(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.CloseEarly","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	wait.For(t, "the call to end", done)
	out := sourceOutbox(w)
	if !strings.Contains(out, "source closed") {
		t.Errorf("outbox = %q, want the closed-source error", out)
	}
	if !strings.Contains(out, `"t":"src-close"`) {
		t.Errorf("outbox = %q, want a src-close for the page", out)
	}
}

func TestSourceCanceledContext(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	w.mu.Lock()
	cancel := w.pageCancel
	w.mu.Unlock()
	cancel()
	wait.For(t, "the call to end", done)
	if out := sourceOutbox(w); !strings.Contains(out, "context canceled") {
		t.Errorf("outbox = %q, want the context error", out)
	}
}

func TestSourceAcknowledgments(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	big := strings.Repeat("x", 600<<10)
	raw, _ := json.Marshal(big)
	for range 2 {
		w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":` + string(raw) + `}`)
	}
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the call to end", done)
	// The method took over half a MiB: an acknowledgment went to the page.
	if out := sourceOutbox(w); !strings.Contains(out, `"t":"src-ack"`) {
		t.Errorf("outbox = %q, want a src-ack", out)
	}
}
func TestSourceValuesAfterGoClosed(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.TakeOne","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"only"}`)
	wait.For(t, "the call to end", done)
	// The page still had values in flight: they are dropped, not kept for
	// a source that is over until the page navigates.
	for range 10 {
		w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"late"}`)
	}
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	early, gone := 0, false
	if st != nil {
		early, gone = len(st.early), st.gone[7]
	}
	w.mu.Unlock()
	if early != 0 || !gone {
		t.Errorf("after the end: %d early sources, gone=%v, want none and gone", early, gone)
	}
}

// A page sending more than flow control lets it hold for a source whose
// call never comes fails that source instead of dropping its values,
// which would leave its call waiting forever.
func TestSourceFloodFailsTheSource(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	big := make([]byte, 64<<10)
	for range 50 { // past what flow control lets a page hold
		w.sourceMessage(7, "tok", big, false)
	}
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the call to end", done)
	if out := sourceOutbox(w); !strings.Contains(out, "source closed") {
		t.Errorf("outbox = %q, want the method to see the source closed", out)
	}
}

// A page that is not trusted holds no sources: its calls are refused,
// so its pushes are dropped instead of buffered for calls never made.
func TestEarlySourceUntrustedDropped(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	w.trusted = false
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"x"}`)
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	early := 0
	if st != nil {
		early = len(st.early)
	}
	w.mu.Unlock()
	if early != 0 {
		t.Errorf("an untrusted page's pushes held %d early sources, want none", early)
	}
}

// One value larger than a source's whole early allowance fails that
// source at once, holding nothing: the allowance is charged before the
// value is kept, not after.
func TestEarlySourceOversizeFirstValueFails(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	w.sourceMessage(7, "tok", make([]byte, maxEarlySourceBytes+1), false)
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	held := st != nil && st.early[7] != nil
	gone := st != nil && st.gone[7]
	w.mu.Unlock()
	if held || !gone {
		t.Errorf("an oversize first value: held %v, gone %v; want failed and holding nothing", held, gone)
	}
}

// Early values across all of a page's waiting sources share one budget:
// past eight sources' allowance the incoming source fails instead of
// the page retaining gigabytes for calls that never come.
func TestEarlySourceAggregateBound(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	raw := make([]byte, 1<<20)
	for id := int64(1); id <= 40; id++ {
		w.sourceMessage(id, "tok", raw, false)
	}
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	retained, gone := 0, 0
	if st != nil {
		for _, e := range st.early {
			retained += e.bytes
		}
		gone = len(st.gone)
	}
	firstHeld := st != nil && st.early[1] != nil
	w.mu.Unlock()
	if retained > 8*maxEarlySourceBytes {
		t.Errorf("early values retained %d bytes across sources, want at most %d", retained, 8*maxEarlySourceBytes)
	}
	if gone == 0 {
		t.Errorf("no source failed past the aggregate budget")
	}
	if !firstHeld {
		t.Errorf("the first source's early values were not kept")
	}
}

// A wrong-token push during a live source waits in early; closing the
// source releases its entry and budget instead of stranding both.
func TestEarlySourceCloseReleasesEarlyEntry(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	s := w.newSource(w.pageContext(), context.Background(), 7, "tok")
	w.sourceMessage(7, "wrong", []byte(`"x"`), false)
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	held := st != nil && st.early[7] != nil
	w.mu.Unlock()
	if !held {
		t.Fatal("a wrong-token push held no early entry to release")
	}
	s.close(closedByGo)
	w.mu.Lock()
	st, _ = w.sourceStates.(*sourceStore)
	left := st != nil && (st.early[7] != nil || st.earlyBytes != 0)
	w.mu.Unlock()
	if left {
		t.Errorf("close stranded the early entry or its budget")
	}
}

// Repeated ends for one waiting source are held once: the page's end
// is idempotent, and ends ride outside flow control.
func TestEarlySourceRepeatedEndsHeldOnce(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	for range 5 {
		w.sourceMessage(7, "tok", nil, true)
	}
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	n := 0
	if st != nil && st.early[7] != nil {
		n = len(st.early[7].values)
	}
	w.mu.Unlock()
	if n != 1 {
		t.Errorf("repeated ends held %d values, want 1", n)
	}
}

// Draining a waiting source back into its call returns its bytes to
// the aggregate budget, so a later source fits again.
func TestEarlySourceDrainReturnsBudget(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	raw := make([]byte, 1<<20)
	for id := int64(1); id <= 40; id++ {
		w.sourceMessage(id, "tok", raw, false)
	}
	w.newSource(w.pageContext(), context.Background(), 1, "tok")
	w.sourceMessage(99, "tok", raw, false)
	w.mu.Lock()
	st, _ := w.sourceStates.(*sourceStore)
	held := st != nil && st.early[99] != nil
	gone := st != nil && st.gone[99]
	w.mu.Unlock()
	if !held || gone {
		t.Errorf("after a drain a new source held %v, gone %v; want it held", held, gone)
	}
}

// The values a bridge sends straight after its call — many small ones,
// within the window's bytes — are not a flood: the call must get them.
func TestSourceManySmallEarlyValues(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	for range 3000 {
		w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"x"}`)
	}
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the call to end", done)
	out := sourceOutbox(w)
	if !strings.Contains(out, `"ok":true`) || strings.Contains(out, "source closed") {
		t.Errorf("outbox = %q, want the method to get every value", out)
	}
}

// A page that fills its flow window before its source exists, and ends,
// is not a flood: the end comes outside flow control, and Go's UTF-8
// bytes count more than the page's UTF-16 units.
func TestSourceEarlyWindowEnd(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	value := append(append([]byte(`"`), bytes.Repeat([]byte("A"), 64<<10)...), '"')
	for range 17 { // over a window by the page's count
		w.sourceMessage(7, "tok", value, false)
	}
	w.sourceMessage(7, "tok", nil, true)
	wait.For(t, "the call to end", startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`))
	if out := sourceOutbox(w); !strings.Contains(out, `"ok":true`) {
		t.Errorf("outbox = %q, want the method to get the values", out[:min(len(out), 200)])
	}
}

// The page numbers its streams from 1 on every load: a source that closes
// after a navigation must not fail the new page's source of the same id.
func TestSourceIdReusedAfterNavigation(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the first call to start", svc.started)
	w.resetPage() // the page navigates: the old call's context is canceled
	wait.For(t, "the old call to end", done)
	svc.started = make(chan struct{})
	done = startSourceCall(w, `{"id":2,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the new call to start", svc.started)
	w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"a"}`)
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the new call to end", done)
	if out := sourceOutbox(w); !strings.Contains(out, `"v":"a"`) {
		t.Errorf("outbox = %q, want the new page's call to get its value", out)
	}
}

// Tiny values count their envelope: a page fills its window with about
// 16,000 empty ones, not half a million, and Go's early buffer fails a
// source past a bounded number of them.
func TestSourceTinyValuesAreBounded(t *testing.T) {
	sourceServiceFor(t)
	w := &Window{}
	sourceWindowSetup(w)
	empty := []byte(`""`)
	// What the page may send without an acknowledgment, as runtime.ts
	// counts: while less than a window is unacknowledged.
	perPage := (sourceWindow + len(empty) + sourceEnvelope - 1) / (len(empty) + sourceEnvelope)
	if perPage > 16_000 {
		t.Fatalf("a window holds %d empty values, want at most 16,000", perPage)
	}
	gone := func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		st, _ := w.sourceStates.(*sourceStore)
		return st != nil && st.gone[7]
	}
	n := 0
	for ; !gone(); n++ {
		if n > maxEarlySourceBytes/sourceEnvelope+1 {
			t.Fatalf("Go held %d empty values early and still takes more", n)
		}
		w.sourceMessage(7, "tok", empty, false)
	}
	// A page within its window is never failed: Go's count of the same
	// values is never below the page's.
	if n <= perPage {
		t.Errorf("Go failed the source after %d empty values; a page may send %d", n, perPage)
	}
}

// Go acknowledges tiny values by the same count as the page, so a page
// sending them is never left waiting: the ack comes once the method took
// half a window of them.
func TestSourceTinyValuesAcknowledged(t *testing.T) {
	svc := sourceServiceFor(t)
	svc.started = make(chan struct{})
	w := &Window{}
	sourceWindowSetup(w)
	done := startSourceCall(w, `{"id":1,"k":"tok","m":"srcTest.Collect","a":[7]}`)
	wait.For(t, "the call to start", svc.started)
	// As runtime.ts counts "x": its text, 3, and the envelope.
	half := (sourceWindow/2 + 3 + sourceEnvelope - 1) / (3 + sourceEnvelope)
	for range half {
		w.handleMessage(`{"t":"src-push","c":7,"k":"tok","p":"x"}`)
	}
	w.handleMessage(`{"t":"src-end","c":7,"k":"tok"}`)
	wait.For(t, "the call to end", done)
	want := fmt.Sprintf(`{"t":"src-ack","c":7,"k":"tok","n":%d}`, half)
	if out := sourceOutbox(w); !strings.Contains(out, want) {
		t.Errorf("outbox has no %s", want)
	}
}
