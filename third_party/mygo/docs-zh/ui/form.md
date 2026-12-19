# 表单

<!-- preview form 340 -->

`ui.Field` 为它的函数构建的控件加上标签：标签会为辅助技术命名控件，单击标签会聚焦控件，或单击复选框、开关或单选按钮。`Description` 和 `Error` 在控件下方添加文本，辅助技术会连同控件一起读取；错误还会把控件的值标记为无效，文本输入则用主题的 `Danger` 颜色绘制边框。两者都接收字符串，或给出字符串的函数、信号或记忆值；错误为空时，控件保持有效：

```go
email := ui.NewSignal("")
emailError := ui.NewMemo(func() string {
	if v := email.Get(); v != "" && !strings.Contains(v, "@") {
		return "Enter an email address."
	}
	return ""
})

ui.Field("Email", func() {
	ui.TextInput(email)
}).Description("For receipts.").Error(emailError)
```

控件是函数构建的第一个可获得焦点的元素，或这样的一组元素，如[时间输入](time-input.md)或[列表](list.md)。`Control` 返回它。会检查键入内容的控件，如[小数输入](decimal-input.md)，也在下方显示它的消息。

## 表单

字段的标签位于控件上方，与 Web 上一样。在 `ui.Form` 中，字段的标签位于控件旁独立的一列，如同 macOS 的表单：向末端对齐，宽度与最宽的一致，并在控件上居中。字段的描述和错误位于控件下方，在控件所在的列中。出现和消失的字段（`ui.Show`）会随其标签一同移动这一列。

```go
ui.Form(func() {
	ui.Field("Name", func() { ui.TextInput(name) })
	ui.Field("Plan", func() { ui.Select(plan, plans) })
	ui.Field("Sound", func() { ui.Switch(sound, "") })
})
```

## 字段组

`ui.Fieldset` 用一个组标题把字段归为一组，组标题同时为该组命名；其中字段的标签与表单中的其他标签对齐，`Disabled` 会禁用其中所有字段：禁用元素内部的内容不接收按下，Tab 也会跳过它。

```go
ui.Form(func() {
	ui.Field("Name", func() { ui.TextInput(name) })
	ui.Fieldset("Notifications", func() {
		ui.Field("Email", func() { ui.Checkbox(mail, "Weekly summary") })
		ui.Field("Sound", func() { ui.Switch(sound, "") })
	}).Disabled(func() bool { return !signedIn.Get() })
})
```

本身就带名称的控件（如带文本的复选框）会保留自己的名称，字段的标签则命名它们所在的组。

## 自己的标签

自行绘制控件说明文字的视图，例如组件自身布局中位于输入框上方的文本，用 `LabelledBy` 把两者关联起来，如同 Web 上的 `<label
for>`：这段文本代替控件的 `Label` 为辅助技术命名控件，单击它会聚焦控件，或单击复选框、开关或单选按钮，与字段的标签一样。标签可以在控件之前或之后：

```go
caption := ui.Text("Card number").Style(muted)
ui.TextInput(card).LabelledBy(caption)

ui.Row().Style(s.Gap(8)).Children(func() {
	agree := ui.Checkbox(agreed, "")
	agree.LabelledBy(ui.Text("I agree to the terms"))
})
```

## 自己的提示和错误

若视图把提示或错误消息作为独立元素绘制，而不放在字段的 `Description` 和 `Error` 中，可以用 `DescribedBy` 和 `ErrorMessage` 让辅助技术读到它们，作用如同 `aria-describedby` 和 `aria-errormessage`。`Invalid` 在没有消息的情况下把值标记为无效，例如用户留空的必填字段，其消息在表单提交后才显示；`Description` 用一段不显示的文本描述元素：

```go
hint := ui.Text("As printed on the card").Style(muted)
ui.Field("Name", func() {
	ui.TextInput(name).Invalid(func() bool { return touched.Get() && name.Get() == "" })
}).DescribedBy(hint)
```

在字段上使用时，它们作用于该字段的控件，与 `Description` 和 `Error` 一样；在包含控件的元素上使用时，如[数字输入](number-input.md)的行，也作用于其中的控件。每个无效来源分别计算：`Invalid(false)` 不影响字段的 `Error`，也不影响控件自己对键入内容的检查。

## 样式

无效的元素显示其样式的 `Invalid` 状态，合并到其他状态之上，例如文本输入的 `Danger` 边框：

```go
ui.TextInput(code).Invalid(bad).Style(
	s.Invalid(s.BorderColor(s.Palette.Danger), s.Background(s.Palette.Surface)),
)
```

## 辅助功能

辅助技术以字段的标签读取控件，先读错误，再读描述；存在错误或 `Invalid` 如此指明时，值被视为无效。字段组是以组标题命名的组。
