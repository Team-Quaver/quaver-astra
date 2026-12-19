# 评分

<!-- preview rating 110 -->

`ui.Rating` 创建一行星星，填充的数量由 `*ui.Signal[int]` 给出：单击某颗星设置评分，单击已设置的那颗星则把评分清为 `0`；评分获得键盘焦点时，方向键、Home 和 End 可调整它。

```go
stars := ui.NewSignal(3)

ui.Rating(stars, 5).Label("Rating")
ui.Textf("Rated %d of 5", stars)
```

星星的尺寸取自主题的字号；指针停在上面时，会预览单击将设置的评分。要响应变化，在绑定、`ui.Watch` 或 `ui.Effect` 中读取信号。

## 辅助功能

辅助技术看到一个从 `0` 到 `max` 的滑块（`ui.RoleSlider`），带有当前值，由 `Label` 命名。
