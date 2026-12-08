package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// buildSearchPopup returns the popup box lines (only the box itself, no full-area fill).
func (a *App) buildSearchPopup() []string {
	var content strings.Builder

	// tab bar: 搜索 | 高亮 | 隐藏
	tabs := []string{"搜索", "高亮", "隐藏"}
	var tabParts []string
	for i, t := range tabs {
		if i == a.searchTab {
			tabParts = append(tabParts, PopupActiveTabStyle.Render(" "+t+" "))
		} else {
			tabParts = append(tabParts, PopupTabStyle.Render(" "+t+" "))
		}
	}
	content.WriteString(strings.Join(tabParts, "  ") + "\n" + popupTabSep(min(60, a.width-4)) + "\n\n")

	switch a.searchTab {
	case 1:
		a.renderHighlightSection(&content)
	case 2:
		a.renderHideSection(&content)
	default:
		a.renderSearchSection(&content)
	}

	return a.popupBox(content.String())
}

// searchInputLines 搜索分区的输入行 + 可选的时间反馈行(时间条件随输入留在弹窗内,
// 底部搜索栏在弹窗态不再重复)。
func (a *App) searchInputLines() string {
	s := a.inputLine(a.searchInput, a.searchCursor, "输入搜索词，支持 field:value AND/OR") + "\n"
	if fb := strings.TrimSpace(a.timeFeedback(parseSearchQuery(a.searchInput))); fb != "" {
		s += " " + fb + "\n" // 补 1 空格与输入行同缩进
	}
	return s
}

func (a *App) renderSearchSection(content *strings.Builder) {
	if a.timePresetMode {
		a.renderTimePresetList(content)
		content.WriteString(a.searchInputLines())
		return
	}
	if a.searchHistMode {
		a.renderSearchHistoryList(content)
		content.WriteString(a.searchInputLines())
		return
	}
	content.WriteString(a.searchInputLines())
}

// renderSearchHistoryList 渲染历史列表（搜索=最新在上；高亮/隐藏=高频在上），最多 8 行，光标跟随滚动。
// 列表内容随当前分区（搜索/高亮/隐藏）取对应历史。
func (a *App) renderSearchHistoryList(content *strings.Builder) {
	hist := a.currentTabHistory()
	n := len(hist)
	if n == 0 {
		return
	}
	content.WriteString(HelpKeyStyle.Render("历史") + "\n")
	maxRows := 8
	if n < maxRows {
		maxRows = n
	}
	// 滚动窗口起点：保证 searchHistCursor 可见
	start := 0
	if a.searchHistCursor > maxRows-1 {
		start = a.searchHistCursor - maxRows + 1
	}
	for i := 0; i < maxRows; i++ {
		row := start + i // 列表第 i 个可见行
		if row >= n {
			break
		}
		item := a.histRowAt(hist, row) // 搜索=时序倒序;高亮/隐藏=频次快照序
		prefix := "  "
		rowStyle := DetailDimStyle
		if row == a.searchHistCursor {
			prefix = SelArrowStyle.Render("▶ ")
			rowStyle = SelArrowStyle // 光标行文字高亮（橙色粗体，与 ▶ 同色系）
		}
		content.WriteString(prefix + " " + rowStyle.Render(item) + "\n")
	}
	content.WriteString("\n")
}

func (a *App) renderHighlightSection(content *strings.Builder) {
	if a.searchHistMode {
		a.renderSearchHistoryList(content)
		content.WriteString(a.inputLine(a.highlightInput, a.highlightCursor, "高亮关键词，逗号分隔") + "\n")
		return
	}
	if len(a.highlights) > 0 {
		content.WriteString(DetailDimStyle.Render("当前高亮:") + "\n")
		for i, kw := range a.highlights {
			colorIdx := i % len(HighlightColors)
			// 与主界面同款:彩色粗体+下划线,无底色块(与搜索命中的底色块区分)
			style := lipgloss.NewStyle().Foreground(HighlightColors[colorIdx]).Bold(true).Underline(true)
			prefix := "  "
			if i == a.searchWordIdx { // B2：词表光标（C-jC-k 导航/C-d 删除选中）
				prefix = SelArrowStyle.Render("▶ ")
			}
			content.WriteString(fmt.Sprintf("%s %s\n", prefix, style.Render(kw)))
		}
		content.WriteString("\n")
	}
	content.WriteString(a.inputLine(a.highlightInput, a.highlightCursor, "高亮关键词，逗号分隔") + "\n")
}

func (a *App) renderHideSection(content *strings.Builder) {
	if a.searchHistMode {
		a.renderSearchHistoryList(content)
		content.WriteString(a.inputLine(a.hideInput, a.hideCursor, "隐藏关键词，逗号分隔") + "\n")
		return
	}
	if len(a.hides) > 0 {
		content.WriteString(DetailDimStyle.Render("当前隐藏:") + "\n")
		for i, kw := range a.hides {
			prefix := "  "
			if i == a.searchWordIdx { // B2：词表光标（C-jC-k 导航/C-d 删除选中）
				prefix = SelArrowStyle.Render("▶ ")
			}
			content.WriteString(fmt.Sprintf("%s %s %s\n", prefix, HideMarkStyle.Render("✕"), DetailDimStyle.Render(kw)))
		}
		content.WriteString("\n")
	}
	content.WriteString(a.inputLine(a.hideInput, a.hideCursor, "隐藏关键词，逗号分隔") + "\n")
}

// inputLine renders an input field with a cursor block at cursor position.
func (a *App) inputLine(input string, cursor int, placeholder string) string {
	if input == "" {
		return fmt.Sprintf(" %s", DetailDimStyle.Underline(true).Render(placeholder+" "))
	}
	runes := []rune(input)
	pos := cursor
	if pos > len(runes) {
		pos = len(runes)
	}
	return fmt.Sprintf(" %s", lipgloss.NewStyle().Underline(true).Render(
		fmt.Sprintf("%s█%s", string(runes[:pos]), string(runes[pos:]))))
}

// popupBox wraps content in a centered popup box and splits into lines.
func (a *App) popupBox(content string) []string {
	boxW := min(60, a.width-4)
	box := PopupBoxStyle.Width(boxW).Render(content)
	return strings.Split(box, "\n")
}
