// Package appui 是 Quaver Astra 的原生 UI（MyGo ui 包）：视图是状态的函数。
package appui

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/audio"
	mpvaudio "github.com/Team-Quaver/quaver-astra/internal/audio/mpv"
	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/colorprobe"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"
	"github.com/Team-Quaver/quaver-astra/internal/smedia"
	"github.com/Team-Quaver/quaver-astra/internal/update"
	"github.com/Team-Quaver/quaver-astra/internal/vault"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// App 是整个窗口的应用状态；view 从它构建每一帧。
type App struct {
	Win    *mygo.Window
	API    *backend.Client
	Conf   *conf.Store
	Vault  *vault.Vault
	PL     *player.Player
	Router *ui.Router
	Covers *CoverCache
	tint   tintState

	// Version 是当前构建版本（发布 CI 用 -X main.version 注入）；Upd 与 upd
	// 共同驱动「设置 → 关于」里的自动更新。
	Version string
	Upd     *update.Client
	upd     updateState
	// glowNow 是本帧使用的辅色（进度条/氛围），由 buildTheme 刷新。
	glowNow s.Color
	// themeKey names what the window's theme was last built from: setting it
	// again every frame would write the theme signal that the view reads, and
	// the view would wake itself forever. themeApplying guards the reentrant
	// run a theme write starts.
	themeKey      string
	themeApplying bool

	npOpen    *ui.Signal[bool]
	npQueue   bool // 正在播放页右栏显示队列（默认显示歌词）
	queueOpen *ui.Signal[bool]
	// queueJumpPending 表示下一次队列列表建出来时要定位到正在播放的歌曲。
	// 打开停靠栏或正在播放页右栏时置位，列表找到当前曲后清掉。
	queueJumpPending bool
	searchOpen       *ui.Signal[bool]
	// profileOpen 是顶栏头像的下拉浮窗：个人中心只以浮窗形态存在，
	// 负责身份、权益与退出登录，不再占用一条独立路由。
	profileOpen  *ui.Signal[bool]
	searchDraft  *ui.Signal[string]
	pendingToast string
	volOpen      *ui.Signal[bool]
	qualityOpen  *ui.Signal[bool]
	// npMoreOpen / npQInfoOpen 是正在播放页「⋮ 菜单」与「音质胶囊浮窗」的开合。
	// 与播放条的 qualityOpen 各管各的：音质胶囊在正在播放页只展示音频流参数
	//（只读），切档仍只发生在播放条胶囊上，两个浮层互不联动。
	npMoreOpen  *ui.Signal[bool]
	npQInfoOpen *ui.Signal[bool]
	// npSingerOpen 是「跳转歌手」次级菜单的开合；跟主菜单一起关（见 View 的
	// Watch 与 npJump），否则下次打开 ⋮ 会带着上次没关干净的子菜单。
	npSingerOpen *ui.Signal[bool]
	// lyricDelay 是按歌曲记录的歌词延迟（毫秒，正=歌词延后），独立 JSON 落盘。
	lyricDelay lyricDelayState
	// npQInfo 是音质胶囊浮窗的流参数探测缓存（后台探测、回填重绘）。
	npQInfo qinfoProbe
	// commentWin 是当前打开的评论浮窗（同一时刻只开一个）；commentCount
	// 按曲目缓存评论总数（正在播放页右上角的角标）；origin 记下当前曲目
	// 是从哪个页面起播的（评论浮窗顶部的「播放来源」）。见 comments.go。
	commentWin   *mygo.Window
	commentCount commentCountCache
	origin       playOrigin
	// qualTiers 是按曲目缓存的可播档位：切档菜单只列这首歌实际拥有的音质。
	qualTiers    songTierProbe
	seekDragging atomic.Bool
	seekFrac     float32
	// barHover 记指针是否在播放条上（含子控件），驱动进度填充/播放头提亮。
	barHover atomic.Bool
	// barRepaint repaints the player bar without rebuilding the view, for
	// the seek preview a drag shows while the pressed node must stay.
	barRepaint          func()
	probedMid           string
	lastLyricLine       int
	lastInterludeOK     bool
	lastInterludeAnchor int
	// interludeShift 记着当前间奏点行的「下移一行」动画从哪一刻开始，
	// 由 ensureInterludeShift/interludeShiftFactor 推进（见 lyricinterlude.go）。
	interludeShift interludeShiftState

	// dark 是本帧的明暗外观（buildTheme 每帧刷新）。取色 goroutine 要读它，
	// 所以走原子量而不是裸 bool。
	dark atomic.Bool

	// enter 是路由页错峰入场的时钟；pos 把低频采样位置外推成每帧连续值；
	// karaBuf 是逐字进度的复用缓冲。歌词 spans 不能跨行复用：列表的绘制
	// 回调到帧末才执行，后建的行会覆盖先建行的缓冲区。
	enter enterState
	// enterUntil 是本轮路由入场的最后时刻：paintTick 只要还在它之前就继续
	// 推进 paintSig（入场是绘制期的，不重建视图）。
	enterUntil time.Time
	pos        posSmoother
	karaBuf    []float32

	// npBlurKey/npBlurAt 是正在播放页模糊底图的换曲淡入时钟。
	npBlurKey string
	npBlurAt  time.Time

	// 正在播放页封面的换曲蒙版。npCoverKey 是当前曲目；npCoverShown 是
	// 上一帧显示的封面，换曲时留作旧底；npCoverWipeDir 为 +1（下一首：
	// 左下 → 右上）或 -1（上一首：右上 → 左下），0 表示不播；wipeAt 是
	// 新封面就绪后开始擦入的时刻（零值 = 等图）。
	npCoverKey     string
	npCoverShown   *ui.Bitmap
	npCoverPrev    *ui.Bitmap
	npCoverWipeDir int
	npCoverWipeAt  time.Time

	// 封套投影的播放/暂停过渡。npLiftGoal 是目标强度（1 悬浮 / 0 平贴），
	// npLiftAt 非零时表示正从 npLiftFrom 过渡到它；和页面其它动效一样走
	// 绘制期，由 paintTick 推进，不重建视图。npLiftReady 表示页面这次已经
	// 建过：刚打开时直接落位，不补播过渡。
	npLiftGoal  float32
	npLiftFrom  float32
	npLiftAt    time.Time
	npLiftReady bool

	// 换曲时标题/歌手与播放条封面的横向滑动。npSwap 管正在播放页的
	// 歌名与专辑/歌手，barSwap 管播放条的封面与歌名；两者共用同一段
	// 绘制期进度曲线（见 songswap.go），但各自记住上一首的内容。
	npSwap  songSwap
	barSwap songSwap

	// barCoverShown 是播放条封面上一帧实际显示的图：换曲时留作旧层，
	// 新封面从另一侧滑入。npLiveK 不为 0 时（页面开合/展开中）不做
	// 滑动——那时这张封面正在飞去大封面，只画当前曲目。
	barCoverShown *ui.Bitmap

	// splashAt/splashDone 是启动画面的时钟：Attach 时起算，淡出结束置
	// Done，此后不再建层。splashAt 零值（测试直构 App）= 不播，见 splash.go。
	splashAt   time.Time
	splashDone bool
	// splashWarmed 表示主界面已经在启动画面背后建过一次（见 splashWarmDelay）；
	// splashFadeAt 是淡出的起算时刻（零值 = 还没开始），splashWarmTimer /
	// splashFadeTimer 是还没到点的暖场与淡出定时器。它们把冷启动的整页构建
	// 和淡出错开，见 viewBody。
	splashWarmed    bool
	splashFadeAt    time.Time
	splashWarmTimer func()
	splashFadeTimer func()

	npList    listState // 正在播放页歌词列表
	queueList listState // 播放队列列表
	// frame bumps on every invalidation and every frame: the whole view is
	// one Dynamic reading it, so that the app's plain Go state drives
	// elements as the immediate-mode view did.
	frame *ui.Signal[int]
	// lyricFrame 只唤醒正在播放页歌词列那个局部 ui.Dynamic：换行高亮、间奏
	// 点、跟随落定只重挂歌词子树，不碰根 frame，锚在左栏/播放条上的 ⋮ 菜单、
	// 音质浮窗与走带控制条因此保持原节点（不闪、按压与点击不丢）。根重建仍
	// 在浮层开着时压后，关掉后由 flushLyricPending 补一次。
	lyricFrame     *ui.Signal[int]
	dirty          atomic.Bool
	frameAsked     atomic.Bool
	hold           atomic.Bool
	holdAt         atomic.Int64 // 最近一次按住时刻（unix nano）：丢 release 时让守卫自动过期
	heldInvalidate atomic.Bool
	// heldRetryMu/heldRetryStop 保护压后重建的唯一一支单次重试定时器
	// （见 armHeldRetry）：重复 invalidation 共用同一支，不叠定时器风暴。
	heldRetryMu   sync.Mutex
	heldRetryStop func()
	// barDrag：指针正在拖某条滚动条的滑块。拖动期间引擎把偏移写在滚动
	// 容器自己的节点上，而视图重建会把那个节点换掉——拖动随之被打断
	// （表现就是「滚动条拖起来卡手」：封面一张张加载完就重建一次，拖一次
	// 断一次）。所以拖动期间与按住一样把 invalidate 压后到松手。
	barDrag    atomic.Bool
	barHookSet bool
	// deferred marks an invalidation that came while a drawn drop-down was
	// open: rebuilding then would remake the pop-up under the pointer, and
	// the press choosing an option would go to a node that is gone.
	deferred atomic.Bool
	// lyricPending marks a lyric-driven rebuild (line highlight, follow
	// settle, scroll-pause expiry) that was held back because a popover
	// anchored to the player bar or the now-playing page was open: the
	// rebuild would tear that popover down and make it again under the
	// pointer. It is applied when the popover closes (see flushLyricPending).
	lyricPending atomic.Bool
	// asyncPending marks a background backfill (cover, blurred backdrop,
	// tint, comment count) held back for the same reason; a popover's own
	// data goes through invalidateOverlayData and is not held back.
	asyncPending atomic.Bool
	// dialogPending 记下一次因「带输入框的模态对话框开着」而压后的整页重建：
	// 重建会换掉对话框里的 TextInput 元素，正在进行的输入法组合随之被重置。
	// 对话框全部关掉后由 flushDialogPending 补一次（见 rebuildOnView）。
	dialogPending atomic.Bool
	// searchInput 是顶栏搜索浮窗里当前存活的 SearchField 元素引用；它与页内列表
	// 搜索框 songInput 共用同一套组字守卫（见 composingInput / blockComposing）。
	searchInput atomic.Pointer[ui.TextInputElement]
	// lyricDeferred 记下一次只重挂歌词子树的请求被按住 / 拖滚动条 / 下拉框
	// 压后：那一刻重挂会把正在按的歌词行换掉、松手点击落空，等手势结束后的
	// 下一拍只 bump lyricFrame 补上（不走根重建，免得又换掉刚松手的行）。
	lyricDeferred atomic.Bool
	// listTopMu/listTopPending/listTopPendingOK 压下被按住 / 拖滚动条挡住的
	// 「浮钮是否在顶部」布尔翻转：等手势结束后下一拍只写布尔信号刷新浮钮，
	// 同样不走根重建，免得松手点击被换树吃掉。
	listTopMu        sync.Mutex
	listTopPending   *deferredBoolSignal
	listTopPendingOK atomic.Bool
	// playhead is the playback position shown by bindings (the bar's time
	// labels): the 200 ms tick updates it and repaints, without rebuilding
	// the whole view, which would take tooltips, hovers and presses with it.
	playhead *ui.Signal[float64]
	// lastClickKey/lastClickAt detect a double click on the same row across
	// view rebuilds: the engine pairs clicks by element, and a rebuild
	// between them would otherwise make every click the first of a pair.
	lastClickKey   string
	lastClickAt    time.Time
	lastActivateAt time.Time
	// selectOpens are the open signals of the drawn drop-downs, by key, kept
	// for the life of the app: a select made anew with the same signal opens
	// where it was, instead of closing and losing the pointer.
	// testMu serializes state filled by goroutines with the frames a
	// Tester drives: a window has one main thread, a Tester has none.
	testMu sync.Mutex
	// viewCtx 是 View 所在窗口的上下文；后台封面回调在无窗口的 Tester 里要
	// 用它的 Post 排回下一帧（见 coverRedrawAsync）。窗口里走 Win.Update。
	viewCtx       atomic.Pointer[ui.Context]
	selectMu      sync.Mutex
	selectOpens   map[string]*ui.Signal[bool]
	selectSeen    map[string]int
	buildSeq      int
	volSig        *ui.Signal[float64]
	lyricScaleSig *ui.Signal[float64]
	reproCloseAt  time.Time
	// The queue panes ride these paint-time values: AnimateTo follows the
	// open signals and the engine repaints only the pane as it moves, so a
	// slide no longer rebuilds the whole now-playing page 60 times a second.
	npQueueSig    *ui.Signal[bool]
	npQueueFade   *ui.Animated
	npQueueAppear *ui.Animated
	npQueueSlide  *ui.Animated
	queueFade     *ui.Animated
	queueSlide    *ui.Animated

	// 正在播放页整页的开合是绘制期的：元素级的 Enter/Exit 永远播不出来
	// （视图每帧重建，父节点每次都是新的，引擎判定「不是出现在已有的父元素
	// 里」）。进度由 npStep 按帧时钟推进，写进 npKSig——只有 LiveOpacity /
	// LivePose 的小绑定读它，所以整页动画期间视图不重建（每帧重建整个
	// 正在播放页就是「打开时掉帧」的来源）。
	npProg     progress
	npK        float32 // 最近一帧的展开进度：视图体用它决定页面要不要留在树上
	npKSig     *ui.Signal[float32]
	npStepping bool
	// npDirty 是动画期间被压后的重建：封面/模糊底/取色/评论数这类异步数据
	// 在开合途中到达时不立刻重建整页，等动画落定后再统一重建一次。
	npDirty atomic.Bool
	// npAnimating 是页面开合或标题滑入正在跑（原子量：异步回填也会读它）。
	npAnimating atomic.Bool
	// npRemovePending 表示已经为「动画落定后的那次重建」排了帧。
	npRemovePending bool

	// 播放条 ⇄ 正在播放页的「共享元素」几何：打开时只有封面从播放条的
	// 位置放大上移到页面里，关闭时原路退回；评论/喜欢/更多与关闭键则落到
	// 播放条最左侧。这些矩形都在上一帧布局后量得，绘制期只读（见 barCoverPose
	// 等），因此动画期间整页不重建。
	barCoverRect  ui.Rect
	barLoveRect   ui.Rect
	barLikeSlot   ui.Rect
	npCoverTarget ui.Rect
	// npTextAt 是页面标题/歌手入场动画的起算时刻：封面落定后才开始，
	// 播放条自己的歌名/歌手则等封面完全收回后再出现。
	npTextAt time.Time

	// 首页右侧快捷跳转的展开态：navShown 是普通字段（视图与测试读它），
	// navProg/navKSig 是淡入 + 右滑的进度，navTimer 是已排过的到期检查。
	navProg     progress
	navK        float32
	navKSig     *ui.Signal[float32]
	navStepping bool
	navTimer    bool
	// scrollStepping：跳转的平滑滚动正在逐帧推进（见 homeScrollStep）。
	scrollStepping bool

	// 歌词跟随：npScroll 接管列表偏移，换行时按 lyricfollow.go 的曲线缓动
	// 滚到下一句，而不是瞬间跳位。npListRect/npShown 是上一帧的列表视口与
	// 实际偏移，和 LayoutBounds 同口径，用来算居中目标。
	npScroll    *ui.ScrollState
	npListRect  ui.Rect
	npWinH      float32 // 上次量几何时的窗口高度
	npCoverRect ui.Rect // 上一帧封面的 LayoutBounds：歌词对齐到它的正中
	npShown     float32 // npRowRect 这份几何对应的列表偏移
	npPassOff   float32 // 本趟 build 开始时 npScroll.Y（即上一次布局的偏移）
	npRowLine   int     // npRowRect 是哪一句的行号
	npRowRect   ui.Rect // 上一次算目标时当前句的 LayoutBounds
	npFollow    lyricFollow
	// invalidateN 统计应用自己发起的重建请求（Tester 的每帧重建不计）：
	// 排查「帧率不高」时用它看是哪条动画还在整页重建。
	invalidateN atomic.Int64
	// tickSyncPending / tickLyricPending 是 Tester 无窗口模式下心跳记下的
	// 待办：ticker goroutine 只置标记，OnFrame 在测试驱动的那一帧上应用，
	// 避免从心跳协程直接写 reactive 信号或 bump frame。
	tickSyncPending  atomic.Bool
	tickLyricPending atomic.Bool
	// winW/winH/winSeen 是上次看到的窗口内容尺寸：尺寸一变就要重建视图
	// （见 View 里的窗口订阅），页面里按窗口算的几何才会跟着变。
	winW, winH float32
	winSeen    bool
	// frameLoopOff 仅测试用：把 Tester 变成「窗口口径」——不每帧重建，
	// 用来验证窗口尺寸变化时应用自己会重建。
	frameLoopOff bool
	// npFollowStepping：跟随动画的帧链正在跑（见 npFollowStep）。它只往
	// npScroll 写偏移、不重建视图，所以与 npStepping 各管各的。
	npFollowStepping bool
	// npFollowSettle：动画已写完最后一个偏移，等布局把它夹好之后把「见过
	// 的偏移」对齐一次（见 npFollowStep），免得夹回来的差值被当成用户滚动。
	npFollowSettle bool
	// npFollowPause 是用户滚过歌词列表后的静默截止时间：在它之前换行不
	// 自动把列表拽回当前句，好让用户找歌词、点歌词。见 lyricfollow.go。
	npFollowPause time.Time
	// npFollowPauseWall 是同一个静默期的墙钟副本。测试用 time.Now 检查
	// 「刚滚过就暂停」，而 Tester 的 c.Now 是一个假时钟；两个都记，
	// 静默期在任一截止时间到达后一起解除。
	npFollowPauseWall time.Time
	// npPauseWake 是已经为哪个静默截止时间排过到期唤醒，避免每帧重复排。
	npPauseWake time.Time
	// npScrollSeen 是上一帧结束时列表的偏移，用来认出帧与帧之间由用户
	// （滚轮、拖动滚动条）造成的位移；npScrollAbsorb 是「下一帧的偏移
	// 是我们自己滚的」，不计为用户滚动。
	npScrollSeen     float32
	npScrollMaxSeen  float32 // 记下 npScrollSeen 时的可滚上限 MaxY，用来认出布局钳位
	npScrollSeenOK   bool
	npScrollAbsorb   bool
	npScrollAbsorbAt time.Time
	npWrote          bool // 上一帧的偏移是跟随动画写的
	// npResume/npSnapAt：静默期结束、当前句又不在已建的行里时，列表只能
	// 瞬间跳过去；npSnapAt 让这一跳淡入，而不是硬切。
	npResume bool
	npSnapAt time.Time
	// paintSig 是只重绘帧链的节拍：paintTick 每帧加一，绘制期动画
	// （LiveOpacity 的绑定）读它才重算，视图不重建。paintTicking 是帧链
	// 在跑的标记。
	paintSig     *ui.Signal[int]
	paintTicking bool
	// stickyActive 是当前路由页的吸顶形变状态：滚动目标变化时启动
	// paintTick，按帧推进弹簧；落定后停止排帧。
	stickyActive *stickyMorph
	// songView 是当前路由页的列表内搜索/排序状态（有控件的五个页面在
	// stickyDockLayer 里登记；每次整页重建先置空，没有控件的页面保持空）。
	// 整页重建的守卫要问它的输入框是否正在组字（见 blockComposing）。
	songView atomic.Pointer[songViewFilter]
	// songInput 是当前页搜索控件里建的 TextInput 元素：整页重建会换掉
	// 节点，组字期间若重建就会把预编辑文本清掉（见 blockComposing）。
	songInput atomic.Pointer[ui.TextInputElement]
	// composingPending 表示有一次整页重建因搜索框正在组字被压后；
	// composingRetryStop/composingSince 是唯一的重查定时器与压后起点
	// （组字最长压后 composingHoldMax，到点无条件放行）。
	composingPending   atomic.Bool
	composingMu        sync.Mutex
	composingRetryStop func()
	composingSince     time.Time
	// coverSig bumps when a displayed cover lands: coverImage/avatarImage
	// follow it and repaint only the picture, so loading covers never remake
	// the view that shows them. coverAsked coalesces a burst of downloads
	// into one repaint pass.
	coverSig   *ui.Signal[int]
	coverAsked atomic.Bool
	// npLyricHover：指针正停在歌词列表上。只用来撤销非当前句的模糊（方便
	// 阅读）；不暂停换行自动跟随——跟随只在用户自行滚动后的静默期暂停。
	// 见 lyricfollow.go。
	npLyricHover bool
	// npDragHover：指针正停在正在播放页顶部的窗口拖拽层上（且没落在它上面
	// 的标签/关闭键等控件）。根 ObserveInput 在按下时据此跳过 setHold：
	// DragWindow 只带 flagDragWindow，引擎不会为它记录 pressed，也不派发
	// release；若把它当成「按住节点」占用整树，拖动期间歌词换行/跟随会被
	// 一直压后，松手才整段补上，甚至会因丢 release 卡住 10 秒。见
	// nowPlaying 的拖拽层与 mainView 的 ObserveInput。
	npDragHover bool
	// npLyricHoverSig 是 npLyricHover 的信号镜像：歌词行的模糊量是响应式
	// 样式，订阅它。悬停进出因此只重算这些行的样式，不重建整棵视图——重建
	// 会换掉指针下面的节点，tooltip 与悬停底色跟着闪一次（见 lyricHover）。
	npLyricHoverSig *ui.Signal[bool]
	// npSongKey 是歌词跟随所属的曲目（Mid）。换曲时清掉上一首的偏移与
	// 动画，新歌从第一句重新开始。
	npSongKey string

	// marquee 记着走带控制条与正在播放页那几行歌名/歌手/专辑的滚动时钟
	// （见 marquee.go）：视图每帧重建，滚动相位必须跨重建保持，否则每来
	// 一次重建文字就跳回行首。
	marquee marqueeState

	// media 是系统媒体控制中心会话（Linux MPRIS / Windows SMTC），
	// 在 New 建立会话，Attach 时补窗口句柄，Close 时注销。
	media smedia.Controller
	// mediaPosSec 是上次经播放心跳同步给媒体中心的整秒位置。MPRIS 的
	// Position 查询时现算，但快照需要一个定期刷新的锚点：播放心跳每秒
	// 最多回写一次，把引擎的真实位置校正回来（缓冲、时钟漂移都靠它）。
	mediaPosSec int
	// hotkeys 是快捷键运行态：全局注册（mygo.GlobalShortcut）与窗口内
	// 轮询（ui.Context.Shortcut）共用一套动作，见 hotkeys.go。
	// 零值可用：测试直构 App 不碰注册面。
	hotkeys hotkeyState
	// 托盘与应用级资源。Close 幂等：OnQuit 与 main 的 defer 都会走一次。
	tray                *mygo.Tray
	trayRoot            *mygo.Menu
	trayItems           *trayMenu
	traySig             string
	trayClicks          trayClickTracker
	trayThemeOff        func()
	trayDesktopWatchOff func()
	trayDesktopMu       sync.Mutex
	trayDesktopIsDark   bool
	trayDesktopKnown    bool
	trayIconMu          sync.Mutex
	trayIconFor         trayIconStyle
	trayIconDone        bool
	sleep               *sleepBlocker
	quitStarted         atomic.Bool
	closeOnce           sync.Once

	// 各页面的数据态（历史上往返保留数据本身）
	home              homeState
	cloud             cloudState
	liked             songListState
	history           songListState
	favLists          favListsState
	followSingers     followSingersState
	followCache       singerFollowCache
	unfollowDlg       singerUnfollowDialogState
	daily             songListState
	guess             guessState
	playlistEditState playlistEditState
	playlist          map[int64]*playlistState
	playlistRec       []int64
	search            searchState
	searchHint        searchHintState
	login             loginState
	profile           profileState
	settings          settingsState
	singers           map[string]*singerState // 歌手页（按 mid 缓存）
	singerRec         []string
	albums            map[string]*albumState // 专辑页（按 mid 缓存）
	albumRec          []string
	toplists          map[int64]*toplistState // 排行榜页（按 top id 缓存）
	toplistRec        []int64

	// cloudCoverFresh 记下刚导入封面的网盘条目（key → true）。库列表
	// 重新拉取前，当前播放曲目也要立刻改用新封面。
	cloudCoverFresh sync.Map

	// apiSlots 限制 UI 侧同时进行的 HTTP 请求，避免快速浏览时多个大响应
	// 同时驻留。请求本身仍由各页面后台 goroutine 发起。
	apiOnce  sync.Once
	apiSlots chan struct{}

	// cacheSeed 是本地缓存前端半种（见 localcache.go），首次用到时生成。
	cacheSeedOnce sync.Once
	cacheSeed     string

	// wasLoggedIn 记录上一次通知时的登录态，用来识别「登录/登出」这一跳变
	wasLoggedIn bool
}

