package tui

import (
	"fmt"
	"strings"

	"github.com/mattn/go-runewidth"
)

// buildExportPopup 导出弹窗（s 键）：范围/格式选项 + 路径 + 结果反馈，统一 chrome。
// 定宽与行序分开处理：盒宽按范围/格式行 + 结果行计算（成功行只计前缀、失败行整条计入），不含
// 路径值；渲染顺序固定为 范围 / 格式 / 路径 / （完成后）空行 / 结果行——与旧版一致，失败行在
// 路径行之后。路径值截尾加 …；失败原因超长时保留头尾、中段省略（原因在串尾）。
func (a *App) buildExportPopup(vl int) []string {
	s := a.exportState

	scopeMarker := " "
	if s.Cursor == 0 {
		scopeMarker = "▸"
	}
	scopeOpts := []string{
		fmt.Sprintf("○ 当前筛选(%d条)", len(a.filteredView)),
		fmt.Sprintf("○ 全部缓冲(%d条)", a.buffer.Len()),
	}
	scopeOpts[s.Scope] = strings.Replace(scopeOpts[s.Scope], "○", "●", 1)
	scopeLine := fmt.Sprintf("%s 范围:  %s  %s", scopeMarker, scopeOpts[0], scopeOpts[1])

	formatMarker := " "
	if s.Cursor == 1 {
		formatMarker = "▸"
	}
	formatOpts := []string{"○ 原始", "○ JSON"}
	formatOpts[s.Format] = strings.Replace(formatOpts[s.Format], "○", "●", 1)
	formatLine := fmt.Sprintf("%s 格式:  %s  %s", formatMarker, formatOpts[0], formatOpts[1])

	// 定宽行集合：范围/格式 + 结果行（成功行只计前缀；失败行整条计入——Go 错误串的
	// 原因在末尾,盒宽由它撑开,宽终端才能看全原因;渲染时超长则经 fitReasonLine 保留头尾,窄终端不溢出）
	widthLines := []string{scopeLine, formatLine}
	if s.Done {
		if s.Err != nil {
			widthLines = append(widthLines, fmt.Sprintf("✗ 导出失败: %v", s.Err))
		} else {
			widthLines = append(widthLines, fmt.Sprintf("✓ 已导出 %d 条 → ", s.Exported))
		}
	}
	boxW := a.popupWidth(max(popupContentMax(strings.Join(widthLines, "\n")), displayWidth(" 导出日志 ")), 44)

	// 渲染顺序（与旧版一致）：范围 / 格式 / 路径 / （完成后）空行 / 结果行
	pathMarker := " "
	if s.Cursor == 2 {
		pathMarker = "▸"
	}
	lines := []string{scopeLine, formatLine, fitPathLine(fmt.Sprintf("%s 路径:  ", pathMarker), s.FilePath, boxW-2)}
	if s.Done {
		if s.Err != nil {
			// 失败行已计入盒宽(宽终端看全原因);此处超长时保留头尾、中段省略——
			// 整行 ≤ 盒内宽,且窄终端下末尾的原因仍可见
			lines = append(lines, "", fitReasonLine("✗ 导出失败: ", fmt.Sprintf("%v", s.Err), boxW-2))
		} else {
			lines = append(lines, "", fitPathLine(fmt.Sprintf("✓ 已导出 %d 条 → ", s.Exported), s.FilePath, boxW-2))
		}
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

// fitReasonLine 前缀 + 失败原因截断：整行显示宽不超 maxW。原因超长时保留头尾、中间以 … 省略
// （Go 错误串的原因在末尾，纯截尾会把原因截掉）；尾部拿 2/3 预算——串尾既含原因、也含路径末尾的
// 文件名。宽字符恰好跨在切点上时 runewidth.TruncateLeft 会补 1 个空格占位（库行为，宽度不变）。
func fitReasonLine(prefix, msg string, maxW int) string {
	avail := maxW - displayWidth(prefix)
	if avail < 4 {
		avail = 4 // 极窄终端保底，与 fitPathLine 同口径
	}
	if displayWidth(msg) <= avail {
		return prefix + msg
	}
	headW := (avail - 1) / 3
	tailW := avail - 1 - headW
	return prefix + runewidth.Truncate(msg, headW, "") + "…" + runewidth.TruncateLeft(msg, displayWidth(msg)-tailW, "")
}
