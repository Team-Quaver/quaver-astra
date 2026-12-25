# PermissionFlow

permissionflow 插件检查和请求辅助功能、屏幕录制、麦克风等需要用户授权的系统权限，并引导用户到相应位置授权。在 macOS 上，它会打开系统设置的相应页面，面板随窗口移动，提示用户如何添加应用。插件完全用 Go 编写，没有 JavaScript 包，也无需调用 `mygo.Use`。网页通过应用自己的绑定访问它。

```go
import "github.com/egoist/mygo/plugins/permissionflow"

st, err := permissionflow.Check(permissionflow.Accessibility)
if err == nil && st != permissionflow.Granted {
	st, err = permissionflow.Guide(ctx, permissionflow.Accessibility, permissionflow.GuideOptions{})
}
```

[examples/permissionflow](../../examples/permissionflow) 列出系统的权限及其状态，并以两种方式请求它们。

## 权限

| 权限 | macOS | Windows | 提示（`Request`） | macOS 面板（`Guide`） |
| --- | --- | --- | --- | --- |
| `Accessibility` | 是 | — | 是 | 是 |
| `ScreenRecording` | 是 | — | 是 | 是 |
| `InputMonitoring` | 是 | — | 是 | 是 |
| `FullDiskAccess` | 是，通过读取受保护的文件 | — | — | 是 |
| `AppManagement` | 检查无法判断 | — | — | 是 |
| `DeveloperTools` | 检查无法判断 | — | — | 是 |
| `Microphone` | 是 | 是 | macOS | — |
| `Camera` | 是 | 是 | macOS | — |
| `Calendars` | 是 | — | 是 | — |
| `Reminders` | 是 | — | 是 | — |
| `Bluetooth` | 是 | — | 是 | 是 |
| `MediaAppleMusic` | 检查无法判断 | — | — | 是 |

如果系统不维护这类权限——例如 Windows 对桌面应用只提供麦克风和相机，Linux 对沙箱外的应用则什么都不提供——这些函数会返回 `errors.ErrUnsupported`。`Allowed` 把这一点也考虑在内：它报告应用能否使用某个权限所保护的内容，依据是应用已拥有该权限，或系统并不要求；在浏览器中为 false。

