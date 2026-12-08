package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/Miragefl/logview/internal/encoding"
	"github.com/Miragefl/logview/internal/model"
	"github.com/muesli/termenv"
)

// popupLinesIdx 找弹窗盒(粗线方角,排除主框)顶/底边框所在行号;找不到返回 -1。
func popupLinesIdx(lines []string) (top, bottom int) {
	top, bottom = -1, -1
	for i, l := range lines {
		if strings.Contains(l, "LogView") {
			continue
		}
		if top < 0 && strings.Contains(l, "┏") && strings.Contains(l, "┓") {
			top = i
		}
		// 弹窗底边只有粗线 ━;主框底边含细线 ─(统计分隔),借此区分
		if top >= 0 && strings.Contains(l, "┗") && strings.Contains(l, "┛") && !strings.Contains(l, "─") {
			bottom = i
			break
		}
	}
	return top, bottom
}

// 遮罩:弹窗所在行的背景是暗灰纯文本——不带选中底色,盒左右两侧的背景都带暗灰前景;盒左右各留 1 列空格。
func TestPopupBackdropDim(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	app := newTestApp()
	app.resetViewState()
	app.width = 160
	// 选中长行须落在弹窗覆盖区(盒固定在日志区第 2 行起):先垫短行再灌长行,
	// 使其两个折行段都处于盒身范围内(统一去尾部空行后盒身变矮,靠底对齐不再成立)
	for i := 0; i < 10; i++ {
		app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 INFO short line", Source: "app"})
	}
	app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 INFO " + strings.Repeat("x", 200), Source: "app"})
	for i := 0; i < 30; i++ {
		app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 INFO short line", Source: "app"})
	}
	app.cursor = 10 // 选中行:长消息,会从弹窗两侧透出
	app.openSourcePicker(1)
	raw := strings.Split(app.View(), "\n")
	clean := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(clean)
	if top < 0 {
		t.Fatal("未找到弹窗盒")
	}
	dimFG := "\x1b[38;5;243m" // DetailDimStyle 前景(默认主题)
	sawLeft, sawRight := false, false
	for i := top; i <= bottom; i++ {
		if strings.Contains(raw[i], "48;5;62") {
			t.Fatalf("第 %d 行弹窗背景不应带选中底色: %q", i, clean[i])
		}
		if i > top && i < bottom && !strings.Contains(raw[i], dimFG) {
			t.Fatalf("第 %d 行弹窗背景应带暗灰前景: %q", i, clean[i])
		}
		if i <= top || i >= bottom {
			continue
		}
		// 在 raw 行里按 ┃ 字节位置切两侧片段(clean 与 raw 可见字符同构,
		// 但 raw 带 ANSI 序列,位置必须在 raw 行上找)
		first := strings.Index(raw[i], "┃") // 盒左框
		if first < 0 {
			continue
		}
		rest := raw[i][first+len("┃"):]
		second := strings.Index(rest, "┃") // 盒右框
		if second < 0 {
			continue
		}
		lSeg, rSeg := raw[i][:first], rest[second+len("┃"):]
		// 判断盒右框之后是否真有背景内容:去掉尾部空格与主框右边框(│ 非 243 色)
		rText := strings.TrimSuffix(strings.TrimRight(stripANSI(rSeg), " "), "│")
		if strings.TrimSpace(rText) == "" {
			continue // 盒右框之后没有背景内容,该行验不了右侧段
		}
		// 选中长行被盒盖住时:左框前与右框后的背景段都必须是暗灰纯文本
		// (旧 SGR 拼接实现左侧片段保留日志原样式,不含 dimFG——断言可辨别)
		if !strings.Contains(lSeg, dimFG) {
			t.Fatalf("第 %d 行盒左边框之前的背景应为暗灰: %q", i, lSeg)
		}
		if !strings.Contains(rSeg, dimFG) {
			t.Fatalf("第 %d 行盒右边框之后的背景应为暗灰: %q", i, rSeg)
		}
		sawLeft, sawRight = true, true
	}
	if !sawLeft || !sawRight {
		t.Fatal("长行的选中背景被弹窗盖住时,盒左右两侧都应是暗灰背景")
	}
	if c := clean[top]; !strings.Contains(c, " ┏") || !strings.Contains(c, "┓ ") {
		t.Fatalf("弹窗左右应各留 1 列空格: %q", c)
	}
}

