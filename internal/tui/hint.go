package tui

import (
	"regexp"
	"strings"
)

// hintKeyRe 匹配 hint 文本中的按键词（长词优先，避免 C-j 被 Enter 类误切）。
var hintKeyRe = regexp.MustCompile(`C-[a-zA-Z/]+|S-Tab|Backspace|Space|Enter|Esc|Tab|j/k|↑/k|↓/j|←/h|→/l|g/G`)

// keycapHint 把 hint 文本中的按键词渲染为键帽色块，其余文字保持暗灰。
// 分段独立渲染（不做 ANSI 嵌套），reset 不会污染后续文字颜色。
func keycapHint(s string) string {
	matches := hintKeyRe.FindAllStringIndex(s, -1)
	if len(matches) == 0 {
		return PopupTabStyle.Render(s)
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		b.WriteString(PopupTabStyle.Render(s[last:m[0]]))
		b.WriteString(KeyCapStyle.Render(s[m[0]:m[1]]))
		last = m[1]
	}
	b.WriteString(PopupTabStyle.Render(s[last:]))
	return b.String()
}

// popupTabSep 弹窗 tab 栏下的通栏分隔线，宽度与弹窗内容区对齐
// （boxW 为 lipgloss Width 内容宽，含左右 padding 各 1，不含边框）。
func popupTabSep(boxW int) string {
	n := boxW - 2 // 左右 padding 各 1
	if n < 8 {
		n = 8
	}
	return DetailDimStyle.Render(strings.Repeat("─", n))
}

// popupChrome 弹窗标题栏：标题行 + 通栏分隔线 + 空行（各以 \n 结尾），
// 与正文拼接后经 renderPopupBox 装配。标题用 active tab 样式（与 tab 型弹窗同语言）。
func popupChrome(title string, boxW int) string {
	return PopupActiveTabStyle.Render(" "+title+" ") + "\n" + popupTabSep(boxW) + "\n\n"
}

// popupChromeCompact popupChrome 的紧凑版：标题行 + 通栏分隔线，无空行（帮助弹窗、
// 预算 0 的行详情用）。
func popupChromeCompact(title string, boxW int) string {
	return PopupActiveTabStyle.Render(" "+title+" ") + "\n" + popupTabSep(boxW) + "\n"
}

// popupWidth 弹窗内容宽（lipgloss Width 口径，含左右 padding 各 1）：内容驱动
// contentMax+2，下限 floor，封顶 max(16, a.width-6)——弹窗总宽 boxW+2（边框）不超
// 主框内容区 a.width-4；极窄终端下限保护 16。
func (a *App) popupWidth(contentMax, floor int) int {
	w := max(floor, contentMax+2)
	return min(w, max(16, a.width-6))
}

// renderPopupBox 弹窗盒统一装配：去掉尾部空行后按 boxW 套 PopupBoxStyle。
func renderPopupBox(content string, boxW int) string {
	return PopupBoxStyle.Width(boxW).Render(strings.TrimRight(content, "\n"))
}

// popupContentMax 内容各行显示宽最大值（ANSI 安全：displayWidth 内部先去 ANSI）。
func popupContentMax(content string) int {
	m := 0
	for _, l := range strings.Split(content, "\n") {
		if w := displayWidth(l); w > m {
			m = w
		}
	}
	return m
}