// New 组装应用（后端已由 main 启动；v 为凭证加密存储，可 nil；version 为
// 当前构建版本，用于更新比较）。
func New(base string, store *conf.Store, v *vault.Vault, version string) *App {
	api := backend.NewClient(base)
	a := &App{
		API:              api,
		Conf:             store,
		Version:          version,
		sleep:            newSystemSleepBlocker(),
		Router:           newAppRouter("/"),
		Covers:           NewCoverCache(),
		queueOpen:        ui.NewSignal(store.Bool("Window.QueueOpen", false)),
		npOpen:           ui.NewSignal(false),
		searchOpen:       ui.NewSignal(false),
		profileOpen:      ui.NewSignal(false),
		searchDraft:      ui.NewSignal(""),
		volOpen:          ui.NewSignal(false),
		qualityOpen:      ui.NewSignal(false),
		npMoreOpen:       ui.NewSignal(false),
		npQInfoOpen:      ui.NewSignal(false),
		npSingerOpen:     ui.NewSignal(false),
		queueJumpPending: store.Bool("Window.QueueOpen", false),
		playlist:         map[int64]*playlistState{},
		lastLyricLine:    -2,
		frame:            ui.NewSignal(0),
		npScroll:         ui.NewScrollState(),
		playhead:         ui.NewSignal(0.0),
		selectOpens:      map[string]*ui.Signal[bool]{},
		selectSeen:       map[string]int{},
	}
	pl := player.New(newAPIAdapter(api, a.localCacheSeed), a.newPlaybackEngine(), store)
	a.PL = pl
	pl.OnTick(a.onTick)
	// 缓存上限只存在内嵌后端的内存里，启动后按用户设置重推一次。
	a.applyLocalCacheLimit()
	// Wayland 会话下全局快捷键经 XDG GlobalShortcuts 门户由桌面代持，
	// 设置页不再展示这一列（见 hotkeys.go）。
	a.hotkeys.wayland = waylandSession()
	a.initMedia()
	a.initUpdate()
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitStarted.Store(true) })
	pl.OnNotify(func() {
		// player 的 OnNotify 可能来自任意 goroutine：所有普通 Go 字段的
		// 读取/重置和重建都切到视图线程（窗口走 Win.Update，Tester 用 testMu），
		// 避免与正在画的那一帧并发改 favLists/profile/cloud/login 造成撕裂读。
		if diagEnabled {
			diagNoteNotify()
		}
		a.update(func() {
			// 登录态变化时，收藏的歌单与个人中心都依赖登录态，缓存要作废重来。
			// 尤其后者：换账号后若还挂着上一位账号的档位和到期时间，等于把别人的
			// 会员信息展示在你面前。（player 不知道 appui 的页面状态，所以在 App 层做。）
			if a.PL.LoggedIn() != a.wasLoggedIn {
				a.wasLoggedIn = a.PL.LoggedIn()
				a.favLists = favListsState{}
				// 关注歌手缓存同样按账号隔离：换账号/登出后不能显示上一位的关注集合。
				a.followCache = singerFollowCache{}
				a.followSingers = followSingersState{}
				if a.unfollowDlg.open != nil {
					a.unfollowDlg.open.Set(false)
				}
				a.profile = profileState{}
				// 网盘条目按 QQ 账号隔离，换账号/登出都要重拉。
				a.cloud = cloudState{}
				// 登录页的「登录成功」文案、快速登录账号与二维码都属于上一次
				// 登录：不整块作废，退出后再进登录页会顶着上一轮的「登录成功」。
				a.resetLogin()
			}
			a.syncSleep()
			a.syncMedia()
			// 当前歌变化时后台取色（不在视图体里探测：视图体只读状态）。
			if cur, ok := a.PL.Current(); ok && cur.Mid != a.probedMid {
				a.probedMid = cur.Mid
				a.probeCover(a.songCoverURL(cur, 300))
			}
		})
		a.syncTray()
	})
	return a
}

