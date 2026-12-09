# Vela patch

基于上游 `github.com/go-gui-org/go-term` **v0.21.0**。

升级流程：整目录覆盖为上游版本 → 按下面补丁清单重新打补丁 → 跑 Stream / ScreenText / BlockInput 相关测试 → 手工验证。

## 补丁清单

| # | 文件 | 类型 | 目的 |
| - | ---- | ---- | ---- |
| 1 | `term/stream.go` | 新增文件 | 导出 `Stream` / `NewWithStream`，远程会话（SSH/串口）不建本地 PTY 也能驱动仿真器 |
| 2 | `term/widget_screen.go`、`term/widget_screen_test.go` | 新增文件 | 导出 `Term.ScreenText`：屏幕 + scrollback 尾部的纯文本，供 AI 上下文读取；alt-screen 下只回当前屏 |
| 3 | `term/widget_cfg.go`、`term/widget.go`、`term/widget_clipboard.go`、`term/widget_mouse.go`、`term/widget_state.go`、`term/block_input_test.go` | 改 / 新增 | 空闲锁定：`Cfg.OnInteract` 报告用户点击/滚轮/指针移动；`Cfg.BlockInput` 在锁定时丢掉写向 PTY 的用户输入（含粘贴路径） |

## 1. term/stream.go（新增）

上游无此文件。`Stream` 的方法集与内部 `ptyIO` 一致，`NewWithStream` 转调 `newWithPTY`。升级后保留 / 重新放回即可。

## 2. term/widget_screen.go（新增）

上游无此文件，升级后保留 / 重新放回即可。`ScreenText` 只读 `grid.Mu` 下的
`rowsText`/`ContentRows`，不改解析与渲染路径；alt-screen（`grid.AltActive`）
时强制忽略 scrollback 参数——alt 下 `g.Scrollback` 仍属主屏，混排会误导调用方。
`term/widget_screen_test.go` 随文件一起放回。

## 3. 空闲锁定钩子（改 cfg + 写入门 + 指针活动）

上游 `Cfg.OnInput` 只能观察按键/粘贴，且**不能拦截**写入。空闲锁定还需要：

- 知道用户在终端上点了、滚了、动了指针（重置计时）
- 锁屏时丢掉键盘与鼠标上报（对话框槽被别的 Dialog 顶掉时仍不能把键送进 SSH）

改动要点：

| 位置 | 内容 |
| ---- | ---- |
| `term/widget_cfg.go` | 新增 `Cfg.OnInteract func()`、`Cfg.BlockInput func() bool`（nil = 不拦截 / 不报告） |
| `term/widget.go` | `inputBlocked` / `reportInteract`；`writeBytes` / `writeRaw` 入口若 `BlockInput()` 为真则直接 return（`OnInput` 也不触发） |
| `term/widget_clipboard.go` | `pasteText` 同样受 `BlockInput` 约束（粘贴不走 `writeRaw`，否则 `SendInput(InputPaste)` / 剪贴板粘贴会绕过锁屏） |
| `term/widget_mouse.go` | `writeMouse` 同样受 `BlockInput` 约束；`onClick` / `onMouseScroll`（非零 delta）/ 坐标变化的 `onMouseMove` 调用 `reportInteract` |
| `term/widget_state.go` | `mouseState.lastInteractX/Y`，避免无位移的 move 刷 `OnInteract` |
| `term/block_input_test.go` | 新增：`BlockInput` 为真时 `writeRaw` / `writeBytes` / `pasteText` 不写 PTY |

业务侧接法（不在本补丁文件内，升级时对照）：`ui/app/controller.go` 的 `attachSession` 里设置 `OnInput` / `OnInteract` → `NoteActivity()`，`BlockInput` → `IdleLocked()`。

升级后若上游已提供等价钩子，可删掉本段本地补丁，改为接官方 API。

## 升级后自检

```bash
rg -n 'func NewWithStream' third_party/go-term/term/stream.go
rg -n 'func \(t \*Term\) ScreenText' third_party/go-term/term/widget_screen.go
rg -n 'OnInteract|BlockInput' third_party/go-term/term/widget_cfg.go
rg -n 'func \(t \*Term\) inputBlocked|func \(t \*Term\) reportInteract' third_party/go-term/term/widget.go
```

```bash
cd third_party/go-term && go test ./term/ -count=1 -run 'ScreenText|BlockInput|NewWithStream'
```

手工：连 SSH 后直接打字有输出；AI 上下文能读到当前屏幕文本；开启空闲锁定并超时后，主窗口锁屏且按键进不了远程会话，解锁后恢复。