在 macOS 27 至 27.2 上，`Accessibility.Title()` 返回**设备控制与数据访问**。从 [macOS 27.3](https://developer.apple.com/documentation/macos-release-notes/macos-27_3-release-notes) 起，名称改为**系统与 App 保护覆盖**。`Check(Accessibility)` 检查应用能否控制所有应用。如果用户仅允许控制指定的应用，即使系统允许这些操作，检查仍返回 `Denied`。

## 手机上

在 iOS 和 Android 上，插件维护 `Camera`、`Microphone`、`Photos`、`Contacts` 和 `Notifications`，在 Android 上还有 `Location`、`Bluetooth`、`Calendars` 和 `FullDiskAccess`，通过系统的提示请求。应用要声明它请求的每个权限：iOS 上在 Info.plist 中，Android 上在 `android.permissions` 中，否则 `Request` 返回 `ErrUsageDescription`。

在 Android 上，`FullDiskAccess` 是“所有文件访问权限”，让应用按路径读写共享存储中的任何文件，例如 `os.ReadFile("/sdcard/Download/notes.txt")`。从 Android 11 起，它是设置中的一个开关，没有提示：`Guide` 打开应用的开关页面，并在用户打开开关后返回。Android 10 及更早版本通过 `Request` 显示存储权限的提示。应用要声明这三个权限；声明了 `MANAGE_EXTERNAL_STORAGE` 时，`mygo build` 还会保留 Android 10 按路径访问的能力（`requestLegacyExternalStorage`）：

```json
"android": {
  "permissions": ["MANAGE_EXTERNAL_STORAGE", "READ_EXTERNAL_STORAGE", "WRITE_EXTERNAL_STORAGE"]
}
```

```go
st, err := permissionflow.Request(ctx, permissionflow.FullDiskAccess) // Android 11 之前显示提示
if err == nil && st != permissionflow.Granted {
	st, err = permissionflow.Guide(ctx, permissionflow.FullDiskAccess, permissionflow.GuideOptions{})
}
```

Google Play 只允许部分类型的应用（如文件管理器和备份应用）声明 `MANAGE_EXTERNAL_STORAGE`。要读取用户选择的文件，`Dialog.Open` 不需要任何权限：它显示系统的选择器，并给出文件的副本。

## 检查与请求

`Check` 返回权限状态 `Status`，不会询问用户：结果为 `Granted`、`Denied`、`Restricted`（受系统策略或家长控制限制，用户无法在系统设置中更改）、`NotDetermined`（尚未询问），或系统无法判断时的 `Unknown`。macOS 不提供辅助功能、屏幕录制和输入监控权限是否已请求过的信息，因此这些权限在获准前都返回 `Denied`；屏幕录制权限的变化还需重启应用后才能检测到。

`Request` 在系统提供提示时向用户询问。在 macOS 27.3 及更高版本上，请求 `Accessibility` 时，应用可能直接出现在**最近请求**中，系统不显示提示。麦克风、相机、日历、提醒事项和蓝牙的提示需要应用在 Info.plist 中说明请求原因（对应 `macos.infoPlist`，在 `mygo.config.ts` 中配置）。

```ts
export default defineConfig({
  macos: {
    infoPlist: {
      NSMicrophoneUsageDescription: "Notes records the voice memos you start.",
    },
  },
});
```

应用没有这项说明却发起请求时，macOS 会终止该应用，因此 `Request` 改为返回 `ErrUsageDescription`。在应用包之外运行的程序，例如用 `go run` 运行的程序，会以启动它的应用（例如终端）的名义请求权限，获得权限的是该应用。

`Wait` 等待直到应用拥有某个权限，或上下文结束。

## 引导

`Guide` 打开系统设置的相应页面（`OpenSettings` 仅打开页面），并等待用户授予权限。在 macOS 上，如果该页面允许用户添加应用，面板就会跟随系统设置窗口。面板让系统设置保持焦点，用户切换到其他应用时，面板会隐藏。

在 macOS 27.3 及更高版本上，面板在系统设置窗口右侧分步显示操作说明，右侧空间不足时移到左侧。

- 对于**系统与 App 保护覆盖**，`Guide` 先为当前运行的应用请求权限，使其可以出现在 **+ → 最近请求** 中。如果列表中没有该应用，用户可以点按**选取 App…**。如需完全控制，用户可点按**覆盖系统保护**，逐条阅读警告，同意后在每项旁点按**好**，最后在系统设置中确认。
- 对于**完全磁盘访问权限**，[macOS 27.3 移除了直达该页面的链接](https://developer.apple.com/documentation/macos-release-notes/macos-27_3-release-notes#System-Settings)。`OpenSettings` 和 `Guide` 都会打开**隐私与安全**，并请求系统设置滚动到对应的条目。用户点按**完全磁盘访问权限**，再点按应用列表下方的 **+**。
- 对于**屏幕录制**，用户点按**录屏与系统录音**下方的 **+**。文件选择框打开后，面板会显示应用图标。将图标拖入文件列表即可选中应用，即使它位于“应用程序”文件夹之外。用户点按**添加**，随后可点按**以后**，在重新启动应用前继续设置。

面板根据菜单和对话框的位置、大小以及拖放结果高亮当前步骤。它无需读取其他窗口的内容。如果面板没有识别出对话框，用户可以点按对应步骤。点按**最近请求**这一步会显示供**选取 App…** 使用的拖放卡片。权限状态仅由系统的权限检查决定。在较早的系统版本上，面板显示在系统设置下方，用户将应用直接拖入列表。

卡片默认显示正在运行的应用包。`GuideOptions.App` 可更改路径，`Name` 可更改标签。如果路径指向其他应用，`Guide` 会跳过让应用出现在“最近请求”中的权限请求。返回的状态始终属于调用方。

`Guide` 在应用拥有权限、用户关闭面板或系统设置、或上下文结束时返回状态。一次只显示一个面板：另一个 `Guide` 会关闭前一个。在 Windows 上，它打开“设置”的“隐私和安全性”页面，并在应用拥有权限或上下文结束时返回。

从 goroutine 调用 `Request`、`Wait` 和 `Guide`，不要从主线程调用，它们会阻塞主线程：绑定的方法和页面的事件处理器在自己的 goroutine 上运行。`OpenSettings` 和 `Guide` 需要 `App.Run` 已启动。

## 声明

最初的引导参考了 [PermissionFlow](https://github.com/jaywcjlove/PermissionFlow)（MIT，© 小弟调调）。许可证见 [NOTICE.md](../../plugins/permissionflow/NOTICE.md)。

macOS 27.3 及更高版本的引导参考了 Skydive 的设计。它在系统设置旁边高亮当前步骤，并让用户将应用拖入文件选择框。两套引导都由 MyGo 用 Go 实现。
