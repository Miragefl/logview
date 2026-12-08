package tui

import (
	"fmt"
)

// timeFeedback 时间条件反馈：解析错误红字优先，其次显示实际解析出的绝对时间窗口。
// 输入中间态（time: / time:> 等悬空）不闪错误，确定错误才红字。
func (a *App) timeFeedback(q SearchQuery) string {
	if pe := q.ParseError(); pe != "" && !isPartialQuery(a.searchInput) {
		return "  [" + LevelError.Render("✗ time: "+pe) + "]"
	}
	if tr := q.TimeRangeHint(); tr != "" {
		return fmt.Sprintf("  [时间: %s]", tr)
	}
	return ""
}

func (a *App) renderSearchBar() string {
	// 搜索弹窗内已有输入行(含时间反馈),底部不再重复画一遍
	if a.searchMode {
		return ""
	}
	if a.searchInput != "" {
		q := parseSearchQuery(a.searchInput)
		return fmt.Sprintf(" 搜索: %s  [%d/%d匹配] [/修改]%s",
			a.searchInput, a.searchMatchIdx, a.searchMatchCount, a.timeFeedback(q))
	}
	return ""
}
