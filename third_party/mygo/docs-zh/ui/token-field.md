# 标记字段

<!-- preview token-field 260 -->

`ui.TokenField` 创建一个标记字段，如标签或邮件收件人，编辑一个 `*ui.Signal[[]string]`：标记显示为小标签，每个都带一个移除它的按钮，后面是一个输入框，按 Enter 或逗号会添加已输入的内容；输入框为空时按 Backspace 会移除最后一个标记。输入框下方显示包含已输入文本的建议，以它开头的排在前面，已成为标记的不再列出：Up 和 Down 在建议之间移动，Enter 或单击添加一项。

```go
tags := ui.NewSignalFunc([]string{"go"}, slices.Equal[[]string])
ui.TokenField(tags, allTags).Label("Tags")
```

建议是一个切片，或给出它的函数、信号或 memo；`[]string(nil)` 表示不提供建议。`Label` 为字段的输入框命名，`Placeholder` 在输入框为空时显示一段文字，如“Add a tag…”；`Style` 设置字段的布局。小标签填满字段后会换到更多行（[换行](layout.md#换行)），输入框占用最后一行剩余的空间，剩余不足 80 DIP 时则独占一行；添加标记只会单独创建它的小标签，并重新布局字段。

## 随输入给出建议

`Query` 把一个 `*ui.Signal[string]` 绑定到正在输入的文本，供应用据此查找建议，如在服务器上的通讯录中查找邮件收件人：信号跟随输入变化，输入法正在组合的文本在提交后才进入，与文本输入的值相同；添加标记会清空它。设置它会设置输入框中的文本，如应用从草稿开始时那样。应用把查到的结果作为字段的建议传入（一个信号），并自行匹配：字段按给定的内容和顺序显示它们，只排除已成为标记的，而不再筛选包含该文本的，这样忽略重音的查找可以为“emile”建议 Émile。

要在用户停止输入后才查找，用 `Context.After` 等待停顿，再用 `Context.Post` 把 goroutine 查到的结果送回：

```go
const pause = 300 * time.Millisecond

c := ui.Current()
query := ui.NewSignal("")
found := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
ui.TokenField(app.to, found).Label("To").Query(query)

var cancel func()
ui.Watch(query.Get, func(q, _ string) {
	if cancel != nil {
		cancel()
	}
	cancel = c.After(pause, func() {
		go func() {
			hits := app.book.Suggest(q) // shown as given: "emile" finds Émile
			c.Post(func() {
				if q == query.Peek() { // no newer text since
					found.Set(hits)
				}
			})
		}()
	})
})
```

## 辅助功能

辅助技术看到由 `Label` 命名的输入框：它是一个组合框，其建议补全已输入的内容（`aria-autocomplete="list"`），显示建议时处于展开状态；没有建议也没有 `Query` 时，它是一个文本框。每个小标签的按钮以应用的语言命名为“Remove”加上它的标记。
