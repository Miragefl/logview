package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	app.width = 160
	app.processLine(model.RawLine{Text: "2026-05-15 09:27:01.130 INFO " + strings.Repeat("x", 200), Source: "app"})
	app.cursor = len(app.viewLines()) - 1 // 选中行:长消息,会从弹窗两侧透出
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

// 弹窗盒是矩形:日志行很短、视口有大片空行、或有 CJK 宽字符时,盒左边框在每一行都落在同一显示列,且左边留 1 列空格。
func TestPopupBoxIsRect(t *testing.T) {
	app := newTestApp()
	app.resetViewState()
	app.processLine(model.RawLine{Text: "short", Source: "s"})
	app.processLine(model.RawLine{Text: strings.Repeat("中", 30), Source: "s"})
	app.width = 160
	app.openSourcePicker(1)
	lines := strings.Split(stripANSI(app.View()), "\n")
	top, bottom := popupLinesIdx(lines)
	if top < 0 || bottom <= top {
		t.Fatalf("未找到完整的弹窗盒: top=%d bottom=%d", top, bottom)
	}
	want := lineCol(lines[top], "┏")
	for i := top; i <= bottom; i++ {
		c := lineCol(lines[i], "┏")
		if c < 0 {
			c = lineCol(lines[i], "┃")
		}
		if c < 0 {
			c = lineCol(lines[i], "┗")
		}
		if c != want || want < 1 || lines[i][want-1] != ' ' {
			t.Fatalf("第 %d 行盒左边框在第 %d 列(应为 %d,且左侧留空格): %q", i, c, want, lines[i])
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
