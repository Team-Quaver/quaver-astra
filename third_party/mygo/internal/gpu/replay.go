package gpu

import "github.com/egoist/mygo/internal/scene"

// Replaying ops. Most of a frame is the last one's: typing into a field
// changes its line, and the rest of the window draws what it drew. With a
// Differ (Builder.Differ), Build takes the instances of each op the Differ
// finds the same as one of the last frame from that frame's, rather than
// making them anew, and puts each in its batch as making it did: what
// decides its batch (its image, scissor rectangle, class, clip mask and
// whether it is an opaque core) is kept beside it. The batches are then the
// ones a whole build makes, joined the same, drawn with the same shaders:
// a frame built so draws the bytes a frame built whole does, on any GPU,
// whose drivers round the shaders of classes apart.
//
// An op replays when what its instances depend on beside itself is as it
// was: the builder's settings, the frame's size, atlases and text, and the
// clip it is in, at the same place. Ops whose instances depend on more are
// made anew: images and effects (their textures, backdrops and uniforms),
// ops painting with stops, whose instances hold where the frame's stops
// are, and ops in a clip with a mask, whose texture the builder keeps only
// while a frame asks for it (dropIdleMasks): replayed, they would not ask,
// and might draw with one let go of.
//
// TestReplayBuildsAsWhole and TestReplayLargeScenes build changing scenes
// both ways and require the same instances and batches; the renderers'
// partial-frame tests require the same pixels.

// instMeta is what put an instance in its batch (batchLast).
type instMeta struct {
	image, chroma, mask uintptr
	sc                  Scissor
	class               Class
	continuous, opaque  bool
}

// metaRun is a contiguous run of instances within a single op that share
// identical batch metadata, along with their summed quad area for joinLast.
type metaRun struct {
	meta       instMeta
	count      int32
	area       float32
	exact      bool
	freshBatch bool // true when this run opened a new tail batch in batchRunArea
}

// steadyKey captures the entire state of the accumulating batch b.Batches[n-2]
// and joinLast flags that determines whether subsequent alternating runs keep
// joining into it identically.
type steadyKey struct {
	scissor       Scissor
	image, chroma uintptr
	clipMask      uintptr
	class         Class
	joined        uint32
	continuous    bool
	opaque        bool
	joinSmall     bool
	joinPlain     bool
}

func steadyKeyOf(bt *Batch, joinSmall, joinPlain bool) steadyKey {
	return steadyKey{
		scissor: bt.Scissor, image: bt.Image, chroma: bt.Chroma, clipMask: bt.ClipMask,
		class: bt.Class, joined: bt.Joined, continuous: bt.Continuous, opaque: bt.Opaque,
		joinSmall: joinSmall, joinPlain: joinPlain,
	}
}

// steadySpan records a maximal contiguous range of runs [startRun, endRun]
// (both freshBatch runs) over which every joinLast absorbed the prior tail
// batch into b.Batches[n-2] without changing its steadyKey.
type steadySpan struct {
	startRun   int32
	endRun     int32
	endInstOff int32 // index in Instances where endRun begins
	key        steadyKey
}

// clipCtx is what an op's instances depend on of the clip they are in.
type clipCtx struct {
	rect    scene.Rect
	radii   [4]float32
	scissor Scissor
}

// opRecord is what a frame keeps of an op, to replay it in the next.
type opRecord struct {
	// cores is how many opaque cores the frame had drawn before it.
	cores  int32
	clipID int32 // index into replay.clips
	ok     bool  // it replays, from where its clip was
}

// frameKey is what the instances of every op depend on beside the op.
type frameKey struct {
	classes, noClasses, opaque, noCull, generalFill, noClipSkip, clipSkip, noJoin, noFold, noShareClips bool
	noShadowSplit, noRingSplit, noCornerSplit, splitCorners, contClips, wide                            bool
	generalClasses                                                                                      uint32
	width, height                                                                                       int
	mask, color                                                                                         *scene.Atlas
	maskW, maskH, colorW, colorH                                                                        int
	text                                                                                                scene.TextParams
}

