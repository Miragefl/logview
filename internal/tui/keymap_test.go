package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/Miragefl/logview/internal/model"
	tea "github.com/charmbracelet/bubbletea"
)

// validKeyName 触发键规范写法校验:三个模式键、单个可见 ASCII 字符(空格除外,
// 空格写 space)、特殊键名集合、ctrl+字母、多键序列的展示形式。
func validKeyName(k string) bool {
	switch k {
	case keyPatternAny, keyPatternDigit, keyPatternAnyKey:
		return true
	case "space", "esc", "enter", "tab", "shift+tab", "backspace", "delete",
		"up", "down", "left", "right", "home", "end", "pgup", "pgdown":
		return true
	case "zt", "zz", "zb", "yy": // 多键序列按展示形式登记
		return true
	}
	// ctrl+字母(ctrl+i/ctrl+m 是 Tab/Enter 的别名,表里不出现)
	if strings.HasPrefix(k, "ctrl+") && len(k) == len("ctrl+x") && k[len(k)-1] >= 'a' && k[len(k)-1] <= 'z' {
		return true
	}
	// 单个可见 ASCII 字符(0x21–0x7e,不含空格)
	if len(k) == 1 && k[0] >= 0x21 && k[0] <= 0x7e {
		return true
	}
	return false
}

// keyMsgOf 把触发键规范写法转成 tea.KeyMsg(闭合扫描发键用);
// 第二返回值为 false 表示单个 KeyMsg 表达不了(模式键需调用方按集合展开、
// 多键序列是两次按键需调用方拆分),不报错只跳过。
func keyMsgOf(name string) (tea.KeyMsg, bool) {
	switch name {
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace}, true
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEscape}, true
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}, true
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}, true
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}, true
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}, true
	case "delete":
		return tea.KeyMsg{Type: tea.KeyDelete}, true
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}, true
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}, true
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}, true
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}, true
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}, true
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}, true
	case "pgup":
		return tea.KeyMsg{Type: tea.KeyPgUp}, true
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}, true
	}
	// ctrl+字母:KeyCtrlA 起连续编排,按字母序偏移
	if strings.HasPrefix(name, "ctrl+") && len(name) == len("ctrl+x") && name[len(name)-1] >= 'a' && name[len(name)-1] <= 'z' {
		return tea.KeyMsg{Type: tea.KeyCtrlA + tea.KeyType(name[len(name)-1]-'a')}, true
	}
	// 单个可见 ASCII 字符
	if len(name) == 1 && name[0] >= 0x21 && name[0] <= 0x7e {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}, true
	}
	return tea.KeyMsg{}, false
}

// 表自身完整:键名合法、无重复触发键、展示项有键帽有说明、每个界面有核心键且含 ? 或 Esc 项。
func TestKeymapIntegrity(t *testing.T) {
	for c := Ctx(0); c < ctxCount; c++ {
		seen := map[string]bool{}
		core, hasExit := 0, false
		for _, b := range bindings(c) {
			for _, k := range b.Keys {
				if !validKeyName(k) {
					t.Errorf("%s: 非法键名 %q", c, k)
				}
				if seen[k] {
					t.Errorf("%s: 触发键重复 %q", c, k)
				}
				seen[k] = true
			}
			if b.Tier != TierHidden && (keyLabel(b) == "" || b.Desc == "") {
				t.Errorf("%s: 展示项缺键帽或说明 %+v", c, b)
			}
			if b.Tier == TierCore {
				core++
				s := keyLabel(b)
				// 退出项:? 或 Esc;帮助界面例外——任意键关闭
				if strings.Contains(s, "?") || strings.Contains(s, "Esc") || slices.Contains(b.Keys, keyPatternAnyKey) {
					hasExit = true
				}
			}
		}
		if core == 0 || !hasExit {
			t.Errorf("%s: 核心键 %d 个,含退出项 %v", c, core, hasExit)
		}
	}
}

func TestKeyLabel(t *testing.T) {
	cases := []struct {
		keys       []string
		show, want string
	}{
		{[]string{"j", "down"}, "", "j/↓"},
		{[]string{"ctrl+u", "ctrl+d"}, "", "C-u/C-d"},
		{[]string{"/", "f"}, "/", "/"},
		{[]string{"E", "W", "I", "D", "A"}, "", "E/W/I/D/A"},
		{[]string{"enter"}, "", "Enter"},
		{[]string{"tab", "shift+tab"}, "", "Tab/S-Tab"},
		{[]string{"zt", "zz", "zb"}, "", "zt/zz/zb"},
	}
	for _, c := range cases {
		if got := keyLabel(Binding{Keys: c.keys, Show: c.show}); got != c.want {
			t.Errorf("keyLabel(%v) = %q, want %q", c.keys, got, c.want)
		}
	}
}

