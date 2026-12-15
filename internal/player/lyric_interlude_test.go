package player

import (
	"math"
	"testing"
)

func approxEq(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// TestComputeLyricInterludesFromExplicitDurations 守住间奏区间的来源与口径：
// 只有行尾时长明确的歌词（QRC/TTML）才会产生足够长的空隙；空隙按 AMLL
// 的 7s 阈值筛选，并按歌词时钟的 0.2s 提前量落到渲染时钟上。
func TestComputeLyricInterludesFromExplicitDurations(t *testing.T) {
	lines := []LyricLine{
		{Time: 0, End: 2, Text: "第一句"},
		{Time: 10, End: 12, Text: "第二句"},
		{Time: 13, End: 15, Text: "第三句"},
	}
	got := computeLyricInterludes(lines, nil)
	if len(got) != 1 {
		t.Fatalf("应只推导出 1 段间奏（2..10s），实测 %+v", got)
	}
	il := got[0]
	if il.Anchor != 0 || !approxEq(il.Start, 1.8) || !approxEq(il.End, 9.8) {
		t.Errorf("间奏 = %+v，期望 anchor=0、1.8..9.8（2..10 减去 0.2s 提前量）", il)
	}

	// 太短的空隙（5s < 7s）不是间奏。
	short := []LyricLine{
		{Time: 0, End: 2, Text: "a"},
		{Time: 7, End: 9, Text: "b"},
	}
	if got := computeLyricInterludes(short, nil); len(got) != 0 {
		t.Errorf("5s 空隙不应生成间奏，实测 %+v", got)
	}
}

// TestComputeLyricInterludesIntroAndLRC：前奏（第一句之前）也能成为锚点为
// -1 的间奏；纯行级 LRC 没有行尾时长，用后继行起点兜底后空隙为 0，不会
// 凭空长出错位的间奏点。
func TestComputeLyricInterludesIntroAndLRC(t *testing.T) {
	intro := []LyricLine{{Time: 8, Text: "第一句"}, {Time: 9, End: 12, Text: "第二句"}}
	got := computeLyricInterludes(intro, nil)
	if len(got) != 1 {
		t.Fatalf("8s 前奏应推导出 1 段间奏，实测 %+v", got)
	}
	if got[0].Anchor != -1 || !approxEq(got[0].Start, 0) || !approxEq(got[0].End, 7.8) {
		t.Errorf("前奏间奏 = %+v，期望 anchor=-1、0..7.8", got[0])
	}

	lrc := []LyricLine{{Time: 1, Text: "a"}, {Time: 20, Text: "b"}}
	if got := computeLyricInterludes(lrc, nil); len(got) != 0 {
		t.Errorf("无行尾时长的行级 LRC 不应生成间奏，实测 %+v", got)
	}
}

// TestComputeLyricInterludesFallsBackToQrcEnd 行级视图没带 End 时用同序 QRC
// 的 End() 补上；重叠行的结束时间取前缀最大值，产物不与其他行交叠。
func TestComputeLyricInterludesFallsBackToQrcEnd(t *testing.T) {
	lines := []LyricLine{
		{Time: 0, Text: "a"},
		{Time: 1, Text: "b"},
		{Time: 14, Text: "c"},
	}
	qrc := []QrcLine{
		{Time: 0, Dur: 3, Text: "a"},
		{Time: 1, Dur: 5, Text: "b"}, // 结束于 6s，晚于 a 的 3s
		{Time: 14, Dur: 1, Text: "c"},
	}
	got := computeLyricInterludes(lines, qrc)
	if len(got) != 1 {
		t.Fatalf("应推导出 1 段间奏（6..14s），实测 %+v", got)
	}
	if got[0].Anchor != 1 || !approxEq(got[0].Start, 5.8) || !approxEq(got[0].End, 13.8) {
		t.Errorf("间奏 = %+v，期望 anchor=1、5.8..13.8（用前缀最大结束 6s）", got[0])
	}
}

// TestQrcLineHeaderDurationDoesNotSwallowInterlude 守住 QQ QRC 的真实形态：
// 行头 [start,dur] 可能一直拉到下一行开头，但词在更早的最后一个词就已唱完。
// 行尾必须按最后一个词算（与 AMLL resetLineTimestamps 同口径），否则整段
// 间奏被行头吞掉，参考曲目《resonance》里句后的 28s 间奏点就不会出现。
func TestQrcLineHeaderDurationDoesNotSwallowInterlude(t *testing.T) {
	src := "[55364,40422]だ(55364,214)け(55578,280)て(64329,3278)\n" +
		"[95787,6816]声(95787,776)に(96563,272)"
	ql := ParseQRC(src)
	if len(ql) != 2 {
		t.Fatalf("应解析出 2 行，实测 %d", len(ql))
	}
	if got := ql[0].End(); !approxEq(got, 67.607) {
		t.Fatalf("首行结束时间 = %.3f，期望 67.607（最后一个词结束，而非行头 95.786）", got)
	}
	lines := qrcToLines(ql)
	all := computeLyricInterludes(lines, ql)
	var il *LyricInterlude
	for i := range all {
		if all[i].Anchor == 0 {
			il = &all[i]
			break
		}
	}
	if il == nil {
		t.Fatalf("词间 67.6..95.8s 的长间奏应推导出 anchor=0 的间奏，实测 %+v", all)
	}
	if !approxEq(il.Start, 67.407) || !approxEq(il.End, 95.587) {
		t.Errorf("间奏 = %+v，期望 anchor=0、67.407..95.587", *il)
	}

	// 伪 QRC（没有词级时间）仍然按行头时长算行尾。
	pseudo := QrcLine{Time: 0, Dur: 3.5, Text: "整行"}
	if got := pseudo.End(); !approxEq(got, 3.5) {
		t.Errorf("伪 QRC 行尾 = %.3f，期望 3.5", got)
	}
}

// TestPlayerLyricInterludeAt 守住按当前时钟命中的二分查找：间奏只在其
// [Start, End) 内命中，锚点与边界都要对得上。
func TestPlayerLyricInterludeAt(t *testing.T) {
	p := &Player{interludes: []LyricInterlude{
		{Start: 1.8, End: 9.8, Anchor: 0},
		{Start: 20, End: 30, Anchor: 2},
	}}
	if _, ok := p.LyricInterludeAt(1.7); ok {
		t.Error("间奏开始前不应命中")
	}
	il, ok := p.LyricInterludeAt(5)
	if !ok || il.Anchor != 0 {
		t.Errorf("5s 应命中间奏 0，实测 %+v ok=%v", il, ok)
	}
	if _, ok := p.LyricInterludeAt(9.8); ok {
		t.Error("间奏结束边界（下一句开始）不应继续命中")
	}
	il, ok = p.LyricInterludeAt(25)
	if !ok || il.Anchor != 2 {
		t.Errorf("25s 应命中间奏 2，实测 %+v ok=%v", il, ok)
	}
	if _, ok := p.LyricInterludeAt(35); ok {
		t.Error("所有间奏结束后不应命中")
	}
}