// Close 应用退出时释放睡眠禁止并终止音频引擎。幂等，可同时挂 OnQuit 与 defer。
func (a *App) Close() {
	a.closeOnce.Do(func() {
		a.quitStarted.Store(true)
		if a.media != nil {
			a.media.Close()
		}
		a.closeHotkeys()
		a.sleep.close()
		if a.commentWin != nil {
			a.commentWin.Close()
			a.commentWin = nil
		}
		a.PL.Close()
		if a.Covers != nil {
			a.Covers.Close()
		}
		if a.trayThemeOff != nil {
			a.trayThemeOff()
			a.trayThemeOff = nil
		}
		if a.trayDesktopWatchOff != nil {
			a.trayDesktopWatchOff()
			a.trayDesktopWatchOff = nil
		}
		a.trayIconMu.Lock()
		tray := a.tray
		a.tray = nil
		a.trayIconMu.Unlock()
		if tray != nil {
			tray.Destroy()
		}
	})
}

const uiRequestLimit = 6

// withAPILimit 在 UI 侧 HTTP 调用外加一个全局并发闸门，限制响应解析和
// 临时对象同时占用的内存。闸门初始化是幂等的，测试中直接构造 App 也可用。
func (a *App) withAPILimit(fn func()) {
	a.apiOnce.Do(func() { a.apiSlots = make(chan struct{}, uiRequestLimit) })
	a.apiSlots <- struct{}{}
	defer func() { <-a.apiSlots }()
	fn()
}

// syncSleep 只在「设置开启 + 音频引擎实际出声」时持有系统睡眠禁止。
// 暂停、停止、载入中和关闭开关都会立即释放。
func (a *App) syncSleep() {
	want := a.Conf != nil && a.Conf.Bool(sleepInhibitKey, true) && a.PL.PlayingAudio()
	a.sleep.set(want)
}

// Attach 绑定窗口：接上重绘通知、启动播放器与登录态刷新、跑自检钩子。
func (a *App) Attach(win *mygo.Window) {
	a.Win = win
	a.startFreezeWatchdog()
	// 首帧前窗口已经存在；先按配置铺底色，避免深色模式下等首帧时闪
	// 一下白底。MyGo 的首帧随后覆盖，设置页切主题时会再次同步。
	a.ApplyWindowBackground()
	// 系统标题栏/Alt+F4 走 OnClose，与自绘关闭按钮共用「关闭窗口行为」设置。
	// 真正退出时 OnBeforeQuit 已置 quitStarted，放行原生关闭流程。
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.quitStarted.Load() {
			return
		}
		e.PreventDefault()
		a.closeWindow()
	})
	// 启动画面从窗口就绪起算（与帧时钟同为 wall clock，首帧即 0.00s）。
	a.splashAt = time.Now()
	// The window's view may have run before Attach, when splashAt was zero:
	// rebuild now so the splash layer exists and its clock starts.
	a.invalidate()
	a.PL.Boot()
	if cur, ok := a.PL.Current(); ok && cur.Mid != a.probedMid {
		a.probedMid = cur.Mid
		a.probeCover(a.songCoverURL(cur, 300))
	}
	a.PL.RefreshUser()
	// 启动画面还盖着时就把首页数据拉起来：撤层后直接是内容，而不是先露出
	// 一屏 spinner 再等一轮网络。首页是默认路由，其他页面由各自视图首次
	// 构建时拉取。
	if a.API != nil {
		a.ensureHome()
	}
	a.setupTray()
	// 全局快捷键必须等应用就绪才能注册（MyGo 在 App.Run 之前会直接 panic），
	// Attach 正好在 WhenReady 之后。
	a.syncHotkeys()
	// SMTC 需要窗口句柄；MPRIS 忽略此调用。
	if a.media != nil {
		a.media.AttachWindow(win.NativeHandle())
	}
	a.maybeSelfCheck()
}

// ApplyWindowBackground 让原生窗口的启动底色跟上配置的明暗。
func (a *App) ApplyWindowBackground() error {
	if a.Win == nil || a.Conf == nil {
		return nil
	}
	return a.Win.SetBackgroundColor(WindowBackground(a.Conf))
}

// WindowBackground 返回启动首帧前的窗口底色：强制浅/深色按对应的主题
// 变体，跟随系统时交给 MyGo 的 light-dark（两侧都用用户选定的变体）。
func WindowBackground(store *conf.Store) string {
	light := colorHex(paletteFor(store, false).bg)
	dark := colorHex(paletteFor(store, true).bg)
	mode := themeSystem
	if store != nil {
		mode = themeMode(store.String("Style.Theme", themeSystem))
	}
	switch mode {
	case themeLight:
		return light
	case themeDark:
		return dark
	default:
		return "light-dark(" + light + ", " + dark + ")"
	}
}

func (a *App) initSignals() {
	if a.frame == nil {
		a.frame = ui.NewSignal(0)
	}
	if a.lyricFrame == nil {
		a.lyricFrame = ui.NewSignal(0)
	}
	if a.npOpen == nil {
		a.npOpen = ui.NewSignal(false)
	}
	if a.queueOpen == nil {
		v := false
		if a.Conf != nil {
			v = a.Conf.Bool("Window.QueueOpen", false)
		}
		a.queueOpen = ui.NewSignal(v)
	}
	if a.searchOpen == nil {
		a.searchOpen = ui.NewSignal(false)
	}
	if a.profileOpen == nil {
		a.profileOpen = ui.NewSignal(false)
	}
	if a.searchDraft == nil {
		a.searchDraft = ui.NewSignal("")
	}
	if a.volOpen == nil {
		a.volOpen = ui.NewSignal(false)
	}
	if a.qualityOpen == nil {
		a.qualityOpen = ui.NewSignal(false)
	}
	if a.npMoreOpen == nil {
		a.npMoreOpen = ui.NewSignal(false)
	}
	if a.npQInfoOpen == nil {
		a.npQInfoOpen = ui.NewSignal(false)
	}
	if a.npSingerOpen == nil {
		a.npSingerOpen = ui.NewSignal(false)
	}
	if a.npScroll == nil {
		a.npScroll = ui.NewScrollState()
	}
	if a.playhead == nil {
		a.playhead = ui.NewSignal(0.0)
	}
	if a.selectOpens == nil {
		a.selectOpens = map[string]*ui.Signal[bool]{}
	}
	if a.selectSeen == nil {
		a.selectSeen = map[string]int{}
	}
	if a.npQueueSig == nil {
		a.npQueueSig = ui.NewSignal(a.npQueue).OwnedWrite()
	}
	if a.npKSig == nil {
		a.npKSig = ui.NewSignal(float32(0))
	}
	if a.paintSig == nil {
		// 绘制期动画的节拍（模糊底/封面擦入/标题入场）：先建好，标题的
		// Live 绑定才能在挂载时就订阅到它。
		a.paintSig = ui.NewSignal(0)
	}
	if a.coverSig == nil {
		a.coverSig = ui.NewSignal(0)
	}
	if a.npLyricHoverSig == nil {
		a.npLyricHoverSig = ui.NewSignal(a.npLyricHover)
	}
	if a.navKSig == nil {
		a.navKSig = ui.NewSignal(float32(0))
	}
	if a.lyricScaleSig == nil {
		// 歌词字号缩放的信号镜像（配置里存的是百分数）：⋮ 菜单的步进器写它，
		// 歌词列的局部 Dynamic 订阅它（见 npLyricPane）。
		v := 1.0
		if a.Conf != nil {
			v = a.Conf.Float("Style.LyricScale", 100) / 100
		}
		a.lyricScaleSig = ui.NewSignal(v)
	}
	// 设置页与搜索页的标签信号必须在这里就建好，不能等页面自己懒建：
	// 根 ui.Dynamic 只在自己的顶层读它们（见 View），而页面正文是经
	// Router.View 的 Untrack 边界建的——页面里第一次懒建信号时，根 Dynamic
	// 那一轮已经跑完、订阅不到它。冷启动后第一次进设置页时，标签点击只写
	// 信号、内容不换（要等下一次别的重建才碰巧订阅上），用户看到的就是
	// 「刚启动时设置页的标签点不动」。
	a.settings.tabSig()
	a.search.tabSig()
	// 模态输入框对话框的开合信号也在此建好（生命周期内不换实例）：
	// Watch 要一直订阅到它们，open 也不能因为重建被换成新信号。
	a.playlistEdit()
	a.cloud.editOpen()
}

// setNPQueue switches the now-playing page's right pane and mirrors the
// choice to the signal the pane animations follow. It is for handlers: a
// signal written while the view is made would wake that view again.
func (a *App) setNPQueue(v bool) {
	if a.npQueueSig != nil {
		a.npQueueSig.Set(v)
	}
	a.npQueue = v
}

// syncVolumeSignal keeps the volume signal in step with the player when
// something else changed it (mute, hotkeys, the system media center, another
// window). It runs from the player's tick, on the window thread.
func (a *App) syncVolumeSignal() {
	if a.volSig == nil {
		return
	}
	a.volSig.Set(a.PL.Volume())
}

// syncRadioQueue closes the queue dock once radio takes the player: radio has
// no editable queue. It runs from the player's tick, on the window thread,
// rather than from the view body, where writing a signal is not allowed.
func (a *App) syncRadioQueue() {
	if a.queueOpen == nil || !a.queueOpen.Peek() || !a.PL.RadioActive() {
		return
	}
	a.queueOpen.Set(false)
	if a.Conf != nil {
		a.Conf.Set("Window.QueueOpen", false)
	}
}

// selectOpen returns the kept open signal of the drawn drop-down named key.
func (a *App) selectOpen(key string) *ui.Signal[bool] {
	a.selectMu.Lock()
	defer a.selectMu.Unlock()
	if a.selectOpens == nil {
		a.selectOpens = map[string]*ui.Signal[bool]{}
	}
	if a.selectSeen == nil {
		a.selectSeen = map[string]int{}
	}
	a.selectSeen[key] = a.buildSeq
	if sig := a.selectOpens[key]; sig != nil {
		return sig
	}
	sig := ui.NewSignal(false)
	a.selectOpens[key] = sig
	return sig
}

// drawnMenuOpen reports whether a drawn drop-down is open, as SelectOpen's.
// Peek reads the signals without subscribing the caller.
func (a *App) drawnMenuOpen() bool {
	a.selectMu.Lock()
	defer a.selectMu.Unlock()
	for key, sig := range a.selectOpens {
		// Only a select still made in the last view counts: one whose page
		// was left while its options were open must not defer every rebuild
		// for the rest of the session.
		if a.selectSeen[key] == a.buildSeq && sig.Peek() {
			return true
		}
	}
	return false
}

// watchSelectClose applies an invalidation that was deferred while open was
// true once it closes (see invalidate). The effect is remade with the view,
// which is fine: it reads the kept open signal, so it subscribes again.
func (a *App) watchSelectClose(open *ui.Signal[bool]) {
	ui.Effect(func() {
		if open.Get() {
			return
		}
		if !a.drawnMenuOpen() {
			a.scheduleLyricDeferredFlush()
			a.scheduleListTopFlush()
			if a.deferred.Swap(false) {
				a.invalidate()
			}
		}
	})
}

// rootSignalState 是根 Dynamic 需要感知、但又必须经过压后守卫的 UI 开关
// 集合。根 Dynamic 不再直接订阅它们（那会绕过 hold/拖动/浮层守卫），而是
// 由一个 Watch 观察变化后走 signalChangedOnView 的统一守卫。
type rootSignalState struct {
	npOpen, searchOpen, profileOpen, queueOpen, volOpen, qualityOpen, npMoreOpen, npQInfoOpen bool
	settingsTab, searchTab                                                                    int
}

func (a *App) rootSignals() rootSignalState {
	st := rootSignalState{
		npOpen:      a.npOpen.Get(),
		searchOpen:  a.searchOpen.Get(),
		profileOpen: a.profileOpen.Get(),
		queueOpen:   a.queueOpen.Get(),
		volOpen:     a.volOpen.Get(),
		qualityOpen: a.qualityOpen.Get(),
		npMoreOpen:  a.npMoreOpen.Get(),
		npQInfoOpen: a.npQInfoOpen.Get(),
		settingsTab: -1,
		searchTab:   -1,
	}
	if a.settings.tab != nil {
		st.settingsTab = a.settings.tab.Get()
	}
	if a.search.tab != nil {
		st.searchTab = a.search.tab.Get()
	}
	return st
}

// signalChangedOnView 是根开关信号变化时的重建入口：与 invalidateOnView
// 同一套「按住/拖动滚动条/下拉框」压后守卫，用户点开或关闭面板不会被
// 后台回填抢走；等松手/关菜单后通过 heldInvalidate/deferred 补一次。
func (a *App) signalChangedOnView() {
	if a.frame == nil {
		return
	}
	a.dirty.Store(true)
	if a.blockPressOrMenu() {
		return
	}
	a.rebuildOnView()
}