func TestKeycapOf(t *testing.T) {
	if got := keycapOf(CtxMarkList, "ctrl+j"); got != "C-j/C-k" {
		t.Errorf("标记列表 ctrl+j 键帽 = %q, want C-j/C-k", got)
	}
	if got := keycapOf(CtxDetail, "esc"); got != "Esc/d" {
		t.Errorf("行详情 esc 键帽 = %q, want Esc/d", got)
	}
	if got := keycapOf(CtxMain, "F1"); got != "?F1" {
		t.Errorf("表里没有的键应返回带标记占位, got %q", got)
	}
}

// keyContext 按 Update 的分发优先级判定当前界面,提示条说的就是按键实际去的地方。
func TestKeyContext(t *testing.T) {
	cases := []struct {
		name  string
		setup func(a *App)
		want  Ctx
	}{
		{"主界面", nil, CtxMain},
		{"标记列表", func(a *App) { a.markListOpen = true }, CtxMarkList},
		{"统计面板", func(a *App) { a.statsPanel = true }, CtxStats},
		{"混入输入(优先于可视选择)", func(a *App) { a.ctxInput = "+"; a.visualMode = true }, CtxCtxInput},
		{"可视选择", func(a *App) { a.visualMode = true }, CtxVisual},
		{"行详情", func(a *App) { a.detailMode = true }, CtxDetail},
		{"导出", func(a *App) { a.exportMode = true }, CtxExport},
		{"字段面板", func(a *App) { a.panelFocus = true }, CtxPanel},
		{"搜索分区", func(a *App) { a.searchMode = true }, CtxSearch},
		{"高亮分区", func(a *App) { a.searchMode = true; a.searchTab = 1 }, CtxWords},
		{"隐藏分区", func(a *App) { a.searchMode = true; a.searchTab = 2 }, CtxWords},
		{"时间片(优先于高亮分区)", func(a *App) { a.searchMode = true; a.searchTab = 1; a.timePresetMode = true }, CtxTimePreset},
		{"历史列表", func(a *App) { a.searchMode = true; a.searchHistMode = true; a.searchTab = 1 }, CtxSearchHist},
		{"帮助(优先于详情)", func(a *App) { a.helpMode = true; a.detailMode = true }, CtxHelp},
		{"选择器·本地", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 1 }, CtxPickLocal},
		{"选择器·SSH 主机", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 2 }, CtxPickSSHHost},
		{"选择器·SSH 新增", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 2; a.pickerSSHInputMode = true }, CtxPickSSHInput},
		{"选择器·SSH 目录", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 2; a.pickerSSHHost = "srv1" }, CtxPickSSHDir},
		{"选择器·K8s ctx", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 0; a.pickerK8sLevel = 0 }, CtxPickK8sCtx},
		{"选择器·K8s ns", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 0; a.pickerK8sLevel = 1 }, CtxPickK8sNS},
		{"选择器·K8s 资源", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 0; a.pickerK8sLevel = 2 }, CtxPickK8sRes},
		{"选择器·FRP 列表", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 3; a.pickerFRPLevel = 0 }, CtxPickFRPList},
		{"选择器·FRP 选类型", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 0 }, CtxPickFRPType},
		{"选择器·FRP 填表单", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 1 }, CtxPickFRPForm},
		{"选择器·FRP 目录", func(a *App) { a.sourcePickerMode = true; a.sourceTab = 3; a.pickerFRPLevel = 2 }, CtxPickFRPDir},
		{"选择字符集", func(a *App) { a.encPopup = true }, CtxEncPopup},
		{"字符集确认", func(a *App) { a.encConfirming = true }, CtxEncConfirm},
		{"密码框", func(a *App) { a.sshPwMode = true }, CtxSSHPw},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestApp()
			if tc.setup != nil {
				tc.setup(app)
			}
			if got := app.keyContext(); got != tc.want {
				t.Errorf("keyContext() = %v(%d), want %v(%d)", got, got, tc.want, tc.want)
			}
		})
	}
}

