package tui

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

// buildExportPopup 导出弹窗（s 键）：范围/格式选项 + 路径 + 结果反馈，统一 chrome。
// 含路径的两行（路径行、已导出行）不参与定宽（路径可能很长），渲染时把路径值
// 截断到该行放得下盒内宽为止（加 …）。
func (a *App) buildExportPopup(vl int) []string {
	s := a.exportState

	var lines []string

	scopeMarker := " "
	if s.Cursor == 0 {
		scopeMarker = "▸"
	}
	scopeOpts := []string{
		fmt.Sprintf("○ 当前筛选(%d条)", len(a.filteredView)),
		fmt.Sprintf("○ 全部缓冲(%d条)", a.buffer.Len()),
	}
	scopeOpts[s.Scope] = strings.Replace(scopeOpts[s.Scope], "○", "●", 1)
	lines = append(lines, fmt.Sprintf("%s 范围:  %s  %s", scopeMarker, scopeOpts[0], scopeOpts[1]))

	formatMarker := " "
	if s.Cursor == 1 {
		formatMarker = "▸"
	}
	formatOpts := []string{"○ 原始", "○ JSON"}
	formatOpts[s.Format] = strings.Replace(formatOpts[s.Format], "○", "●", 1)
	lines = append(lines, fmt.Sprintf("%s 格式:  %s  %s", formatMarker, formatOpts[0], formatOpts[1]))

	// 定宽：仅按不含路径的正文（范围/格式/失败反馈）；标题" 导出日志 "兜底
	if s.Done && s.Err != nil {
		lines = append(lines, "", fmt.Sprintf("✗ 导出失败: %v", s.Err))
	}
	boxW := a.popupWidth(max(popupContentMax(strings.Join(lines, "\n")), displayWidth(" 导出日志 ")), 44)

	// 含路径的行：截断到盒内可用宽（boxW-2 padding）放得下为止
	pathMarker := " "
	if s.Cursor == 2 {
		pathMarker = "▸"
	}
	lines = append(lines, fitPathLine(fmt.Sprintf("%s 路径:  ", pathMarker), s.FilePath, boxW-2))
	if s.Done && s.Err == nil {
		lines = append(lines, "", fitPathLine(fmt.Sprintf("✓ 已导出 %d 条 → ", s.Exported), s.FilePath, boxW-2))
	}

	box := renderPopupBox(popupChrome("导出日志", boxW)+strings.Join(lines, "\n"), boxW)
	return a.overlayToVL(box, vl, true)
}

// fitPathLine 前缀 + 路径截断：整行显示宽不超 maxW，路径超长时以 … 收尾。
func fitPathLine(prefix, path string, maxW int) string {
	avail := maxW - displayWidth(prefix)
	if avail < 4 {
		avail = 4 // 极窄终端保底：至少留 3 字符 + …
	}
	return prefix + runewidth.Truncate(path, avail, "…")
}