// 弹窗盒是矩形:日志行长短混排(短行 / CJK 宽字符跨切点 / 会折行的长行)铺满视口时,
// 盒上/中/下每一行的左边框都在同一显示列,且紧邻左侧是 1 个空格(留白)。
// (执行期修订:初版只灌 2 行,短行/CJK 行落在盒上方,RED 是字节索引错位的巧合——复审实证)
func TestPopupBoxIsRect(t *testing.T) {
	app := newTestApp()
	app.resetViewState()
	app.width = 160
	// 铺满整个视口(top=2 + 盒高),让短行与 CJK 行确实落在盒下
	for i := 0; i < 40; i++ {
		switch i % 3 {
		case 0:
			app.processLine(model.RawLine{Text: "short", Source: "s"})
		case 1: // 1 个 ASCII 前缀让 CJK 宽字符恰好跨在切点上(切点落在某个"中"的中间)
			app.processLine(model.RawLine{Text: "x" + strings.Repeat("中", 30), Source: "s"})
		default: // 超过内容区宽,被截断的长行(normal 模式只折光标行)
			app.processLine(model.RawLine{Text: strings.Repeat("x", 180), Source: "s"})
		}
	}
	app.openSourcePicker(1)
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(lines)
	if top < 0 || bottom <= top+2 {
		t.Fatalf("未找到完整的弹窗盒: top=%d bottom=%d", top, bottom)
	}
	want := lineCol(lines[top], "┏")
	if want <= 2 {
		t.Fatalf("盒左边框应在内容区内(列 > 2),实际第 %d 列", want)
	}
	for i := top; i <= bottom; i++ {
		mark := "┃"
		if i == top {
			mark = "┏"
		} else if i == bottom {
			mark = "┗"
		}
		bi := strings.Index(lines[i], mark) // 字节位置(边框字符占 3 字节,不能拿显示列当下标)
		if bi <= 0 {
			t.Fatalf("第 %d 行找不到盒左边框 %q: %q", i, mark, lines[i])
		}
		if c := displayWidth(lines[i][:bi]); c != want {
			t.Fatalf("第 %d 行盒左边框在第 %d 列(应为 %d): %q", i, c, want, lines[i])
		}
		if lines[i][bi-1] != ' ' {
			t.Fatalf("第 %d 行盒左边框紧邻左侧应是空格: %q", i, lines[i])
		}
	}
}

// 弹窗顶边稳定:盒高不同的两个 tab,顶边在同一行,且固定在日志区第 2 行(View 第 3 行)。
func TestPopupTopStable(t *testing.T) {
	app := newTestApp()
	app.width, app.height = 160, 45
	app.openSourcePicker(1)
	top1, _ := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	app.Update(tea.KeyMsg{Type: tea.KeyTab}) // SSH(测试环境无主机:盒很矮)
	top2, _ := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	if top1 < 0 || top1 != top2 {
		t.Fatalf("切 tab 后弹窗顶边从第 %d 行跳到第 %d 行", top1, top2)
	}
	if top1 != 3 { // View 第 0 行是主框顶边;日志区第 0、1 行透出,弹窗顶边落在日志区第 2 行
		t.Fatalf("弹窗顶边应在 View 第 3 行,实际第 %d 行", top1)
	}
}

// 日志区为空时开弹窗不 panic,且仍能画出弹窗盒。
func TestPopupEmptyView(t *testing.T) {
	app := newTestApp()
	app.resetViewState()
	app.openSourcePicker(1)
	top, _ := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	if top < 0 {
		t.Fatal("日志为空时弹窗盒仍应可见")
	}
}

