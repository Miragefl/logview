package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Miragefl/logview/internal/model"
)

// handleDetailKeys 详情面板按键：C-j/C-k 联动移动光标（面板内容跟随，方向键兜底），Esc/d/Enter/q 关闭。
func (a *App) handleDetailKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter", "q", "d":
		a.detailMode = false
	case "ctrl+j", "down":
		// 边界取 viewLines:非混入态等价 filteredView(零行为变化);混入态详情内导航可达尾部混入行
		if a.cursor < len(a.viewLines())-1 {
			a.cursor++
			a.detailClampOffset()
		}
	case "ctrl+k", "up":
		if a.cursor > 0 {
			a.cursor--
			a.detailClampOffset()
		}
	case "y":
		a.yankLines(a.cursor, a.cursor)
	}
	return a, nil
}

// detailClampOffset 面板模式下移动光标后把视口拉回可见范围。
func (a *App) detailClampOffset() {
	vl := a.visibleLines() - 1 // 表头占 1 行
	if vl < 1 {
		vl = 1
	}
	if a.cursor < a.offset {
		a.offset = a.cursor
	} else if a.cursor >= a.offset+vl {
		a.offset = a.cursor - vl + 1
	}
}

// buildDetailPanel d 键详情面板：完整字段 + 消息全文（wrap，JSON 自动美化）+ 原始行，
// 统一 chrome（标题 + 通栏分隔线）。
// 行源取 viewLines:混入态光标可落插入行,详情须显示该行本体(filteredView 坐标会取错行)。
func (a *App) buildDetailPanel(vl int) []string {
	lines := a.viewLines()
	if len(lines) == 0 || a.cursor < 0 || a.cursor >= len(lines) {
		return a.buildLogLines(vl)
	}
	line := lines[a.cursor]

	// message/raw 的 wrap 依赖盒宽：先按下限/封顶定宽拼正文，再按实际内容宽校一次
	boxW := a.popupWidth(0, 60)
	inner := boxW - 8 // padding/边框/缩进预留
	if inner < 20 {
		inner = 20
	}

	var content strings.Builder
	row := func(label, val string) {
		content.WriteString(DetailLabelStyle.Render(padDisplayWidth(label, 8)) + " " + DetailValueStyle.Render(val) + "\n")
	}
	if !line.Time().IsZero() {
		row("time", line.Time().Format("2006-01-02 15:04:05.000"))
	}
	if line.Level() != "" {
		row("level", line.Level())
	}
	if line.Raw.Source != "" {
		row("source", line.Raw.Source)
	}
	if line.Thread() != "" {
		row("thread", line.Thread())
	}
	if line.TraceID() != "" {
		row("traceId", line.TraceID())
	}
	if line.Logger() != "" {
		row("logger", line.Logger())
	}

	msg := lineMsg(line)
	if p := prettyPrintJSON(msg); p != msg {
		msg = p // JSON 消息自动美化缩进
	}
	content.WriteString(DetailLabelStyle.Render("message") + "\n")
	for _, wl := range wrapAnsiText(msg, inner) {
		content.WriteString("  " + DetailValueStyle.Render(wl) + "\n")
	}
	content.WriteString(DetailLabelStyle.Render("raw") + "\n")
	for _, wl := range wrapAnsiText(line.Raw.Text, inner) {
		content.WriteString("  " + DetailDimStyle.Render(wl) + "\n")
	}

	// 高度预算：正文行数 ≤ vl-5（标题+分隔线+空行+上下边框；不足 4 取 4），保证盒高
	// 不超过日志区、底边框完整。超出时保留前面的行、丢弃剩余行，末尾追加暗色省略提示。
	rows := strings.Split(strings.TrimRight(content.String(), "\n"), "\n")
	budget := vl - 5
	if budget < 4 {
		budget = 4
	}
	if len(rows) > budget {
		dropped := len(rows) - budget + 1
		rows = append(rows[:budget-1:budget-1],
			DetailDimStyle.Render(fmt.Sprintf("(其余 %d 行未显示)", dropped)))
	}
	body := strings.Join(rows, "\n")

	// 字段值可能超出预估宽（字段行不 wrap）：按实际内容再定一次宽（封顶内生效）
	boxW = a.popupWidth(max(popupContentMax(body), displayWidth(" 行详情 ")), 60)
	box := renderPopupBox(popupChrome("行详情", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}

// lineMsg 行正文：解析出的 message，无则回退原始行。
func lineMsg(line *model.ParsedLine) string {
	if line.Message() != "" {
		return line.Message()
	}
	return line.Raw.Text
}

func prettyPrintJSON(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return s
	}
	if s[0] != '{' && s[0] != '[' {
		return s
	}
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(s), "", "  ") == nil {
		return buf.String()
	}
	return s
}

// compactDetailJSON 把多行 JSON 压缩成单行（详情栏单行显示，避免撑破布局）。
func compactDetailJSON(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || (s[0] != '{' && s[0] != '[') {
		return s
	}
	var out bytes.Buffer
	if json.Compact(&out, []byte(s)) == nil {
		return out.String()
	}
	return s
}
