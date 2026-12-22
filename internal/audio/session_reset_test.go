package audio

import (
	"testing"
	"time"
)

// 用户反馈：连续切歌后有时界面在走却完全不出声。Liino 侧需要能报告
// 「已经交给设备的帧数」并允许丢弃卡住的底层会话；这条守住适配层暴露的
// OutputHealth 随真实播放推进，以及 ResetSession 换成全新 Player 后还能
// 重新载入并真正出声（旧会话被关闭，不是原句柄上重试）。
func TestOutputHealthAndResetSessionRecovers(t *testing.T) {
	e := newFakeEngine(t)
	if err := e.OpenURL("fake://tone", 0, 2, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "loaded", 2*time.Second, e.Loaded)
	waitFor(t, "playing", 2*time.Second, e.IsPlaying)
	waitFor(t, "output frames", 2*time.Second, func() bool {
		frames, _ := e.OutputHealth()
		return frames > 0
	})

	e.mu.Lock()
	old := e.p
	e.mu.Unlock()
	if old == nil {
		t.Fatal("engine has no liino player")
	}
	if err := e.ResetSession(); err != nil {
		t.Fatalf("reset session: %v", err)
	}
	e.mu.Lock()
	replaced := e.p
	e.mu.Unlock()
	if replaced == nil || replaced == old {
		t.Fatal("reset session kept the old liino player")
	}
	waitFor(t, "old session closed", 2*time.Second, func() bool {
		return old.State().String() == "closed"
	})

	if err := e.OpenURL("fake://tone", 0, 2, true); err != nil {
		t.Fatalf("open after reset: %v", err)
	}
	waitFor(t, "rebuild loaded", 2*time.Second, e.Loaded)
	waitFor(t, "rebuild playing", 2*time.Second, e.IsPlaying)
	waitFor(t, "rebuild output frames", 2*time.Second, func() bool {
		frames, _ := e.OutputHealth()
		return frames > 0
	})

	e.Close()
	if err := e.ResetSession(); err == nil {
		t.Fatal("ResetSession succeeded on a closed engine")
	}
}