// View 是窗口根视图，MyGo 1.0 的保留式视图：它只建一次，长期存在的
// 交互状态（打开/关闭的浮层、搜索词、播放位置、队列动画）都是信号，
// 绑定直接跟随信号更新，不必重建整棵树。应用里大量页面状态仍是普通
// Go 字段，由后台加载或处理器修改后调用 invalidate；因此这里再套一个
// 读 frame 信号的 ui.Dynamic：普通字段变化时只让这个区域重新生成，
// 与 1.0 之前“每帧视图”的行为等价。
//
// 高频值刻意不经过这次重建：播放位置走 playhead 绑定，逐字歌词在绘制
// 回调里按 Painter.Now 推进，面板开合走 AnimateTo/Live* 的绘制期动画。
//
// mygo vet 会把经辅助函数读到的信号报成“在视图体里读一次”：它们实际是
// 这个 Dynamic 的订阅，正是整块重建的触发条件，不能改成 Peek/Untrack。
func (a *App) View() {
	a.initSignals()
	c := ui.Current()
	a.viewCtx.Store(c)
	// 窗口尺寸变化。主界面的网格是引擎布局期的 auto-fill Grid，分栏、封面、
	// 虚拟列表也都是弹性布局：缩放窗口时引擎直接重排，不必重建整棵保留树——
	// 拖拽边缘时高频 invalidate 把整页节点销毁重建，正是卡顿/闪烁、点击被抢的
	// 来源。只有正在播放页的封面边长与歌词排版宽度仍是建视图时按窗口算死的，
	// 需要重建一次；invalidate 自己会在按住、拖滚动条、下拉打开时把它压后。
	winSize := c.Size()
	ui.Effect(func() {
		sz := winSize.Get()
		resized := a.winSeen && (sz.Width != a.winW || sz.Height != a.winH)
		a.winW, a.winH, a.winSeen = sz.Width, sz.Height, true
		if resized && a.npOpen != nil && a.npOpen.Peek() {
			a.invalidate()
		}
	})
	// 滚动条拖动的开始/结束由引擎通知（ui.OnBarDrag）：拖动期间不重建视图，
	// 否则滚动容器被换掉，拖动当场结束。钩子是进程级的，只登记一次。
	if !a.barHookSet {
		a.barHookSet = true
		ui.OnBarDrag(a.setBarDrag)
	}
	// A frame clock keeps the immediate-mode behavior the app is written
	// for: every frame rebuilds the Dynamic below. In a Tester, Frame and
	// Advance drive it, so no goroutine writes signals in tests.
	// Queue slides are paint-time: the animations follow the open signals,
	// moving only the panes, and ask for frames only while they move.
	anim := ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}
	a.npQueueFade = ui.AnimateTo(func() float32 {
		if a.npQueueSig.Get() {
			return 0
		}
		return 1
	}, anim)
	a.npQueueAppear = ui.AnimateTo(func() float32 {
		if a.npQueueSig.Get() {
			return 1
		}
		return 0
	}, anim)
	a.npQueueSlide = ui.AnimateTo(func() float32 {
		if a.npQueueSig.Get() {
			return 0
		}
		return 56
	}, anim)
	a.queueFade = ui.AnimateTo(func() float32 {
		if a.queueOpen.Get() {
			return 1
		}
		return 0
	}, anim)
	a.queueSlide = ui.AnimateTo(func() float32 {
		if a.queueOpen.Get() {
			return 0
		}
		return 300
	}, anim)
	// 停靠队列收起后仍留在树上把退场动画播完（见 mainRow）：动画落定时
	// 重建一次，把这个已经淡出、滑到右缘外的面板摘掉。第一次运行是在建
	// 视图时（值本来就落定），跳过，免得开局就多一次重建。
	queueSettleFirst := true
	ui.Watch(func() bool { return a.queueFade.Settled() }, func(settled, prev bool) {
		if queueSettleFirst {
			queueSettleFirst = false
			return
		}
		if settled && !prev && !a.queueOpen.Peek() {
			a.invalidate()
		}
	})
	// 主浮层被点外面或 Escape 关掉时，次级「跳转歌手」菜单没有回调可用：
	// 由 Watch 把开合信号一起收回，下次打开不会自动弹出旧子菜单。
	ui.Watch(func() bool { return a.npMoreOpen.Get() && a.npSingerOpen.Get() }, func(open, _ bool) {
		if !open && a.npSingerOpen.Peek() {
			a.npSingerOpen.Set(false)
		}
	})
	// 浮层开着时歌词换行/跟随落定/后台回填的重建被压后（见 invalidateLyric、
	// invalidateAsyncOnView）：浮层一关就补上，歌词高亮与封面不会永远停旧。
	ui.Watch(a.overlayOpenTracked, func(open, _ bool) {
		if !open {
			a.flushLyricPending()
			a.flushAsyncPending()
		}
	})
	// 模态输入框对话框开着期间压后的整页重建（dialogPending），在最后一个
	// 对话框关掉后补上：歌词高亮、页面回填、面板开关不能一直停在旧状态。
	ui.Watch(a.modalInputDialogOpenTracked, func(open, prev bool) {
		if prev && !open {
			a.flushDialogPending()
		}
	})
	// 搜索草稿变化（上屏、提交搜索）走统一重建入口：syncSearchHints 里已改
	// 用 Peek 不再让根 Dynamic 直接订阅 searchDraft，上屏重建必须受组字守卫管。
	ui.Watch(func() string { return a.searchDraft.Get() }, func(_, _ string) {
		a.invalidate()
	})
	// 浮窗关闭兜底：清理可能指向已退役 SearchField 的引用，清掉组字计时起点，
	// 并补上被压后的重建——守卫同时要求 searchOpen 为真，绝不在关窗后卡死。
	ui.Watch(func() bool { return a.searchOpen.Get() }, func(open, _ bool) {
		if !open {
			a.searchInput.Store(nil)
			a.composingMu.Lock()
			a.composingSince = time.Time{}
			a.composingMu.Unlock()
			a.flushComposingPending()
		}
	})
	// The theme is applied outside the Dynamic below: the view reads the
	// theme, so writing it from inside the view it wakes would wake itself.
	ui.Effect(func() {
		c := ui.Current()
		// Run with each rebuild the view asked for, and when the desktop's
		// appearance or preferences change.
		a.frame.Get()
		_ = c.Preferences()
		a.applyTheme(c)
	})
	ui.OnFrame(func(ui.Frame) bool {
		// A press owns the tree until it is released: the pointer is captured
		// on the node it went down on, and building the view anew would take
		// that node away, so its moves and its release would never reach the
		// handler (a seek that never ends, a click that never clicks).
		if a.hold.Load() || a.seekDragging.Load() || a.barDrag.Load() {
			// The pressed node must stay: repaint the seek preview in place
			// instead of rebuilding the bar from beneath the pointer. A
			// scroll bar's thumb lives on its container's node too, so a
			// rebuild would end the drag.
			if a.seekDragging.Load() && a.barRepaint != nil {
				a.barRepaint()
			}
			return a.Win == nil && !a.frameLoopOff
		}
		// A window is driven by its signals: invalidate and the player's
		// tick write them on the window thread, which asks the next frame
		// itself. Keeping this loop running in a window made it ask for a
		// frame every display refresh even while nothing moved, which kept
		// the CPU (and the GPU) busy at 60 fps on an idle player.
		// Tester：应用心跳在 ticker 上记下的待办（音量/队列信号同步、歌词
		// 换行压后的重建）——必须在帧线程上写信号，不能在心跳协程上做。
		a.applyTesterTickPending()
		if a.Win != nil || a.frameLoopOff {
			return false
		}
		// A Tester has no main loop of its own, and the tests drive the
		// immediate-mode view: every frame it drives lays the view out anew,
		// so plain Go state changes show. A window does not: it rebuilds when
		// a signal it reads changes, and asks no frames while idle.
		a.dirty.Store(false)
		a.frame.Update(func(n int) int { return n + 1 })
		return true
	})
	// The search page starts at 歌曲 whenever the keyword changes. A Watch
	// applies it in a handler-like scope, where writing the tab signal is
	// allowed, instead of the view body doing it as it is made.
	ui.Watch(func() string {
		if a.Router.Path() != "/search" {
			return ""
		}
		return a.Router.Query("kw")
	}, func(kw, prev string) {
		if kw == "" || kw == prev {
			return
		}
		a.resetSearch(kw)
	})
	// 根开关信号统一经过守卫：直接把它们喂给根 Dynamic 会让任何一次 Set
	// 立刻重建整棵树，绕过按住/拖动滚动条/下拉菜单的压后（例如心跳里的
	// syncRadioQueue 每 200ms 关队列面板）。这里 Watch 到变化只走统一入口。
	ui.Watch(func() rootSignalState { return a.rootSignals() }, func(cur, prev rootSignalState) {
		if cur != prev {
			a.signalChangedOnView()
		}
	})
	// 离开登录路由时停止二维码轮询，别让 2 秒一次的请求一直打到进程退出；
	// 多轮失败登录也不会叠一堆泄漏 goroutine。（不能放在 loginView 里用
	// OnCleanup：根 Dynamic 每帧重挂页面，cleanup 每帧都会触发。）
	ui.Watch(func() string { return a.Router.Path() }, func(path, prev string) {
		if prev == "/login" && path != "/login" {
			a.login.pollStop = true
			a.login.gen++
		}
	})
	ui.Dynamic(func() {
		// 根 Dynamic 只订阅 frame；导航/开关类变化由上面的 Watch 路由到
		// signalChangedOnView 的统一守卫后再在此重建。页面正文里的信号读取
		// 走局部 Dynamic/Memo 或 Untrack（根树重建由 frame 驱动）。
		a.frame.Get()
		if a.Win == nil {
			a.testMu.Lock()
			defer a.testMu.Unlock()
		}
		a.viewBody()
	})
}

// initSignals makes the signals a View needs on an App built by hand
// (tests) rather than by New; it is idempotent.
func (a *App) viewBody() {
	a.selectMu.Lock()
	a.buildSeq++
	a.selectMu.Unlock()
	// 每次重建先清掉当前吸顶页：本帧若是吸顶页面会由 stickyMorphLayer 重新
	// 登记；切到非吸顶页后不再让 paintTick 继续推进已卸载页面的弹簧。
	a.stickyActive = nil
	a.songView.Store(nil)
	a.songInput.Store(nil)
	c := ui.Current()
	t := c.Theme()
	a.dark.Store(t.Dark)
	// 每帧推进路由入场时钟（页面里没有入场区块时也要走，否则路径变化会被漏掉）。
	a.routeEnter()

	// 录制态要有尽头：离开「设置 → 快捷键」这一页、或者按下新键之前超时，
	// 都要收回去——录制中会整段压住窗口内快捷键，放着不管等于把它们全关掉。
	recording := a.expireRecording()
	// 窗口内快捷键（全局那条由系统直接回调，不经过这里）。
	if !recording {
		a.localHotkeys()
	}

	if a.npOpen.Peek() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			// 从后往前收：先收起队列、回到歌词，再按一次才关整页。电台没有队列，
			// 右栏恒为歌词，直接关页。
			if a.npQueue && !a.PL.RadioActive() {
				a.setNPQueue(false)
			} else {
				a.npOpen.Set(false)
			}
			a.invalidate()
		})
	}

	// 电台没有可编辑队列：状态一旦生效就收起队列停靠（见 syncRadioQueue，
	// 在那里改信号而不是在视图体里写）。

	// 启动画面的前半段不建后面的主界面：它被整层盖住，每帧重建只会让设置页的
	// Tabs 反复重新 realize，GTK 无障碍层因此反复打印 gtk_widget_get_parent
	// 断言，也白白花掉启动时的布局/绘制。
	//
	// 内容动画播完后（见 splashWarmDelay）先把主界面建在启动画面背后：冷启动
	// 的第一次整页构建（字体、SVG 栅格化、GTK 无障碍树）就落在这里，淡出时
	// 露出的已经是界面，而不是一块窗口底色。数据仍在 Attach 时开始拉（见
	// ensureHome），首页不会先对着 spinner 等一轮。
	splash := a.splashShow()
	if splash {
		if !a.splashWarmed {
			if c.Now().Sub(a.splashAt) >= splashWarmDelay {
				a.splashWarmed = true
			} else if a.splashWarmTimer == nil {
				// 内容动画播完后不会再有帧自己醒来：到点把暖场的重建排上。
				a.splashWarmTimer = c.After(a.splashAt.Add(splashWarmDelay).Sub(c.Now()), a.warmSplash)
			}
		}
		if a.splashWarmed {
			if a.splashWarmTimer != nil {
				a.splashWarmTimer()
				a.splashWarmTimer = nil
			}
			a.mainView(t)
			// 暖场的这一帧先落到屏幕上，再起淡出：冷构建花掉的时间不能算进
			// 淡出进度，否则画面会从完整启动画面直接跳到半透明。
			if a.splashFadeAt.IsZero() && a.splashFadeTimer == nil {
				wait := a.splashAt.Add(splashFadeDelay).Sub(c.Now())
				if wait < 16*time.Millisecond {
					wait = 16 * time.Millisecond
				}
				a.splashFadeTimer = c.After(wait, a.beginSplashFade)
			}
		}
	} else {
		a.mainView(t)
	}

	// 启动画面盖在最上，播完自动撤层；Escape 跳过剩余动画（见 splash.go）。
	if splash {
		ui.Shortcut(0, ui.KeyEscape, a.skipSplash)
		a.splash()
	}
}

// pressOwnsTreeOn 判断这次按下是否由应用接管「按住期间不重建」的守卫。
// MyGo 的 pointerDown 只在主键按下时记 pressed 并派发抬起；次键/中键按下会
// 直接弹菜单或 return，macOS 的 Ctrl+主键同理，抬起回不到窗口。若对它们置
// hold，后续回填会被永久压后（刚打开时右键跳歌手/专辑/歌单，目标页一直转圈）。
// 平台单独传参，便于在没有 macOS 构建的测试里钉住这条引擎口径。
func pressOwnsTreeOn(goos string, button int, mods ui.Modifiers) bool {
	if button != 0 {
		return false
	}
	if goos == "darwin" && mods&ui.Ctrl != 0 {
		return false
	}
	return true
}

