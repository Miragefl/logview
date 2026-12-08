package tui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// ===== 界面夹具:每个 Ctx 一个构造函数,供提示条/帮助的逐界面断言使用 =====

// applySearch 让主界面带一个生效的搜索词(n/N、+/- 才可用)。
func applySearch(a *App) {
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "test" {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
}

// ctxFixtures 界面 → 构造函数:全部走真实按键/真实入口(与 Update 分发同源),
// 不直接改浮层开关字段,保证夹具落在的界面就是用户按出来的界面。
var ctxFixtures = map[Ctx]func(t *testing.T) *App{
	CtxMain:     func(t *testing.T) *App { a := newTestApp(); applySearch(a); return a },
	CtxMarkList: func(t *testing.T) *App { a := newTestApp(); a.toggleBookmark(); pressKey(a, '\''); return a },
	CtxStats:    func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'S'); return a },
	CtxCtxInput: func(t *testing.T) *App { a := newTestApp(); applySearch(a); pressKey(a, '+'); return a },
	CtxVisual:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'v'); return a },
	CtxDetail:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'd'); return a },
	CtxExport: func(t *testing.T) *App {
		a := newTestApp()
		pressKey(a, 's')
		a.exportState.FilePath = filepath.Join(t.TempDir(), "x.log")
		return a
	},
	CtxPanel:  func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'F'); return a },
	CtxSearch: func(t *testing.T) *App { a := newTestApp(); pressKey(a, '/'); return a },
	CtxWords:  func(t *testing.T) *App { a := newTestApp(); pressKey(a, '/'); a.searchTab = 1; return a },
	CtxSearchHist: func(t *testing.T) *App {
		a := newTestApp()
		a.searchHistory = []string{"ERROR", "WARN"}
		pressKey(a, '/')
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		return a
	},
	CtxTimePreset: func(t *testing.T) *App {
		a := newTestApp()
		pressKey(a, '/')
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
		return a
	},
	CtxHelp: func(t *testing.T) *App { a := newTestApp(); pressKey(a, '?'); return a },

	CtxPickLocal: func(t *testing.T) *App { a := newTestApp(); a.openSourcePicker(1); return a },
	CtxPickSSHHost: func(t *testing.T) *App {
		t.Cleanup(func() { SetSSHHosts(nil, nil) }) // 包级候选复位,防泄漏后续测试
		SetSSHHosts([]string{"srv1", "srv2"}, nil)
		a := newTestApp()
		a.openSourcePicker(2)
		return a
	},
	CtxPickSSHInput: func(t *testing.T) *App {
		t.Cleanup(func() { SetSSHHosts(nil, nil) }) // 包级候选复位,防泄漏后续测试
		SetSSHHosts([]string{"srv1"}, nil)
		a := newTestApp()
		a.openSourcePicker(2)
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
		return a
	},
	CtxPickSSHDir: pickDir(2, func(a *App) { a.pickerSSHHost, a.pickerSSHDir, a.pickerSSHRoot = "srv1", "/var/log", "/var/log" }),
	CtxPickK8sCtx: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerContexts = []sourceCandidate{{label: "ctx-a", value: "ctx-a"}}
		a.k8sUseContextFn = func(string) error { return nil } // 不真跑 kubectl use-context
		return a
	},
	CtxPickK8sNS: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerK8sLevel, a.pickerKubeCtx = 1, "ctx-a"
		a.pickerNamespaces = []sourceCandidate{{label: "ns-a", value: "ns-a"}}
		return a
	},
	CtxPickK8sRes: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerK8sLevel = 2
		a.pickerCandidates = []sourceCandidate{{label: "pod-a", value: "pod-a"}}
		return a
	},
	CtxPickFRPList: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		return a
	},
	CtxPickFRPType: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		a.pickerFRPLevel, a.pickerFRPStep = 1, 0
		return a
	},
	CtxPickFRPForm: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		a.pickerFRPLevel, a.pickerFRPStep = 1, 1
		return a
	},
	CtxPickFRPDir: pickDir(3, func(a *App) { a.pickerFRPLevel, a.pickerFRPPort = 2, 7000 }),
	CtxEncPopup:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'P'); return a },
	CtxEncConfirm: func(t *testing.T) *App { a := newTestApp(); a.encConfirming = true; return a },
	CtxSSHPw:      func(t *testing.T) *App { a := newTestApp(); a.sshPwMode, a.sshPwHost = true, "srv1"; return a },
}

// pickDir 打开某个 tab 并摆成一个目录项(光标落在目录上,Enter 不会同步建流)。
func pickDir(tab int, setup func(*App)) func(t *testing.T) *App {
	return func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(tab)
		setup(a)
		a.pickerCandidates = []sourceCandidate{{label: "logs/", value: "logs", dir: true}}
		return a
	}
}

