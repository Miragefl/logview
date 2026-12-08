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
		// 全部选择器层核心键顺序统一:Enter → Tab → 移动 → 该层特有键 → Esc
		// (fitHelpItems 从第一个放不下的项起截断,最重要的键必须排在前面)。
		{"本地", func(a *App) { a.sourceTab = 1 },
			[]helpItem{{"Enter", "打开"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"Backspace", "删词/上级"}, {"C-h", "上级"}, {"Esc", "清词/关闭"}}},
		{"SSH 主机", func(a *App) { a.sourceTab = 2 },
			[]helpItem{{"Enter", "连接"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"C-a", "新增主机"}, {"C-d", "删除"}, {"Esc", "清词/关闭"}}},
		{"SSH 新增", func(a *App) { a.sourceTab = 2; a.pickerSSHInputMode = true },
			[]helpItem{{"Enter", "保存"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动候选高亮"}, {"Esc", "取消"}}},
		{"FRP 选类型", func(a *App) { a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 0 },
			[]helpItem{{"Enter", "下一步"}, {"Tab", "切换类别"}, {"↑/↓", "选类型"}, {"Esc", "回退一步"}}},
		{"FRP 填表单", func(a *App) { a.sourceTab = 3; a.pickerFRPLevel = 1; a.pickerFRPStep = 1 },
			[]helpItem{{"Enter", "下一步/提交"}, {"Tab", "切换类别"}, {"C-u", "清空"}, {"Esc", "回退一步"}}},
		{"FRP 列表", func(a *App) { a.sourceTab = 3 },
			[]helpItem{{"Enter", "连接"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"C-a", "新增"}, {"C-e", "编辑"}, {"C-d", "删除"}, {"Esc", "关闭"}}},
		{"K8s ctx", func(a *App) { a.sourceTab = 0 },
			[]helpItem{{"Enter", "切换"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"C-n", "到命名空间层"}, {"Esc", "清词/关闭"}}},
		{"K8s 资源", func(a *App) { a.sourceTab = 0; a.pickerK8sLevel = 2 },
			[]helpItem{{"Enter", "打开"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"Space", "勾选"}, {"C-c/C-n", "跳到 ctx/ns 层"}, {"Esc", "返回"}}},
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

// I1 回归钉死:80 列终端下每个选择器层的提示条必须同时含 Enter / Tab / 移动 /
// Esc 项(fitHelpItems 从第一个放不下的项起截断,这四项是切换日志源的最低需求;
// 回归前五层 80 列下 Tab 切换类别被截掉)。窄屏被截的应是 C-h 上级、C-c/C-n
// 跳到 ctx/ns 层这类进阶键(宽屏仍可见)。FRP 填表单步不渲染候选列表、无移动键
// (up/down/C-j/C-k 均不生效,表里也无登记),该层验收为 Enter/Tab/Esc 三项。
func TestPickerFooter80FitsCoreKeys(t *testing.T) {
	cases := []struct {
		ctx    Ctx
		moveKw string // 移动项键帽;空串 = 该层无移动键
	}{
		{CtxPickLocal, "C-j/C-k"},
		{CtxPickSSHHost, "C-j/C-k"},
		{CtxPickSSHInput, "C-j/C-k"},
		{CtxPickSSHDir, "C-j/C-k"},
		{CtxPickK8sCtx, "C-j/C-k"},
		{CtxPickK8sNS, "C-j/C-k"},
		{CtxPickK8sRes, "C-j/C-k"},
		{CtxPickFRPList, "C-j/C-k"},
		{CtxPickFRPType, "↑/↓"},
		{CtxPickFRPForm, ""},
		{CtxPickFRPDir, "C-j/C-k"},
	}
	for _, c := range cases {
		t.Run(c.ctx.String(), func(t *testing.T) {
			app := ctxFixture(t, c.ctx)
			app.width = 80
			lines := strings.Split(stripANSI(app.renderFooter()), "\n")
			last := lines[len(lines)-1]
			for _, kw := range []string{"Enter", "Tab", "Esc"} {
				if !strings.Contains(last, kw) {
					t.Errorf("80 列提示条应含 %q:\n%s", kw, last)
				}
			}
			if c.moveKw != "" && !strings.Contains(last, c.moveKw) {
				t.Errorf("80 列提示条应含移动项 %q:\n%s", c.moveKw, last)
			}
			if w := displayWidth(last); w > 80 {
				t.Errorf("80 列提示条宽 %d,应 ≤ 80:\n%s", w, last)
			}
		})
	}
}

// 各界面提示条字面钉死:TestFooterItemsMatchKeymap 与实现同构(表里说明写错它
// 跟着绿,变异实证),这里逐界面写死字面期望——键帽/说明与表漂移在此红。
// 覆盖没有专属字面表的选择器层(TestPickerFooterPerLayer 已钉)之外的界面;
// 标记列表 / 统计面板是非模态浮层,期望 = 浮层键 + 主界面 6 个核心键。
func TestFooterLiterals(t *testing.T) {
	mainCore := []helpItem{{"/", "搜索"}, {"o", "切换源"}, {"E/W/I/D/A", "级别过滤"}, {"d", "行详情"}, {"s", "导出"}, {"?", "帮助"}}
	cases := []struct {
		ctx  Ctx
		want []helpItem
	}{
		{CtxDetail, []helpItem{{"C-j/C-k", "上下换行"}, {"y", "复制该行"}, {"Esc/d", "关闭"}}},
		{CtxExport, []helpItem{{"C-k/↑ C-j/↓", "移动"}, {"←/h →/l", "切换选项"}, {"Enter", "导出"}, {"Esc/q", "关闭"}}},
		{CtxPanel, []helpItem{{"C-k/↑ C-j/↓", "移动"}, {"Space/Enter", "切换显示"}, {"Esc/q", "关闭"}}},
		{CtxVisual, []helpItem{{"j/k", "移动选区"}, {"y", "复制选中"}, {"Esc", "退出选择"}}},
		{CtxWords, []helpItem{{"Enter", "确认"}, {"Tab", "切换分区"}, {"C-j/C-k", "词表上下"}, {"C-d", "删词"}, {"C-r", "历史"}, {"Esc", "取消"}}},
		{CtxTimePreset, []helpItem{{"↑/↓", "选择"}, {"Enter", "插入"}, {"Esc", "关闭列表"}}},
		{CtxHelp, []helpItem{{"任意键", "关闭"}}},
		{CtxEncPopup, []helpItem{{"C-j/C-k", "移动"}, {"Enter", "应用"}, {"Esc/q", "关闭"}}},
		{CtxEncConfirm, []helpItem{{"y/Enter", "继续"}, {"n/Esc", "取消"}}},
		{CtxSSHPw, []helpItem{{"Enter", "重连"}, {"Esc", "取消"}}},
		{CtxCtxInput, []helpItem{{"Enter", "生效"}, {"Esc", "取消"}, {"数字", "行数,默认 5,上限 1000"}}},
		{CtxPickSSHDir, []helpItem{{"Enter", "打开"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"Backspace", "删词/上级"}, {"C-h", "上级"}, {"Esc", "返回"}}},
		{CtxPickK8sNS, []helpItem{{"Enter", "选择并进资源层"}, {"Tab", "切换类别"}, {"C-j/C-k", "移动"}, {"C-c/C-n", "跳到 ctx/ns 层"}, {"Esc", "返回"}}},
	}
	for _, c := range cases {
		if got := ctxFixture(t, c.ctx).shortcutItems(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s 提示条 = %+v, want %+v", c.ctx, got, c.want)
		}
	}
	markWant := append([]helpItem{{"Enter", "跳到选中标记"}, {"C-j/C-k", "选择标记"}, {"m", "标记 / 取消标记"}, {"Esc", "关闭列表"}}, mainCore...)
	if got := ctxFixture(t, CtxMarkList).shortcutItems(); !reflect.DeepEqual(got, markWant) {
		t.Errorf("标记列表提示条 = %+v, want %+v", got, markWant)
	}
	statsWant := append([]helpItem{{"S/Esc", "关闭统计"}}, mainCore...)
	if got := ctxFixture(t, CtxStats).shortcutItems(); !reflect.DeepEqual(got, statsWant) {
		t.Errorf("统计面板提示条 = %+v, want %+v", got, statsWant)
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