func pressOwnsTree(button int, mods ui.Modifiers) bool {
	return pressOwnsTreeOn(runtime.GOOS, button, mods)
}

// mainView 建主界面（顶栏、路由页、播放条）。启动画面的最后阶段也会调用
// 它，让淡出露出的是已经建好的界面，而不是空底色。见 viewBody。
func (a *App) mainView(t *ui.Theme) {
	c := ui.Current()
	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	// 根 Column 的 OnPointer 收不到子控件上的按压（引擎只派发给命中的节点）；
	// ObserveInput 在捕获阶段看见窗口内任意位置的按下/抬起/cancel，节点被
	// 重建掉也不会漏掉 release，保证 a.hold 不会永久卡住。
	// 只有主键按下才占树：次键/中键与 macOS Ctrl+主键在引擎里直接弹菜单，
	// 不给抬起；抬起/取消仍然无条件放行，免得任何路径漏清 hold。
	root.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if pressOwnsTree(ev.Button, ev.Mods) {
				a.setHold(true)
			}
		case ui.PointerRelease, ui.PointerCancel:
			a.setHold(false)
		}
	}).ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			// 顶部拖拽层不占用整树：引擎的 DragWindow 路径不记录 pressed、
			// 也不会派发 release，按住守卫只会在整段拖动里把歌词子树（含
			// 换行跟随）压后，松手后才一次性跳回当前句；丢 release 时还会
			// 卡到 holdTimeout。窗口拖动不需要节点留活——它由系统接管。
			if pressOwnsTree(ev.Button, ev.Mods) && !a.npDragHover {
				a.setHold(true)
			}
		case ui.InputPointerUp:
			a.setHold(false)
		}
	})
	root.Children(func() {
		body := ui.Box().Style(s.Grow(1), s.Overflow(s.Clip))
		body.Children(func() {
			a.mainRow()
			// 正在播放页的整页动效是绘制期的（见 npStep）：收起后页面要
			// 多留到进度落回 0，把退场播完再从树上摘掉。
			if a.npOpen.Peek() || a.npK > 0 {
				a.nowPlaying(t)
				a.npStepArm(c)
			} else {
				// 歌词列表不在树上：悬停标记跟着清，否则「不模糊」会一直挂着。
				a.npLyricHover = false
				a.npDragHover = false
				a.npCoverIdle()
			}
		})
		a.playerBar(t)
	})
	// 歌单新建/重命名/删除对话框挂在根上：歌曲右键、歌单卡片右键、正在播放页右键
	// 都从这里打开，不随路由页销毁。
	a.playlistDialogs()
	// 取消关注歌手确认框同理挂在根上：歌手页与关注的歌手卡片共用同一个模态框。
	a.singerUnfollowDialog()
	// 网盘编辑对话框同样挂在根上：离开 /cloud 路由不会把对话框的 layer 作用域
	// 拆掉而 open 信号仍为 true（那样根重建会被一直压后）。
	a.cloudEditDialog(&a.cloud)

	if a.pendingToast != "" {
		c.Toast(a.pendingToast)
		a.pendingToast = ""
	}
}

func (a *App) mainRow() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		a.topBar()
		row := ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch))
		row.Children(func() {
			a.routeArea()
			// 占位槽的宽度跟着队列滑入/滑出同步走：内容区像窗口变窄/变宽
			// 一样平滑收放，而不是面板一出现就瞬间被挤掉 300px。停靠栏
			// 本身绝对定位在右侧、随同一段动画滑入滑出，不参与排布。
			ui.Box().Style(s.Width(func() float32 { return queueDockW - a.queueSlide.Get() }))
			// 正在播放页会把内容区整页盖住，队列这时走页面右栏；
			// 停靠栏建了也看不见，只会白占一次列表状态。
			// 收起时还要多留 340ms 让退场动画播完，等 queueFade 落定
			// 再把它从树上摘掉。
			if !a.npOpen.Peek() && (a.queueOpen.Peek() || a.queueFade.Peek() > 0.001) {
				a.queuePanel()
			}
		})
	})
}

// pageQuery 读页面路由上的查询参数。
//
// 路由页的正文是在自己的 effect 里、被 Untrack 包着建出来的（MyGo 的
// router.go 就是这么做的），所以在正文里直接读 r.Query 会被 MyGo 报
// 「reads a signal outside any binding」。这里读的 name/kw 都只在建页时
// 用一次：歌手/专辑名只是数据回来前的占位，搜索词换了则由 View 里的
// Watch 调 resetSearch 重建页面。用 Untrack 明确这是一次性读取，不订阅
// 位置信号。
func pageQuery(r *ui.Route, name string) string {
	return ui.Untrack(func() string { return r.Query(name) })
}

// routeArea 把路由页铺进内容区。
func (a *App) routeArea() {
	a.Router.View(func(r *ui.Route) {
		switch {
		case r.Match("/"):
			r.Title("首页")
			a.homeView()
		case r.Match("/guess"):
			r.Title("猜你喜欢")
			a.guessView()
		case r.Match("/daily"):
			r.Title("每日 30 首")
			a.dailyView()
		case r.Match("/liked"):
			r.Title("我喜欢")
			a.likedView()
		case r.Match("/history"):
			r.Title("播放历史")
			a.historyView()
		case r.Match("/playlists"):
			r.Title("歌单")
			a.playlistsView()
		case r.Match("/cloud"):
			r.Title("音乐网盘")
			a.cloudView()
		case r.Match("/favlists"):
			r.Title("收藏的歌单")
			a.favListsView()
		case r.Match("/singers"):
			r.Title("关注的歌手")
			a.followSingersView()
		case r.Match("/toplist/{id}"):
			r.Title("排行榜")
			id, _ := strconv.ParseInt(r.Param("id"), 10, 64)
			a.toplistView(id)
		case r.Match("/playlist/{id}"):
			r.Title("歌单")
			id, _ := strconv.ParseInt(r.Param("id"), 10, 64)
			a.playlistView(id)
		case r.Match("/singer/{mid}"):
			r.Title("歌手")
			a.singerView(r.Param("mid"), pageQuery(r, "name"))
		case r.Match("/album/{mid}"):
			r.Title("专辑")
			a.albumView(r.Param("mid"), pageQuery(r, "name"))
		case r.Match("/search"):
			r.Title("搜索")
			a.searchView(pageQuery(r, "kw"))
		case r.Match("/login"):
			r.Title("登录")
			a.loginView()
		case r.Match("/settings"):
			r.Title("设置")
			a.settingsView()
		default:
			ui.Text("页面不存在").Style(s.TextColor(s.Palette.TextMuted), s.Padding(24))
		}
	})
}

// ===== 顶部菜单 =====

type navItem struct {
	path  string
	icon  string
	label string
}

var navItems = []navItem{
	{"/", "home", "首页"},
	{"/guess", "guess", "猜你喜欢"},
	{"/daily", "daily", "每日 30 首"},
	{"/liked", "heart", "我喜欢"},
	{"/history", "history", "播放历史"},
	{"/cloud", "cloud", "音乐网盘"},
	{"/playlists", "list", "歌单"},
	{"/singers", "singer", "关注的歌手"},
}

// 顶栏几何。导航与右侧工具按钮共用接近的点击盒与图标尺寸，
// 它们的中线因此天然落在同一条水平线上。
const (
	topBarH       = 46.0
	topBtnSize    = 32.0
	topNavSize    = 34.0
	topIconSize   = 17.0
	topAvatarSize = 26.0
	macDotSize    = 12.0
	macDotHit     = 20.0
)

// macTrafficOnLeft 报告自绘窗口按钮是否按 macOS HIG 放在左边。
// 单独成函数便于在没有 macOS 构建的测试里断言这条平台约定。
func macTrafficOnLeft(goos string) bool { return goos == "darwin" }

// backOrBrand 画返回按钮；没有历史时退回品牌音符。顶栏只此一处品牌标记。
func (a *App) backOrBrand(t *ui.Theme) {
	if a.Router.CanGoBack() {
		a.topIconBtn("back", "返回", func() {
			// 正在播放页是盖在内容区上的整页浮层：不收起它，路由换了
			// 也看不见，用户只得把 NP 打开再关一次才能看到目标页。
			a.npOpen.Set(false)
			a.Router.Back()
		})
		return
	}
	ui.Icon(Icons["note"]).Style(s.FontSize(fz(topIconSize)), s.AlignSelf(s.Center), s.TextColor(t.Accent))
}

// topNavItem 是顶部菜单的一项：只有图标，功能名放在 tooltip 与无障碍名里。
func (a *App) topNavItem(t *ui.Theme, it navItem) {
	active := a.Router.Path() == it.path
	b := ui.ButtonBase().Style(s.Width(topNavSize), s.Height(topNavSize)).Style(s.Radius(9), s.Align(s.Center), s.Justify(s.Center)).Style(hoverFade)
	if !active {
		b.Style(s.Hover(s.Background(t.SurfaceHover)))
	}
	b.Children(func() {
		size := fz(topIconSize)
		// ∞ 在 24 网格里只有 10 单位高，按常规 17px 画会比邻居矮一截；
		// 单独放大到 21px，视觉重量才和日历/红心一致。
		if it.icon == "guess" {
			size = fz(21)
		}
		ui.Icon(Icons[it.icon]).Style(s.FontSize(size), s.AlignSelf(s.Center))
	})
	b.Tooltip(it.label)
	b.Label(it.label)
	if active {
		b.Style(s.Background(t.Accent.Alpha(0.13)))
		b.Style(s.TextColor(t.Accent))
	}
	b.OnClick(func() {
		// 顶部导航在 NP 打开时也必须落到目标页：先收起整页浮层，
		// 否则路由变了却仍被 NP 盖住（看起来像「点了没反应」）。
		a.npOpen.Set(false)
		a.searchOpen.Set(false)
		a.Router.Push(it.path)
	})
}

// topIconBtn 是顶栏的纯图标按钮（悬停底色 + tooltip + 无障碍名）。
func (a *App) topIconBtn(icon, tip string, onClick func()) ui.Element {
	b := ui.ButtonBase().Style(s.Width(topBtnSize), s.Height(topBtnSize)).Style(s.Radius(8), s.Align(s.Center), s.Justify(s.Center)).Style(hoverFade, s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(s.FontSize(fz(topIconSize)), s.AlignSelf(s.Center))
	})
	b.Tooltip(tip)
	b.Label(tip)
	b.OnClick(func() {
		onClick()
	})
	return b
}

// searchButton 是搜索入口：按钮 + 下拉浮窗，浮窗里才放输入框。
func (a *App) searchButton(t *ui.Theme) {
	b := a.topIconBtn("search", "搜索", func() { a.searchOpen.Set(!a.searchOpen.Get()) })
	if a.searchOpen.Peek() {
		b.Style(s.Background(t.Accent.Alpha(0.13)))
		b.Style(s.TextColor(t.Accent))
		a.syncSearchHints()
	}
	ui.PopoverBase(b, a.searchOpen, func(panel ui.Element) {
		// 右缘对齐搜索按钮，320 宽的浮窗才不会被窗口右缘裁掉。
		panel.Style(s.Width(320), s.Padding(10), s.Background(s.Palette.Surface), s.Radius(12),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: s.RGBA(0, 0, 0, 0.18)}))
		panel.Children(func() {
			sf := ui.SearchField(a.searchDraft)
			sf.Label("搜索音乐")
			sf.Placeholder("搜索音乐")
			sf.Style(s.Width(s.Fill))
			sf.AutoFocus()
			// 登记当前存活的输入框引用，供整页重建的组字守卫查询；输入法
			// 组合结束（上屏或取消）时立刻补上组字期间压后的整页重建。
			a.searchInput.Store(sf)
			ui.Watch(func() bool { return sf.Composing() }, func(composing, _ bool) {
				if !composing {
					a.flushComposingPending()
				}
			})
			items := a.visibleSearchHints()
			a.searchHintInput(sf, items)
			if len(items) > 0 {
				a.searchHintList(items)
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
}

// avatarButton 是右上角的用户入口：登录后展开个人中心浮窗，未登录进登录页。
func (a *App) avatarButton(t *ui.Theme) {
	me := a.PL.Me()
	b := ui.ButtonBase().Style(s.Width(topNavSize), s.Height(topNavSize)).Style(s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).Style(hoverFade)
	if !a.PL.LoggedIn() {
		b.Children(func() {
			ui.Icon(Icons["user"]).Style(s.FontSize(fz(topIconSize)), s.AlignSelf(s.Center))
		})
		b.Tooltip("登录")
		b.Label("登录")
		b.Style(s.Hover(s.Background(t.SurfaceHover)))
		b.OnClick(func() {
			a.npOpen.Set(false)
			a.searchOpen.Set(false)
			a.Router.Push("/login")
		})
		return
	}
	b.Children(func() {
		a.avatarImage(me.Name, me.Avatar).Style(s.Width(topAvatarSize), s.Height(topAvatarSize))
	})
	b.Tooltip("个人中心")
	b.Label("个人中心")
	b.Style(s.Hover(s.Background(t.SurfaceHover)))
	if a.profileOpen.Peek() {
		b.Style(s.Background(t.Accent.Alpha(0.13)))
	}
	b.OnClick(func() {
		a.searchOpen.Set(false)
		a.profileOpen.Set(!a.profileOpen.Get())
	})
	a.profilePopover(t, b)
}

// macWindowButtons 按 macOS HIG 把交通灯放在左上：关、最小化、缩放。
// 自绘 CSD 时它们只是三枚圆点，不依赖系统标题栏。
func (a *App) macWindowButtons() {
	if a.Win == nil {
		return
	}
	row := ui.Row().Style(s.Align(s.Center), s.Gap(8))
	row.Children(func() {
		a.macTrafficLight("关闭", "#ff5f57", "#e0443e", "×", a.closeWindow)
		a.macTrafficLight("最小化", "#febc2e", "#d89e24", "−", func() { a.Win.Minimize() })
		a.macTrafficLight("缩放", "#28c840", "#1aab29", "+", func() { a.Win.ToggleMaximize() })
	})
}

// macTrafficLight 画一枚交通灯圆点；悬停时显示 HIG 的符号。
func (a *App) macTrafficLight(tip, fill, ring, glyph string, fn func()) {
	hover := ui.NewSignal(false)
	b := ui.ButtonBase().Style(s.Width(macDotHit), s.Height(macDotHit)).Style(s.Radius(999), s.Align(s.Center), s.Justify(s.Center))
	b.OnHover(func(in bool) { hover.Set(in) })
	b.Children(func() {
		ui.Box().Style(s.Width(macDotSize), s.Height(macDotSize)).Style(s.Radius(999), s.Background(s.Hex(fill)), s.BorderWidth(1), s.BorderColor(s.Hex(ring)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(glyph).Style(s.FontSize(fz(9)), s.FontWeight(800), s.TextColor(s.RGBA(0, 0, 0, 0.62)), s.AlignSelf(s.Center), s.Opacity(func() float32 {
				if hover.Get() {
					return 1
				}
				return 0
			}))
		})
	})
	b.Tooltip(tip)
	b.Label(tip)
	b.OnClick(func() {
		fn()
	})
}

// panelBg 是侧边面板/队列停靠栏的底色（与窗口底色区分开）。它取当前
// 主题变体的 side 色，纯白/纯黑（OLED）变体因此也能同步，而不是停在
// 暖灰纸面/深墨那两套固定值上。
func (a *App) panelBg(t *ui.Theme) s.Color {
	return a.paletteFor(t.Dark).side
}

// ===== 顶栏 =====

func (a *App) topBar() {
	c := ui.Current()
	t := c.Theme()
	bar := ui.Row().Style(s.Width(s.Fill), s.Height(topBarH), s.Padding(0, 14), s.Gap(6), s.Align(s.Center)).DragWindow()
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, t.Border.Alpha(0.65), 0)
	})
	bar.Children(func() {
		// 左组：macOS 的交通灯在最左（HIG），随后是返回/品牌图标。
		// 左右两组等权 Grow，导航组因此落在窗口真正的中线上。
		left := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8))
		left.Children(func() {
			if macTrafficOnLeft(runtime.GOOS) {
				a.macWindowButtons()
				ui.Box().Style(s.Width(2))
			}
			a.backOrBrand(t)
		})

		nav := ui.Row().Style(s.Align(s.Center), s.Gap(2))
		nav.Children(func() {
			for _, it := range navItems {
				a.topNavItem(t, it)
			}
		})

		// 右组：搜索、设置、头像。非 macOS 再跟上自绘 CSD 按钮；
		// macOS 的窗口按钮已经在左边，设置与头像留在最右。
		right := ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(2))
		right.Children(func() {
			a.searchButton(t)
			a.topIconBtn("settings", "设置", func() {
				a.npOpen.Set(false)
				a.searchOpen.Set(false)
				a.Router.Push("/settings")
			})
			a.avatarButton(t)
			if !macTrafficOnLeft(runtime.GOOS) {
				ui.Box().Style(s.Width(6))
				a.windowButtons()
			}
		})
	})
}