// TestInlineKeycapTextUnchanged 四段界面文字钉住现状:键帽改走表之后不许变样。
func TestInlineKeycapTextUnchanged(t *testing.T) {
	app := newTestApp()
	app.markListOpen = true
	if v := stripANSI(app.View()); !strings.Contains(v, "标记(Esc 关闭，m 添加 · C-j/C-k 选中，Enter 跳转)") {
		t.Errorf("标记列表标题变了:\n%s", v)
	}
	app2 := newTestApp()
	applySearch(app2) // 没有生效的搜索词时 + 不会进入混入输入态
	pressKey(app2, '+')
	if app2.yankMsg != "上下文 + (Enter 确认/Esc 取消)" {
		t.Errorf("混入输入提示变了: %q", app2.yankMsg)
	}
	app3 := newTestApp()
	app3.ctxN = 2
	if f := stripANSI(app3.renderFooter()); !strings.Contains(f, "混入 ×2(Esc/-- 关闭)") {
		t.Errorf("混入徽章变了:\n%s", f)
	}
}

// stackFoldFixture 造一个可折叠的 Java 堆栈组:组首 + 3 帧行 + 1 普通行,
// 过滤后组首与帧行留存并检出 1 个堆栈组(与 ctxview_test 的混入回归同款夹具)。
func stackFoldFixture(t *testing.T) *App {
	t.Helper()
	app := newTestApp()
	app.buffer.Clear()
	app.levelCounts = map[string]int{}
	app.filteredView = nil
	app.stGroups = nil
	for _, txt := range []string{
		"java.lang.RuntimeException: com.foo boom", // 组首(含 Exception,自身不折叠)
		"\tat com.foo.Bar.run(Bar.java:10)",
		"\tat com.foo.Baz.call(Baz.java:20)",
		"\tat com.foo.Qux.work(Qux.java:30)",
		"INFO all done, nothing here",
	} {
		app.processLine(model.RawLine{Text: txt, Source: "st.log"})
	}
	app.searchInput = "com.foo" // 过滤留组首+3 帧行
	app.recomputeView()
	if len(app.filteredView) != 4 || len(app.stGroups) != 1 {
		t.Fatalf("前置:过滤视图应 4 行且检出 1 个堆栈组, view=%d groups=%d",
			len(app.filteredView), len(app.stGroups))
	}
	return app
}

// TestFoldHintKeycapUnchanged 折叠占位行的键帽提示钉住现状:改走表之后不许变样。
// 展开后折叠占位整段消失、帧行逐行显示(foldedGroup 对已展开组返回 nil),
// 所以"收起"提示在现有渲染下不可达,这里只钉"展开"键帽与展开行为。
func TestFoldHintKeycapUnchanged(t *testing.T) {
	app := stackFoldFixture(t)
	app.cursor = 2 // 组内帧行 → 组折叠渲染
	if v := stripANSI(app.View()); !strings.Contains(v, "[C-e展开]") {
		t.Errorf("折叠占位应含 [C-e展开]:\n%s", v)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
	v := stripANSI(app.View())
	if strings.Contains(v, "(折叠 ") || strings.Contains(v, "C-e展开") {
		t.Errorf("展开后折叠占位应消失:\n%s", v)
	}
	for _, want := range []string{"Bar.run", "Baz.call", "Qux.work"} {
		if !strings.Contains(v, want) {
			t.Errorf("展开后帧行 %q 应逐行可见", want)
		}
	}
}

// TestCtxMixedVKeycapUnchanged 混入态按 v 的提示钉住现状:--/++ 是连按序列字面量。
func TestCtxMixedVKeycapUnchanged(t *testing.T) {
	app := newTestApp()
	applySearch(app) // 没有生效的搜索词时 + 不会进入混入输入态
	pressKey(app, '+')
	pressKey(app, '3')
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // 混入生效(Enter 是独立 KeyType)
	if len(app.ctxLines) == 0 {
		t.Fatal("前置:混入应已生效")
	}
	pressKey(app, 'v')
	if app.yankMsg != "混入态不可视选择(--/++ 或 Esc 退出后再用)" {
		t.Errorf("混入态 v 提示变了: %q", app.yankMsg)
	}
}

// TestMarkListEmptyKeycapUnchanged 标记列表空态行钉住现状:改走表之后不许变样。
func TestMarkListEmptyKeycapUnchanged(t *testing.T) {
	app := newTestApp()
	app.markListOpen = true
	if v := stripANSI(app.View()); !strings.Contains(v, "（无标记，m 添加）") {
		t.Errorf("标记列表空态应含 （无标记，m 添加）:\n%s", v)
	}
}
