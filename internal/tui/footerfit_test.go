package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// 页脚按宽度适配:80/40 列下每行不超宽,主界面常态的 ? 帮助 一定在;收起提示后也不超宽。
func TestFooterFitsWidth(t *testing.T) {
	for _, w := range []int{80, 40} {
		app := newTestApp()
		app.width = w
		footer := stripANSI(app.renderFooter())
		for _, l := range strings.Split(footer, "\n") {
			if displayWidth(l) > w {
				t.Fatalf("width %d: 页脚行超宽 %d: %q", w, displayWidth(l), l)
			}
		}
		if !strings.Contains(footer, "? 帮助") {
			t.Fatalf("width %d: 页脚应保留 ? 帮助: %q", w, footer)
		}
	}
}

func TestFooterFitsHiddenHints(t *testing.T) {
	app := newTestApp()
	app.width = 40
	app.showKeyHints = false
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, l := range strings.Split(stripANSI(app.renderFooter()), "\n") {
		if displayWidth(l) > 40 {
			t.Fatalf("收起提示后页脚行仍超宽: %q", l)
		}
	}
	if !strings.Contains(stripANSI(app.renderFooter()), "显示快捷键") {
		t.Fatal("收起提示后应保留 \\显示快捷键")
	}
}

// 搜索弹窗态不再重复底部输入行;弹窗关闭、搜索仍生效时底栏没有过时的 [Esc清除]。
func TestSearchBarSinglePlace(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	typeRunes(app, "timeout")
	if bar := app.renderSearchBar(); bar != "" {
		t.Fatalf("搜索弹窗态不应再有底部输入行,got %q", bar)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	bar := stripANSI(app.renderSearchBar())
	if !strings.Contains(bar, "搜索: timeout") || strings.Contains(bar, "Esc清除") {
		t.Fatalf("底栏应为 搜索: timeout 且无 [Esc清除],got %q", bar)
	}
}

// 弹窗态不再为已移除的搜索底栏预留行(否则整帧比终端少一行)。
func TestVisibleLinesNoSearchBarReserve(t *testing.T) {
	app := newTestApp()
	base := app.visibleLines()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if got := app.visibleLines(); got != base {
		t.Fatalf("搜索弹窗态 visibleLines = %d,应与常态 %d 相同", got, base)
	}
}

// 无 ? 帮助项的模式(搜索弹窗态)下,页脚为 Esc 项预留宽度:80 列仍能看到取消键。
func TestFooterKeepsEscInSearchMode(t *testing.T) {
	app := newTestApp()
	app.width = 80
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	f := stripANSI(app.renderFooter())
	if !strings.Contains(f, "Esc 取消") {
		t.Fatalf("80 列搜索态页脚应保留 Esc 取消: %q", f)
	}
	for _, l := range strings.Split(f, "\n") {
		if displayWidth(l) > 80 {
			t.Fatalf("页脚行超宽 %d: %q", displayWidth(l), l)
		}
	}
}

// 时间条件反馈随输入行留在弹窗内(底栏移除后不丢)。
func TestSearchTimeFeedbackInPopup(t *testing.T) {
	app := newTestApp()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	typeRunes(app, "time:>xx")
	if v := stripANSI(app.View()); !strings.Contains(v, "✗") {
		t.Fatalf("时间条件解析错误应在弹窗内反馈:\n%s", v)
	}
}

// searchInputLines:有时间条件反馈时多一行(与输入行同缩进),没有时只有输入行。
func TestSearchInputLines(t *testing.T) {
	app := newTestApp()
	app.searchInput = "timeout"
	if got := stripANSI(app.searchInputLines()); strings.Count(got, "\n") != 1 || strings.Contains(got, "✗") {
		t.Fatalf("无时间条件时只应有输入行,got %q", got)
	}
	app.searchInput = "time:>xx"
	if got := stripANSI(app.searchInputLines()); !strings.Contains(got, "\n [✗ time:") {
		t.Fatalf("时间条件错误应在输入行下一行(带 1 空格缩进),got %q", got)
	}
}

// View 整帧不超终端宽:页脚状态行很长时被截断,而不是留给终端折行。
func TestViewNeverWiderThanTerminal(t *testing.T) {
	app := newTestApp()
	app.width = 80
	app.yankMsg = strings.Repeat("已复制", 60)
	for i, l := range strings.Split(app.View(), "\n") {
		if displayWidth(l) > 80 {
			t.Fatalf("View 第 %d 行超宽 %d(终端宽 80)", i, displayWidth(l))
		}
	}
}
