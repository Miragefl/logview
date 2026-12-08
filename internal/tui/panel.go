package tui

import (
	"fmt"
	"strings"

	"github.com/Miragefl/logview/internal/model"
)

func (a *App) renderFieldsPanel() string {
	var items []string
	for i, f := range model.AllFields {
		cb := DetailDimStyle.Render(CheckboxUnchecked)
		if a.fieldMask.IsVisible(f) {
			cb = DetailLabelStyle.Render(CheckboxChecked)
		}
		prefix := "  "
		nameStyle := DetailValueStyle
		if a.panelFocus && i == a.fieldCursor {
			// 光标行：▶ + 橙色高亮（与选择器列表同一套焦点语言）
			prefix = SelArrowStyle.Render("▶ ")
			nameStyle = SelArrowStyle
		}
		items = append(items, prefix+" "+cb+" "+nameStyle.Render(headerLabel(f)))
	}
	return strings.Join(items, "\n")
}

func (a *App) buildStatsPanel(vl int) []string {
	// calculate stats from filteredView
	counts := map[string]int{
		"DEBUG": 0, "INFO": 0, "WARN": 0, "ERROR": 0, "OTHER": 0,
	}
	for _, line := range a.filteredView {
		lv := strings.ToUpper(line.Level())
		switch {
		case lv == "DEBUG" || lv == "DBG":
			counts["DEBUG"]++
		case lv == "INFO":
			counts["INFO"]++
		case lv == "WARN" || lv == "WARNING":
			counts["WARN"]++
		case lv == "ERROR" || lv == "ERR" || lv == "FATAL":
			counts["ERROR"]++
		default:
			counts["OTHER"]++
		}
	}

	total := len(a.filteredView)
	bufTotal := a.buffer.Len()

	var rows []string
	for _, lvl := range []string{"ERROR", "WARN", "INFO", "DEBUG"} {
		c := counts[lvl]
		pct := 0.0
		if total > 0 {
			pct = float64(c) / float64(total) * 100
		}
		rows = append(rows, fmt.Sprintf("  %-8s %6d (%5.1f%%)", lvl, c, pct))
	}
	if counts["OTHER"] > 0 {
		pct := float64(counts["OTHER"]) / float64(total) * 100
		rows = append(rows, fmt.Sprintf("  %-8s %6d (%5.1f%%)", "OTHER", counts["OTHER"], pct))
	}
	tail := fmt.Sprintf("  显示: %d  总计: %d  隐藏: %d", total, bufTotal, bufTotal-total)

	// 定宽：先按正文（不含通栏分隔线）算，分隔线随 boxW 通栏（popupTabSep），不再写死 30
	base := append(append([]string{}, rows...), tail)
	boxW := a.popupWidth(max(popupContentMax(strings.Join(base, "\n")), displayWidth(" 统计 ")), 44)
	rows = append(rows, popupTabSep(boxW), tail)

	box := renderPopupBox(popupChrome("统计", boxW)+strings.Join(rows, "\n"), boxW)
	return a.overlayToVL(box, vl, false)
}