func (a *App) windowButtons() {
	// Win 为 nil 时（无头测试/启动早期）不能碰窗口 API：那些调用会被转发到
	// 主线程执行，没有主线程就会永远等下去。
	if a.Win == nil {
		return
	}
	if !a.reproCloseAt.IsZero() && time.Now().After(a.reproCloseAt) {
		a.reproCloseAt = time.Time{}
		a.closeWindow()
	}

	mk := func(icon, tip string, danger bool, fn func()) {
		b := ui.ButtonBase().Style(s.Width(24), s.Height(24)).Style(s.Radius(12), s.Align(s.Center), s.Justify(s.Center))
		b.Children(func() { ui.Icon(Icons[icon]).Style(s.FontSize(fz(14)), s.AlignSelf(s.Center)) })
		if danger {
			b.Style(s.Hover(s.Background(s.Hex("#e81123"))))
		} else {
			b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		}
		b.Tooltip(tip)
		b.OnClick(func() {
			if a.Win != nil {
				fn()
			}
		})
	}
	mk("winMin", "最小化", false, func() { a.Win.Minimize() })
	if a.Win.IsMaximized() {
		mk("winRestore", "向下还原", false, func() { a.Win.ToggleMaximize() })
	} else {
		mk("winMax", "最大化", false, func() { a.Win.ToggleMaximize() })
	}
	mk("winClose", "关闭", true, a.closeWindow)
}

// invalidate 是给异步回调用的重绘入口。
// animationFrame 请求下一帧（16ms 后重建一次），同一时刻只有一个请求在飞。
// 视图是即时模式的：每处动画都在构建时排一个 16ms 定时器，而一次重建会把
// 它们全部再排一遍；排进来的定时器到期又各自触发一次重建——重建数与定时器数
// 互相放大，界面很快就被每秒几百次重建压住（看着像卡死）。合并成一个在飞的
// 请求后，动画仍是每帧一次，速率却封顶在每秒 60 帧。
func (a *App) animationFrame() {
	if a.frameAsked.Swap(true) {
		return
	}
	ui.Current().After(16*time.Millisecond, func() {
		a.frameAsked.Store(false)
		a.invalidate()
	})
}

// onTick follows the player's 200 ms position tick. Only the position moves:
// update what displays it (a binding and the bar's drawing) and rebuild only
// when the current lyric line changed. Rebuilding on every tick remade the
// whole tree five times a second, which is what lost hovers, tooltips,
// presses over a click's press and release, and a drawn drop-down's pop-up.
//
// 换行那一次重建走 invalidateLyric：它与 invalidate 一样尊重「按住/拖滚动
// 条/页面开合/下拉框」这些压后条件，并且额外把「锚在播放条上的浮层开着」
// 算进去。窗口口径下这里【不能】再直接 bump frame——那会绕过全部压后条件，
// 歌词一滚就把 ⋮ 菜单与走带控制条的节点换掉：菜单闪一下、正在按的按钮和
// 菜单项点击落空（用户报的就是这条）。
func (a *App) onTick() {
	pos := a.PL.Position()
	// 媒体中心的 Position 需要定期锚定：Update 只在状态变化时由
	// OnNotify 推送，光靠它的话整首歌的进度都会停在起播那一刻。
	// 整秒去重后每秒最多补一次，mpris.Update 内部会吞掉无变化的广播。
	// 这一步只碰播放器/媒体控制器（有锁），不碰 UI 信号，可直接在 ticker 上做。
	if a.media != nil && int(pos) != a.mediaPosSec {
		a.mediaPosSec = int(pos)
		a.syncMedia()
	}
	if a.Win != nil {
		a.Win.Update(func() { a.applyTickOnView(pos) })
		return
	}
	// Tester 没有窗口线程：ticker goroutine 只记意图（待办原子标记），
	// 实际的信号写入与重建统一由 OnFrame 在测试帧线程上应用（见 OnFrame），
	// 避免从心跳协程直接写 val/信号 / 与视图线程抢包级 reactive 运行时。
	a.tickSyncPending.Store(true)
	if a.lyricTickMoved(pos) {
		a.dirty.Store(true)
		// 换行高亮即使浮层开着也要更新歌词子树，所以待办一律记下来，在测试
		// 帧线程上走 invalidateLyricOnView；浮层开着时顺带记 lyricPending，
		// 让根重建继续压后到关掉再补。
		a.tickLyricPending.Store(true)
		if a.overlayOpen() {
			a.lyricPending.Store(true)
		}
	}
}

// applyTesterTickPending 在 Tester 的帧线程上应用心跳待办。
func (a *App) applyTesterTickPending() {
	if a.Win != nil {
		return
	}
	if a.tickSyncPending.Swap(false) {
		a.syncRadioQueue()
		a.syncVolumeSignal()
	}
	if a.tickLyricPending.Swap(false) {
		a.invalidateLyricOnView()
	}
}

// lyricTickMoved 在 testMu 下检查当前句/间奏变化，保护 lastLyricLine 与
// lastInterlude* 不被视图线程同时改写。
func (a *App) lyricTickMoved(pos float64) bool {
	a.testMu.Lock()
	moved := a.lyricLineMoved(pos)
	a.testMu.Unlock()
	return moved
}

// applyTickOnView 在视图线程（窗口主线程）应用一次播放心跳。
func (a *App) applyTickOnView(pos float64) {
	a.syncRadioQueue()
	a.syncVolumeSignal()
	if a.playhead != nil {
		a.playhead.Set(pos)
	}
	if a.barRepaint != nil {
		a.barRepaint()
	}
	if a.lyricLineMoved(pos) {
		// 已经在视图线程上：直接走视图线程的入口，不再套一层 Win.Update。
		a.invalidateLyricOnView()
	}
}

// lyricLineMoved reports whether the lyric line at pos differs from the one
// the last view built, and the now-playing page is showing that list.
func (a *App) lyricLineMoved(pos float64) bool {
	if a.npOpen == nil || !a.npOpen.Peek() || a.npQueue {
		// The lyric list is not built while the queue takes the right pane;
		// its line would look forever stale and rebuild on every tick.
		return false
	}
	lines, state := a.PL.LyricLines()
	if state != "ok" || len(lines) == 0 {
		return false
	}
	clock := a.lyricClockAt(pos)
	if a.PL.LyricIndex(clock) != a.lastLyricLine {
		return true
	}
	// 间奏点的插入/摘除不伴随换行，也要在心跳里认出来并重建一次。
	il, ok := a.PL.LyricInterludeAt(clock)
	if ok != a.lastInterludeOK {
		return true
	}
	return ok && il.Anchor != a.lastInterludeAnchor
}

// applyTheme gives the window this frame's theme. Only a change writes it:
// the view reads the window's theme, so writing the same one again would
// make the view that wrote it run once more, forever. The key names what the
// theme is built from, which is cheaper and stabler than comparing themes.
func (a *App) applyTheme(c *ui.Context) {
	if a.themeApplying {
		// The theme write ran the view again within it: this run must not
		// write the theme it is looking at.
		return
	}
	a.themeApplying = true
	defer func() { a.themeApplying = false }()
	mode := themeMode(a.Conf.String("Style.Theme", themeSystem))
	dark := c.SystemDark()
	if forced, ok := forcedDark(mode); ok {
		dark = forced
	}
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	accent, glow := a.configuredAccent()
	key := fmt.Sprintf("%s|%t|%s|%s|%s|%s|%s|%s|%s|%s|%v|%v|%v", mode, dark,
		a.Conf.String("Style.FontMode", ""), a.Conf.String("Style.FontCustom", ""),
		a.Conf.String("Style.LyricFontMode", ""), a.Conf.String("Style.LyricFontCustom", ""),
		a.lightPalette(), a.darkPalette(),
		a.accentMode(), a.Conf.String(accentCustomKey, ""),
		accent, glow, c.Preferences().TextScale)
	a.glowNow = glow
	a.dark.Store(dark)
	if key == a.themeKey {
		return
	}
	// Assign before writing the theme: the view reads the theme, and may run
	// again within the write. Seeing the new key, that run writes nothing.
	a.themeKey = key
	if _, forced := forcedDark(mode); forced {
		c.SetTheme(a.buildThemeFor(dark, base))
		return
	}
	// Follow the desktop with both looks: MyGo picks one as the system
	// appearance changes, which SetTheme alone would stop doing.
	c.SetThemes(a.buildThemeFor(false, ui.LightTheme()), a.buildThemeFor(true, ui.DarkTheme()))
}

func (a *App) invalidate() {
	a.invalidateN.Add(1)
	if diagEnabled {
		diagNoteInvalidate()
	}
	if a.frame == nil {
		return
	}
	if a.Win != nil {
		// The guards below ask the tree (a drawn drop-down), so they run with
		// the view thread; the caller may be any goroutine.
		a.Win.Update(a.invalidateOnView)
		return
	}
	a.invalidateOnView()
}

// invalidateAsync 是后台数据回填专用的重建入口：封面位图、模糊底、取色、
// 评论数、探针结果到达时走这里。正在播放页的换曲过渡（文字滑动 + 封面
// 擦入）期间先压后，等过渡收尾的那次重建一起补上——否则新封面或评论数在
// 动画中间落地，整页被重挂一次，滑动/蒙版就顿一下。用户操作仍走
// invalidate，暂停、拖动、切歌都是即时的。
func (a *App) invalidateAsync() {
	if a.frame == nil {
		return
	}
	a.invalidateN.Add(1)
	if diagEnabled {
		diagNoteInvalidate()
	}
	if a.Win != nil {
		a.Win.Update(a.invalidateAsyncOnView)
		return
	}
	a.invalidateAsyncOnView()
}

// invalidateAsyncOnView 在视图线程上决定是压后还是立刻重建。
func (a *App) invalidateAsyncOnView() {
	if a.npTransitioning() {
		a.npDirty.Store(true)
		return
	}
	// 浮层开着：后台回填（封面、模糊底、取色、评论数、档位/流参数探测）的整页
	// 重建会把浮层连同锚点一起拆掉重建——菜单闪一下，按住的菜单项/步进器跟着
	// 节点一起没了（npmenu 的「按住连发」就是这么断的）。压后到浮层关掉再补
	// 一次；浮层自己要的数据走 invalidateOverlayData，照常刷新。
	if a.overlayOpen() {
		a.asyncPending.Store(true)
		return
	}
	a.invalidateOnView()
}

// invalidateOverlayData 是「浮层自己要的数据回来了」的重建入口：流参数探测、
// 可播档位探测这类回填只服务那个浮层。它不能和普通后台回填一起被压后——
// 压后会让开着的浮层一直停在「探测中…」。
//
// open 是这份数据服务的那个浮层的开合信号：它正开着就放行（照常重建），没开
// 则按普通后台回填处理——否则这份回填会把此刻开着的【另一个】浮层拆掉。
func (a *App) invalidateOverlayData(open *ui.Signal[bool]) {
	if a.frame == nil {
		return
	}
	a.invalidateN.Add(1)
	if diagEnabled {
		diagNoteInvalidate()
	}
	if a.Win != nil {
		a.Win.Update(func() { a.invalidateOverlayDataOnView(open) })
		return
	}
	a.invalidateOverlayDataOnView(open)
}

