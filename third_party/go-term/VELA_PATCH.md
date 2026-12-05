# Vela patch

基于上游 `github.com/go-gui-org/go-term` **v0.21.0**。

升级流程：整目录覆盖为上游版本 → 按下面补丁清单重新打补丁 → 跑 Stream / ScreenText 相关测试 → 手工验证。

## 补丁清单

| # | 文件 | 类型 | 目的 |
| - | ---- | ---- | ---- |
| 1 | `term/stream.go` | 新增文件 | 导出 `Stream` / `NewWithStream`，远程会话（SSH/串口）不建本地 PTY 也能驱动仿真器 |
| 2 | `term/widget_screen.go`、`term/widget_screen_test.go` | 新增文件 | 导出 `Term.ScreenText`：屏幕 + scrollback 尾部的纯文本，供 AI 上下文读取；alt-screen 下只回当前屏 |

## 1. term/stream.go（新增）

上游无此文件。`Stream` 的方法集与内部 `ptyIO` 一致，`NewWithStream` 转调 `newWithPTY`。升级后保留 / 重新放回即可。

## 2. term/widget_screen.go（新增）

上游无此文件，升级后保留 / 重新放回即可。`ScreenText` 只读 `grid.Mu` 下的
`rowsText`/`ContentRows`，不改解析与渲染路径；alt-screen（`grid.AltActive`）
时强制忽略 scrollback 参数——alt 下 `g.Scrollback` 仍属主屏，混排会误导调用方。
`term/widget_screen_test.go` 随文件一起放回。

## 升级后自检

```bash
rg -n 'func NewWithStream' third_party/go-term/term/stream.go
rg -n 'func \(t \*Term\) ScreenText' third_party/go-term/term/widget_screen.go
```

手工：连 SSH 后直接打字有输出；AI 上下文能读到当前屏幕文本。
