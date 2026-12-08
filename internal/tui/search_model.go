package tui

import (
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Miragefl/logview/internal/model"
)

// 本文件集中承载搜索/高亮/隐藏三个同构弹窗的状态逻辑：
// 输入编辑、历史、字段建议、确认与匹配跳转。app.go 只保留按键分发。

// searchDebounce 搜索输入防抖间隔:连续打字期间不触发全量过滤,
// 停手该时长后兜底扫描一次(空格/Enter/Esc 为立即路径)。测试可注入短值。
var searchDebounce = 1 * time.Second

// searchDebounceMsg 防抖到期消息(tok 为发起时的令牌,新输入会作废旧令牌)。
type searchDebounceMsg struct{ tok int }

// flushSearch 应用未生效的搜索输入(幂等):pending 时全量重算。
// Enter/Esc/关闭弹窗/历史选词等立即路径调用。
// 大视图走分帧异步(返回续跑 cmd,打字/渲染不冻结);小视图同步完成返回 nil。
func (a *App) flushSearch() tea.Cmd {
	if a.searchPending {
		a.searchPending = false
		a.searchDebounceTok++
		return a.startChunkedRecompute()
	}
	return nil
}

// scheduleSearchDebounce 返回携带当前令牌的防抖 tick(输入变更时调用)。
func (a *App) scheduleSearchDebounce() tea.Cmd {
	tok := a.searchDebounceTok
	return tea.Tick(searchDebounce, func(time.Time) tea.Msg {
		return searchDebounceMsg{tok: tok}
	})
}

func (a *App) updateSearchStats() {
	if a.searchInput == "" {
		a.searchMatchCount = 0
		a.searchMatchIdx = 0
		return
	}
	q := a.currentQuery()
	// 混入态光标是 ctxLines 坐标,先换算回 filteredView 再比较——
	// 否则 dim 行偏移使"第 m/N"序号失真(末尾段恒计满)(M2)
	cur := a.cursor
	if len(a.ctxLines) > 0 {
		cur = a.ctxToFv(a.cursor)
	}
	count := 0
	idx := 0
	for i, line := range a.filteredView {
		if q.MatchLine(line) {
			count++
			if i <= cur {
				idx = count
			}
		}
	}
	a.searchMatchCount = count
	a.searchMatchIdx = idx
}

func (a *App) addSearchHistory(query string) {
	if query == "" {
		return
	}
	// deduplicate
	for i, h := range a.searchHistory {
		if h == query {
			a.searchHistory = append(a.searchHistory[:i], a.searchHistory[i+1:]...)
			break
		}
	}
	a.searchHistory = append(a.searchHistory, query)
	if len(a.searchHistory) > 20 {
		a.searchHistory = a.searchHistory[len(a.searchHistory)-20:]
	}
}

func (a *App) matchHides(line *model.ParsedLine) bool {
	text := line.Raw.Text
	for _, kw := range a.hides {
		if containsIgnoreCase(text, kw) {
			return true
		}
	}
	return false
}

func (a *App) currentQuery() SearchQuery {
	if isPartialQuery(a.searchInput) {
		return parseSearchQuery(strippedQuery(a.searchInput)) // 中间态：去掉末尾未完成操作符，用剩余搜索
	}
	if a.cachedQuery.Raw != a.searchInput {
		a.cachedQuery = parseSearchQuery(a.searchInput)
	}
	return a.cachedQuery
}

func (a *App) jumpSearchMatch(dir int) {
	if len(a.filteredView) == 0 {
		return
	}
	var matches []int
	if a.searchInput != "" {
		q := a.currentQuery()
		if q.IsEmpty() {
			return
		}
		for i, line := range a.filteredView {
			if q.MatchLine(line) {
				matches = append(matches, i)
			}
		}
	} else if len(a.highlights) > 0 {
		for i, line := range a.filteredView {
			msg := line.Get(model.FieldMessage)
			for _, kw := range a.highlights {
				if strings.Contains(msg, kw) {
					matches = append(matches, i)
					break
				}
			}
		}
	}
	if len(matches) == 0 {
		return
	}
	// 混入态光标是 ctxLines 坐标,起点先换算回 filteredView 再比较
	cur := a.cursor
	if len(a.ctxLines) > 0 {
		cur = a.ctxToFv(a.cursor)
	}
	idx := sort.Search(len(matches), func(i int) bool { return matches[i] >= cur })
	if dir > 0 {
		next := idx + 1
		if next >= len(matches) {
			next = 0
		}
		a.jumpToFv(matches[next]) // 混入态落点换算;目标不在快照(follow 追加行)则退出后直接落
	} else {
		prev := idx - 1
		if prev < 0 {
			prev = len(matches) - 1
		}
		a.jumpToFv(matches[prev])
	}
	a.autoscroll = false
	a.updateSearchStats()
}

