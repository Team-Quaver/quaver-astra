package appui

import (
	"math"
	"testing"
	"time"
)

// ===== 歌名/歌手/专辑的单行内滚动 =====
//
// 用户反馈：走带控制条与正在播放页的歌名、歌手、专辑超长时被截断成「…」，
// 后半截看不到是谁。改成超长时在这一行里来回滚动。
//
// 后来又反馈滚动太急、像「一直在撞墙」：整段三次缓动的中点斜率是平均速度
// 的 3 倍，峰值冲到约 138 DIP/s，中段猛冲、两端硬停。现在改成限速梯形：
// 巡航速度即峰值（24 DIP/s），起步 1.2s 缓起、收尾 1.0s 滑停，行尾比行首
// 多停一会儿。下面只守不依赖像素采样的纯逻辑。

// marqueeCycleSeconds 是测试用的周期时长（秒），与实现同一套分段口径。
func marqueeCycleSeconds(dist float32) (accel, decel, total, cycle float64) {
	accel, decel, total = marqueeTrapezoid(dist)
	cycle = marqueeHold.Seconds() + total + marqueeTailHold.Seconds() + total
	return
}

func TestMarqueeOffsetZeroGuards(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	if got := marqueeOffsetAt(base, time.Time{}, 120); got != 0 {
		t.Errorf("起点为零值时应停在行首，实测 %v", got)
	}
	if got := marqueeOffsetAt(base, base, 0); got != 0 {
		t.Errorf("放得下（dist=0）时不应滚动，实测 %v", got)
	}
	if got := marqueeOffsetAt(base, base, -10); got != 0 {
		t.Errorf("dist 为负时不应滚动，实测 %v", got)
	}
}

// TestMarqueeOffsetPingPong 钉住两个停留期与周期边界：行首停、行尾停（2.0s，
// 比行首略长）、滑到行尾正好等于溢出量、一个周期后回到行首。
func TestMarqueeOffsetPingPong(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	dist := float32(120)
	_, _, travel, cycle := marqueeCycleSeconds(dist)
	hold := marqueeHold.Seconds()
	tail := marqueeTailHold.Seconds()
	at := func(sec float64) float32 {
		return marqueeOffsetAt(base.Add(time.Duration(sec*float64(time.Second))), base, dist)
	}

	if got := marqueeOffsetAt(base.Add(marqueeHold/2), base, dist); got != 0 {
		t.Errorf("行首停留期内应停在行首，实测 %v", got)
	}
	if got := at(hold + travel); math.Abs(float64(got-dist)) > 1e-3 {
		t.Errorf("滑到行尾应正好是溢出量 %v，实测 %v", dist, got)
	}
	if got := at(hold + travel + tail/2); math.Abs(float64(got-dist)) > 1e-3 {
		t.Errorf("行尾停留期中段应停在行尾，实测 %v", got)
	}
	if got := at(hold + travel + tail - 0.002); math.Abs(float64(got-dist)) > 1e-3 {
		t.Errorf("行尾停留应持续满 2.0s，实测 %v", got)
	}
	if got := at(hold + travel + tail + 0.05); got >= dist {
		t.Errorf("行尾停留结束后应开始回程，实测 %v", got)
	}
	if got := at(cycle); math.Abs(float64(got)) > 1e-3 {
		t.Errorf("一个周期后应回到行首，实测 %v", got)
	}
}

// TestMarqueeOffsetMonotonicAndContinuous 用小步长采样整段行程：去程单调
// 不减、回程单调不增，段间与端点无跳变。
func TestMarqueeOffsetMonotonicAndContinuous(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	for _, dist := range []float32{5, 20, 120} {
		_, _, travel, _ := marqueeCycleSeconds(dist)
		hold := marqueeHold.Seconds()
		tail := marqueeTailHold.Seconds()
		at := func(sec float64) float32 {
			return marqueeOffsetAt(base.Add(time.Duration(sec*float64(time.Second))), base, dist)
		}

		// 去程：从行首停留结束到行尾停留开始，单调不减、不越界。
		prev := at(hold)
		step := 0.001
		maxStep := marqueeSpeed * step * 1.02
		for sec := hold + step; sec <= hold+travel+1e-9; sec += step {
			cur := at(sec)
			if cur < prev-1e-4 {
				t.Fatalf("dist=%v 去程在 %.3fs 回退：%v → %v", dist, sec, prev, cur)
			}
			if cur-prev > float32(maxStep)+1e-3 {
				t.Fatalf("dist=%v 去程在 %.3fs 跳变：%v → %v（步长 %.3fs）", dist, sec, prev, cur, step)
			}
			if cur < -1e-4 || cur > dist+1e-3 {
				t.Fatalf("dist=%v 去程偏移越界：%v", dist, cur)
			}
			prev = cur
		}

		// 回程：从行尾停留结束到周期结束，单调不增、不越界。
		start := hold + travel + tail
		prev = at(start)
		for sec := start + step; sec <= start+travel+1e-9; sec += step {
			cur := at(sec)
			if cur > prev+1e-4 {
				t.Fatalf("dist=%v 回程在 %.3fs 前进：%v → %v", dist, sec, prev, cur)
			}
			if prev-cur > float32(maxStep)+1e-3 {
				t.Fatalf("dist=%v 回程在 %.3fs 跳变：%v → %v（步长 %.3fs）", dist, sec, prev, cur, step)
			}
			if cur < -1e-4 || cur > dist+1e-3 {
				t.Fatalf("dist=%v 回程偏移越界：%v", dist, cur)
			}
			prev = cur
		}
	}
}

