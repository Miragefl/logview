package tui

import (
	"reflect"
	"strings"
	"testing"
)

// 界面夹具(applySearch/ctxFixtures/pickDir/ctxFixture)与闭合扫描
// 已整体挪到 keymap_sweep_test.go。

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
