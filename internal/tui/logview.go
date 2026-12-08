package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/Miragefl/logview/internal/model"
	"github.com/Miragefl/logview/internal/stacktrace"
	"github.com/mattn/go-runewidth"
)

const scrollOff = 5

// lineNumStyle 行号前缀的暗淡样式。
var lineNumStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))

// prefixLineNums 给 wrap 后的行首加行号前缀（首行行号、续行空白对齐）。
func prefixLineNums(wrapped []string, lineIdx, total int) []string {
	if len(wrapped) == 0 {
		return wrapped
	}
	nw := len(fmt.Sprintf("%d", total))
	numStr := fmt.Sprintf("%*d │ ", nw, lineIdx+1)
	pad := fmt.Sprintf("%*s │ ", nw, "")
	wrapped[0] = lineNumStyle.Render(numStr) + wrapped[0]
	for j := 1; j < len(wrapped); j++ {
		wrapped[j] = lineNumStyle.Render(pad) + wrapped[j]
	}
	return wrapped
}

// buildLogLines returns rendered lines for the log area.
func (a *App) buildLogLines(vl int) []string {
	if vl < 1 {
		vl = 1
	}

	if a.autoscroll && len(a.viewLines()) > 0 {
		a.cursor = len(a.viewLines()) - 1
	}

	if a.wrapMode {
		return a.buildWrapLines(vl)
	}

	// --- normal mode: cursor wraps, other lines truncated ---

	// pre-render cursor line to know its wrap height
	cursorWrapped := []string{""}
	cursorHeight := 1
	if a.cursor >= 0 && a.cursor < len(a.viewLines()) {
		cursorWrapped = a.renderLineWrapped(a.viewLines()[a.cursor], a.cursor)
		cursorHeight = len(cursorWrapped)
	}

	// how many single-line entries fit alongside the wrapped cursor
	singleSlots := vl - cursorHeight
	if singleSlots < 0 {
		singleSlots = 0
	}

	// calculate start based on scroll anchor, counting visual lines (not indices)
	var start int
	switch a.scrollAnchor {
	case 1: // zt: cursor at top
		start = a.cursor
	case 2: // zz: cursor at center
		start = a.visualStartFrom(a.cursor, singleSlots/2)
	case 3: // zb: cursor at bottom
		start = a.visualStartFrom(a.cursor, singleSlots)
	default: // auto: scrolloff
		if a.autoscroll {
			start = a.visualStartFrom(a.cursor, singleSlots)
		} else {
			start = a.offset
			beforeCursor := a.visualLinesBetween(start, a.cursor)
			if beforeCursor < scrollOff {
				start = a.visualStartFrom(a.cursor, scrollOff)
			} else if beforeCursor > vl-scrollOff-cursorHeight {
				start = a.visualStartFrom(a.cursor, vl-scrollOff-cursorHeight)
			}
		}
	}
	a.offset = start

	var lines []string
	rendered := make(map[int]bool)

	addLine := func(idx int) {
		if g := a.foldedGroup(idx); g != nil && !rendered[g.Start] {
			rendered[g.Start] = true
			// 行内键帽取自键位表(keymap-registry),与提示条/帮助同源
			hint := keycapOf(CtxMain, "ctrl+e") + "展开"
			if a.expanded[g.Start] {
				hint = keycapOf(CtxMain, "ctrl+e") + "收起"
			}
			lines = append(lines, FoldedStyle.Render(fmt.Sprintf("  (折叠 %d 行) [%s]", g.End-g.Start, hint)))
		} else if g == nil {
			// vim-copy(Final Review I3):字符选区行强制 wrap 不截断——所见即所选
			// (普通路径 renderLine 被 MaxWidth 截断丢尾,选区尾部不可见)
			if _, _, sel := a.charSelRowRange(idx); sel && idx != a.cursor {
				w := a.contentWidth()
				if w < 1 {
					w = 1
				}
				wrapped := wrapAnsiText(a.renderLineText(a.viewLines()[idx], idx), w)
				if a.showLineNum {
					wrapped = prefixLineNums(wrapped, idx, len(a.viewLines()))
				}
				for _, wl := range wrapped {
					lines = append(lines, lipgloss.NewStyle().MaxWidth(w).Render(wl))
				}
				return
			}
			lines = append(lines, a.renderLine(a.viewLines()[idx], false, idx))
		}
	}

	// fill before cursor
	for i := start; i < a.cursor; i++ {
		addLine(i)
	}

	// cursor line(s)
	lines = append(lines, cursorWrapped...)

	// fill after cursor until we reach vl
	for i := a.cursor + 1; i < len(a.viewLines()) && len(lines) < vl; i++ {
		addLine(i)
	}

	// pad or trim to exactly vl
	for len(lines) < vl {
		lines = append(lines, "")
	}
	if len(lines) > vl {
		lines = lines[:vl]
	}

	return lines
}