// searchWords 当前分区词表（B2：tab1=高亮词 / tab2=隐藏词，词表渲染与 C-d 删除数据源）。
func (a *App) searchWords() []string {
	if a.searchTab == 1 {
		return a.highlights
	}
	if a.searchTab == 2 {
		return a.hides
	}
	return nil
}

// deleteSearchWord 删除词表光标词并重算（B2；空表无动作，删后 idx 前移钳制）。
func (a *App) deleteSearchWord() {
	words := a.searchWords()
	if len(words) == 0 || a.searchWordIdx >= len(words) {
		return
	}
	w := words[a.searchWordIdx]
	if a.searchTab == 1 {
		out := a.highlights[:0]
		for _, x := range a.highlights {
			if x != w {
				out = append(out, x)
			}
		}
		a.highlights = out
		// Final Review I2：同步输入框（confirmHighlights 按 input 全量重建——
		// 不同步则 Enter 复活已删词），光标置尾
		a.highlightInput = strings.Join(a.highlights, ", ")
		a.highlightCursor = len([]rune(a.highlightInput))
	} else {
		out := a.hides[:0]
		for _, x := range a.hides {
			if x != w {
				out = append(out, x)
			}
		}
		a.hides = out
		a.hideInput = strings.Join(a.hides, ", ")
		a.hideCursor = len([]rune(a.hideInput))
		a.recomputeView() // 隐藏词变更影响过滤视图
	}
	if a.searchWordIdx > 0 {
		a.searchWordIdx--
	}
}

func (a *App) handleSearchKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if a.searchHistMode {
		return a.handleSearchHistKeys(msg)
	}
	if a.timePresetMode {
		return a.handleTimePresetKeys(msg)
	}
	input := a.activeSearchInput()
	switch msg.Type {
	case tea.KeyEscape:
		return a, a.closeSearchPopup()
	case tea.KeyEnter:
		return a, a.confirmSearchTab()
	case tea.KeyTab:
		a.searchTab = (a.searchTab + 1) % 3
		a.activeSearchInput().clamp()
		a.searchPending = false // 切分区取消未应用输入的防抖
		a.searchDebounceTok++
		a.searchWordIdx = 0 // B2：切分区词表光标归零
	case tea.KeyShiftTab:
		a.searchTab = (a.searchTab + 2) % 3
		a.activeSearchInput().clamp()
		a.searchPending = false
		a.searchDebounceTok++
		a.searchWordIdx = 0
	default:
		handled, changed := input.handleEditKeys(msg)
		if changed && a.searchTab == 0 {
			a.chunkTok++ // 输入已变,作废在途分帧刷新(其查询条件已过期)
			if msg.String() == " " {
				// 词边界立即过滤(用户敲完一个词),并作废在途防抖
				a.searchDebounceTok++
				a.searchPending = false
				return a, a.startChunkedRecompute()
			} else {
				// 连续输入防抖:不立即全量扫描,停手 searchDebounce 后兜底
				a.searchDebounceTok++
				a.searchPending = true
				return a, a.scheduleSearchDebounce()
			}
		}
		if handled {
			// 输入框已消费(words 分区字符输入、空输入的 backspace/delete 等数据边界):
			// 分区专属键 switch 不需要再看,也不算未处理
			return a, nil
		}
		switch msg.String() {
		case "ctrl+t":
			// 时间快捷片（仅搜索分区）
			if a.searchTab == 0 {
				a.timePresetMode = !a.timePresetMode
				a.timePresetCursor = 0
			} else {
				a.markUnhandled() // 高亮/隐藏分区不提供 C-t(规则2:分区守卫,D6)
			}
		case "ctrl+j":
			// keybind-unify-r2 B2：tab1/2 词表导航（fview WordsPopup 同款）
			if a.searchTab == 1 || a.searchTab == 2 {
				if a.searchWordIdx < len(a.searchWords())-1 {
					a.searchWordIdx++
				}
			} else {
				a.markUnhandled() // 搜索分区不提供词表导航(规则2:分区守卫,D6)
			}
		case "ctrl+k":
			if a.searchTab == 1 || a.searchTab == 2 {
				if a.searchWordIdx > 0 {
					a.searchWordIdx--
				}
			} else {
				a.markUnhandled() // 搜索分区不提供词表导航(规则2:分区守卫,D6)
			}
		case "ctrl+d":
			// keybind-unify-r2 B2：删词表光标词（历史态 C-d 由 handleSearchHistKeys
			// 接管=无操作，fview WordsPopup 历史态不删同款）
			if a.searchTab == 1 || a.searchTab == 2 {
				a.deleteSearchWord()
			} else {
				a.markUnhandled() // 搜索分区不提供删词(规则2:分区守卫,D6)
			}
		case "ctrl+r":
			// 打开当前分区历史列表(搜索=时序;高亮/隐藏=当前源词频快照)
			if a.searchTab == 1 || a.searchTab == 2 {
				kind := usageHighlight
				if a.searchTab == 2 {
					kind = usageHide
				}
				a.keywordHist = sortedUsageWords(kind, a.currentScope, 20)
			}
			if len(a.currentTabHistory()) > 0 {
				a.searchHistMode = true
				a.searchHistCursor = 0
			}
			// 历史为空时不打开:数据边界(规则3),不算未处理
		default:
			// 输入框与分区专属键都不提供(up/down/pgup 等游离键):本分区不提供
			// (规则1:兜底;能到这里 handled 必为 false,输入框没消费)
			a.markUnhandled()
		}
	}
	return a, nil
}

