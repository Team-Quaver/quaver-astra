package appui

import (
	"strconv"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// lyricFollow 是歌词列表的换行跟随：当前句变了，列表从原位置缓动到把新句
// 放在封面正中（红线），而不是 ListState.ScrollTo 那样一步跳过去。
//
// 主项目的行级歌词用的是 `lyrics.scrollTo({ top, behavior: "smooth" })`，
// 这里做同一件事，只是偏移由 App 自己按帧推进（npScroll.Y），这样目标可
// 以用上一帧量到的行/列表位置现算，不必依赖列表内部的锚点状态。
type lyricFollow struct {
	// pending 表示新当前句已经确定，但还没在列表里建出来量到位置。
	// 行建出来时调 followLyricRow 才真正起步；一直没建出来（跳转很远）
	// 就在列表构建完后退回瞬间居中。
	pending bool
	// seen 表示这一帧当前句的行已经建出来了，只是可能还没量到几何。
	// 首帧的列表和行都还没有上一帧的 LayoutBounds，不能因此当成「跳转
	// 很远」而瞬间居中——那样首句会停在旧位置，再也不跟到封面中心。
	seen   bool
	active bool
	line   int
	from   float32
	to     float32
	start  time.Time
}

// lyricFollowDur 比行高亮的 260ms 略长：位移走完时下一句的强调也刚好落定。
const lyricFollowDur = 320 * time.Millisecond

// lyricFollowPause 是用户滚过歌词列表后暂停自动跟随的时长。滚轮/拖动
// 滚动条时列表必须停在用户放下的地方，否则换行会把正在找的那一句拽走；
// 停手 3 秒后再缓动回当前句。每次滚动都会续期，所以计的是「停手后」。
const lyricFollowPause = 3 * time.Second

// lyricFollowPaused 报告此刻是否正处于「用户自行滚动」后的静默暂停期：
// 滚轮或拖动滚动条之后的 lyricFollowPause 内，换行不把列表拽走。
//
// 指针悬停【不】算暂停：悬停只撤销模糊（见 lyricLineBlur），自动跟随照常
// 把当前句滚到中心——鼠标放上去可以不糊，但歌词该自己滚还是自己滚，只有
// 用户真的动手滚了才打断它。
func (a *App) lyricFollowPaused(now time.Time) bool {
	if !a.npFollowPause.IsZero() && now.Before(a.npFollowPause) {
		return true
	}
	// Tester 的假时钟从 1970 开始；只有真实墙钟（窗口或测试显式传 time.Now）
	// 才看墙钟副本，否则跑得慢的测试会因现实时间超过 3 秒而提前解除假时钟
	// 上的静默期。
	if now.Year() >= 2000 && !a.npFollowPauseWall.IsZero() && time.Now().Before(a.npFollowPauseWall) {
		return true
	}
	return false
}

// lyricHover 是歌词列表的 OnHover：指针进/出歌词区。
//
// 悬停只决定模糊——指针停在歌词上时整片不糊（见 lyricLineBlur），方便
// 阅读；它【不】暂停换行跟随，列表该自动滚到当前句就自动滚。只有用户
// 自己滚轮 / 拖滚动条才暂停跟随（见 pauseLyricFollow）。移走指针也立即
// 恢复模糊目标，不再多等一遍静默期：悬停压根没打断跟随，没有要「等回归」
// 的东西；若用户真滚过，静默期由滚动那一侧自己计着，与悬停无关。
//
// 这里【不】重建视图：模糊量是行上的响应式样式，写 npLyricHoverSig 就够。
// 重建会把指针下面的节点换掉，tooltip 先收再重新计时弹出、悬停底色从零
// 重新过渡——歌词滚动时行不断从指针下面经过，悬停进出每帧都在发生，整页
// 重建因此会把 tooltip 与 hover 搅成一片闪烁。
//
// 视图重建会换掉悬停节点，旧节点的 OnHover(false) 收不到；这里不靠
// 「每趟 build 清标记」，而是在列表没建出来的地方显式清（见 lyricColumn），
// 否则每次重建都会把指针仍在上面的状态清成「已移走」，模糊会错误恢复。
func (a *App) lyricHover(in bool) {
	if a.npLyricHover == in {
		return
	}
	a.npLyricHover = in
	if a.npLyricHoverSig != nil {
		a.npLyricHoverSig.Set(in)
	}
}

// pauseLyricFollow 记下用户刚滚过列表：停掉还在路上的跟随动画，并把恢复
// 时间推到 now+lyricFollowPause。偏移保持用户滚到的位置，不在这里改。
func (a *App) pauseLyricFollow(now time.Time) {
	a.npFollow = lyricFollow{}
	a.npFollowSettle = false
	a.npFollowPause = now.Add(lyricFollowPause)
	a.npFollowPauseWall = time.Now().Add(lyricFollowPause)
}

// advanceLyricFollow 每帧建视图前推进跟随动画，并记下本趟 build 开始时的
// 偏移（npPassOff）：行与列表的 LayoutBounds 都是上一次布局的结果，而那次
// 布局正是按这个偏移摆的。
//
// 一帧里视图可能建不止一趟，中间还可能重新布局：同一帧里行位置会变一次，
// 而偏移每趟都在推进。所以基准偏移只在行几何变化时更新——用同一趟的
// 偏移硬配上一趟的几何，目标就会被反复修正、越修越偏，换行时来回抽。
//
// 帧与帧之间偏移若变了，可能是用户滚了列表：滚轮和拖动滚动条都发生在
// 建视图之前，而列表布局对偏移的修正发生在建视图之后。于是拿它当「用户
// 滚动」的信号，暂停跟随；自己发起的 ScrollTo（跳太远时的瞬间居中）会把
// npScrollAbsorb 置上，下一帧不计。
//
// 跟随动画自己推动偏移时不能这样判断：布局会把写进去的值再校正一点，
// 差值会被误认成用户滚动，动画刚起步就被取消——表现就是当前句越走越
// 往下、却不回正中。所以 pending/active 或上一帧刚写过偏移时一律不识别。
func (a *App) advanceLyricFollow() {
	c := ui.Current()
	now := c.Now()
	f := &a.npFollow
	f.seen = false
	own := a.npWrote || f.pending || f.active
	a.npWrote = false
	switch {
	case a.npScrollAbsorb:
		// 自己发起的 ScrollTo 在上一帧布局时才落位：第一趟新帧吸收它，
		// 同一帧后面的几趟不吸收（那时偏移还没被布局改）。
		if now.After(a.npScrollAbsorbAt) {
			a.npScrollAbsorb = false
		}
	case !own && a.npScrollSeenOK:
		// 偏移差了不一定是用户滚的：行高/换行/间奏点变化会让内容高度和
		// 可滚范围（MaxY）跟着变，布局会把旧偏移钳回新范围（或在末端把
		// 跟随末端对齐），差值不能当成用户滚动去开 3s 静默期。只有滚动
		// 范围没变时的偏移变化（滚轮之外的键盘滚动、滚动条拖动）才算。
		if d := a.npScroll.Y() - a.npScrollSeen; (d > 0.5 || d < -0.5) && a.npScroll.MaxY() == a.npScrollMaxSeen {
			a.pauseLyricFollow(now)
		}
	}
	a.npPassOff = a.npScroll.Y()

	// 静默期结束：让本次构建重新跟随当前句。期间 lastLyricLine 照常
	// 更新，所以换行本身不触发动画；这里清成哨兵才会强制跟一次。
	//
	// 静默期里画面可能完全静止（暂停播放、没有输入）：到期时得醒一次，
	// 才能把歌词模糊恢复、把跟随接回当前句。同一个截止时间只排一次。
	if !a.npFollowPause.IsZero() {
		switch {
		case !now.Before(a.npFollowPause):
			// Either clock's end releases the pause: clear both, so the wall
			// copy cannot keep the page paused after the frame clock did.
			a.npFollowPause = time.Time{}
			a.npFollowPauseWall = time.Time{}
			a.npPauseWake = time.Time{}
			a.lastLyricLine = -2
			a.npResume = true
		case a.npPauseWake != a.npFollowPause:
			a.npPauseWake = a.npFollowPause
			// 到期唤醒只跟歌词有关（恢复模糊 + 把列表带回当前句）：浮层开着
			// 时不能为它把浮层拆掉重建（见 invalidateLyric）。
			c.After(a.npFollowPause.Sub(now), a.invalidateLyric)
		}
		// 墙钟副本只服务真实墙钟（生产窗口 now 与 time.Now 同期；测试传
		// time.Now 查暂停）。Tester 的假时钟（1970）不能因测试跑得慢被墙钟
		// 提前唤醒，否则 Advance(3s) 里淡入会提前播完、断言落空。
		if now.Year() >= 2000 && !a.npFollowPause.IsZero() && !time.Now().Before(a.npFollowPauseWall) {
			a.npFollowPause = time.Time{}
			a.npFollowPauseWall = time.Time{}
			a.npPauseWake = time.Time{}
			a.lastLyricLine = -2
			a.npResume = true
		}
	}

	if !f.active {
		a.npScrollSeen, a.npScrollSeenOK, a.npScrollMaxSeen = a.npScroll.Y(), true, a.npScroll.MaxY()
		return
	}
	// 动画由 npFollowStep 按帧推进：它只往 npScroll 写偏移，视图不重建。
	// 重建会把滚动容器换成新节点、几何清零，跟随目标会被反复修正；这里
	// 只负责在重建（比如封面加载完）之后把帧链续上。
	a.npFollowArm(c)
}

// npFollowArm 起一条只写滚动偏移的帧链（同时只跑一条）。
func (a *App) npFollowArm(c *ui.Context) {
	if a.npFollowStepping {
		return
	}
	a.npFollowStepping = true
	c.After(16*time.Millisecond, a.npFollowStep)
}

// npFollowStep 推进一帧换行跟随：只往持久 ScrollState 写插值偏移，视图不
// 重建（与 homeScrollStep 同一写法）。走完才重建一次，让记录的行几何与
// 实际位置对上。
func (a *App) npFollowStep() {
	a.npFollowStepping = false
	f := &a.npFollow
	c := ui.Current()
	if a.npFollowSettle {
		// 落定：布局已经把偏移夹进可滚动范围，行也摆到了目标位置。帧链
		// 不重建视图，所以「见过的偏移」要在这里对齐到布局后的值——首句/
		// 末句的目标本来就越界，夹回来的差值不能被当成用户滚动。
		a.npFollowSettle = false
		f.active = false
		a.npScrollSeen, a.npScrollSeenOK, a.npScrollMaxSeen = a.npScroll.Y(), true, a.npScroll.MaxY()
		a.npWrote = true
		if a.npRowRect.H > 0 {
			a.npRowRect.Y = a.npLyricFocusY(a.npListRect) - a.npRowRect.H/2
		}
		// 落定重建只跟歌词有关：⋮ 菜单/音质浮窗开着时不能把它拆掉重建
		// （见 invalidateLyric）。
		a.invalidateLyricAsync()
		return
	}
	if !f.active {
		return
	}
	k, moving := motion{start: f.start, dur: lyricFollowDur, ease: easePage}.at(c.Now())
	a.npScroll.ScrollTo(0, f.from+(f.to-f.from)*k)
	// 写偏移的这一帧都算「自己滚的」：布局可能把这次写入再校正一点，下一
	// 趟 build 不能把它当成用户滚动。
	a.npWrote = true
	if moving {
		a.npFollowArm(c)
		return
	}
	// 再走一帧收尾：等布局把最后一个偏移落下，再对齐记录并重建一次。
	a.npFollowSettle = true
	a.npFollowArm(c)
}

// resetLyricFollowOnSongChange 换曲时把跟随状态清零：上一首的偏移、
// 还在路上的动画和当前行号都不能带进新歌。新歌从列表顶部开始，第一句
// 出来时它已经在附近，跟随只需走一小段——否则第一句会把列表从上一首
// 的深处猛地拽回来，看着就是抽搐。
func (a *App) resetLyricFollowOnSongChange(key string) {
	if key == a.npSongKey {
		return
	}
	a.npSongKey = key
	a.npFollow = lyricFollow{}
	a.npFollowSettle = false
	a.npFollowPause = time.Time{}
	a.npFollowPauseWall = time.Time{}
	a.npPauseWake = time.Time{}
	a.lastLyricLine = -2
	a.lastInterludeOK, a.lastInterludeAnchor = false, 0
	a.interludeShift = interludeShiftState{}
	a.npShown = 0
	// 换一个全新的 ScrollState 而不是对旧的 ScrollTo(0)：旧状态要等下一次
	// 布局才落位，期间只要跟随动画或用户滚动把它写成非零，旧偏移就会被误判
	// 成用户滚动，或者让跟随目标继续拿过期的 0 当基准、一换句就跳回顶部。
	// 新状态从 Y=0 起步，列表重新绑定它的那一帧就在顶部，不需要跨帧等待；
	// 队列占着右栏/正在播放页关着时同样成立，新列表绑定时直接是 0。
	a.npScroll = ui.NewScrollState()
	a.npScrollSeen, a.npScrollSeenOK, a.npScrollMaxSeen = 0, true, 0
	a.npScrollAbsorb, a.npWrote = false, false
	a.npResume, a.npSnapAt = false, time.Time{}
	a.npRowLine, a.npRowRect = -1, ui.Rect{}
	a.npList.ScrollTo(0, s.Start)
}

// lyricFollowKey 是歌词跟随所属曲目的稳定标识：曲库用 Mid，网盘用 CloudKey，
// 再退回 SongID/歌名，避免没有 Mid 的曲目切歌时被当成同一首而不重置跟随状态。
func lyricFollowKey(s player.Song) string {
	if s.CloudKey != "" {
		return "cloud:" + s.CloudKey
	}
	if s.CloudFileID != "" {
		return "cloudfile:" + s.CloudFileID
	}
	if s.Mid != "" {
		return s.Mid
	}
	if s.SongID > 0 {
		return strconv.FormatInt(s.SongID, 10) + "/" + s.DisplayName()
	}
	return s.DisplayName() + "\x00" + s.Artists
}

// followLyricLine 记下「当前句变了」，目标偏移等这一行建出来再算。
func (a *App) followLyricLine(line int) {
	a.npFollow = lyricFollow{pending: true, line: line}
}

// followLyricRow 在构建当前句时调用：用最近一次布局的行/列表位置把它滚到中心。
// 目标偏移 = 那份几何对应的偏移 + (行中心 − 列表中心)，与主项目
// followCurrent 同式。
//
// 每帧都重算：当前句被强调后行高会变，目标要跟着修正。重算时用的偏移必须
// 是行几何布局时的那个（见 advanceLyricFollow），否则同一份几何会被不断
// 当成别的偏移去换算，目标来回跳，歌词就抽。
func (a *App) followLyricRow(row ui.Element, line int) {
	// 这里的偏移/行几何都是一次快照；若这些读被外层 Dynamic 订阅，
	// 每帧布局写回的 ScrollState 会再把整页重建一遍。
	ui.Untrack(func() struct{} { a.followLyricRowAt(row, line); return struct{}{} })
}

func (a *App) followLyricRowAt(row ui.Element, line int) {
	c := ui.Current()
	f := &a.npFollow
	if f.line != line || !(f.pending || f.active) {
		return
	}
	if f.pending {
		f.seen = true
	}
	rr, lr := row.LayoutBounds(), a.npListRect
	if rr.H <= 0 || lr.H <= 0 {
		// 这一行还没布局：等它的 Effect 在布局后重试。
		return
	}
	// 行几何换了，说明中间又布局过：这一份几何对应的偏移就是本趟开始时
	// 的那个。几何没变时沿用上次记下的偏移，它们仍然是同一份。
	if line != a.npRowLine || rr != a.npRowRect {
		a.npRowLine, a.npRowRect = line, rr
		a.npShown = a.npPassOff
	}
	// 对齐封面正中（用户画的红线），而不是列表视口中心：封面列有
	// 歌名/音质等元信息，封面中心通常比列表中心更靠上。
	focus := a.npLyricFocusY(lr)
	to := a.npShown + (rr.Y + rr.H/2) - focus
	// 首句/末句居中所需的偏移会落在列表可滚动范围之外，布局会把它夹回
	// 0 / MaxY。目标若仍保留越界值，动画结束后这个「布局夹回来的差值」
	// 会被误认成用户滚动，触发 3s 静默期——表现就是歌词模糊突然消失。
	// 首尾留白已按封面中心分配，正常不会越界；这里仍按上一帧的滚动范围
	// 夹好，动画与布局写的才是同一个值。
	if a.npListRect.H > 0 {
		if to < 0 {
			to = 0
		}
		// MaxY 是上一帧布局写回的：视图刚建出来的那一帧它还是 0，
		// 此时按 0 夹会把目标直接夹成 0，跟随就永远不动。未知时不夹，
		// 交给布局自己夹回可滚动范围。
		if max := a.npScroll.MaxY(); max > 0 && to > max {
			to = max
		}
	}
	if f.pending {
		f.pending = false
		f.active = true
		f.from = a.npScroll.Y()
		f.to = to
		f.start = c.Now()
		// 动画期间偏移是我们自己写的，且布局会把它夹来夹去：关掉「见过
		// 的偏移」比对，用户滚动由 OnScroll / 拖动滚动条的回调认出。
		a.npScrollSeenOK = false
		// 静默期结束、用户已经滚得很远时，跟着动画走回去会像被硬拽：
		// 让这一跳淡入，而不是把整页歌词瞬间换掉。
		if a.npResume {
			a.npResume, a.npSnapAt = false, c.Now()
		}
		// 下一帧由我们自己排：帧链只写偏移、不重建视图，不排就没人推进
		// 这条动画（换行后的歌词会停在起点）。
		a.npFollowArm(c)
		return
	}
	// 动画已经在跑：只更新这一行的几何（测试与模糊判断要读它），不要
	// 再用「本趟的偏移」去重算目标。每趟 build 时 npPassOff 与布局真正
	// 使用的偏移可能差一次动画步进，重算会把目标一步步推回 0。
	a.npRowLine, a.npRowRect = line, rr
}
