package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Miragefl/logview/internal/model"
	"github.com/Miragefl/logview/testutil"
)

// 表头各列与数据列严格对齐:用真实 java-logback 解析器(newParsedTestApp),
// 来源标签长短不一(含中文、超 24 列)时,表头标签起始显示列 == 数据行对应字段起始显示列
// (光标行与非光标行皆然)。时间列显示的是截尾后的 时:分:秒.毫秒。
func TestHeaderAlignsWithColumns(t *testing.T) {
	app := newParsedTestApp() // 默认可见列:时间 / 来源 / 级别 / 消息
	text := "2026-05-15 09:27:01.130 [http-nio-80-exec-3] [abc123] INFO  com.example.App - test message here"
	for _, src := range []string{"app", "生产环境-订单服务网关", "a-very-very-long-pod-name-abcdefghijklmnop"} {
		app.processLine(model.RawLine{Text: text, Source: src})
	}
	app.cursor = len(app.viewLines()) - 1 // 光标落在超长来源标签那行
	lines := strings.Split(stripANSI(app.View()), "\n")
	var header string
	for _, l := range lines {
		if strings.Contains(l, "时间") && strings.Contains(l, "消息") {
			header = l
		}
	}
	if header == "" {
		t.Fatal("未找到表头行")
	}
	n := 0
	for _, l := range lines {
		var token string
		switch {
		case strings.Contains(l, "[test-pod]"):
			token = "[test-pod]"
		case strings.Contains(l, "[app]"):
			token = "[app]"
		case strings.Contains(l, "[生产"):
			token = "[生产"
		case strings.Contains(l, "[a-very"):
			token = "[a-very"
		default:
			continue
		}
		n++
		for _, p := range [][2]string{{"时间", "09:27:01"}, {"来源", token}, {"级别", "INFO"}, {"消息", "test message here"}} {
			hc, rc := lineCol(header, p[0]), lineCol(l, p[1])
			if hc < 0 || rc < 0 || hc != rc {
				t.Fatalf("表头 %q 列 %d != 数据 %q 列 %d\n表头: %q\n数据: %q", p[0], hc, p[1], rc, header, l)
			}
		}
	}
	if n != 4 {
		t.Fatalf("应检查 4 个来源的数据行,实际 %d", n)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "…]") {
		t.Fatal("超 24 列的来源标签应截断加 …")
	}
}

// 程序提示行(切换/错误提示)不计入来源列宽采样。
// (评审原稿用 newTestApp(),但其 helper 预灌 20 行 test-pod 已把列宽顶到 10,
// 断言 ==4 恒假;改用裸 NewApp 不预灌任何行,从干净起点验证程序行排除。)
func TestProgramLineNotSampled(t *testing.T) {
	app := NewApp(&mockStream{}, nil, 1000, nil)
	app.processLine(model.RawLine{Text: "-- 已切换到 x --", Source: programSource})
	if app.sourceColW() != 4 {
		t.Fatalf("程序行不应计入来源列宽,got %d", app.sourceColW())
	}
}

// 换源/清屏后来源列宽回缩。
func TestResetClearsSourceWidth(t *testing.T) {
	app := newParsedTestApp()
	app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 [t] [abc] INFO  c.a.B - x", Source: "a-much-longer-source-label"})
	if app.sourceColW() <= 10 {
		t.Fatalf("采样后来源列宽应变宽,got %d", app.sourceColW())
	}
	app.resetViewState()
	if app.sourceColW() != 4 {
		t.Fatalf("resetViewState 后来源列宽应回缩到 4,got %d", app.sourceColW())
	}
}

// rules.yaml fields[].width 显式配置来源列宽时优先于动态宽度。
func TestSourceColumnConfigWins(t *testing.T) {
	old, had := columnWidths[model.FieldSource]
	columnWidths[model.FieldSource] = 16
	defer func() {
		if had {
			columnWidths[model.FieldSource] = old
		} else {
			delete(columnWidths, model.FieldSource)
		}
	}()
	app := newTestApp()
	if app.colWidth(model.FieldSource) != 16 {
		t.Fatalf("显式配置的来源列宽应优先,got %d", app.colWidth(model.FieldSource))
	}
}

