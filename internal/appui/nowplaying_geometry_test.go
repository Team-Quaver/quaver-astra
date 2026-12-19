package appui

import (
	"image/color"
	"testing"
)

// TestNowPlayingGeometryFollowsResize 守住正在播放页的两处几何缓存：
// 歌词列表的视口与封面的盒子必须随窗口尺寸更新，而不是停在首帧。
//
// 根因：两处 Effect 的第一次运行没有读任何信号，于是依赖为空、永不重跑；
// 加上每帧重建的节点在布局前量不到盒子，缓存会一直停在 0。修法是让 Effect
// 跟着元素自己的 Size reader 走（1.0 里唯一会变化的几何 reader）。
func TestNowPlayingGeometryFollowsResize(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Frame()
	if got := tester.StaticEffects(); len(got) > 0 {
		t.Errorf("出现依赖为空的 Effect：%v", got)
	}
	list, cover := app.npListRect, app.npCoverRect
	if list.H <= 0 || cover.H <= 0 {
		t.Fatalf("首帧量不到几何：列表 %v，封面 %v", list, cover)
	}
	if app.npList.viewport != list.H {
		t.Errorf("列表视口 %v 与几何高度 %v 不一致", app.npList.viewport, list.H)
	}

	tester.Resize(testWinW*0.7, testWinH*0.7)
	tester.Frame()
	if app.npListRect.H >= list.H {
		t.Errorf("窗口变矮后列表高度没跟着变：%v → %v", list.H, app.npListRect.H)
	}
	if app.npList.viewport != app.npListRect.H {
		t.Errorf("列表视口 %v 与几何高度 %v 不一致", app.npList.viewport, app.npListRect.H)
	}
	if app.npCoverRect.H >= cover.H {
		t.Errorf("窗口变矮后封面高度没跟着变：%v → %v", cover.H, app.npCoverRect.H)
	}
}