// buildWrapLines renders all lines with word wrap enabled.
func (a *App) buildWrapLines(vl int) []string {
	w := a.contentWidth()
	if w < 1 {
		w = 1
	}
	var start int
	switch a.scrollAnchor {
	case 1:
		start = a.cursor
	case 2:
		start = a.visualStartFromWrap(a.cursor, vl/2)
	case 3:
		start = a.visualStartFromWrap(a.cursor, vl-1)
	default:
		if a.autoscroll {
			start = a.visualStartFromWrap(a.cursor, vl-1)
		} else {
			start = a.offset
			// cursor jumped above viewport
			if a.cursor < start {
				start = a.cursor
			} else if a.cursor > start {
				// count visual rows from start, check if cursor beyond viewport
				rows := 0
				seen := make(map[int]bool)
				for i := start; i <= a.cursor && i < len(a.viewLines()); i++ {
					if g := a.foldedGroup(i); g != nil {
						if seen[g.Start] {
							continue
						}
						seen[g.Start] = true
						rows++
						i = g.End
						continue
					}
					text := a.renderLineText(a.viewLines()[i], i)
					rows += len(wrapAnsiText(text, w))
				}
				if rows > vl {
					start = a.visualStartFromWrap(a.cursor, vl-1)
				}
			}
		}
	}
	a.offset = start

	var lines []string
	rendered := make(map[int]bool)

	for i := start; i < len(a.viewLines()) && len(lines) < vl; i++ {
		// folded group handling
		if g := a.foldedGroup(i); g != nil {
			if rendered[g.Start] {
				continue
			}
			rendered[g.Start] = true
			// 行内键帽取自键位表(keymap-registry),与提示条/帮助同源
			hint := keycapOf(CtxMain, "ctrl+e") + "展开"
			if a.expanded[g.Start] {
				hint = keycapOf(CtxMain, "ctrl+e") + "收起"
			}
			lines = append(lines, FoldedStyle.Render(fmt.Sprintf("  (折叠 %d 行) [%s]", g.End-g.Start, hint)))
			if len(lines) >= vl {
				break
			}
			continue
		}

		isCursor := i == a.cursor
		inVisual := a.visualMode && i >= min(a.visualStart, a.cursor) && i <= max(a.visualStart, a.cursor)
		var text string
		if isCursor {
			text = a.renderLineTextWithBg(a.viewLines()[i], SelectedBgColor, SelectedFgColor, i)
		} else if inVisual && !a.visualChar {
			text = a.renderLineTextWithBg(a.viewLines()[i], VisualBgColor, VisualFgColor, i)
		} else {
			// vim-copy:字符选区行区间注入走 renderLineText(charSelRowRange)
			text = a.renderLineText(a.viewLines()[i], i)
			// 混入态插入行:剥内层列色统一暗色(内层 SGR 会覆盖外层 dim)+ ┆ 行首标记
			// (wrap 文本生成前加,行号前缀照现有顺序);非混入态 ctxDim 恒 false,路径不变
			if a.ctxDim(i) {
				text = DetailDimStyle.Render("┆ " + model.StripANSI(text))
			}
		}
		wrapped := wrapAnsiText(text, w)
		if a.showLineNum {
			wrapped = prefixLineNums(wrapped, i, len(a.viewLines()))
		}

		for _, wl := range wrapped {
			lines = append(lines, lipgloss.NewStyle().MaxWidth(w).Render(wl))
			if len(lines) >= vl {
				break
			}
		}
	}

	for len(lines) < vl {
		lines = append(lines, "")
	}
	if len(lines) > vl {
		lines = lines[:vl]
	}
	return lines
}

