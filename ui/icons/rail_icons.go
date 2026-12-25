package icons

import (
	_ "embed"

	"github.com/go-gui-org/go-gui/gui"
)

// 工具图标，来源 Lucide v1.95.0（ISC）。
var (
	//go:embed zap.svg
	quickConnectSVG string
	//go:embed bookmark.svg
	bookmarksSVG string
	//go:embed bot.svg
	botSVG string
	//go:embed refresh-cw.svg
	backupSVG string
	//go:embed wrench.svg
	toolsSVG string
	//go:embed command.svg
	commandSVG string
	//go:embed settings.svg
	settingsSVG string
	//go:embed square-terminal.svg
	commandsSVG string
	//go:embed folders.svg
	sftpSVG string
	//go:embed chart-line.svg
	perfSVG string
	//go:embed route.svg
	tunnelSVG string
	//go:embed arrow-up-down.svg
	transferSVG string
	//go:embed mcp.svg
	mcpSVG string
)

// RailIconCfg 配置左侧菜单、右侧工具轨与 AI 助手的线性 SVG 图标。
type RailIconCfg = IconCfg

// QuickConnectIcon 绘制 Lucide zap，表示快速连接入口。
func QuickConnectIcon(cfg RailIconCfg) gui.View {
	return svgIcon(quickConnectSVG, cfg.Size, cfg.Color)
}

// BookmarksIcon 绘制 Lucide bookmark，表示书签入口。
func BookmarksIcon(cfg RailIconCfg) gui.View {
	return svgIcon(bookmarksSVG, cfg.Size, cfg.Color)
}

// BotIcon 绘制 Lucide bot，表示 AI 助手。
func BotIcon(cfg RailIconCfg) gui.View {
	return svgIcon(botSVG, cfg.Size, cfg.Color)
}

// BackupIcon 绘制 Lucide refresh-cw，表示备份与恢复入口。
func BackupIcon(cfg RailIconCfg) gui.View {
	return svgIcon(backupSVG, cfg.Size, cfg.Color)
}

// ToolsIcon 绘制 Lucide wrench，表示工具箱入口。
func ToolsIcon(cfg RailIconCfg) gui.View {
	return svgIcon(toolsSVG, cfg.Size, cfg.Color)
}

// CommandPaletteIcon 绘制 Lucide command，表示左侧命令面板入口。
func CommandPaletteIcon(cfg RailIconCfg) gui.View {
	return svgIcon(commandSVG, cfg.Size, cfg.Color)
}

// SettingsIcon 绘制 Lucide settings，表示设置入口。
func SettingsIcon(cfg RailIconCfg) gui.View {
	return svgIcon(settingsSVG, cfg.Size, cfg.Color)
}

// CommandsIcon 绘制 Lucide square-terminal，表示命令片段面板。
func CommandsIcon(cfg RailIconCfg) gui.View {
	return svgIcon(commandsSVG, cfg.Size, cfg.Color)
}

// SFTPIcon 绘制 Lucide folders，表示本地/远端双栏文件管理。
func SFTPIcon(cfg RailIconCfg) gui.View {
	return svgIcon(sftpSVG, cfg.Size, cfg.Color)
}

// PerfIcon 绘制 Lucide chart-line，表示性能监控曲线。
func PerfIcon(cfg RailIconCfg) gui.View {
	return svgIcon(perfSVG, cfg.Size, cfg.Color)
}

// TunnelIcon 绘制 Lucide route，表示端口转发路径。
func TunnelIcon(cfg RailIconCfg) gui.View {
	return svgIcon(tunnelSVG, cfg.Size, cfg.Color)
}

// TransferIcon 绘制 Lucide arrow-up-down，表示上下行传输队列。
func TransferIcon(cfg RailIconCfg) gui.View {
	return svgIcon(transferSVG, cfg.Size, cfg.Color)
}

// MCPIcon 绘制 Simple Icons Model Context Protocol 标志，表示内置 MCP 服务。
func MCPIcon(cfg RailIconCfg) gui.View {
	return svgIcon(mcpSVG, cfg.Size, cfg.Color)
}