// 窄终端封顶:80 列 + 超宽内容,弹窗总宽不超主框内容区(右框完整),整帧无超宽行。
func TestPopupFitsNarrow(t *testing.T) {
	oldHosts := sshHostCandidates
	sshHostCandidates = []string{strings.Repeat("h", 100)}
	defer func() { sshHostCandidates = oldHosts }()
	app := newTestApp()
	app.width = 80
	app.openSourcePicker(2)
	for i, l := range strings.Split(stripANSI(app.View()), "\n") {
		if displayWidth(l) > 80 {
			t.Fatalf("第 %d 行超宽 %d", i, displayWidth(l))
		}
		if strings.Contains(l, strings.Repeat("h", 40)) && strings.Count(l, "┃") != 2 {
			t.Fatalf("第 %d 行弹窗右框被裁: %q", i, l)
		}
	}
}

// 弹窗解剖统一:标题行 + 通栏分隔线开头;底部没有多余空行;统计面板不再有写死的 30 宽内横线。
// exact=false 的 tab 型弹窗(选择器)首行是多 tab 平铺,active tab 未必在首位,断言退化为 Contains。
func TestPopupAnatomyUniform(t *testing.T) {
	cases := []struct {
		name, title string
		exact       bool
		open        func(app *App)
	}{
		{"字段设置", "字段显示设置", true, func(a *App) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}}) }},
		{"统计", "统计", true, func(a *App) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'S'}}) }},
		{"导出", "导出日志", true, func(a *App) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}) }},
		{"行详情", "行详情", true, func(a *App) { a.cursor = 3; a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}}) }},
		{"SSH密码", "SSH 密码认证", true, func(a *App) { a.promptSSHPwForHost("root@10.0.1.7") }},
		{"编码选择", "选择字符集", true, func(a *App) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'P'}}) }},
		{"选择器", "本地", false, func(a *App) { a.openSourcePicker(1) }},
		{"搜索", "搜索", true, func(a *App) { a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			app := newTestApp()
			app.width = 160
			c.open(app)
			lines := strings.Split(stripANSI(app.View()), "\n")
			top, bottom := popupLinesIdx(lines)
			if top < 0 {
				t.Fatal("未找到弹窗盒")
			}
			got := strings.TrimSpace(boxInterior(lines[top+1]))
			ok := strings.HasPrefix(got, c.title)
			if !c.exact {
				ok = strings.Contains(got, c.title)
			}
			if !ok {
				t.Fatalf("弹窗首行应为标题 %q,实际 %q", c.title, got)
			}
			sep := strings.TrimSpace(boxInterior(lines[top+2]))
			if strings.Trim(sep, "─") != "" || len([]rune(sep)) < 16 {
				t.Fatalf("标题下应为通栏分隔线,实际 %q", sep)
			}
			if strings.TrimSpace(boxInterior(lines[bottom-1])) == "" {
				t.Fatalf("弹窗底部不应有多余空行: %q", boxInterior(lines[bottom-1]))
			}
		})
	}
}

// 统计面板:正文里的分隔线是通栏,不再是写死的 30 个 ─。
func TestStatsPanelFullWidthSep(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'S'}})
	for _, l := range strings.Split(stripANSI(app.View()), "\n") {
		if strings.Contains(l, strings.Repeat("─", 30)) && !strings.Contains(l, strings.Repeat("─", 31)) {
			t.Fatalf("统计面板不应再有 30 宽内横线: %q", l)
		}
	}
}