// foldedGroup 返回 viewLines 第 lineIdx 行所属的折叠堆栈组(组首行不折叠;已展开 nil)。
// 混入态(ctxLines 非空)一律返回 nil:混入视图显示原始快照行,索引是快照坐标,
// 而 stGroups 是 filteredView 坐标——错位查表会把快照行误渲染成 (折叠 N 行) 占位
// 并吞掉组内后续行,故混入态禁折叠。
func (a *App) foldedGroup(lineIdx int) *stacktrace.Group {
	if len(a.ctxLines) > 0 {
		return nil
	}
	for i := range a.stGroups {
		g := &a.stGroups[i]
		if lineIdx > g.Start && lineIdx <= g.End && !a.expanded[g.Start] {
			return g
		}
	}
	return nil
}

// skipFolded adjusts target to skip over collapsed stacktrace groups.
// dir: +1 for downward, -1 for upward. Returns adjusted index.
func (a *App) skipFolded(target, dir int) int {
	for {
		g := a.foldedGroup(target)
		if g == nil {
			return target
		}
		if dir > 0 {
			target = g.End + 1
		} else {
			target = g.Start
		}
	}
}

// visualLinesBetween counts visual lines from startIdx to endIdx (exclusive),
// treating each folded group as 1 placeholder line.
func (a *App) visualLinesBetween(startIdx, endIdx int) int {
	if endIdx <= startIdx {
		return 0
	}
	rendered := make(map[int]bool)
	count := 0
	for i := startIdx; i < endIdx; i++ {
		g := a.foldedGroup(i)
		if g != nil {
			if rendered[g.Start] {
				continue
			}
			rendered[g.Start] = true
			count++
			i = g.End
			continue
		}
		count++
	}
	return count
}

// visualStartFrom walks backward from cursor, counting visual lines
// (each folded group = 1 placeholder line), returns the start index
// that produces exactly n visual lines before cursor.
// visualStartFromWrap walks backward from cursor, counting visual rows
// (each log entry wrapped to terminal width), returns the start index
// that produces exactly targetRows visual rows before cursor.
func (a *App) visualStartFromWrap(cursor, targetRows int) int {
	if targetRows <= 0 || cursor <= 0 {
		return cursor
	}
	w := a.contentWidth()
	if w < 1 {
		w = 1
	}
	rendered := make(map[int]bool)
	rows := 0
	for i := cursor - 1; i >= 0; i-- {
		g := a.foldedGroup(i)
		if g != nil {
			if rendered[g.Start] {
				continue
			}
			rendered[g.Start] = true
			rows++
			if rows >= targetRows {
				return g.Start + 1
			}
			i = g.Start + 1
			continue
		}
		text := a.renderLineText(a.viewLines()[i], i)
		rows += len(wrapAnsiText(text, w))
		if rows >= targetRows {
			return i
		}
	}
	return 0
}

func (a *App) visualStartFrom(cursor, n int) int {
	if n <= 0 || cursor <= 0 {
		return cursor
	}
	rendered := make(map[int]bool)
	count := 0
	for i := cursor - 1; i >= 0; i-- {
		g := a.foldedGroup(i)
		if g != nil {
			if rendered[g.Start] {
				continue
			}
			rendered[g.Start] = true
			count++
			if count >= n {
				return g.Start + 1
			}
			i = g.Start + 1
			continue
		}
		count++
		if count >= n {
			return i
		}
	}
	return 0
}

// headerLabels 字段显示名(表头/字段设置面板/行详情共用一套,技术名词保留英文)。
// raw 非解析字段(不进 AllFields),仅行详情的原始行段使用。
var headerLabels = map[model.Field]string{
	model.FieldTime:    "时间",
	model.FieldLevel:   "级别",
	model.FieldSource:  "来源",
	model.FieldThread:  "线程",
	model.FieldTraceID: "Trace",
	model.FieldLogger:  "Logger",
	model.FieldMessage: "消息",
	model.Field("raw"): "原始行",
}