func (a *App) invalidateOverlayDataOnView(open *ui.Signal[bool]) {
	if a.frame == nil {
		return
	}
	a.dirty.Store(true)
	if a.npTransitioning() {
		a.npDirty.Store(true)
		return
	}
	if open != nil && open.Peek() {
		// 浮层自己的数据回来：允许立即重建开着的菜单，但仍尊重按住/拖动/
		// 下拉菜单这些保留节点的守卫（blockPressOrMenu 会记待补）。
		if a.blockPressOrMenu() {
			return
		}
		a.rebuildOnView()
		return
	}
	a.invalidateAsyncOnView()
}

// invalidateLyric 是「只跟歌词有关」的重建入口：换行高亮、跟随落定、静默期
// 到期。它与 invalidate 的区别只有一条——锚在播放条/正在播放页节点上的浮层
// 开着时（⋮ 菜单、跳转歌手次级菜单、音频流信息浮窗、切档菜单、音量浮窗），
// 重建必须压后。
//
// 病根（用户报的「歌词滚动时 ⋮ 菜单与走带控制条闪烁、点不中」）：歌词一换行
// 就要整页重建，而浮层是 showLayer 挂在建它的那一趟构建上的——重建会把浮层
// 连同锚点一起拆掉重建：菜单闪一下，落在菜单项/播放条按钮上的按压跟着节点
// 一起没了，松手的点击落空。这类重建的内容与浮层无关，压后到浮层关掉再补
// 一次没有任何损失；反过来，浮层自己的数据（流参数探测、切档列表）仍走
// invalidate，照旧即时刷新。
func (a *App) invalidateLyric() {
	if a.frame == nil {
		return
	}
	a.invalidateN.Add(1)
	if diagEnabled {
		diagNoteInvalidate()
	}
	if a.Win != nil {
		a.Win.Update(a.invalidateLyricOnView)
		return
	}
	a.invalidateLyricOnView()
}

// invalidateLyricAsync 与 invalidateLyric 同一口径，只是换曲过渡（文字滑动 +
// 封面擦入）期间也压后：跟随落定的那次重建不能落在蒙版中间。
func (a *App) invalidateLyricAsync() {
	if a.frame == nil {
		return
	}
	a.invalidateN.Add(1)
	if diagEnabled {
		diagNoteInvalidate()
	}
	if a.Win != nil {
		a.Win.Update(a.invalidateLyricAsyncOnView)
		return
	}
	a.invalidateLyricAsyncOnView()
}

// invalidateLyricOnView 在视图线程上只重挂歌词子树（bump lyricFrame），不再
// 整页重建：歌词换行/间奏变化/静默期到期都只影响歌词列，整页重建会把 ⋮ 菜单、
// 音质详情、走带控制条一起换掉。浮层开着时根重建仍记在 lyricPending 里压后，
// 但歌词子树照常更新——否则菜单开着歌词就停住不换行也不跟随。
func (a *App) invalidateLyricOnView() {
	if a.frame == nil {
		return
	}
	a.dirty.Store(true)
	// 浮层开着时只重挂歌词子树，根重建记在 lyricPending 里压后到关掉再补。
	if a.overlayOpen() {
		a.lyricPending.Store(true)
		a.bumpLyricOnView()
		return
	}
	// 页面开合/标题入场期间仍在运动：不在中间重挂歌词子树，等落定后由
	// npFinish/npTextTick 的那次重建一起补（与整页重建同一时机）。
	if a.npAnimating.Load() {
		a.npDirty.Store(true)
		return
	}
	a.bumpLyricOnView()
}

// invalidateLyricAsyncOnView 与 invalidateLyricOnView 同一口径，只是换曲过渡
// （文字滑动 + 封面擦入）且浮层没开时继续把跟随落定压后：那一跳不能落在
// 蒙版中间。浮层开着时仍只 bump 歌词子树，保证菜单/浮窗不打断歌词更新。
func (a *App) invalidateLyricAsyncOnView() {
	if a.frame == nil {
		return
	}
	a.dirty.Store(true)
	if a.overlayOpen() {
		a.lyricPending.Store(true)
		a.bumpLyricOnView()
		return
	}
	if a.npTransitioning() || a.npAnimating.Load() {
		a.npDirty.Store(true)
		return
	}
	a.bumpLyricOnView()
}

// bumpLyricOnView 只让歌词列那个局部 Dynamic 重建，不碰根 frame。按住歌词
// 行 / 拖滚动条 / 下拉框打开期间按「按压期间不重建」压后：这里用与
// blockPressOrMenu 同一套守卫（pressOrMenuGuard），但不设 heldInvalidate——
// 歌词子树不是整页重建，不需要在松手时触发根重建；不然刚松手的歌词行会被
// 整页重建换掉，点击落空。压后的那次只记 lyricDeferred，手势结束后下一拍
// 补 bump lyricFrame。
func (a *App) bumpLyricOnView() {
	if a.lyricFrame == nil {
		return
	}
	if press, menu := a.pressOrMenuGuard(); press || menu {
		a.lyricDeferred.Store(true)
		return
	}
	a.lyricDeferred.Store(false)
	a.lyricFrame.Update(func(n int) int { return n + 1 })
}

// scheduleLyricDeferredFlush 把被手势/下拉框压后的歌词子树重建排到下一拍：
// 松手时点击还要发给旧节点，不能在同一拍立刻换树。
func (a *App) scheduleLyricDeferredFlush() {
	if !a.lyricDeferred.Load() {
		return
	}
	if !onViewThread() {
		a.flushLyricDeferred()
		return
	}
	ui.Current().After(0, a.flushLyricDeferred)
}

// flushLyricDeferred 在按住/拖滚动条/下拉框结束后补上歌词子树重建；仍被
// 别的守卫挡着时再留到下一次手势结束。
func (a *App) flushLyricDeferred() {
	if !a.lyricDeferred.Load() {
		return
	}
	if press, menu := a.pressOrMenuGuard(); press || menu {
		return
	}
	a.lyricDeferred.Store(false)
	if a.lyricFrame == nil {
		return
	}
	a.lyricFrame.Update(func(n int) int { return n + 1 })
}

// flushLyricPending 补上被浮层压后的那次歌词重建。浮层关掉时由 View 里的
// Watch 调用；仍有别的压后条件（按住、拖滚动条、页面开合）时什么也不做，
// 那些条件自己会在解除时补重建。
func (a *App) flushLyricPending() {
	if !a.lyricPending.Load() || a.overlayOpen() {
		return
	}
	a.lyricPending.Store(false)
	a.invalidate()
}

// flushAsyncPending 补上被浮层压后的后台回填重建（封面、模糊底、取色、评论
// 数）。与 flushLyricPending 同一时机：浮层一关就补。
func (a *App) flushAsyncPending() {
	if !a.asyncPending.Load() || a.overlayOpen() {
		return
	}
	a.asyncPending.Store(false)
	a.invalidate()
}

// overlayOpen 报告是否有锚在「会被整页重建换掉」的节点上的浮层开着。读的是
// Peek：调用点（心跳、跟随落定）在处理器里，不该为此订阅信号。
func (a *App) overlayOpen() bool {
	for _, sig := range []*ui.Signal[bool]{
		a.npMoreOpen, a.npSingerOpen, a.npQInfoOpen, a.qualityOpen, a.volOpen,
	} {
		if sig != nil && sig.Peek() {
			return true
		}
	}
	return false
}

// modalInputDialogOpen 报告是否有带输入框的模态对话框开着（新建/重命名歌单、
// 网盘编辑曲目信息）。用 Peek：重建守卫在处理器/后台回填入口里调用，不该为此
// 订阅信号。只读已有字段、不懒建信号，供任意线程的调用路径安全读取。
func (a *App) modalInputDialogOpen() bool {
	for _, sig := range []*ui.Signal[bool]{
		a.playlistEditState.createOpen, a.playlistEditState.renameOpen, a.cloud.edit.open,
	} {
		if sig != nil && sig.Peek() {
			return true
		}
	}
	return false
}

// modalInputDialogOpenTracked 与 modalInputDialogOpen 同一口径，但用 Get 读：
// 供 View 里监听关框的 ui.Watch 订阅。信号在 initSignals 里已建好且不换实例。
func (a *App) modalInputDialogOpenTracked() bool {
	open := false
	for _, sig := range []*ui.Signal[bool]{
		a.playlistEditState.createOpen, a.playlistEditState.renameOpen, a.cloud.edit.open,
	} {
		if sig != nil && sig.Get() {
			open = true
		}
	}
	return open
}

// flushDialogPending 补上被模态输入框对话框压后的整页重建（由 View 里的
// Watch 在最后一个模态框关掉时调用）。仍开着的框会自己守住，不在这里抢跑。
func (a *App) flushDialogPending() {
	if a.modalInputDialogOpen() || !a.dialogPending.Swap(false) {
		return
	}
	// 走统一 invalidate：若此刻又按着指针/开着浮层，交给那些守卫继续记待补。
	a.invalidate()
}

// overlayOpenTracked 与 overlayOpen 同一口径，但用 Get 读：ui.Watch 的计算
// 函数要靠它订阅，Peek 订阅不到，Watch 就永远不会触发。
func (a *App) overlayOpenTracked() bool {
	for _, sig := range []*ui.Signal[bool]{
		a.npMoreOpen, a.npSingerOpen, a.npQInfoOpen, a.qualityOpen, a.volOpen,
	} {
		if sig != nil && sig.Get() {
			return true
		}
	}
	return false
}

// invalidateOnView applies the reasons to hold a rebuild back, then bumps the
// frame signal. It runs on the view thread, inside a handler, effect or frame,
// so what it writes flushes once with the state writes around it.
func (a *App) invalidateOnView() {
	if a.frame == nil {
		return
	}
	a.dirty.Store(true)
	// 正在播放页开合/标题滑入期间把重建压后：异步封面/模糊底/取色/评论数
	// 在运动中间到达时重建整页，会闪一下。动画落定后会补一次重建。
	// 换曲滑动/封面擦入期间只压后后台数据（见 invalidateAsync），用户操作
	// 仍然即时——暂停、拖动、切歌不能等蒙版播完。
	if a.npAnimating.Load() {
		a.npDirty.Store(true)
		return
	}
	if a.blockPressOrMenu() {
		return
	}
	// 与 invalidateLyric/invalidateAsync 同一口径：锚在播放条/正在播放页
	// 上的浮层开着时整页重建会把浮层与锚点拆掉（歌词延迟步进器每点一次
	// 菜单就闪一下）；压后到浮层关掉统一补，overlay 自己的数据回填走
	// invalidateOverlayData，即时刷新。
	if a.overlayOpen() {
		a.asyncPending.Store(true)
		return
	}
	a.rebuildOnView()
}

const (
	// holdTimeout：按住超过 10 秒视为 release 丢失（节点被别的路径换掉时旧
	// 节点收不到 release）自动放行，避免界面永久锁死。
	holdTimeout = 10 * time.Second
	// heldRetryDelay：被按住/拖动压后的重建按这个节拍重查守卫。真按住/拖动
	// 期间绝不重建；守卫解除或 hold 过期后由最后一次重试把 heldInvalidate 补上。
	heldRetryDelay = time.Second
)

// viewNow 取视图所在窗口的时钟：窗口里接近真实时间，Tester 里跟随 Advance
// 推进。hold 的过期判定与重试定时器必须用同一只时钟，否则测试里用 Advance
// 推不动过期。窗口尚未建（或纯逻辑单测）时退回真实时间，保持原口径。
func (a *App) viewNow() time.Time {
	if c := a.viewCtx.Load(); c != nil {
		return c.Now()
	}
	return time.Now()
}

// pressOrMenuGuard 检查「按住/拖滚动条/拖着下拉菜单」三类必须保留节点的
// 状态，不产生补重建副作用；blockPressOrMenu 与歌词子树的压后共用同一套判据。
// 按住超过 holdTimeout 视为 release 丢失自动放行，避免界面永久锁死。
func (a *App) pressOrMenuGuard() (press, menu bool) {
	if a.hold.Load() {
		if at := a.holdAt.Load(); at != 0 && a.viewNow().Sub(time.Unix(0, at)) > holdTimeout {
			a.hold.Store(false)
			a.holdAt.Store(0)
		} else {
			return true, false
		}
	}
	if a.seekDragging.Load() || a.barDrag.Load() {
		return true, false
	}
	if a.drawnMenuOpen() {
		return false, true
	}
	return false, false
}

// blockPressOrMenu 检查三类必须保留节点的状态；命中时记下待补重建并返回
// true。
func (a *App) blockPressOrMenu() bool {
	press, menu := a.pressOrMenuGuard()
	if press {
		a.heldInvalidate.Store(true)
		a.armHeldRetry()
	}
	if menu {
		a.deferred.Store(true)
	}
	return press || menu
}

// armHeldRetry 保证同一时刻只挂一支单次重试定时器：被压后的重建不能只等
// 松手，抬起一旦丢失（例如右键菜单吃掉抬起、hold 一直为真），heldInvalidate
// 就再也没人补，目标页会永远停在 spinner。重复 invalidation 共用这一支，
// 不叠定时器风暴；到点只重查守卫，不直接重建。
func (a *App) armHeldRetry() {
	a.heldRetryMu.Lock()
	defer a.heldRetryMu.Unlock()
	if a.heldRetryStop != nil {
		return
	}
	if onViewThread() {
		a.heldRetryStop = ui.Current().After(heldRetryDelay, a.retryHeldInvalidate)
		return
	}
	// 测试里常从 Tester 帧外直接 state 写后 invalidate，此时没有当前窗口
	// 上下文；拿 View 存下的上下文排进同一只 Tester 时钟，Advance 能推进。
	c := a.viewCtx.Load()
	if c == nil {
		return
	}
	a.heldRetryStop = c.After(heldRetryDelay, a.retryHeldInvalidate)
}