// currentTabHistory 返回当前分区对应的历史列表
// (搜索=时序;高亮/隐藏=打开 C-r 时的词频快照)。
func (a *App) currentTabHistory() []string {
	switch a.searchTab {
	case 1, 2:
		return a.keywordHist
	}
	return a.searchHistory
}

// histRowAt 历史列表第 row 行的条目:
// 搜索=时序倒序(最新在前);高亮/隐藏=快照序(高频在前)。
func (a *App) histRowAt(hist []string, row int) string {
	if a.searchTab == 0 {
		return hist[len(hist)-1-row]
	}
	return hist[row]
}

// handleSearchHistKeys 处理历史列表展开时的按键（导航/选中/关闭/续输）。
func (a *App) handleSearchHistKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	hist := a.currentTabHistory()
	n := len(hist)
	if n == 0 {
		// 无历史时不应进入列表（ctrl+r 打开有 len>0 守门），防御性关闭
		a.searchHistMode = false
		return a, nil
	}
	switch msg.Type {
	case tea.KeyEscape:
		a.searchHistMode = false
	case tea.KeyEnter:
		a.applySearchHistory(a.histRowAt(hist, a.searchHistCursor))
	case tea.KeyUp:
		if a.searchHistCursor > 0 {
			a.searchHistCursor--
		}
	case tea.KeyDown:
		if a.searchHistCursor < n-1 {
			a.searchHistCursor++
		}
	case tea.KeyCtrlJ:
		if a.searchHistCursor < n-1 {
			a.searchHistCursor++
		}
	case tea.KeyCtrlK:
		if a.searchHistCursor > 0 {
			a.searchHistCursor--
		}
	case tea.KeyRunes:
		switch string(msg.Runes) {
		case "j", "k":
			// 导航统一 C-j/C-k：裸 j/k 退役，列表内不移动、不关闭
			a.markUnhandled() // 裸键退役=刻意无动作(规则2,D6)
		default:
			// 其他字符：关闭列表，按正常逻辑进入搜索框
			a.searchHistMode = false
			m, cmd := a.handleSearchKeys(msg)
			a.keyUnhandled = false // 关列表转发本身是已登记动作(<任意键>),下游分区再落空不算本层的未处理
			return m, cmd
		}
	case tea.KeyCtrlR:
		// 列表内再按 ctrl+r：无操作（避免误关）
		a.markUnhandled() // 刻意无动作(规则2,D6)
	case tea.KeyCtrlD:
		// 列表内 ctrl+d：无操作（Final Review I1——default 关列表转发会误删词表词；
		// fview WordsPopup 历史态 navIdx 语义：C-d 只在非历史态删词）
		a.markUnhandled() // 刻意无动作(规则2,D6)
	default:
		// 其他未识别键（Tab 等）：关闭列表，回正常搜索处理
		a.searchHistMode = false
		m, cmd := a.handleSearchKeys(msg)
		a.keyUnhandled = false // 关列表转发本身是已登记动作(<任意键>),下游分区再落空不算本层的未处理
		return m, cmd
	}
	return a, nil
}