// 编码确认层是弹窗盒(标题 + 分隔线);两个编码弹窗的键位提示都在底部栏,盒内不印。
func TestEncPopupsBoxed(t *testing.T) {
	app := newTestApp()
	app.width = 160
	app.encConfirming = true
	app.encPending = encoding.EncGBK
	app.encPendingBytes = 1 << 20
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, _ := popupLinesIdx(lines)
	if top < 0 || !strings.HasPrefix(strings.TrimSpace(boxInterior(lines[top+1])), "确认切换") {
		t.Fatalf("编码确认层应为带标题的弹窗盒:\n%s", stripANSI(app.View()))
	}
	if !strings.Contains(stripANSI(app.renderFooter()), "继续") {
		t.Fatal("编码确认的键位提示应在底部栏")
	}

	app2 := newTestApp()
	app2.width = 160
	app2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'P'}})
	// 盒内不印快捷键提示(键位提示沉底部栏);footer 键位本身含 "Enter 应用",
	// 断言须圈定弹窗盒身(实现期修正:简报原断言查全 View 与沉底键位物理互斥)
	lines2 := strings.Split(stripANSI(app2.View()), "\n")
	top2, bottom2 := popupLinesIdx(lines2)
	if top2 < 0 {
		t.Fatal("编码选择应为弹窗盒")
	}
	for i := top2; i <= bottom2; i++ {
		if strings.Contains(strings.TrimSpace(boxInterior(stripANSI(lines2[i]))), "Enter 应用") {
			t.Fatalf("编码选择弹窗盒内不应再印快捷键提示: %q", lines2[i])
		}
	}
	if !strings.Contains(stripANSI(app2.renderFooter()), "应用") {
		t.Fatal("编码选择的键位提示应在底部栏")
	}
}

// 遮罩范围分两档:真模态弹窗(选择器)整个日志区调暗;搜索弹窗只调暗被盒盖住的行,盒外的行保留原色。
func TestModalPopupDimsWholeArea(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	infoFG := "\x1b[38;5;61m" // LevelInfo 前景(默认主题):日志行只要没被调暗就会带它
	newApp := func() *App {
		app := newParsedTestApp()
		app.width = 160
		for i := 0; i < 30; i++ {
			app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 [t] [abc] INFO  c.a.B - test message here", Source: "app"})
		}
		return app
	}
	app := newApp()
	app.openSourcePicker(1) // 真模态:盒上方第 1 行日志也应被调暗
	if r1 := strings.Split(app.View(), "\n")[1]; strings.Contains(r1, infoFG) {
		t.Fatalf("模态弹窗应把盒外的日志行也调暗: %q", stripANSI(r1))
	}
	// 模态:盒下方的日志行同样被调暗
	rawLines := strings.Split(app.View(), "\n")
	_, bottom := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	if bottom < 0 || bottom+1 >= len(rawLines) {
		t.Fatalf("测试场景失效:弹窗盒贴底,无法检验盒下方行(bottom=%d, 总行数=%d)", bottom, len(rawLines))
	}
	if rb := rawLines[bottom+1]; strings.Contains(rb, infoFG) {
		t.Fatalf("模态弹窗应把盒下方的日志行也调暗: %q", stripANSI(rb))
	}
	app2 := newApp()
	app2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}) // 搜索:盒外的行保留原色
	if r1 := strings.Split(app2.View(), "\n")[1]; !strings.Contains(r1, infoFG) {
		t.Fatalf("搜索弹窗不应调暗盒外的日志行: %q", stripANSI(r1))
	}
}

// 编码确认正文在宽终端下只占一行(wrap 宽 = 盒内宽 = 全文宽,不折),盒内不再有 y/n 提示。
func TestEncConfirmSingleLine(t *testing.T) {
	app := newTestApp()
	app.width = 160
	app.encConfirming = true
	app.encPending = encoding.EncGBK
	app.encPendingBytes = 1 << 20
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(lines)
	if top < 0 || bottom-top != 5 { // 顶边框 / 标题 / 分隔线 / 空行 / 正文 1 行 / 底边框 → 盒高 6
		t.Fatalf("编码确认正文应只有 1 行(盒高 6),实际盒高 %d:\n%s", bottom-top+1, stripANSI(app.View()))
	}
	if body := boxInterior(lines[top+4]); !strings.Contains(body, "继续?") || strings.Contains(body, "y 继续") {
		t.Fatalf("正文应一行写完且不含 y/n 提示,实际 %q", body)
	}
}