// replay is what Build keeps of a frame to replay it in the next.
type replay struct {
	// recording says Build keeps what it built (a Differ is set), valid
	// that it may replay the last frame's ops in this one.
	recording, valid bool
	// last are the last frame's instances, runs/opRun the run-length encoded
	// batch metadata per op, ops and opStart the records and first instances
	// of its ops, clips the deduplicated clipCtxs pushed in the frame.
	last                         []Instance
	runs, lastRuns               []metaRun
	opRun, lastOpRun             []int32
	ops, lastOps                 []opRecord
	lastOpStart                  []int32
	clips, lastClips             []clipCtx
	steadySpans, lastSteadySpans []steadySpan
	lastFreshRun                 int32
	curOpRunBase                 int32
	key                          frameKey
	diffs, remembers             uint64
	builtWithDiffer              bool
	// plan and lastPlan are what planCull found of each op of the frame
	// and of the last, which an op the same within the same clip takes.
	plan, lastPlan           []cullCache
	planClips, lastPlanClips []clipCtx
	// reshaped caches per-op Reshaped(s, op) results for markEnclosing across
	// replayed frames: 0 unknown, 1 false, 2 true.
	reshaped, lastReshaped []uint8
}

// cullCache is what planCull found of an op within its clip.
type cullCache struct {
	clipID      int32 // index into replay.planClips
	ok          bool
	masked      bool
	glyphsState uint8 // 0 unknown, 1 full glyphsVisible, 2 first-glyph subset v0
	info        cullInfo
	// glyphs holds either full glyphsVisible (glyphsState==1) or first-glyph
	// subset v0 (glyphsState==2).
	glyphs Scissor
}

func (b *Builder) frameKey(s *scene.Scene) frameKey {
	k := frameKey{
		classes: b.Classes, noClasses: b.NoClasses, opaque: b.Opaque, noCull: b.NoCull, generalFill: b.GeneralFill,
		noClipSkip: b.NoClipSkip, clipSkip: b.ClipSkip, noJoin: b.NoJoin, noFold: b.NoFold, noShareClips: b.NoShareClips,
		noShadowSplit: b.NoShadowSplit, noRingSplit: b.NoRingSplit, noCornerSplit: b.NoCornerSplit,
		splitCorners: b.cutCorners != nil, contClips: b.contClips, wide: b.Wide,
		generalClasses: b.GeneralClasses, width: s.Width, height: s.Height,
		mask: s.MaskAtlas, color: s.ColorAtlas, text: s.Text,
	}
	if a := s.MaskAtlas; a != nil {
		k.maskW, k.maskH = a.W, a.H
	}
	if a := s.ColorAtlas; a != nil {
		k.colorW, k.colorH = a.W, a.H
	}
	return k
}

// startReplay readies b to build s: what the last frame built becomes
// what it may replay, if the Differ compared s with that frame.
func (b *Builder) startReplay(s *scene.Scene) {
	rp := &b.rp
	rp.recording = b.Differ != nil && !b.NoReplay
	if !rp.recording {
		rp.valid, rp.builtWithDiffer = false, false
		b.Instances = b.Instances[:0]
		return
	}
	key := b.frameKey(s)
	diffs, remembers := b.Differ.Counts()
	// The Differ compares s with the scene remembered once this builder
	// built it last: remembered once since, and compared since.
	rp.valid = rp.builtWithDiffer && remembers == rp.remembers+1 && diffs > rp.diffs && key == rp.key &&
		(!b.Wide || b.Differ.Wide)
	rp.key, rp.diffs, rp.remembers, rp.builtWithDiffer = key, diffs, remembers, true
	rp.last, b.Instances = b.Instances, rp.last[:0]
	rp.lastRuns, rp.runs = rp.runs, rp.lastRuns[:0]
	rp.lastOpRun, rp.opRun = rp.opRun, rp.lastOpRun[:0]
	rp.lastOps, rp.ops = rp.ops, rp.lastOps[:0]
	rp.lastOpStart = append(rp.lastOpStart[:0], b.OpStart...)
	rp.lastClips, rp.clips = rp.clips, rp.lastClips[:0]
	rp.lastSteadySpans, rp.steadySpans = rp.steadySpans, rp.lastSteadySpans[:0]
	rp.lastFreshRun = -1
	rp.lastPlan, rp.plan = rp.plan, rp.lastPlan[:0]
	rp.lastPlanClips, rp.planClips = rp.planClips, rp.lastPlanClips[:0]
	rp.lastReshaped, rp.reshaped = rp.reshaped, rp.lastReshaped[:0]
}