// headerLabel 字段显示名:查 headerLabels,未登记字段(如 rules.yaml 自定义字段)回落原名。
func headerLabel(f model.Field) string {
	if label, ok := headerLabels[f]; ok {
		return label
	}
	return string(f)
}

// renderHeaderLine 渲染表头行:跟随字段可见性,列宽与数据列严格对齐
// (来源列经 a.colWidth 取会话内动态宽,与数据行 sourceLabel 补齐宽度一致)。
func (a *App) renderHeaderLine() string {
	var parts []string
	for _, f := range model.AllFields {
		if !a.fieldMask.IsVisible(f) {
			continue
		}
		styled := DetailDimStyle.Render(headerLabel(f))
		w := a.colWidth(f)
		if f == model.FieldLevel {
			w = 5
		}
		if w > 0 {
			styled = padDisplayWidth(styled, w)
		}
		parts = append(parts, styled)
	}
	return "  " + strings.Join(parts, "  ")
}

// renderLineWrapped renders the cursor line with selected background baked into each field.
func (a *App) renderLineWrapped(line *model.ParsedLine, lineIdx int) []string {
	text := SelArrowStyle.Render("▶ ") + a.renderLineTextWithBg(line, SelectedBgColor, SelectedFgColor, lineIdx)
	w := a.contentWidth()
	if w < 1 {
		w = 1
	}
	result := wrapAnsiText(text, w)
	if a.showLineNum && len(result) > 0 {
		result = prefixLineNums(result, lineIdx, len(a.viewLines()))
	}
	return result
}

// applyHighlights 叠加搜索命中高亮与用户自定义高亮词。
// 两类命中按明暗双域区分(2026-10-12 用户需求,弃用搜索底色块):
// 搜索=暗色系前景+粗体(同查询多词按索引轮换);高亮词=亮色系+粗体+下划线。
func (a *App) applyHighlights(text string) string {
	if a.searchInput != "" {
		q := a.currentQuery()
		for i, kw := range q.HighlightKeywords() {
			colorIdx := i % len(SearchColors)
			style := lipgloss.NewStyle().Foreground(SearchColors[colorIdx]).Bold(true)
			text = highlightTextWithStyle(text, kw, style)
		}
	}
	for i, kw := range a.highlights {
		if kw == "" {
			continue
		}
		colorIdx := i % len(HighlightColors)
		// 高亮词=亮色系粗体+下划线前景,无底色;与搜索命中(暗色无下划线)双维度区分
		style := lipgloss.NewStyle().Foreground(HighlightColors[colorIdx]).Bold(true).Underline(true)
		text = highlightTextWithStyle(text, kw, style)
	}
	return text
}

// cursorLineEq 行是否当前光标行(渲染注入字符光标块的判定,指针比较)。
func (a *App) cursorLineEq(line *model.ParsedLine) bool {
	vl := a.viewLines()
	return a.cursor >= 0 && a.cursor < len(vl) && vl[a.cursor] == line
}

