package appui

import (
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// 换曲的横向滑动动画。
//
// 上一首：内容从左侧进入、向右落位；下一首：内容从右侧进入、向左落位。
// 换曲时刻由播放器给出方向（Player.NavDirection），这里只负责把上一首
// 的内容留在原地、让新内容从对应方向滑进来——旧标题同时向反方向退场。
//
// 与正在播放页的开合是两套独立的动画：开合用 npTextAt/npMetaReveal，
// 换曲用这里的 songSwap；后者只在页面完全落定（k==1）后接管文字，
// 因此不会干扰「播放条封面 ⇄ 页面大封面」的无缝交接。

const (
	// songSwapDur 与标题入场同一档节奏：240ms 够看出方向，又不会拖住
	// 用户连按上一首/下一首。
	songSwapDur = 240 * time.Millisecond

	// npSwapSlide/barSwapSlide 是文字层的行程。文字只移一小段并交叉
	// 淡入淡出；封面则整张滑过（见 barCoverSize）。
	npSwapSlide  = 30.0
	barSwapSlide = 16.0
)

// songSwap 记录一组「当前显示的内容」和换曲滑动的起算时刻。它只存值，
// 进度在绘制期按帧时钟现算，视图不随动画重建。
type songSwap struct {
	key       string
	title     string
	sub       string
	prevTitle string
	prevSub   string
	prevArt   *ui.Bitmap
	at        time.Time
	dir       int // +1 下一首（从右到左），-1 上一首（从左到右）
}

// songSwapKey 返回曲目的稳定标识；网盘曲目没有 Mid，用 CloudKey。
func songSwapKey(s player.Song) string {
	if s.Mid != "" {
		return s.Mid
	}
	return s.CloudKey
}

// songSwapDir 把 NavDirection 映射成滑动方向。整队替换等没有方向的换曲
// 按「下一首」处理，至少不会看起来像原地换字。
func songSwapDir(nav int) int {
	if nav < 0 {
		return -1
	}
	return 1
}

// note 跟上当前曲目。key 变化且前后都有曲目时起一段滑动，返回是否
// 起了新的一段；旧内容记进 prevTitle/prevSub，供旧层继续画到动画结束。
func (s *songSwap) note(key, title, sub string, now time.Time, nav int) bool {
	if key == s.key {
		s.title, s.sub = title, sub
		return false
	}
	started := s.key != "" && key != ""
	if started {
		s.prevTitle, s.prevSub = s.title, s.sub
		s.dir = songSwapDir(nav)
		s.at = now
	} else {
		// 首次出现或回到空曲目：直接落位，不补一次换曲动画。
		s.prevTitle, s.prevSub = "", ""
		s.at = time.Time{}
	}
	s.key, s.title, s.sub = key, title, sub
	return started
}

// sync 让状态跟上当前曲目但不播滑动：正在播放页从收起/展开中恢复时用，
// 页面重新打开不该补播页面关着时切过的歌。
func (s *songSwap) sync(key, title, sub string) {
	s.key, s.title, s.sub = key, title, sub
	s.prevTitle, s.prevSub = "", ""
	s.at = time.Time{}
}

// progress 返回缓动后的滑动进度（0 起点 → 1 落位）与是否还在动。
func (s *songSwap) progress(now time.Time) (float32, bool) {
	if s.at.IsZero() {
		return 1, false
	}
	return motion{start: s.at, dur: songSwapDur, ease: easeNPMorph}.at(now)
}

// swapProgress 读一次 paintSig，让 LivePose/LiveOpacity 绑定在纯重绘帧里
// 也重新求值（视图不重建）。
func (a *App) swapProgress(s *songSwap, now time.Time) (float32, bool) {
	if sig := a.paintSig; sig != nil {
		sig.Get()
	}
	return s.progress(now)
}

// armSongSwap 起一条只重绘的帧链；换曲滑动本身不重建视图。
func (a *App) armSongSwap(c *ui.Context) {
	if a.paintSig == nil {
		a.paintSig = ui.NewSignal(0)
	}
	a.paintArm(c)
}

// songSwapTick 推进换曲滑动，结束后清掉旧内容并重建一次（把旧层从树上
// 摘掉）。返回是否还有一段在动。
func (a *App) songSwapTick(c *ui.Context) bool {
	moving := false
	finished := false
	for _, s := range []*songSwap{&a.npSwap, &a.barSwap} {
		if s.at.IsZero() {
			continue
		}
		if _, m := s.progress(c.Now()); m {
			moving = true
			continue
		}
		s.at = time.Time{}
		s.prevTitle, s.prevSub = "", ""
		s.prevArt = nil
		finished = true
	}
	if finished {
		a.finishSongSwap()
	}
	return moving
}

// finishSongSwap 收尾换曲滑动：旧的一层文字要从树上摘掉。摘层的重建不能
// 落在别的动画中间——封面擦入（640ms）比滑动（240ms）长，滑动结束时擦入
// 通常还在跑，这时只记一笔，交给擦入收尾的那次重建一起做。否则一段 640ms
// 的蒙版动画中间会整页重挂一次，滑到最后会明显顿一下。
func (a *App) finishSongSwap() {
	if a.npAnimating.Load() || !a.npCoverWipeAt.IsZero() {
		a.npDirty.Store(true)
		return
	}
	a.npDirty.Store(false)
	a.invalidate()
}
