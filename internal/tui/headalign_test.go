package tui

import (
	"strings"
	"testing"

	"github.com/Miragefl/logview/internal/model"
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