// 导出失败提示在路径行之后(与旧版顺序一致);宽终端完整原因可见,窄终端不超宽。
func TestExportFailureAfterPath(t *testing.T) {
	app := newTestApp()
	app.width = 160
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app.exportState.Done = true
	longErr := errors.New("create export file: open /var/lib/logview/exports/2026/12/logview-export-20261208.log: permission denied")
	app.exportState.Err = longErr
	v := stripANSI(app.View())
	ip, ie := strings.Index(v, "路径:"), strings.Index(v, "导出失败")
	if ip < 0 || ie < 0 || ip > ie {
		t.Fatalf("导出失败提示应在路径行之后:\n%s", v)
	}
	// 宽终端:整条失败原因可见(Go 错误串的原因在末尾,盒宽由失败行撑开)
	if !strings.Contains(v, "导出失败: "+longErr.Error()) {
		t.Fatalf("宽终端应显示完整失败原因:\n%s", v)
	}
	// 窄终端:失败行被截断但不超宽
	app.width = 60
	for i, l := range strings.Split(stripANSI(app.View()), "\n") {
		if displayWidth(l) > 60 {
			t.Fatalf("窄终端第 %d 行超宽 %d", i, displayWidth(l))
		}
	}
}

// 导出失败原因超长被截断时保留头尾（中段省略）：窄终端下末尾的原因仍可见，整行不超宽。
func TestExportFailureKeepsReasonWhenTruncated(t *testing.T) {
	app := newTestApp()
	app.width = 60
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app.exportState.Done = true
	app.exportState.Err = errors.New("create export file: open /var/lib/logview/exports/2026/12/logview-export-20261208.log: permission denied")
	var fail string
	for i, l := range strings.Split(stripANSI(app.View()), "\n") {
		if in := boxInterior(l); strings.Contains(in, "导出失败") {
			fail = in
		}
		if displayWidth(l) > 60 {
			t.Fatalf("窄终端第 %d 行超宽 %d", i, displayWidth(l))
		}
	}
	if fail == "" {
		t.Fatalf("未找到导出失败行:\n%s", stripANSI(app.View()))
	}
	if !strings.Contains(fail, "✗ 导出失败: create") || !strings.Contains(fail, "…") || !strings.HasSuffix(strings.TrimRight(fail, " "), "permission denied") {
		t.Fatalf("超长失败原因应保留头尾(开头 create / 中段 … / 末尾原因),实际 %q", fail)
	}
}

// fitReasonLine：超长时保留头尾、中段省略（尾部拿 2/3 预算）；未超宽原样；整行恰不超 maxW。
func TestFitReasonLine(t *testing.T) {
	msg := "create export file: open /var/lib/logview/exports/2026/12/logview-export-20261208.log: permission denied"
	// avail=41 → 预算 40:头 13 + … + 尾 27
	if got := fitReasonLine("ERR: ", msg, 46); got != "ERR: create export…1208.log: permission denied" {
		t.Fatalf("中段省略结果不符,got %q", got)
	}
	// 盒内宽 52:前缀 12 列 → avail=40 → 头 13 + … + 尾 26
	got, want := fitReasonLine("✗ 导出失败: ", msg, 52), "✗ 导出失败: create export…208.log: permission denied"
	if got != want {
		t.Fatalf("got %q,want %q", got, want)
	}
	if got := fitReasonLine("ERR: ", "boom", 46); got != "ERR: boom" {
		t.Fatalf("未超宽应原样返回,got %q", got)
	}
	// 中文按显示宽取尾部:整行恰为 maxW
	if w := displayWidth(fitReasonLine("E: ", strings.Repeat("目录", 8)+": permission denied", 30)); w != 30 {
		t.Fatalf("中文场景整行宽 %d,应为 30", w)
	}
}

// 行详情面板有高度预算:长消息折行后总行数超过日志区时,盒不溢出(底边框完整),末行提示省略行数。
func TestDetailPanelFitsHeight(t *testing.T) {
	app := newTestApp()
	app.width, app.height = 160, 30
	app.processLine(model.RawLine{Text: strings.Repeat("long message ", 200), Source: "app"})
	app.cursor = len(app.viewLines()) - 1
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(lines)
	vl := app.visibleLines()
	if top < 0 || bottom < top || bottom-top+1 > vl {
		t.Fatalf("行详情盒高 %d 超过日志区 %d(底边框被截)", bottom-top+1, vl)
	}
	if !strings.Contains(boxInterior(lines[bottom-1]), "未显示") {
		t.Fatalf("截断时末行应有省略提示,实际 %q", boxInterior(lines[bottom-1]))
	}
}