// noteSteady updates steadySpans when a freshBatch run opens at runIdx/instStart.
func (b *Builder) noteSteady(runIdx, instStart int32, steady bool, key steadyKey) {
	rp := &b.rp
	if steady && rp.lastFreshRun >= 0 {
		if n := len(rp.steadySpans); n > 0 && rp.steadySpans[n-1].endRun == rp.lastFreshRun && rp.steadySpans[n-1].key == key {
			rp.steadySpans[n-1].endRun = runIdx
			rp.steadySpans[n-1].endInstOff = instStart
		} else {
			rp.steadySpans = append(rp.steadySpans, steadySpan{startRun: rp.lastFreshRun, endRun: runIdx, endInstOff: instStart, key: key})
		}
	}
	rp.lastFreshRun = runIdx
}

// replayable reports whether op's instances depend on nothing but it,
// the frame and its clip.
func replayable(op *scene.Op) bool {
	switch op.Kind {
	case scene.OpFill, scene.OpGlyphs:
		return !op.Paint.HasStops()
	case scene.OpShadow:
		return true
	}
	return false
}

// recordOp notes op i, about to be built within cur, for the next frame
// (its record, Build appended), and replays it from the last frame's,
// reporting whether it did.
func (b *Builder) recordOp(i int, op *scene.Op, cur *clip) bool {
	rp := &b.rp
	if !replayable(op) || cur.masked {
		return false
	}
	rp.ops[i].ok, rp.ops[i].clipID = true, cur.clipID
	if !rp.valid {
		return false
	}
	last, ok := b.Differ.Unchanged(i)
	if !ok || last+1 >= len(rp.lastOps) || last+1 >= len(rp.lastOpStart) || last+1 >= len(rp.lastOpRun) {
		return false
	}
	r := &rp.lastOps[last]
	if !r.ok {
		return false
	}
	if r.clipID != b.curMatchClipID {
		ctx := clipCtx{cur.rect, cur.radii, cur.scissor}
		if r.clipID < 0 || int(r.clipID) >= len(rp.lastClips) || rp.lastClips[r.clipID] != ctx {
			return false
		}
		b.curMatchClipID = r.clipID
	}
	// Its instances and batch-metadata runs, copied whole, then replayed.
	lo, hi := int(rp.lastOpStart[last]), int(rp.lastOpStart[last+1])
	rLo, rHi := int(rp.lastOpRun[last]), int(rp.lastOpRun[last+1])
	start := len(b.Instances)
	runBase := int32(len(rp.runs))
	b.Instances = append(b.Instances, rp.last[lo:hi]...)
	rp.runs = append(rp.runs, rp.lastRuns[rLo:rHi]...)
	at := start
	for k := rLo; k < rHi; k++ {
		mr := &rp.lastRuns[k]
		curRunIdx := runBase + int32(k-rLo)
		b.preparedMask, b.opaque, b.chroma = mr.meta.mask, mr.meta.opaque, mr.meta.chroma
		fresh, steady, key := b.batchRunArea(at, int(mr.count), mr.meta.image, mr.meta.sc, mr.meta.class, mr.meta.continuous, mr.area, mr.exact)
		rp.runs[curRunIdx].freshBatch = fresh
		if fresh {
			b.noteSteady(curRunIdx, int32(at), steady, key)
		}
		at += int(mr.count)
	}
	b.opaque, b.chroma = false, 0
	b.OpaqueCores += int(rp.lastOps[last+1].cores - rp.lastOps[last].cores)
	b.Replayed++
	return true
}