// renderLineText builds the full text of a line without truncation or selection styling.
// lineIdx 供 vim-copy 字符光标/选区注入(非日志区调用传 -1 跳过)。
func (a *App) renderLineText(line *model.ParsedLine, lineIdx int) string {
	var parts []string
	fi := 0 // tui-word-field:非 message 可见字段栏序(与 visibleFieldAt 同源)
	for _, f := range model.AllFields {
		if !a.fieldMask.IsVisible(f) {
			continue
		}
		val := line.Get(f)
		cw := a.colWidth(f)
		if val == "" {
			if cw > 0 {
				parts = append(parts, strings.Repeat(" ", cw)) // 空字段占位，保持列对齐
			}
			if f != model.FieldMessage {
				fi++
			}
			continue
		}
		var styled string
		switch f {
		case model.FieldLevel:
			styled = LevelStyle(val).Render(padLevel(val))
		case model.FieldSource:
			srcStyle := lipgloss.NewStyle().Foreground(SourceColors[0])
			if idx, ok := a.sourceColorIdx[val]; ok {
				srcStyle = lipgloss.NewStyle().Foreground(SourceColors[idx%len(SourceColors)])
			}
			// 来源列已在 sourceLabel 内截断+补齐到列宽,这里只套前景色
			styled = srcStyle.Render(a.sourceLabel(val))
		case model.FieldTime:
			styled = TimeStyle.Render(fitFieldVal(f, val))
		case model.FieldTraceID:
			styled = TraceIDStyle.Render(fitFieldVal(f, val))
		case model.FieldThread:
			styled = ThreadStyle.Render(fitFieldVal(f, val))
		case model.FieldMessage:
			// vim-copy:选区底纹+光标块一次注入(在样式/compactJSON 前,纯文本
			// rune 域;compactJSON 遇 ESC 非 JSON 兜底返回原串)
			from, to, selOK := a.charSelRowRange(lineIdx)
			curCol := -1
			if a.cursorCol >= 0 && a.cursorLineEq(line) {
				curCol = a.cursorCol
			}
			if selOK || curCol >= 0 {
				val = markSelAndCursor(val, from, to, curCol)
			}
			styled = compactJSON(val)
		default:
			styled = fitFieldVal(f, val)
		}
		if cw > 0 && f != model.FieldLevel && f != model.FieldSource {
			styled = padDisplayWidth(styled, cw)
		}
		// tui-word-field:光标行字段域栏位逆视频高亮(与 message 光标块同视觉族)
		if f != model.FieldMessage && a.fieldFocus == fi && a.cursorLineEq(line) {
			styled = lipgloss.NewStyle().Reverse(true).Render(styled)
		}
		if f != model.FieldMessage {
			fi++
		}
		parts = append(parts, styled)
	}
	return a.applyHighlights(strings.Join(parts, "  "))
}

