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
		if top >= 0 && strings.Contains(l, "┗") && strings.Contains(l, "┛") {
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
	sawBoth := false
	for i := top; i <= bottom; i++ {
		if strings.Contains(raw[i], "48;5;62") {
			t.Fatalf("第 %d 行弹窗背景不应带选中底色: %q", i, clean[i])
		}
		if i > top && i < bottom {
			if !strings.Contains(raw[i], dimFG) {
				t.Fatalf("第 %d 行弹窗背景应带暗灰前景: %q", i, clean[i])
			}
			if strings.Count(raw[i], dimFG) >= 2 {
				sawBoth = true
			}
		}
	}
	if !sawBoth {
		t.Fatal("长行的选中背景被弹窗盖住时,盒左右两侧都应是暗灰背景")
	}
	if c := clean[top]; !strings.Contains(c, " ┏") || !strings.Contains(c, "┓ ") {
		t.Fatalf("弹窗左右应各留 1 列空格: %q", c)
	}
}

// 弹窗顶边稳定:盒高不同的两个 tab,顶边在同一行。
func TestPopupTopStable(t *testing.T) {
	app := newTestApp()
	app.width, app.height = 160, 45
	app.openSourcePicker(1)
	top1, _ := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	app.Update(tea.KeyMsg{Type: tea.KeyTab}) // SSH(测试环境无主机:盒很矮)
	top2, _ := popupLinesIdx(strings.Split(stripANSI(app.View()), "\n"))
	if top1 < 0 || top2 < 0 || top1 != top2 {
		t.Fatalf("切 tab 后弹窗顶边从第 %d 行跳到第 %d 行", top1, top2)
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
