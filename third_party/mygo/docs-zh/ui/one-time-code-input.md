# 一次性验证码输入

<!-- preview one-time-code-input 160 -->

`ui.OneTimeCodeInput` 创建一排用于一次性验证码的方框，用于登录、两步验证或邮箱验证等界面。它编辑一个 `*ui.Signal[string]`，默认为六位数字。这些方框是同一个文本框：一个光标、一个选择、一份编辑历史，对系统的输入法、自动填充和辅助技术来说也是一个文本框。

```go
code := ui.NewSignal("")

ui.OneTimeCodeInput(code).
	OnComplete(func(c string) { verify(c) }).
	Label("Verification code")
```

键入时从左边起依次填入方框，并移到下一个方框；光标所在的方框带强调色边框，空方框中显示光标。Backspace 删除光标前的字符，Delete 删除方框中的字符，Left 和 Right 在方框之间移动，单击会移到所单击的方框，或最后一个字符之后。在已有字符的方框上键入会替换它；验证码填满后，键入会替换最后一个字符。用 Tab 进入时，光标位于已有内容之后。

粘贴时会略去空格、短横线以及验证码不接受的字符，因此 `123-456` 和 `Your code: 123 456` 都会填入 `123456`。在部分填写的验证码中粘贴，会从光标处起覆盖之后的方框，能放下多少就覆盖多少；完整的验证码，无论是粘贴的、输入法输入的，还是系统自动填充的，都会替换整个值，不论光标在哪里。

用户的编辑填满最后一个方框时，`OnComplete` 以验证码为参数运行；完整的验证码替换已填满的验证码时，它会再次运行；修改已填满验证码中的一个方框则不会运行它。应用在信号上设置的值也不会运行它，且不会被截断到长度。

## 选项

| 方法 | 作用 |
|---|---|
| `Length(n)` | `n` 个方框，默认 6 个 |
| `Groups(sizes...)` | 方框分组，组间显示短横线，如 `Groups(3, 3)`；长度为各组之和 |
| `Alphanumeric()` | 除数字外也接受字母；手机的屏幕键盘显示字母 |
| `Accept(fn)` | 接受 `fn` 接受的字符，并按它返回的字符映射 |
| `Masked(v)` | `v` 为 true 时，每个方框显示圆点而不是字符 |
| `OnComplete(fn)` | 验证码填满时运行 |
| `OnSubmit(fn)` | 在其中按 Enter 时运行 |

用 `Accept` 可以把键入的大小写字母都变成大写的验证码：

```go
upper := func(r rune) (rune, bool) {
	r = unicode.ToUpper(r)
	return r, r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
ui.OneTimeCodeInput(code).Accept(upper).Label("Recovery code")
```

中文或日文输入法输入的全角数字和字母，会以 ASCII 字符进入。

该字段是一个元素：`Disabled`、`Invalid`、`Label`、`AutoFocus` 等都作用于它。`Invalid` 用 `s.Palette.Danger` 绘制方框的边框，例如验证码错误时：

```go
wrong := ui.NewSignal(false)
ui.OneTimeCodeInput(code).
	OnComplete(func(c string) { wrong.Set(!check(c)) }).
	Label("Verification code").
	Invalid(wrong)
```

## 外观

方框的高度由字体决定，约为 1.75 行，宽度略小于高度。字段的样式决定方框的外观：`s.FontSize` 决定字符的大小，进而决定方框的大小；`s.Gap` 决定方框之间的间距，`s.Radius` 决定圆角，`s.TextColor` 决定字符颜色，`s.CaretColor` 决定光标颜色。在拉伸字段的列中，方框保持自身宽度，位于起始处；给出 `s.Width` 或 `s.Grow` 时，方框会填满字段。

## 自动填充

该字段告诉系统它保存的是一次性验证码（`ui.AutofillOneTimeCode`）：iOS 在键盘上方提供短信中的验证码，Android 的自动填充提供短信验证码，浏览器使用 `autocomplete="one-time-code"`，macOS 使用 `NSTextContentTypeOneTimeCode`。验证码作为一次插入进入，填满所有方框。手机显示数字键盘，使用 `Alphanumeric` 时显示字母键盘。

## 从右到左

在从右到左的窗口中，方框仍然从左到右排列，因为那里的验证码也是这样书写和阅读的，Left 仍然移到前一个方框。字段比方框宽时，方框位于窗口方向的起始处。

## 辅助功能

辅助技术看到一个由 `Label` 命名的文本框（`ui.RoleTextField`），其值为验证码。为空时，它以窗口的语言读出“6-digit code”（使用 `Alphanumeric` 时为“6-character code”，中文界面中为“6 位数字验证码”和“6 位验证码”）；应用没有给出 `Label` 时，这也是它的名称。遮盖的验证码是密码框，辅助技术不读出其中任何内容。
