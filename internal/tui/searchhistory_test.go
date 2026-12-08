package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// fakeKey 构造 default-case 字符串键（如 "ctrl+r"）的 KeyMsg。
// bubbletea 里 ctrl+r 是 KeyCtrlR，其 String() 返回 "ctrl+r"，匹配 handleSearchKeys 的 default 分支。
func fakeKey(s string) tea.KeyMsg {
	switch s {
	case "ctrl+r":
		return tea.KeyMsg{Type: tea.KeyCtrlR}
	case "ctrl+j":
		return tea.KeyMsg{Type: tea.KeyCtrlJ}
	case "ctrl+k":
		return tea.KeyMsg{Type: tea.KeyCtrlK}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

// 进搜索 + 确认一次搜索产生历史后，ctrl+r 应打开历史列表。
func TestSearchHistPopupOpens(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 进搜索
	for _, r := range "ERROR" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})                     // 确认 → 历史记 "ERROR" + 关弹窗
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 再进搜索
	app.Update(fakeKey("ctrl+r"))                                  // 打开历史列表
	if !app.searchHistMode {
		t.Fatalf("ctrl+r 后 searchHistMode 应为 true，实际 false")
	}
	if app.searchHistCursor != 0 {
		t.Fatalf("searchHistCursor 应为 0（最新），实际 %d", app.searchHistCursor)
	}
}

// 空历史时 ctrl+r 不打开列表。
func TestSearchHistPopupEmpty(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 进搜索，无历史
	app.Update(fakeKey("ctrl+r"))
	if app.searchHistMode {
		t.Fatalf("空历史时 searchHistMode 应保持 false")
	}
}

// 列表展开时，搜索弹窗应渲染出历史词条与选中标记、改提示行。
func TestSearchHistPopupRender(t *testing.T) {
	app := newTestApp()
	app.searchHistory = []string{"ERROR", "WARN"}                  // append 顺序，WARN 最新
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 进搜索
	app.Update(fakeKey("ctrl+r"))                                  // 打开列表

	view := app.View()
	if !strings.Contains(view, "历史") {
		t.Fatalf("应渲染“历史”标题，view=\n%s", view)
	}
	// 倒序：WARN（最新）在 ERROR 之上
	warnPos := strings.Index(view, "WARN")
	errPos := strings.Index(view, "ERROR")
	if warnPos < 0 || errPos < 0 || warnPos > errPos {
		t.Fatalf("最新历史 WARN 应在 ERROR 之上，warnPos=%d errPos=%d", warnPos, errPos)
	}
	// 底栏按界面分层（keymap-registry）：历史列表态显示自己的核心键
	// （↑/↓ 选择 / Enter 填入 / Esc 关闭列表）；C-r 列表内再按无动作，不再展示。
	if !strings.Contains(view, "关闭列表") {
		t.Fatalf("弹窗 hint 已移除，历史快捷键应由底栏显示（Esc 关闭列表），view=\n%s", view)
	}
}

// 列表打开后 Esc 关闭。
func TestSearchHistPopupEscCloses(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "ERROR" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // 记历史
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	app.Update(fakeKey("ctrl+r")) // 打开
	app.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if app.searchHistMode {
		t.Fatalf("Esc 后 searchHistMode 应为 false")
	}
}

// 历史 ["ERROR","WARN","INFO"]，倒序显示 WARN/INFO/ERROR... 展开后 cursor=0（最新=最后append的）。
// C-j/↓ 往下（更旧），C-k/↑ 往上（更新），夹紧。
func TestSearchHistPopupNavigate(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, q := range []string{"ERROR", "WARN", "INFO"} {
		for _, r := range q {
			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		}
		app.Update(tea.KeyMsg{Type: tea.KeyEnter})
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	}
	app.Update(fakeKey("ctrl+r")) // 打开，cursor=0
	n := len(app.searchHistory)   // 3

	app.Update(fakeKey("ctrl+j")) // 往下
	if app.searchHistCursor != 1 {
		t.Fatalf("j 后 cursor 应=1，实际 %d", app.searchHistCursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown}) // ↓ 往下
	if app.searchHistCursor != 2 {
		t.Fatalf("↓ 后 cursor 应=2，实际 %d", app.searchHistCursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown}) // 再 ↓ 夹紧
	if app.searchHistCursor != 2 {
		t.Fatalf("到底应夹紧 2，实际 %d", app.searchHistCursor)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyUp}) // ↑ 往上
	if app.searchHistCursor != 1 {
		t.Fatalf("↑ 后 cursor 应=1，实际 %d", app.searchHistCursor)
	}
	app.Update(fakeKey("ctrl+k")) // C-k 往上
	if app.searchHistCursor != 0 {
		t.Fatalf("C-k 后 cursor 应=0，实际 %d", app.searchHistCursor)
	}
	app.Update(fakeKey("ctrl+k")) // 到顶夹紧
	if app.searchHistCursor != 0 {
		t.Fatalf("到顶应夹紧 0，实际 %d", app.searchHistCursor)
	}
	_ = n
}

// Enter 选中：填入 searchInput、关闭列表、按该词过滤。
func TestSearchHistPopupEnterFills(t *testing.T) {
	app := newTestApp() // 20 行 "test message"
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "test" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // 历史 ["test"]，过滤到全部含 test
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	// 进入搜索不会清空 searchInput（app.go 进搜索分支仅重置 cursor），
	// 这里显式清空，确保后续 Enter 必须真正从历史“填入”，否则 RED。
	app.searchInput = ""
	app.Update(fakeKey("ctrl+r"))              // 打开，cursor=0 → 选中 "test"
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // 选中填入

	if app.searchHistMode {
		t.Fatalf("Enter 后应关闭列表")
	}
	if app.searchInput != "test" {
		t.Fatalf("应填入 test，实际 %q", app.searchInput)
	}
	if len(app.filteredView) != 20 {
		t.Fatalf("test 应匹配全部 20 行（实时过滤），实际 %d", len(app.filteredView))
	}
}