// 极矮终端下行详情只画 chrome,盒高恰为日志区高,底边框完整。
func TestDetailPanelTinyTerminal(t *testing.T) {
	for _, h := range []int{9, 10} { // vl = 5 / 6
		app := newTestApp()
		app.width, app.height = 160, h
		app.processLine(model.RawLine{Text: strings.Repeat("long message ", 200), Source: "app"})
		app.cursor = len(app.viewLines()) - 1
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
		lines := strings.Split(stripANSI(app.View()), "\n")
		top, bottom := popupLinesIdx(lines)
		if top < 0 || bottom-top+1 != app.visibleLines() {
			t.Fatalf("高 %d: 行详情盒高应为 %d,实际 %d..%d", h, app.visibleLines(), top, bottom)
		}
	}
}

// 弹窗宽度:内容驱动 + 下限,封顶 a.width-6(主框内容区),极窄终端下限保护 16。
func TestPopupWidth(t *testing.T) {
	app := newTestApp()
	app.width = 160
	if got := app.popupWidth(20, 44); got != 44 {
		t.Fatalf("下限:got %d, want 44", got)
	}
	if got := app.popupWidth(60, 44); got != 62 {
		t.Fatalf("内容驱动:got %d, want 62", got)
	}
	app.width = 60
	if got := app.popupWidth(60, 44); got != 54 {
		t.Fatalf("封顶 width-6:got %d, want 54", got)
	}
	app.width = 18
	if got := app.popupWidth(60, 44); got != 16 {
		t.Fatalf("下限保护:got %d, want 16", got)
	}
}