// recordMetaRun notes a run of count instances added with metadata m within the
// current op, merging adjacent non-fresh runs of the same op that share
// identical metadata. It returns the index of the run in rp.runs.
func (b *Builder) recordMetaRun(m instMeta, count int, area float32, exact, fresh bool) int32 {
	rp := &b.rp
	if !fresh {
		if n := len(rp.runs); n > int(rp.curOpRunBase) {
			last := &rp.runs[n-1]
			if last.meta == m {
				if last.area <= joinGlyphArea {
					if count == 1 {
						last.area += area
					} else {
						last.area += area
						last.exact = false
					}
				}
				last.count += int32(count)
				return int32(n - 1)
			}
		}
	}
	idx := int32(len(rp.runs))
	rp.runs = append(rp.runs, metaRun{meta: m, count: int32(count), area: area, exact: exact, freshBatch: fresh})
	return idx
}

// endReplay notes, after the last op, how many opaque cores the frame drew
// and seals the sentinel entries for opRun and ops.
func (b *Builder) endReplay() {
	rp := &b.rp
	if !rp.recording {
		return
	}
	rp.ops = append(rp.ops, opRecord{cores: int32(b.OpaqueCores)})
	rp.opRun = append(rp.opRun, int32(len(rp.runs)))
}

// replayRun replays the ops from j on that the Differ found the same as a
// run of the last frame's, in order, each replayable within the clip it
// was in, which is the current one throughout (no op of the run pushes or
// pops one): their instances, what put them in their batches, where they
// start and their records, a run at a time. It returns how many, 0 for
// fewer than two, which recordOp replays one at a time.
func (b *Builder) replayRun(s *scene.Scene, j int) int {
	rp := &b.rp
	d := b.Differ
	first, ok := d.Unchanged(j)
	if !ok || first+1 >= len(rp.lastOps) {
		return 0
	}
	cur := &b.stack[len(b.stack)-1]
	if cur.masked {
		return 0
	}
	ctx := clipCtx{cur.rect, cur.radii, cur.scissor}
	matchID := b.curMatchClipID
	maxK := min(len(s.Ops)-j, min(len(rp.lastOps)-1-first, min(len(rp.lastOpStart)-1-first, len(rp.lastOpRun)-1-first)))
	k := 0
	for k < maxK {
		if i, ok := d.Unchanged(j + k); !ok || i != first+k || b.culled[j+k] || !replayable(&s.Ops[j+k]) {
			break
		}
		r := &rp.lastOps[first+k]
		if !r.ok {
			break
		}
		if r.clipID != matchID {
			if r.clipID < 0 || int(r.clipID) >= len(rp.lastClips) || rp.lastClips[r.clipID] != ctx {
				break
			}
			matchID = r.clipID
		}
		k++
	}
	b.curMatchClipID = matchID
	if k < 2 {
		return 0
	}
	lo, hi := rp.lastOpStart[first], rp.lastOpStart[first+k]
	rLo, rHi := rp.lastOpRun[first], rp.lastOpRun[first+k]
	base := int32(len(b.Instances))
	runBase := int32(len(rp.runs))
	cores := rp.lastOps[first].cores
	curClipID := cur.clipID
	curCores := int32(b.OpaqueCores)
	for t := range k {
		b.OpStart = append(b.OpStart, base+rp.lastOpStart[first+t]-lo)
		rp.opRun = append(rp.opRun, runBase+rp.lastOpRun[first+t]-rLo)
		rp.ops = append(rp.ops, opRecord{ok: true, clipID: curClipID, cores: curCores + rp.lastOps[first+t].cores - cores})
	}
	b.Instances = append(b.Instances, rp.last[lo:hi]...)
	rp.runs = append(rp.runs, rp.lastRuns[rLo:rHi]...)
	spans := rp.lastSteadySpans
	spanIdx := 0
	for spanIdx < len(spans) && spans[spanIdx].endRun <= rLo {
		spanIdx++
	}
	at := int(base)
	for x := int(rLo); x < int(rHi); x++ {
		mr := &rp.lastRuns[x]
		curRunIdx := runBase + int32(x) - rLo
		b.preparedMask, b.opaque, b.chroma = mr.meta.mask, mr.meta.opaque, mr.meta.chroma
		fresh, steady, key := b.batchRunArea(at, int(mr.count), mr.meta.image, mr.meta.sc, mr.meta.class, mr.meta.continuous, mr.area, mr.exact)
		rp.runs[curRunIdx].freshBatch = fresh
		if fresh {
			b.noteSteady(curRunIdx, int32(at), steady, key)
		}
		at += int(mr.count)
		if !fresh || !mr.freshBatch || spanIdx >= len(spans) {
			continue
		}
		for spanIdx < len(spans) && int(spans[spanIdx].endRun) <= x {
			spanIdx++
		}
		if spanIdx >= len(spans) {
			continue
		}
		sp := &spans[spanIdx]
		if x < int(sp.startRun) || x >= int(sp.endRun) {
			continue
		}
		nb := len(b.Batches)
		if nb < 2 || b.Batches[nb-2].Effect != nil || b.Batches[nb-2].Hole ||
			steadyKeyOf(&b.Batches[nb-2], b.joinSmall, b.joinPlain) != sp.key {
			continue
		}
		// Fast-forward through the steady-state span in O(1): every run in
		// (x, end] absorbs into b.Batches[nb-2] leaving its steadyKey unchanged
		// and opens a fresh tail batch at end.
		var end, endStart int
		if int(sp.endRun) < int(rHi) {
			end = int(sp.endRun)
			endStart = int(base) + int(sp.endInstOff) - int(lo)
		} else {
			end = int(rHi) - 1
			tailCount := int(rp.lastRuns[end].count)
			steps := 0
			for end > x && !rp.lastRuns[end].freshBatch && steps < 8 {
				end--
				tailCount += int(rp.lastRuns[end].count)
				steps++
			}
			if !rp.lastRuns[end].freshBatch {
				continue
			}
			endStart = int(base) + int(hi-lo) - tailCount
		}
		if end <= x {
			continue
		}
		endMR := &rp.lastRuns[end]
		b.Batches[nb-2].Count = endStart - b.Batches[nb-2].Start
		b.Batches[nb-1] = Batch{
			Start: endStart, Count: int(endMR.count), Scissor: endMR.meta.sc,
			Image: endMR.meta.image, Chroma: endMR.meta.chroma, ClipMask: endMR.meta.mask,
			Opaque: endMR.meta.opaque, Class: endMR.meta.class, Continuous: endMR.meta.continuous,
		}
		b.batchArea, b.batchAreaExact, b.batchAreaValid = endMR.area, endMR.exact, true
		endRunIdx := runBase + int32(end) - rLo
		if sn := len(rp.steadySpans); sn > 0 && rp.steadySpans[sn-1].endRun == curRunIdx && rp.steadySpans[sn-1].key == sp.key {
			rp.steadySpans[sn-1].endRun = endRunIdx
			rp.steadySpans[sn-1].endInstOff = int32(endStart)
		} else {
			rp.steadySpans = append(rp.steadySpans, steadySpan{startRun: curRunIdx, endRun: endRunIdx, endInstOff: int32(endStart), key: sp.key})
		}
		rp.lastFreshRun = endRunIdx
		x = end
		at = endStart + int(endMR.count)
	}
	b.opaque, b.chroma = false, 0
	b.OpaqueCores += int(rp.lastOps[first+k].cores - cores)
	b.Replayed += k
	return k
}