// TestMarqueeOffsetSpeedCap 钉住本次回归的核心：峰值速度不得超过巡航速度
// （不再有三次缓动那种 3 倍尖峰），且长行程确实能跑到巡航速度。
func TestMarqueeOffsetSpeedCap(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	dist := float32(120)
	_, _, travel, _ := marqueeCycleSeconds(dist)
	hold := marqueeHold.Seconds()
	tail := marqueeTailHold.Seconds()
	at := func(sec float64) float32 {
		return marqueeOffsetAt(base.Add(time.Duration(sec*float64(time.Second))), base, dist)
	}

	step := 0.002
	worst := 0.0
	for _, start := range []float64{hold, hold + travel + tail} {
		prev := at(start)
		for sec := start + step; sec <= start+travel+1e-9; sec += step {
			cur := at(sec)
			speed := math.Abs(float64(cur-prev)) / step
			if speed > worst {
				worst = speed
			}
			if speed > marqueeSpeed*1.005 {
				t.Fatalf("在 %.3fs 采样速度 %.2f DIP/s 超过巡航速度 %.2f", sec, speed, marqueeSpeed)
			}
			prev = cur
		}
	}
	if worst < marqueeSpeed*0.95 {
		t.Errorf("长行程应能达到巡航速度 %.1f DIP/s，实测峰值仅 %.2f", marqueeSpeed, worst)
	}
}

// TestMarqueeOffsetGentleStart 钉住起步更缓：加速段最开始 0.2s 的平均速度
// 明显低于巡航速度；收尾最后 0.2s 同样在缓慢滑停。
func TestMarqueeOffsetGentleStart(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	dist := float32(120)
	_, _, travel, _ := marqueeCycleSeconds(dist)
	hold := marqueeHold.Seconds()
	tail := marqueeTailHold.Seconds()
	at := func(sec float64) float32 {
		return marqueeOffsetAt(base.Add(time.Duration(sec*float64(time.Second))), base, dist)
	}

	window := 0.2
	startSpeed := float64(at(hold+window)-at(hold)) / window
	if startSpeed > marqueeSpeed*0.25 {
		t.Errorf("起步 0.2s 平均速度 %.2f DIP/s，未明显低于巡航 %.1f", startSpeed, marqueeSpeed)
	}
	endStart := hold + travel + tail + travel - window
	endSpeed := float64(at(hold+travel+tail+travel)-at(endStart)) / window
	if endSpeed > marqueeSpeed*0.25 {
		t.Errorf("收尾 0.2s 平均速度 %.2f DIP/s，未明显低于巡航 %.1f", endSpeed, marqueeSpeed)
	}
}

// TestMarqueeOffsetSmallDist 钉住小溢出量：缓动段按比例缩短，全程仍落在
// [0, dist] 内、不出现负位移/跳变/超速。
func TestMarqueeOffsetSmallDist(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	for _, dist := range []float32{0.5, 5, 20} {
		_, _, travel, cycle := marqueeCycleSeconds(dist)
		if travel < 0 {
			t.Fatalf("dist=%v 行程时长不应为负：%v", dist, travel)
		}
		at := func(sec float64) float32 {
			return marqueeOffsetAt(base.Add(time.Duration(sec*float64(time.Second))), base, dist)
		}

		step := 0.0005
		maxStep := marqueeSpeed * step * 1.02
		prev := at(0)
		peak := at(0)
		for sec := step; sec <= cycle+1e-9; sec += step {
			cur := at(sec)
			if cur < -1e-4 || cur > dist+1e-3 {
				t.Fatalf("dist=%v 在 %.4fs 偏移越界：%v", dist, sec, cur)
			}
			if math.Abs(float64(cur-prev)) > maxStep+1e-3 {
				t.Fatalf("dist=%v 在 %.4fs 跳变：%v → %v（步长 %.4fs）", dist, sec, prev, cur, step)
			}
			if cur > peak {
				peak = cur
			}
			prev = cur
		}
		if math.Abs(float64(peak-dist)) > 1e-2 {
			t.Errorf("dist=%v 应能完整滑到行尾，实测峰值 %v", dist, peak)
		}
		if got := at(cycle); math.Abs(float64(got)) > 1e-2 {
			t.Errorf("dist=%v 一个周期后应回到行首，实测 %v", dist, got)
		}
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