// retryHeldInvalidate 是压后重建的单次重试：守卫仍生效就再挂下一次，绝不
// 在真按住/真拖动期间重建；守卫解除或 hold 过期后把这次重建补上。
func (a *App) retryHeldInvalidate() {
	a.heldRetryMu.Lock()
	a.heldRetryStop = nil
	a.heldRetryMu.Unlock()
	if !a.heldInvalidate.Load() {
		return
	}
	if press, menu := a.pressOrMenuGuard(); press || menu {
		a.armHeldRetry()
		return
	}
	if !a.heldInvalidate.Swap(false) {
		return
	}
	a.invalidateOnView()
}

const (
	// composingRetryDelay：组字期间被压后的重建按这个短节拍重查组字是否
	// 结束。不依赖输入法结束时一定发信号（有的平台组字态跨帧变化），
	// 结束时自然补上；组字一直不结束也有 composingHoldMax 兜底。
	composingRetryDelay = 60 * time.Millisecond
	// composingHoldMax：组字最长压后约 3 秒。到点无条件放行——引用可能
	// 指向已销毁的旧输入框、或者输入法异常没清组字态，不能把重建永久
	// 压死。
	composingHoldMax = 3 * time.Second
)

// composingInput 返回当前是否有搜索输入框正在组字：顶栏搜索浮窗（searchOpen
// 开着且 searchInput 已登记）或当前页列表吸顶搜索框（songView/songInput）。
// 读 Composing 走 Untrack：它是查询，不是订阅（输入法结束另有 Watch 与定时器兜底）。
func (a *App) composingInput() bool {
	if a.searchOpen != nil && a.searchOpen.Peek() {
		if in := a.searchInput.Load(); in != nil && ui.Untrack(func() bool { return in.Composing() }) {
			return true
		}
	}
	if a.songView.Load() == nil {
		return false
	}
	in := a.songInput.Load()
	if in == nil {
		return false
	}
	return ui.Untrack(func() bool { return in.Composing() })
}

// blockComposing 检查搜索框是否正在组字；是则记下待补重建并排一支重查
// 定时器，返回 true 让调用方压后这次整页重建。组字最长压后 composingHoldMax。
func (a *App) blockComposing() bool {
	if !a.composingInput() {
		a.composingMu.Lock()
		a.composingSince = time.Time{}
		a.composingMu.Unlock()
		return false
	}
	a.composingMu.Lock()
	now := a.viewNow()
	if a.composingSince.IsZero() {
		a.composingSince = now
	}
	held := now.Sub(a.composingSince)
	a.composingMu.Unlock()
	if held >= composingHoldMax {
		// 到点无条件放行：清掉组字起点，下一次重新计时。
		a.composingMu.Lock()
		a.composingSince = time.Time{}
		a.composingMu.Unlock()
		return false
	}
	a.composingPending.Store(true)
	a.armComposingRetry()
	return true
}

// armComposingRetry 保证同一时刻只挂一支单次重查定时器（口径同
// armHeldRetry）：重复 invalidation 共用这一支，不叠定时器风暴。
func (a *App) armComposingRetry() {
	a.composingMu.Lock()
	defer a.composingMu.Unlock()
	if a.composingRetryStop != nil {
		return
	}
	if onViewThread() {
		a.composingRetryStop = ui.Current().After(composingRetryDelay, a.retryComposingInvalidate)
		return
	}
	c := a.viewCtx.Load()
	if c == nil {
		return
	}
	a.composingRetryStop = c.After(composingRetryDelay, a.retryComposingInvalidate)
}

// retryComposingInvalidate 是组字期间压后重建的重查：仍在组字且未超过
// 上限就再挂下一次；组字结束（或到点放行）后把这次重建补上。
func (a *App) retryComposingInvalidate() {
	a.composingMu.Lock()
	a.composingRetryStop = nil
	a.composingMu.Unlock()
	a.flushComposingPending()
}

// flushComposingPending 在组字结束（Watch）或重查/关窗兜底时补做被压后的整页
// 重建。不在外层先判 blockComposing 再调 rebuildOnView：守卫统一由 rebuildOnView
// 判一次，否则 3s 上限到点那次放行会被外层先消费、内层重新计时导致永远压后。
// 仍在组字且未超上限时 rebuildOnView 内的 blockComposing 会重记 pending 并续排重查。
func (a *App) flushComposingPending() {
	if !a.composingPending.Load() || a.frame == nil {
		return
	}
	a.rebuildOnView()
}

// rebuildOnView bumps the frame signal in the current handler, effect or
// frame, where the reactive flush happens once at its end: a plain state
// write and the signals it changed then wake the Dynamic once, not twice.
// A Tester has no main loop of its own: it only marks the view for the next
// frame it drives, and rebuilding outside one would leave the new tree
// unlaid until then (see invalidateNow).
func (a *App) rebuildOnView() {
	if a.frame == nil || (a.Win == nil && !a.frameLoopOff) {
		return
	}
	// 带输入框的模态对话框开着时不做整页重建：重建会把 ui.DialogBase 连同
	// TextInput 元素一起换掉，新 textEdit 带出的 clientEditor 指针改变后，
	// Linux 的 SetTextInput 判定 Client != 旧 Client 就 clientComposition.Reset()
	// + gtkIMContextReset()，正在拼的拼音与候选当场被丢弃，光标也被重置到末尾。
	// 所有经过根 frame 的整页重建（invalidate/invalidateAsync/signalChanged/
	// invalidateOverlayData/invalidateNow/update）统一在这里压后，关框后补一次。
	// 对话框自身的输入值与开合都走信号绑定，压后根重建不影响框内交互。
	if a.modalInputDialogOpen() {
		a.dialogPending.Store(true)
		return
	}
	// 正在组字的搜索输入框（顶栏浮窗或页内列表搜索框）同样在这里判唯一一次：
	// 后台回填、面板开关、搜索建议计时器与 invalidateNow 都不在组字中换掉输入框。
	if a.blockComposing() {
		return
	}
	// 真的发生了整页重建：两类压后待补与组字计时起点一并清零，新输入框随新树就位。
	a.dialogPending.Store(false)
	a.composingPending.Store(false)
	a.composingMu.Lock()
	a.composingSince = time.Time{}
	a.composingMu.Unlock()
	a.dirty.Store(false)
	a.frame.Update(func(n int) int { return n + 1 })
}

// invalidateNow rebuilds without the drawn drop-down deferral, for a change
// that must show at once, as opening or closing a panel: waiting for a select
// that is open (or was left open) would make the queue look frozen.
func (a *App) invalidateNow() {
	if a.frame == nil {
		return
	}
	a.heldInvalidate.Store(false)
	a.dirty.Store(true)
	if a.Win != nil {
		a.Win.Update(func() {
			a.heldInvalidate.Store(false)
			a.rebuildOnView()
		})
		return
	}
	// 测试的窗口口径没有帧循环，直接重建；Tester 只标脏，等它自己的下一帧。
	a.rebuildOnView()
}

// onViewThread reports whether the caller can write signals: inside a
// view, a handler, an effect or a frame, where ui.Current is available.
func onViewThread() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = ui.Current()
	return true
}

// isCreatedPlaylist 报告 id 是否是当前登录用户自建的歌单。
// 自建歌单在歌单页列表里（PL.Playlists），tid 即路由参数 id。
func (a *App) isCreatedPlaylist(id int64) bool {
	for _, pl := range a.PL.Playlists() {
		if pl.ID == id {
			return true
		}
	}
	return false
}

// probeCover 封面可用后做取色（url 是封面地址）。
func (a *App) probeCover(url string) {
	if url == "" {
		return
	}
	raw := a.Covers.FetchRaw(url)
	if raw == nil {
		// 还没加载：挂一个加载完成回调再试
		a.Covers.Get(url, a.coverRedrawAsync(func() { a.probeCover(url) }))
		return
	}
	go func() {
		r, ok := colorprobe.DominantFromBytes(raw)
		if !ok {
			return
		}
		// 明暗取 a.dark（由 buildTheme 按 Style.Theme 定），不用
		// mygo.Theme.IsDark()——Linux 上后者会被桌面的 portal 覆盖，
		// 强制浅色时取色映射也会跟着错。
		a.tint.set(r, a.dark.Load())
		a.coverRedrawAsync(a.invalidateAsync)()
	}()
}

// maybeSelfCheck 处理 QUAVER_ROUTE / QUAVER_SCREENSHOT / QUAVER_PLAY_FIRST 自检钩子。
func (a *App) maybeSelfCheck() {
	if route := os.Getenv("QUAVER_ROUTE"); route != "" && a.Win != nil {
		a.Win.Update(func() { a.Router.Push(route) })
	}
	if os.Getenv("QUAVER_PLAY_FIRST") == "1" {
		go func() {
			time.Sleep(2 * time.Second)
			var res struct {
				Songs []backend.Song `json:"songs"`
			}
			var err error
			a.withAPILimit(func() { res, err = a.API.RecommendNewsong() })
			if err != nil {
				fmt.Fprintln(os.Stderr, "play-first:", err)
				return
			}
			a.update(func() {
				songs := toPlayerSongs(res.Songs)
				if len(songs) > 0 {
					a.playListNow(songs, 0)
					a.npOpen.Set(true)
					a.setNPQueue(false)
				}
			})
		}()
	}
	if os.Getenv("QUAVER_REPRO_CLOSE_WINDOW") == "1" {
		go func() {
			time.Sleep(4 * time.Second)
			a.update(func() {
				a.npOpen.Set(false)
				a.reproCloseAt = time.Now().Add(100 * time.Millisecond)
			})
		}()
	}
	if os.Getenv("QUAVER_REPRO_OPEN_NP") == "1" {
		// 复现钩子：不起新歌，只把「正在播放」页打开，用来在真实窗口上
		// 观察歌词页的卡死/崩溃。
		go func() {
			time.Sleep(4 * time.Second)
			a.update(func() { a.npOpen.Set(true) })
		}()
	}
	if shot := os.Getenv("QUAVER_SCREENSHOT"); shot != "" && a.Win != nil {
		delay := 4.0
		if d, err := strconv.ParseFloat(os.Getenv("QUAVER_SCREENSHOT_DELAY"), 64); err == nil && d > 0 {
			delay = d
		}
		win := a.Win
		go func() {
			time.Sleep(time.Duration(delay * float64(time.Second)))
			png, err := win.CapturePage()
			if err != nil {
				fmt.Fprintln(os.Stderr, "screenshot:", err)
				win.Close()
				return
			}
			if err := os.WriteFile(shot, png, 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "screenshot write:", err)
			} else {
				fmt.Fprintln(os.Stderr, "screenshot saved:", shot)
			}
			win.Close()
		}()
	}
}

// ApplyThemeSource 依据配置应用明暗主题来源（启动时调用一次）。
func (a *App) ApplyThemeSource() {
	switch themeMode(a.Conf.String("Style.Theme", themeSystem)) {
	case themeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case themeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// ===== 播放后端选择 =====

// mpvBackendKey 是「使用 MPV 作为播放后端」开关。Linux/Windows 默认关闭：
// Liino 在进程内解码、直连系统音频；打开后改由 mpv 子进程播放（兼容性兜底，
// 也保留 mpv 自己的缓存/断流重连能力）。macOS 上 Liino 仍是实验性后端，
// 默认打开 MPV，避免其严重问题影响播放体验。
const mpvBackendKey = "Playing.MPVBackend"

// PipeWire 自适应采样率：Liino 默认固定 48 kHz；打开 AdaptiveRate 后
// 解码、DSP、环形缓冲与输出流都跟随曲目采样率。SwitchDeviceRate 再让
// PipeWire 把 graph 时钟切到该采样率（node.rate）。
const (
	adaptiveRateKey     = "Playing.AdaptiveRate"
	switchDeviceRateKey = "Playing.SwitchDeviceRate"
)

// mpvBackendDefault 返回「使用 MPV 作为播放后端」的平台默认值。
func mpvBackendDefault() bool {
	return runtime.GOOS == "darwin"
}

// liinoExperimental 表示 Liino 在当前平台是否属于实验性后端。
func liinoExperimental() bool {
	return runtime.GOOS == "darwin"
}

func (a *App) mpvBackendEnabled() bool {
	return a.Conf != nil && a.Conf.Bool(mpvBackendKey, mpvBackendDefault())
}

// newPlaybackEngine 按当前设置构造播放引擎。MPV 不可用时它的构造仍会
// 成功（后台 spawn 失败后是哑引擎），首次播放会把原因报给播放器。
func (a *App) newPlaybackEngine() player.Engine {
	if a.mpvBackendEnabled() {
		return mpvaudio.New()
	}
	return audio.NewWithOptions(a.audioOptions())
}

// audioOptions 读取当前采样率策略。没有配置存储时退回 Liino 默认值
// （固定 48 kHz），方便测试直接构造 App。
func (a *App) audioOptions() audio.Options {
	if a.Conf == nil {
		return audio.Options{}
	}
	return audio.Options{
		AdaptiveRate:     a.Conf.Bool(adaptiveRateKey, false),
		SwitchDeviceRate: a.Conf.Bool(switchDeviceRateKey, false),
	}
}

// applyRatePolicy 把设置推给正在使用的引擎。Liino 在下一首生效；mpv
// 后端不支持时由 player 的可选接口静默忽略。
func (a *App) applyRatePolicy() {
	if a.PL == nil || a.Conf == nil {
		return
	}
	a.PL.SetRatePolicy(
		a.Conf.Bool(adaptiveRateKey, false),
		a.Conf.Bool(switchDeviceRateKey, false),
	)
}

// setMPVBackend 切换播放后端并立即生效：正在播放时从当前进度重新取流，
// 暂停时保留进度。
func (a *App) setMPVBackend(v bool) {
	if a.Conf == nil || a.mpvBackendEnabled() == v {
		return
	}
	a.Conf.Set(mpvBackendKey, v)
	a.settings.mpvInfoAt = time.Time{}
	if a.PL != nil {
		a.PL.SetEngine(a.newPlaybackEngine())
	}
	a.invalidate()
}