// ctxFixture 取某界面的夹具实例;没登记构造函数直接 Fatal(表加了界面必须配套加夹具)。
func ctxFixture(t *testing.T, c Ctx) *App {
	t.Helper()
	f, ok := ctxFixtures[c]
	if !ok {
		t.Fatalf("界面 %v 没有夹具", c)
	}
	return f(t)
}

// 夹具确实落在目标界面(keyContext 与 Update 的分发优先级同源,可作代理指标)。
func TestCtxFixturesReachContext(t *testing.T) {
	for c := Ctx(0); c < ctxCount; c++ {
		if got := ctxFixture(t, c).keyContext(); got != c {
			t.Errorf("夹具 %v 的 keyContext = %v", c, got)
		}
	}
}

// ===== 提示条按表生成 =====

// 主界面提示条 = 6 个核心键,顺序与文案固定。
func TestMainFooterCoreSix(t *testing.T) {
	want := []helpItem{{"/", "搜索"}, {"o", "切换源"}, {"E/W/I/D/A", "级别过滤"}, {"d", "行详情"}, {"s", "导出"}, {"?", "帮助"}}
	if got := newTestApp().shortcutItems(); !reflect.DeepEqual(got, want) {
		t.Fatalf("主界面提示条 = %+v, want %+v", got, want)
	}
}

// 80 列终端:6 个核心键全部出现且不超宽。
func TestMainFooterFits80(t *testing.T) {
	app := newTestApp()
	app.width = 80
	lines := strings.Split(stripANSI(app.renderFooter()), "\n")
	last := lines[len(lines)-1]
	for _, kw := range []string{"/ 搜索", "o 切换源", "E/W/I/D/A 级别过滤", "d 行详情", "s 导出", "? 帮助"} {
		if !strings.Contains(last, kw) {
			t.Errorf("80 列提示条应完整含 %q:\n%s", kw, last)
		}
	}
	if w := displayWidth(last); w > 76 {
		t.Errorf("80 列终端提示条宽 %d,应 ≤ 76", w)
	}
}

// 每个界面的提示条 = 表里核心键的键帽与说明(生成规则与顺序)。
func TestFooterItemsMatchKeymap(t *testing.T) {
	for c := Ctx(0); c < ctxCount; c++ {
		var want []helpItem
		add := func(c Ctx) {
			for _, b := range bindings(c) {
				if b.Tier == TierCore {
					want = append(want, helpItem{keyLabel(b), b.Desc})
				}
			}
		}
		add(c)
		if c == CtxMarkList || c == CtxStats {
			add(CtxMain)
		}
		if got := ctxFixture(t, c).shortcutItems(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s 提示条 = %+v, want %+v", c, got, want)
		}
	}
}

// 选择器各层提示条:表驱动逐层断言键帽与说明的字面值(picker-width-hints
// 期望表的表序版本,正本为 keymap 各层 TierCore 条目)。
func TestPickerFooterPerLayer(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*App)
		want  []helpItem
	}{
		{"本地", func(a *App) { a.sourceTab = 1 },
			[]helpItem{{"Enter", "打开"}, {"C-j/C-k", "移动"}, {"Backspace", "删词/上级"}, {"C-h", "上级"}, {"Tab", "切换类别"}, {"Esc", "清词/关闭"}}},
		{"SSH 主机", func(a *App) { a.sourceTab = 2 },
			[]helpItem{{"Enter", "连接"}, {"C-j/C-k", "移动"}, {"C-a", "新增主机"}, {"C-d", "删除"}, {"Tab", "切换类别"}, {"Esc", "清词/关闭"}}},
		{"SSH 新增", func(a *App) { a.sourceTab = 2; a.pickerSSHInputMode = true },
			[]helpItem{{"Enter", "保存"}, {"Esc", "取消"}, {"Tab", "切换类别"}}},
		{"FRP 选类型", func(a *App) { a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 0 },
			[]helpItem{{"↑/↓", "选类型"}, {"Enter", "下一步"}, {"Esc", "回退一步"}, {"Tab", "切换类别"}}},
		{"FRP 填表单", func(a *App) { a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 1 },
			[]helpItem{{"Enter", "下一步/提交"}, {"C-u", "清空"}, {"Esc", "回退一步"}, {"Tab", "切换类别"}}},
		{"FRP 列表", func(a *App) { a.sourceTab = 3 },
			[]helpItem{{"Enter", "连接"}, {"C-j/C-k", "移动"}, {"C-a", "新增"}, {"C-e", "编辑"}, {"C-d", "删除"}, {"Tab", "切换类别"}, {"Esc", "关闭"}}},
		{"K8s ctx", func(a *App) { a.sourceTab = 0 },
			[]helpItem{{"Enter", "切换"}, {"C-j/C-k", "移动"}, {"C-n", "到命名空间层"}, {"Tab", "切换类别"}, {"Esc", "清词/关闭"}}},
		{"K8s 资源", func(a *App) { a.sourceTab = 0; a.pickerK8sLevel = 2 },
			[]helpItem{{"Enter", "打开"}, {"Space", "勾选"}, {"C-j/C-k", "移动"}, {"C-c/C-n", "跳到 ctx/ns 层"}, {"Tab", "切换类别"}, {"Esc", "返回"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app := newTestApp()
			app.sourcePickerMode = true
			c.setup(app)
			if got := app.shortcutItems(); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("%s 提示条 = %+v, want %+v", c.name, got, c.want)
			}
		})
	}
}