// 列表内 ctrl+r 无操作（不关列表，且不重置光标位置）。
func TestSearchHistPopupCtrlRNoop(t *testing.T) {
	app := newTestApp()
	app.searchHistory = []string{"ERROR", "WARN"} // n=2，使 KeyDown 能把 cursor 移到 1
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	app.Update(fakeKey("ctrl+r"))             // 打开 → cursor=0
	app.Update(tea.KeyMsg{Type: tea.KeyDown}) // cursor=1
	app.Update(fakeKey("ctrl+r"))             // 列表内再 ctrl+r：应无操作
	if !app.searchHistMode {
		t.Fatalf("列表内 ctrl+r 应保持展开")
	}
	if app.searchHistCursor != 1 {
		t.Fatalf("列表内 ctrl+r 不应重置光标，应保留 1，实际 %d", app.searchHistCursor)
	}
}

// 列表内按其他字符：关列表，字符进入搜索框。
func TestSearchHistPopupCharClosesAndTypes(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "ERROR" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	// 进入搜索不会清空 searchInput（app.go 进搜索分支仅重置 cursor），
	// 这里显式清空，确保 'x' 是续输产生的唯一输入（与 EnterFills 测试一致）。
	app.searchInput = ""
	app.Update(fakeKey("ctrl+r"))                                  // 打开
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}}) // 续输字符
	if app.searchHistMode {
		t.Fatalf("字符键应关闭列表")
	}
	if app.searchInput != "x" {
		t.Fatalf("字符应进入搜索框，实际 %q", app.searchInput)
	}
}

// 无历史时若意外进入列表模式，按键不应 panic，且列表应关闭。
func TestSearchHistPopupEmptyNoPanic(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 进搜索
	app.searchHistMode = true                                      // 绕过 ctrl+r 守门，强制进入列表模式
	app.searchHistory = nil                                        // 空历史
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})                     // 之前会 panic，现在应被 guard 拦截
	if app.searchHistMode {
		t.Fatalf("空历史时 guard 应关闭列表")
	}
}

// 导航统一 C-j/C-k:历史列表裸 j/k 退役,cursor 不再移动。
func TestSearchHistBareJKRetired(t *testing.T) {
	app := newTestApp()
	app.searchHistory = []string{"a", "b", "c"}
	app.searchTab = 0
	app.searchMode = true
	app.Update(fakeKey("ctrl+r"))
	if !app.searchHistMode {
		t.Fatal("C-r 应打开历史列表")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if app.searchHistCursor != 0 {
		t.Fatalf("裸 j 应无导航作用, cursor=%d", app.searchHistCursor)
	}
	app.Update(fakeKey("ctrl+j"))
	if app.searchHistCursor != 1 {
		t.Fatalf("C-j 应下移, cursor=%d", app.searchHistCursor)
	}
}

// keybind-unify-r2 B2：tab1/2 词表光标+C-jC-k 导航+C-d 删词（fview WordsPopup 同款；
// 历史列表态 C-d 不删——只导历史）。
func TestSearchWordDelete(t *testing.T) {
	app := markSetup(t)
	app.highlights = []string{"err", "timeout"}
	app.openUnifiedPopup(1) // tab1 高亮
	// 词表渲染 + 光标落首项
	view := stripANSI(app.View())
	if !strings.Contains(view, "当前高亮") || !strings.Contains(view, "▶") {
		t.Fatalf("词表应渲染并含光标前缀:\n%s", view)
	}
	// C-j 移到第二项；C-d 删该词并 clamp
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	if app.searchWordIdx != 1 {
		t.Fatalf("C-j 应移到第二词, idx=%d", app.searchWordIdx)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if len(app.highlights) != 1 || app.highlights[0] != "err" {
		t.Fatalf("C-d 应删第二词, 剩 %v", app.highlights)
	}
	if app.searchWordIdx != 0 {
		t.Fatalf("删后 idx 应 clamp, idx=%d", app.searchWordIdx)
	}
	// 历史列表态：C-d 不删也不关（fview 历史态 navIdx 语义同款）。
	// 前提：keywordHist 必须非空——空表走 n==0 防御分支吞键，是 Final Review I1
	// 揪出的假绿路径（真实场景 C-r 开历史必先有历史词）。
	app.keywordHist = []string{"err", "warn"}
	app.searchHistMode = true
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if len(app.highlights) != 1 {
		t.Fatal("历史态 C-d 不应删词")
	}
	if !app.searchHistMode {
		t.Fatal("历史态 C-d 不应关闭历史列表")
	}
	// tab2 隐藏词同款
	app.searchHistMode = false
	app.searchTab = 2
	app.hides = []string{"h1", "h2", "h3"}
	app.searchWordIdx = 1
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if len(app.hides) != 2 || app.hides[1] != "h3" {
		t.Fatalf("tab2 C-d 应删光标词 h2, 剩 %v", app.hides)
	}
	// 空表 C-d 无动作
	app.hides = nil
	app.searchWordIdx = 0
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	if app.hides != nil {
		t.Fatal("空表 C-d 应无动作")
	}
	// Final Review I2：C-d 删词同步输入框——Enter 全量重建不得复活已删词
	app.searchTab = 1
	if app.highlightInput != "err" {
		t.Fatalf("删词后输入框应同步剩余词, got %q", app.highlightInput)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(app.highlights) != 1 || app.highlights[0] != "err" {
		t.Fatalf("Enter 后已删词不应复活, got %v", app.highlights)
	}
}
