

[![Listed on Awesome MyGo](img/astra-intro.webp)](https://awesomemygo.dev/apps/quaver-astra)

# Quaver Music Astra

现代、美观的跨平台第三方 Q 音客户端，现已轻装上阵

<p align="center">
  <img src="img/astra.webp" width="480">
</p>

Quaver （Music） Astra，是一个基于 MyGO 的，使 Quaver Music 轻量化为目的的第三方 QQ 音乐客户端。以复用 Typhoeus Go 后端，而非重复造轮子，Astra 名字取自《绝区零》角色耀嘉音（Astra Yao）。

- **UI**：[MyGo](https://github.com/egoist/mygo) 1.0 的原生 UI 工具包（`ui` 包）——保留式视图 + 信号：视图只建一次，长期状态放在信号里，只有绑定到变化信号的属性、布局与绘制会更新；由 MyGo 在 GPU 上直接绘制（Linux 走 GTK4 + GSK：有 GPU 时用 Vulkan，无 GPU 回退 Cairo），不开 WebKitGTK，窗口秒开、内存占用小。 
- **系统/网络后端**：[Typhoeus-go](https://github.com/Team-Quaver/typhoeus-go)（子模块 `third_party/Typhoeus-go`），Quaver Music 同款的后端工具，只不过不再成为子进程，而在客户端内
- **音频后端**：[Liino](https://github.com/Team-Quaver/liino)（子模块 `third_party/Liino`），由 Liino 负责与系统解码库/FFmpeg 通信解码音频流，且负责 DSP 和出声工作。

> [!CAUTION]
> 真爱音乐，尊重正版，音乐平台不易，该应用**不提供盗版 QQ 音乐曲目服务！**

> [!CAUTION]
> **Fuck Anthropic, BPC**：
>
> 本项目禁止使用 Claude 系列模型，Claude 家族 Harness 贡献，本项目有权关闭因使用 Claude 的合并请求

> [!CAUTION]
> 真爱音乐，尊重正版，音乐平台不易，该应用**不提供盗版 QQ 音乐曲目服务！**

> [!WARNING]
> **免责声明**：
>
> 本软件属于 **Vibe Coding** 产物，仅有限代码的 Review 与有限环境下的功能测试（Windows / Linux 的 X86_64）做审计，不做任何可用性担保，按**原样**发行
>
> 已在 openSUSE、Fedora、Windows 测试

## 

<p align="center">
  <img src="img/dark.webp" width="480">
</p>

<p align="center">
  <img src="img/nowplaying.webp" width="480">
</p>

<p align="center">
  <img src="img/songlist.webp" width="480">
</p>

<p align="center">
  <img src="img/search.webp" width="480">
</p>


## 构建与运行

依赖：

- Go 1.27+（Linux 需 GTK4 4.14+）
- **Liino 运行库**（播放必需）：
  - Linux：系统 FFmpeg 共享库（`libavformat` / `libavcodec` / `libavutil` / `libswresample`，装 `ffmpeg` 或发行版的 `ffmpeg-libs` 即可）与 PipeWire，设置 → 关于页会显示解码后端/输出驱动的自检结果。
  - Windows：WinRT `Windows.Media.Core` / `AudioGraph` + WASAPI（Windows N 版需 Media Feature Pack）；Ogg/Opus 依赖 Microsoft Store 的「Web Media Extensions」，WinRT 打不开时回退 WMF，容器仍不支持再回退系统 FFmpeg DLL。
  - macOS：AVFoundation + Go 语言的 OGG 配套解码库 + Core Audio；同样在需要时回退系统 FFmpeg 动态库。

```sh
git clone --recurse-submodules https://github.com/Team-Quaver/quaver-astra
cd quaver-astra
go build .
./quaver-astra
```

Windows 的图标与版本信息资源在 CI 里由
[go-winres](https://github.com/tc-hib/go-winres) 从 `winres/` 现场生成
（macOS 的 icns 同样在打包脚本里从 `img/app-icon.png` 现场缩放生成）。
本地构建 Windows 版想带图标时执行一次：
`go install github.com/tc-hib/go-winres@v0.3.3 && go-winres make --in winres/winres.json --out rsrc --arch amd64,arm64`。

测试：

```sh
go test ./...
go test -race ./internal/...
```



自检钩子（开发用）：

- `QUAVER_ROUTE=<path>` 启动后导航到指定路由
- `QUAVER_SCREENSHOT=<png>` + `QUAVER_SCREENSHOT_DELAY=<秒>` 延时截图后退出
- `QUAVER_PLAY_FIRST=1` 自动播一首新歌（验证播放链路）
- `QUAVER_CONFIG_DIR=<dir>` 自定义配置目录
- `XDG_CACHE_HOME=<dir>`（Linux）改变默认音乐缓存位置；用户自定义位置存在配置里的 `Playing.LocalCacheDir`，不读 `QUAVER_CACHE_DIR`（那个变量在内嵌后端眼里等于「平台默认」，写进去会让设置页的「恢复默认」失效）

## 与主项目（Quaver Music）的差异

Astra 缺少以下内容：本地音乐。

## 许可

AGPL-3.0-Only（见 [LICENSE](LICENSE)）。第三方依赖见 go.mod；MyGo（MIT）、Typhoeus-go、Liino（AGPL-3.0，子模块）、jixunmoe-go/qrc（MIT，QRC 本地兜底解码）。