// appendKeywordToInput 历史选词追加进输入框:框空直接返回 q,
// 已含该词(拆词比较)则原样返回,否则逗号拼接。
func appendKeywordToInput(existing, q string) string {
	if existing == "" {
		return q
	}
	for _, w := range splitKeywords(existing) {
		if w == q {
			return existing
		}
	}
	return existing + "," + q
}

// applySearchHistory 把选中的历史词填入搜索框、关闭列表、重新过滤。
func (a *App) applySearchHistory(q string) {
	a.searchHistMode = false
	// 填入当前分区的输入框(高亮/隐藏追加累加,搜索整句替换)
	switch a.searchTab {
	case 1:
		a.highlightInput = appendKeywordToInput(a.highlightInput, q)
		a.highlightCursor = len([]rune(a.highlightInput))
	case 2:
		a.hideInput = appendKeywordToInput(a.hideInput, q)
		a.hideCursor = len([]rune(a.hideInput))
	default:
		a.searchInput = q
		a.searchCursor = len([]rune(q))
		a.searchDebounceTok++ // 立即路径:作废在途防抖
		a.searchPending = false
		a.recomputeView()
	}
}

// activeSearchInput returns the input editor for the current search tab.
func (a *App) activeSearchInput() inputRef {
	switch a.searchTab {
	case 1:
		return inputRef{&a.highlightInput, &a.highlightCursor}
	case 2:
		return inputRef{&a.hideInput, &a.hideCursor}
	default:
		return inputRef{&a.searchInput, &a.searchCursor}
	}
}

func (a *App) closeSearchPopup() tea.Cmd {
	cmd := a.flushSearch() // 关闭前应用未生效的输入(与防抖前语义一致,不丢最后一次输入)
	a.searchMode = false
	return cmd
}

// splitKeywords parses a comma-separated keyword string into a clean slice.
func splitKeywords(kw string) []string {
	parts := strings.Split(kw, ",")
	var clean []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	return clean
}

func (a *App) confirmHighlights() {
	kw := strings.TrimSpace(a.highlightInput)
	if kw != "" {
		a.highlights = splitKeywords(kw)
		// 逐词计频(源 scope 隔离):C-r 高频列表数据源
		for _, w := range a.highlights {
			BumpUsage(keywordHistKey(usageHighlight, a.currentScope, w))
		}
	} else {
		a.highlights = nil
	}
}

func (a *App) confirmHides() {
	kw := strings.TrimSpace(a.hideInput)
	if kw != "" {
		a.hides = splitKeywords(kw)
		// 逐词计频(源 scope 隔离):C-r 高频列表数据源
		for _, w := range a.hides {
			BumpUsage(keywordHistKey(usageHide, a.currentScope, w))
		}
	} else {
		a.hides = nil
	}
	a.recomputeView()
}

// confirmSearchTab handles Enter based on the current search tab.
// 返回续跑 cmd(大视图分帧刷新链透传给 tea)。
func (a *App) confirmSearchTab() tea.Cmd {
	switch a.searchTab {
	case 1:
		a.confirmHighlights()
		return a.closeSearchPopup()
	case 2:
		a.confirmHides()
		return a.closeSearchPopup()
	default:
		a.addSearchHistory(a.searchInput)
		a.recomputeView()
		return a.closeSearchPopup()
	}
}

