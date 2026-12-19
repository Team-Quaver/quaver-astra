package appui

import (
	"testing"
	"time"
)

// ===== 歌名/歌手/专辑的单行内滚动 =====
//
// 用户反馈：走带控制条与正在播放页的歌名、歌手、专辑超长时被截断成「…」，
// 后半截看不到是谁。改成超长时在这一行里来回滚动。
//
// 这里只守不依赖像素采样的纯逻辑：滚动相位是「行首停 → 滑到行尾 → 停 → 滑回」
// 的循环，且起点为零值时不动（首帧、测试环境、桌面要求减少动效时都不会把文字
// 藏起来）；混进来的换行会被压成单行文本。

// TestMarqueeOffsetPingPong 钉住滚动曲线：两端各停一段，行程内单调，
// 一个周期后回到行首。
func TestMarqueeOffsetPingPong(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	dist := float32(120)
	travel := time.Duration(float64(dist) / marqueeSpeed * float64(time.Second))

	if got := marqueeOffsetAt(base, time.Time{}, dist); got != 0 {
		t.Errorf("起点为零值时应停在行首，实测 %v", got)
	}
	if got := marqueeOffsetAt(base, base, 0); got != 0 {
		t.Errorf("放得下（dist=0）时不应滚动，实测 %v", got)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold/2), base, dist); got != 0 {
		t.Errorf("行首停留期内应停在行首，实测 %v", got)
	}
	mid := marqueeOffsetAt(base.Add(marqueeHold+travel/2), base, dist)
	if mid <= 0 || mid >= dist {
		t.Errorf("去程中段应落在两端之间，实测 %v（溢出量 %v）", mid, dist)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold+travel), base, dist); got != dist {
		t.Errorf("滑到行尾应正好是溢出量 %v，实测 %v", dist, got)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold+travel+marqueeHold/2), base, dist); got != dist {
		t.Errorf("行尾停留期内应停在行尾，实测 %v", got)
	}
	back := marqueeOffsetAt(base.Add(2*marqueeHold+travel+travel/2), base, dist)
	if back <= 0 || back >= dist {
		t.Errorf("回程中段应落在两端之间，实测 %v", back)
	}
	if got := marqueeOffsetAt(base.Add(2*marqueeHold+2*travel), base, dist); got != 0 {
		t.Errorf("一个周期后应回到行首，实测 %v", got)
	}
}

// TestMarqueeTextFlattensNewlines：滚动只有一行，混进来的换行必须压成空格，
// 否则排版会变成两行、偏移算错。
func TestMarqueeTextFlattensNewlines(t *testing.T) {
	if got := marqueeText("晴天"); got != "晴天" {
		t.Errorf("没有换行时不应改动，实测 %q", got)
	}
	if got := marqueeText("晴天\n叶惠美\tLive"); got != "晴天 叶惠美 Live" {
		t.Errorf("换行/制表应压成空格，实测 %q", got)
	}
}