// 字段设置面板与行详情使用表头同款中文名;详情不再出现英文字段标签。
func TestUnifiedFieldNames(t *testing.T) {
	app := newParsedTestApp() // 真实解析器:行详情才有 时间/级别/线程/Trace/Logger 各行
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	v := stripANSI(app.View())
	for _, want := range []string{"时间", "来源", "级别", "消息"} {
		if !strings.Contains(v, want) {
			t.Fatalf("字段设置面板应显示中文名 %q", want)
		}
	}
	if strings.Contains(v, "traceId") {
		t.Fatal("字段设置面板不应再显示英文字段名 traceId")
	}

	app.Update(tea.KeyMsg{Type: tea.KeyEscape})
	app.cursor = 0
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	v = stripANSI(app.View())
	for _, want := range []string{"时间", "级别", "来源", "线程", "Trace", "Logger", "消息", "原始行"} {
		if !strings.Contains(v, want) {
			t.Fatalf("行详情应含中文名 %q", want)
		}
	}
	for _, l := range strings.Split(v, "\n") {
		in := strings.TrimSpace(boxInterior(l))
		for _, bad := range []string{"time ", "level ", "source ", "thread ", "traceId ", "logger ", "message", "raw"} {
			if strings.HasPrefix(in, bad) {
				t.Fatalf("行详情标签应为中文,实际 %q", in)
			}
		}
	}
}

// 行详情高度预算对超宽字段值同样成立:字段值比盒宽还长时折行计入预算,盒不溢出、底边框完整。
func TestDetailBudgetWithWideField(t *testing.T) {
	app := newParsedTestApp()
	app.width, app.height = 80, 30
	app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 [t] [abc] INFO  c.a.B - x", Source: strings.Repeat("s", 120)})
	app.cursor = len(app.viewLines()) - 1
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(lines)
	if top < 0 || bottom < top || bottom-top+1 > app.visibleLines() {
		t.Fatalf("超宽来源字段下行详情盒应完整落在日志区内(高 %d,%d..%d)", bottom-top+1, top, bottom)
	}
	// 续行:缩进 9 列(标签列 8 + 1)后接来源值的后续片段——钉住"字段值确实被折行"这一新行为
	found := false
	for _, l := range lines {
		in := boxInterior(l)
		rest := strings.TrimLeft(in, " ")
		if len(in)-len(rest)-1 == 9 && strings.HasPrefix(rest, "s") { // 减去 PopupBoxStyle 的 1 列左 padding
			found = true
		}
	}
	if !found {
		t.Fatal("超宽来源字段应折行,续行缩进 9 列后接值的后续片段")
	}
}

// 折叠占位中文化:堆栈折叠行显示 (折叠 N 行),不再出现 (N lines)。
func TestFoldedPlaceholderChinese(t *testing.T) {
	app := newTestApp()
	for _, l := range testutil.JavaLogbackLines() {
		app.processLine(model.RawLine{Text: l, Source: "app"})
	}
	// JavaLogbackLines 的帧行带 logback 前缀,检测器认不出(Message=整行文本),
	// 其 NPE 行只能成单行空组;追加未解析的 组首+纯栈帧(TestViewSlideWindowStackGroups
	// 同款形态)构成真正可折叠的组
	for _, l := range []string{
		"java.lang.NullPointerException",
		"\tat com.example.App.run(App.java:42)",
		"\tat com.example.App.process(App.java:10)",
	} {
		app.processLine(model.RawLine{Text: l, Source: "app"})
	}
	app.processBatch(nil) // 触发 DetectAppend:processLine 不做堆栈检测
	v := stripANSI(app.View())
	if !strings.Contains(v, "(折叠 ") || strings.Contains(v, " lines)") {
		t.Fatalf("折叠占位应为 (折叠 N 行):\n%s", v)
	}
}