// 搜索弹窗分区提示:搜索分区不含词表专属键;高亮/隐藏分区有自己的词表键;
// 历史列表、标记列表浮层各有固定提示(标记列表先浮层键再主界面核心键)。
func TestSearchAndOverlayFooters(t *testing.T) {
	search := joinHelpItems(ctxFixture(t, CtxSearch).shortcutItems())
	for _, bad := range []string{"删词", "词表"} {
		if strings.Contains(search, bad) {
			t.Errorf("搜索分区提示不应含 %q:\n%s", bad, search)
		}
	}
	words := joinHelpItems(ctxFixture(t, CtxWords).shortcutItems())
	for _, kw := range []string{"词表上下", "删词"} {
		if !strings.Contains(words, kw) {
			t.Errorf("高亮/隐藏分区提示应含 %q:\n%s", kw, words)
		}
	}
	hist := ctxFixture(t, CtxSearchHist).shortcutItems()
	want := []helpItem{{"↑/↓", "选择"}, {"Enter", "填入"}, {"Esc", "关闭列表"}}
	if !reflect.DeepEqual(hist, want) {
		t.Errorf("历史列表提示 = %+v, want %+v", hist, want)
	}
	marks := ctxFixture(t, CtxMarkList).shortcutItems()
	if marks[0].key != "Enter" {
		t.Errorf("标记列表提示首项 = %q, want Enter", marks[0].key)
	}
	if marks[len(marks)-1].key != "?" {
		t.Errorf("标记列表提示末项 = %q, want ?", marks[len(marks)-1].key)
	}
	if len(marks) <= 4 {
		t.Errorf("标记列表提示应含浮层+主界面核心键,实得 %d 项", len(marks))
	}
}

// K8s 环境不可见时:o 打开的选择器钳制到本地层,提示条是本地层的键位。
func TestFooterK8sTabInvisible(t *testing.T) {
	a := newTestApp()
	a.availableTabs = []int{1}
	pressKey(a, 'o')
	if !a.sourcePickerMode || a.sourceTab != 1 {
		t.Fatalf("按 o 应打开本地层选择器:pickerMode=%v tab=%d", a.sourcePickerMode, a.sourceTab)
	}
	if f := stripANSI(a.renderFooter()); !strings.Contains(f, "切换类别") {
		t.Errorf("选择器提示条应含 切换类别:\n%s", f)
	}
}

// 渲染接线:FRP L0 底部栏出现键位说明;主日志界面快捷键栏不受影响。
func TestPickerFooterHints(t *testing.T) {
	app := newTestApp()
	app.sourcePickerMode = true
	app.sourceTab = 3
	footer := app.renderFooter()
	for _, kw := range []string{"新增", "编辑", "删除"} {
		if !strings.Contains(footer, kw) {
			t.Errorf("FRP L0 底部栏应含 %q:\n%s", kw, footer)
		}
	}

	app2 := newTestApp()
	if f := app2.renderFooter(); !strings.Contains(f, "搜索") {
		t.Errorf("主界面底部栏应不受影响(含 /搜索):\n%s", f)
	}
}

// keybind-unify-r2 T8:帮助弹窗文案与实际 handler 对齐——假承诺/陈旧语义清零。
func TestHelpPopupContent(t *testing.T) {
	var all strings.Builder
	for _, sec := range helpSections() {
		all.WriteString(sec.title + "\n")
		for _, it := range sec.items {
			all.WriteString(it.key + " " + it.desc + "\n")
		}
	}
	s := all.String()

	// 陈旧假承诺不得复现（历史漂移项；"D 全部级别"=旧错档位描述，新 D=仅DEBUG）
	for _, bad := range []string{"切换分区/字段", "上下字段", "D 全部级别"} {
		if strings.Contains(s, bad) {
			t.Errorf("help 不应再含陈旧文案 %q:\n%s", bad, s)
		}
	}
	// 新语义条目（keybind-unify-r2 各任务落地后的正本）
	for _, want := range []string{
		"仅DEBUG",  // D=DEBUG 档（app.go toggleLevelFilter("DEBUG")）
		"需已选 ctx", // C-n 直达 ns 层的生效条件（A4 豁免注记）
		"上下文混入",   // +/- 混入键此前 help 全缺
		"路径直达",    // 目录层 Enter /path 直达
		"删词",      // B2 C-d 词表删词
		"回上级",     // B1 C-h 目录层回上级
		"标记列表",    // A2 ' 键新语义
	} {
		if !strings.Contains(s, want) {
			t.Errorf("help 应含 %q:\n%s", want, s)
		}
	}
}