// 帮助弹窗高度受控:各尺寸下盒都不溢出日志区(底边框完整);能放下的分组尽量都留下,
// 放不下时给提示;首组恰好填满预算时省略提示行;内容放不进双栏的宽度退回单栏。
// keymap-registry 重定基:分组变为 常用(10 行)/导航(15)/搜索与过滤(11)/选择与复制(4)/
// 标记与工具(8)/源与面板(8)/弹窗内(17,含 3 条宽度驱动续行),总 73。
// 160×45 是 tui-tidy 建立的"帮助全显"验收口径,回归钉在矩阵第二行:内容预算 = vl-4 = 37,
// k=3 两栏 36/37 全显(低信息量 Long 为此删并,见 keymap.go;"字段显示设置"清单行改名
// "字段设置"后 63 列不再折行)。
func TestHelpPopupFitsHeight(t *testing.T) {
	// wantAll: 7 个分组须完整可见(以全表末行"路径直达"可见且无截断提示为准);
	// wantTools: "C-c 退出"(源与面板组)须可见;wantHint: 须有截断提示;
	// wantCommon: 盒身首个内容行以首组标题"常用"开头(极矮连首组都放不下时为 false,
	// 此时该行是截断提示)。
	// 切分记录(预算感知 helpSplitIndex,丢整组代价最小):160×45 → k=3 两栏全显
	// (盒 41 恰为日志区高);160×52 → k=4 全显;160×42 / 160×40 → k=4 / k=2;
	// 160×14 → k=3(左只剩提示,右保留最小的"选择与复制")。
	cases := []struct {
		w, h                         int
		wantAll, wantTools, wantHint bool
		wantCommon                   bool
	}{
		{160, 52, true, true, false, true},   // 双栏 k=4 全显(历史基线)
		{160, 45, true, true, false, true},   // tui-tidy 验收口径:160×45 帮助全显(两栏 36/37 各 ≤ 预算 37,盒恰为日志区高)
		{160, 42, false, true, true, true},   // 双栏 k=4:右 标记工具+源面板+弹窗内全显,左 kept 常用+导航+提示
		{160, 40, false, true, true, true},   // 双栏 k=2:左 常用+导航全显,右 kept 到源面板(丢弹窗内)
		{80, 40, false, false, true, true},   // 单栏:装不下(常用+导航后截断),有提示
		{100, 24, false, false, true, true},  // 单栏重度截断:只留首组"常用",有提示
		{80, 21, false, false, true, true},   // 单栏:首组 10 行放得下且剩 3 行,有提示(盒 14 ≤ vl 17)
		{80, 18, false, false, false, true},  // 单栏首组恰好填满预算(10 == 10):省略提示行,盒恰为日志区高
		{100, 42, false, false, true, true},  // 100 列放不下完整双栏内容 → 退回单栏,不折行、不溢出
		{160, 14, false, false, true, false}, // 极矮:连首组都放不下,左栏只剩提示,右栏保留首组("选择与复制"),盒仍完整
		{160, 9, false, false, true, false},  // vl=5、预算 1:两栏都只剩提示,盒高 5 == vl
		{160, 8, false, false, false, false}, // vl=4、预算 0:只画标题与分隔线,盒高 4 == vl,无提示
	}
	for _, c := range cases {
		app := newTestApp()
		app.width, app.height = c.w, c.h
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
		lines := strings.Split(stripANSI(app.View()), "\n")
		top, bottom := popupLinesIdx(lines)
		vl := app.visibleLines()
		if top < 0 || bottom < top || bottom-top+1 > vl {
			t.Fatalf("%dx%d: 帮助弹窗高 %d 超过日志区 %d(底边框被截): top=%d bottom=%d", c.w, c.h, bottom-top+1, vl, top, bottom)
		}
		if !strings.HasPrefix(strings.TrimSpace(boxInterior(lines[top+1])), "快捷键") {
			t.Fatalf("%dx%d: 帮助弹窗首行应为标题", c.w, c.h)
		}
		sep := strings.TrimSpace(boxInterior(lines[top+2]))
		if strings.Trim(sep, "─") != "" {
			t.Fatalf("%dx%d: 标题下应为通栏分隔线,实际 %q", c.w, c.h, sep)
		}
		in3 := strings.TrimSpace(boxInterior(lines[top+3]))
		if c.wantCommon {
			// 双栏时同行右半是右栏首组标题(JoinHorizontal 同行拼接),按前缀钉住左栏首组
			if !strings.HasPrefix(in3, "常用") {
				t.Fatalf("%dx%d: 分隔线下应直接是分组标题\"常用\",实际 %q", c.w, c.h, in3)
			}
		} else if c.h == 8 {
			// 预算 0:没有提示行,分隔线下即底边框(boxInterior 为空串)
			if in3 != "" {
				t.Fatalf("%dx%d: 预算 0 时分隔线下应为空(底边框),实际 %q", c.w, c.h, in3)
			}
		} else if !strings.Contains(in3, "放大终端") {
			t.Fatalf("%dx%d: 首组放不下时分隔线下应直接是截断提示,实际 %q", c.w, c.h, in3)
		}
		inside := stripANSI(app.View())
		if c.w == 160 && c.h == 42 && !strings.Contains(in3, "标记与工具") {
			t.Fatalf("160x42: 右栏首个分组应为\"标记与工具\"(切分点 k=4,右栏全显),实际 %q", in3)
		}
		if c.wantAll && (!strings.Contains(inside, "路径直达") || strings.Contains(inside, "放大终端")) {
			t.Fatalf("%dx%d: 应完整显示 7 个分组且无截断提示", c.w, c.h)
		}
		if c.wantTools && !strings.Contains(inside, "C-c 退出") {
			t.Fatalf("%dx%d: \"源与面板\"分组(含 C-c 退出)必须可见", c.w, c.h)
		}
		if got := strings.Contains(inside, "放大终端查看更多"); got != c.wantHint {
			t.Fatalf("%dx%d: 截断提示出现=%v,应为 %v", c.w, c.h, got, c.wantHint)
		}
	}
}
