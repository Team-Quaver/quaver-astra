module github.com/Team-Quaver/quaver-astra

go 1.27.3

require (
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v1.0.0-beta.18
	github.com/godbus/dbus/v5 v5.2.2
	github.com/jixunmoe-go/qrc v0.0.0-20230917162828-866e996416b0
	github.com/team-quaver/liino v0.0.0-00010101000000-000000000000
	github.com/team-quaver/typhoeus-go v0.0.0-00010101000000-000000000000
	golang.org/x/crypto v0.57.0
	golang.org/x/image v0.46.0
	golang.org/x/sys v0.50.0
	golang.org/x/text v0.43.0
)

require (
	github.com/bnema/purego v0.11.0-bnema.3 // indirect
	github.com/bnema/purego-pipewire v0.1.6 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/deploymenttheory/go-bindings-macosplatform v0.20.1 // indirect
	github.com/deploymenttheory/go-bindings-win32 v0.5.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/jfreymuth/oggvorbis v1.0.6 // indirect
	github.com/team-quaver/ffgo v0.0.0 // indirect
	github.com/thesyncim/gopus v0.2.3 // indirect
	github.com/vcaesar/audio-go v0.10.0 // indirect
)

// Typhoeus-go（QQ 音乐后端）以子模块形式随仓库分发，进程内嵌入。
replace github.com/team-quaver/typhoeus-go => ./third_party/Typhoeus-go

// Liino（原生音频管线）同样以子模块随仓库分发。它是独立 module，其
// go.mod 里的 replace 对下游模块不生效，所以这里必须一并转发它自带的
// 两个本地 fork：ffgo（动态加载系统 FFmpeg）与 purego-pipewire。
replace github.com/team-quaver/liino => ./third_party/Liino

replace github.com/team-quaver/ffgo => ./third_party/Liino/third_party/ffgo

replace github.com/bnema/purego-pipewire => ./third_party/Liino/third_party/purego-pipewire

// ffgo / purego-pipewire 用的是 bnema 的 purego fork，MyGo 与我们自己的 FFI
// 用的是 ebitengine/purego。两份 purego 的 dlfcn_stubs.s 都定义全局符号
// `dlopen`，同时链接会报 duplicated definition。shim 保留 bnema 的导入路径，
// 但把所有符号转发给 ebitengine/purego，二进制里只剩一份汇编桩。
replace github.com/bnema/purego => ./third_party/purego-shim

// MyGo Linux GtkGLArea render callbacks must stay on the native thread that
// owns the current OpenGL context; see third_party/mygo/internal/linux/surface.go.
//
// 固定到 1.0.0-beta.18：commit 3770faaa06605dc395c95353ce6d518c97f9f6a3。
// 第三方源码随仓库分发，团队补丁见 mygo-team-patches.diff。
//
// beta.6 时代回移的两个上游 PR 现已随 beta.7/beta.9 上线，补丁里不再保留：
// PR #3077（Linux 滚轮按 GDK 增量滚动）与 PR #3012（Vulkan 改在 GTK 合成所用的
// 首个 GPU 上绘制）。beta.11 起上游自带懒惰的 compositor 装饰判断
// （hasServerDecoration / decorationsChecked），补丁不再提前设置
// b.compositorDecorates。beta.15/beta.16/beta.17/beta.18 未收编下面任何一项团队改动；
// 适配仅跟随上游新代码结构改写合并点：Select 保留上游 #4358 的超长选项虚拟化
// （selectWith 内走 sel.Items），滚动条滑块按下改调上游 e.stopScroll。beta.18 的改写：
//   - Linux 程序身份：上游新增 AppOptions.Slug 并改按 prgname 命名 desktop entry；
//     团队 Identifier 与 setProgramIdentity 保留，并在上游设完 slug 之后覆盖
//     prgname，desktopEntryID 仍优先按 identifier 命名；
//   - 输入法焦点：上游新增 surface.focused 与 focusIn/focusOut（GTK 可能在
//     gtk_widget_has_focus 变 true 之前就发 enter）；团队 updateIMFocus 的
//     「area 持有焦点」因此取 focused || gtkWidgetHasFocus，否则上游
//     TestInputMethodRefocus 会失败，状态去重与抢回焦点逻辑不变；
//   - Release Notes：上游把可选文本选择移到容器（Column().Selectable()），
//     团队的 imageBase / images() 原样保留。
// 仍在补丁里的团队改动：
//   - Linux 程序身份：AppOptions.Identifier、setProgramIdentity、desktopEntryID
//     按 identifier 命名 desktop entry（门户按该 id 注册应用）；
//   - edgeTakesPointer：按住按键时无边框窗口边缘的指针移动归页面（滑块拖到边不卡）；
//   - ui.OnBarDrag / Context.BarDragging：拖动滚动条滑块期间应用可暂缓重建视图；
//   - Context.SystemDark：应用自绘两套外观时仍能读到系统明暗；
//   - ui.SelectOpen / SelectOpenNamed：下拉选项的展开状态由调用方持有，视图重建
//     不会关掉它（复用上游 SelectBaseOpen，并与 Select/SelectNamed 共用 selectWith）；
//   - MYGO_TIMER_STATS：按延时与调用点统计定时器，定位主线程被定时器链占满的卡顿；
//   - updater 插件：Options.Enabled / Check / ImageBase 与 Release，Release Notes
//     里的 Markdown 图片按原格式渲染。
replace github.com/egoist/mygo => ./third_party/mygo