// renderLineTextWithBg renders line text with a forced background color on every field,
// so inner ANSI resets don't break the selection background.
// lineIdx 供 vim-copy 字符光标/选区注入(非日志区调用传 -1 跳过)。
func (a *App) renderLineTextWithBg(line *model.ParsedLine, bg lipgloss.Color, fg lipgloss.Color, lineIdx int) string {
	var parts []string
	fi := 0 // tui-word-field:非 message 可见字段栏序(与 visibleFieldAt 同源)
	for _, f := range model.AllFields {
		if !a.fieldMask.IsVisible(f) {
			continue
		}
		val := line.Get(f)
		cw := a.colWidth(f)
		if val == "" {
			if cw > 0 {
				parts = append(parts, lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", cw)))
			}
			if f != model.FieldMessage {
				fi++
			}
			continue
		}
		var styled string
		switch f {
		case model.FieldLevel:
			// 选中行保留级别徽章原色，徽章即定位锚点
			styled = LevelStyle(val).Render(padLevel(val))
		case model.FieldSource:
			// 来源列已在 sourceLabel 内截断+补齐到列宽,这里只套背景+前景
			styled = SourceStyle.Background(bg).Foreground(fg).Render(a.sourceLabel(val))
		case model.FieldTime:
			styled = TimeStyle.Background(bg).Foreground(fg).Render(fitFieldVal(f, val))
		case model.FieldTraceID:
			styled = TraceIDStyle.Background(bg).Foreground(fg).Render(fitFieldVal(f, val))
		case model.FieldThread:
			styled = ThreadStyle.Background(bg).Foreground(fg).Render(fitFieldVal(f, val))
		default:
			// vim-copy:光标行 message 选区底纹+光标块一次注入(样式 Render 前)
			if f == model.FieldMessage {
				from, to, selOK := a.charSelRowRange(lineIdx)
				curCol := -1
				if a.cursorCol >= 0 && a.cursorLineEq(line) {
					curCol = a.cursorCol
				}
				if selOK || curCol >= 0 {
					val = markSelAndCursor(val, from, to, curCol)
				}
			}
			styled = lipgloss.NewStyle().Background(bg).Foreground(fg).Render(fitFieldVal(f, val))
		}
		if cw > 0 && f != model.FieldLevel && f != model.FieldSource {
			styled = padDisplayWidth(styled, cw)
		}
		// tui-word-field:光标行字段域栏位逆视频高亮(renderLineText 同款)
		if f != model.FieldMessage && a.fieldFocus == fi && a.cursorLineEq(line) {
			styled = lipgloss.NewStyle().Reverse(true).Render(styled)
		}
		if f != model.FieldMessage {
			fi++
		}
		parts = append(parts, styled)
	}
	text := strings.Join(parts, "  ")
	return a.applyHighlights(text)
}

func (a *App) renderLine(line *model.ParsedLine, selected bool, lineIdx int) string {
	text := a.renderLineText(line, lineIdx)
	prefix := "  "
	if a.bookmarks[line.Raw.Seq] {
		prefix = BookmarkStyle.Render("▸ ")
	}
	if selected {
		prefix = SelArrowStyle.Render("▶ ")
	}
	text = prefix + text
	if a.showLineNum {
		total := len(a.viewLines())
		w := len(fmt.Sprintf("%d", total))
		numStr := fmt.Sprintf("%*d │ ", w, lineIdx+1)
		text = lineNumStyle.Render(numStr) + text
	}
	// 混入态插入行:剥内层列色统一暗色(内层 SGR 会覆盖外层 dim)+ ┆ 行首标记;非混入态 ctxDim 恒 false 路径不变
	if a.ctxDim(lineIdx) {
		return DetailDimStyle.Render("┆ " + model.StripANSI(text))
	}
	// vim-copy:整行 VISUAL 背景仅行级模式;字符级选区行背景在 message 区间
	// (renderLineText 注入),此处不再整行铺底
	inVisualRange := a.visualMode && !a.visualChar && lineIdx >= min(a.visualStart, a.cursor) && lineIdx <= max(a.visualStart, a.cursor)
	cw := a.contentWidth()
	if selected && !inVisualRange {
		truncated := lipgloss.NewStyle().MaxWidth(cw).Render(text)
		return SelectedStyle.Width(cw).Render(truncated)
	}
	if inVisualRange {
		truncated := lipgloss.NewStyle().MaxWidth(cw).Render(text)
		return VisualStyle.Width(cw).Render(truncated)
	}
	return text
}

func highlightTextWithStyle(text, query string, style lipgloss.Style) string {
	if query == "" {
		return text
	}
	lowerText := strings.ToLower(text)
	lowerQuery := strings.ToLower(query)
	qLen := len(lowerQuery)
	var result strings.Builder
	i := 0
	for i <= len(lowerText)-qLen {
		if lowerText[i:i+qLen] == lowerQuery {
			result.WriteString(style.Render(text[i : i+qLen]))
			i += qLen
		} else {
			result.WriteByte(text[i])
			i++
		}
	}
	for ; i < len(text); i++ {
		result.WriteByte(text[i])
	}
	return result.String()
}

// wrapAnsiText wraps text at the given display width, preserving ANSI escape codes.
// Active SGR sequences are tracked and replayed at line breaks so wrapped
// sub-lines keep the current color/style state.
func wrapAnsiText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	var cur strings.Builder
	var activeSGR []string
	col := 0
	i := 0
	runes := []rune(text)
	for i < len(runes) {
		if runes[i] == '' {
			var seq strings.Builder
			seq.WriteRune(runes[i])
			i++
			for i < len(runes) {
				seq.WriteRune(runes[i])
				if (runes[i] >= 'a' && runes[i] <= 'z') || (runes[i] >= 'A' && runes[i] <= 'Z') {
					i++
					break
				}
				i++
			}
			s := seq.String()
			cur.WriteString(s)
			// track SGR sequences (ending with 'm') for replay on line break
			if len(s) >= 3 && s[len(s)-1] == 'm' {
				inner := s[2 : len(s)-1]
				if inner == "0" || inner == "" {
					activeSGR = activeSGR[:0]
				} else {
					activeSGR = append(activeSGR, s)
				}
			}
			continue
		}
		rw := 1
		if runes[i] > 0x7f {
			rw = 2
		}
		if col+rw > width {
			lines = append(lines, cur.String())
			cur.Reset()
			for _, s := range activeSGR {
				cur.WriteString(s)
			}
			col = 0
		}
		cur.WriteRune(runes[i])
		col += rw
		i++
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

// compactJSON compresses JSON string to single line, returns original if not JSON.
func compactJSON(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return s
	}
	if s[0] != '{' && s[0] != '[' {
		return s
	}
	var buf bytes.Buffer
	if json.Compact(&buf, []byte(s)) == nil {
		return buf.String()
	}
	return s
}

// contentWidth 日志内容区宽度（终端宽 - 左右边框 "│ " + " │" 共 4 列）。
func (a *App) contentWidth() int {
	w := a.width - 4
	if w < 1 {
		w = 1
	}
	return w
}

// columnWidths 字段固定列宽（message 弹性不设限），保证 message 列起点恒定。
var columnWidths = map[model.Field]int{
	model.FieldTime:    12,
	model.FieldThread:  10,
	model.FieldTraceID: 12,
	model.FieldLogger:  20,
}

// sourceColW 来源列动态宽度:会话内见过的最大来源标签显示宽,clamp 到 [4,24]
// (下限 4 保住表头"来源"标签,上限 24 防超长 pod 名挤占消息区)。
func (a *App) sourceColW() int {
	return max(4, min(24, a.maxSrcW))
}

// colWidth 各字段列宽:来源列显式配置优先,未配置走会话内动态宽度;其余字段固定列宽。
func (a *App) colWidth(f model.Field) int {
	if f == model.FieldSource {
		if w := columnWidths[f]; w > 0 {
			return w
		}
		return a.sourceColW()
	}
	return columnWidths[f]
}

// sourceLabel 来源栏位纯文本:「[标签]」——标签显示宽超列宽-2 时截断标签本体加 …,
// 再补齐到列宽。样式由渲染函数各自套;已补齐到列宽,调用方无须再 pad。
func (a *App) sourceLabel(val string) string {
	w := a.colWidth(model.FieldSource)
	if displayWidth(val) > w-2 {
		val = runewidth.Truncate(val, w-2, "…")
	}
	return padDisplayWidth("["+val+"]", w)
}

// SetColumnWidths 从 rules.yaml fields[].width 覆盖字段列宽。
func SetColumnWidths(w map[model.Field]int) {
	for f, v := range w {
		if v > 0 {
			columnWidths[f] = v
		}
	}
}

// fitFieldVal 字段值适配列宽：time 超长取尾部（保时分秒弃日期），
// logger 先缩写（com.a.b.Foo → c.a.b.Foo），再按显示宽度截断加 …。
func fitFieldVal(f model.Field, val string) string {
	w := columnWidths[f]
	if w <= 0 || val == "" {
		return val
	}
	switch f {
	case model.FieldTime:
		if runewidth.StringWidth(val) > w && len(val) >= 19 {
			val = val[len(val)-w:] // 完整日期时间为 ASCII，字节截取安全
		}
	case model.FieldLogger:
		val = abbreviateLogger(val)
	}
	return runewidth.Truncate(val, w, "…")
}

// abbreviateLogger 缩写 logger：末段类名全保留，包名段取首字母。
func abbreviateLogger(s string) string {
	parts := strings.Split(s, ".")
	if len(parts) <= 1 {
		return s
	}
	var b strings.Builder
	for _, p := range parts[:len(parts)-1] {
		if p == "" {
			continue
		}
		b.WriteByte(p[0])
		b.WriteByte('.')
	}
	b.WriteString(parts[len(parts)-1])
	return b.String()
}

// frameTop 构造顶部边框行，标题嵌入：┏━ core ━━━━┓。
func (a *App) frameTop(core string) string {
	core = lipgloss.NewStyle().MaxWidth(a.width - 2).Render(core)
	fill := a.width - displayWidth(core) - 3 // "┏━"占2列 + "┓"占1列
	if fill < 0 {
		fill = 0
	}
	return FrameStyle.Render("┏━") + core + FrameStyle.Render(strings.Repeat("━", fill)) + FrameStyle.Render("┓")
}

// frameBottom 构造底部边框行，统计嵌入：┗━ core ━━━━┛。
func (a *App) frameBottom(core string) string {
	core = lipgloss.NewStyle().MaxWidth(a.width - 2).Render(core)
	fill := a.width - displayWidth(core) - 3
	if fill < 0 {
		fill = 0
	}
	return FrameStyle.Render("┗━") + core + FrameStyle.Render(strings.Repeat("━", fill)) + FrameStyle.Render("┛")
}

// padDisplayWidth ANSI 安全地把行补齐到指定显示宽度，保证右边框竖线对齐。
func padDisplayWidth(s string, w int) string {
	d := displayWidth(s)
	if d >= w {
		return s
	}
	return s + strings.Repeat(" ", w-d)
}

// markListOverlay 标记列表浮层（keybind-unify-r2 A2，fview LogView 书签列表同款）：
// 过滤视图序、长列表窗口化滚动跟随 markIdx；非模态，由 View 叠加于日志区右上。
func (a *App) markListOverlay(cw int) string {
	rows := a.markListRows()
	const maxVis = 12 // 浮层最大可见项数，超出窗口化
	off := 0
	if a.markIdx >= maxVis {
		off = a.markIdx - maxVis + 1
	}
	end := min(len(rows), off+maxVis)
	body := make([]string, 0, end-off)
	for i := off; i < end; i++ {
		r := []rune(a.filteredView[rows[i]].Raw.Text)
		if len(r) > 46 {
			r = append(r[:46], '…')
		}
		line := fmt.Sprintf("%5d  %s", rows[i]+1, string(r))
		if i == a.markIdx {
			body = append(body, SelArrowStyle.Render("▶ "+line))
		} else {
			body = append(body, "  "+line)
		}
	}
	if len(rows) == 0 {
		// 空态键帽取自键位表(keymap-registry),与标题同源
		body = []string{"  （无标记，" + keycapOf(CtxMarkList, "m") + " 添加）"}
	}
	// 标题键帽取自键位表(keymap-registry),与帮助同源
	title := " 标记(" + keycapOf(CtxMarkList, "esc") + " 关闭，" + keycapOf(CtxMarkList, "m") +
		" 添加 · " + keycapOf(CtxMarkList, "ctrl+j") + " 选中，" + keycapOf(CtxMarkList, "enter") + " 跳转) "
	innerW := displayWidth(title)
	for _, b := range body {
		if w := displayWidth(b); w > innerW { // displayWidth 自带 ANSI 剥离
			innerW = w
		}
	}
	innerW = min(innerW+2, cw-6)
	box := lipgloss.NewStyle().
		Border(lipgloss.ThickBorder()).
		BorderForeground(SelectedBgColor).
		PaddingLeft(1).PaddingRight(1).
		Width(innerW)
	return box.Render(title + "\n" + strings.Join(body, "\n"))
}

// truncateVisible 按显示宽度截取行（保留行内 ANSI 序列，在宽度处截断）。
func truncateVisible(line string, w int) string {
	if w <= 0 {
		return ""
	}
	var b strings.Builder
	acc := 0
	inEsc := false
	for _, r := range line {
		if inEsc {
			b.WriteRune(r)
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			b.WriteRune(r)
			continue
		}
		rw := runewidth.RuneWidth(r)
		if acc+rw > w {
			break
		}
		acc += rw
		b.WriteRune(r)
	}
	return b.String()
}

// overlayRightTop 浮层叠加（ANSI 感知）：从背景第 y 行起，把 box 各行贴到行内
// x 显示列处（背景行按 truncateVisible 截前缀，浮层覆盖右侧）。lipgloss v1.1.0
// 无 Overlay API，自写（keybind-unify-r2 A2）。
func overlayRightTop(bg, box string, x, y int) string {
	bl := strings.Split(bg, "\n")
	bx := strings.Split(box, "\n")
	for i, line := range bx {
		row := y + i
		if row < 0 || row >= len(bl) {
			continue
		}
		bl[row] = truncateVisible(bl[row], x) + line
	}
	return strings.Join(bl, "\n")
}
