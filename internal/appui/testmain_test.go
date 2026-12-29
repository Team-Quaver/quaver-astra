package appui

import (
	"fmt"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMain 给整个包的 UI 测试注册一份自带的中文字体子集。
//
// 用户反馈 / 病根：CI 的 ubuntu-24.04 runner 只装了 ffmpeg 和拉丁字体，没有
// 任何 CJK 字体。缺中文字形时 fontconfig 找不到替代字体，中文不落墨、宽度
// 退化成 tofu 框甚至 Pango 报 font==NULL，导致依赖高亮文字像素、标题折行和
// 卡片几何的回归测试在 CI 失败、在本机却全绿。
// 这条守住什么：包内测试在进程启动前统一把子集字体加进 fontconfig 应用字体集，
// sans-serif 的中文回退因此始终命中这份固定字体，不再依赖机器装了什么字体。
// 字体是 Source Han Sans CN 的 OFL 1.1 子集（改名为 Quaver Test CJK，许可证见
// testdata/LICENSE-QuaverTestCJK.txt），仅测试使用，不进发布构建。
func TestMain(m *testing.M) {
	data, err := os.ReadFile("testdata/QuaverTestCJK.otf")
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取测试中文字体失败：%v\n", err)
		os.Exit(1)
	}
	// family 与字体内部改名后的 family 一致：注册后它进入 fontconfig 应用字体集，
	// sans-serif 遇到中文时由 fontconfig 自动回退到它（无需 App 改 Style.FontMode）。
	if err := ui.RegisterFont(data, "Quaver Test CJK"); err != nil {
		fmt.Fprintf(os.Stderr, "注册测试中文字体失败：%v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
