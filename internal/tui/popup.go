package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/Miragefl/logview/internal/model"
	"github.com/mattn/go-runewidth"
)

// buildPopupLines returns exactly vl lines for the field settings popup overlay.
func (a *App) buildPopupLines(vl int) []string {
	panelContent := a.renderFieldsPanel()
	boxW := min(48, a.width-4)
	content := PopupActiveTabStyle.Render(" 字段显示设置 ") + "\n" + popupTabSep(boxW) + "\n\n" + panelContent

	box := PopupBoxStyle.Width(boxW).Render(content)
	return a.overlayToVL(box, vl)
}

// overlayToVL 把 box 以“遮罩”方式合成到日志区：背景行先 StripANSI 去样式，再在纯文本
// 上按显示宽度切左右，左右背景段统一 DetailDimStyle 暗灰渲染——弹窗周围不透出日志原
// 样式（选中底色不会漏进弹窗左边框格）。弹窗顶边固定在日志区第 2 行（盒高 ≥ vl-2 时
// 贴顶），盒左右各留 1 列空格（贴到内容区左沿时左侧没有，贴到右沿时右侧没有）。
// 切分成恰好 vl 行。
func (a *App) overlayToVL(box string, vl int) []string {
	boxLines := strings.Split(box, "\n")
	bh := len(boxLines)
	if bh > vl {
		boxLines = boxLines[:vl]
		bh = vl
	}
	bw := 0
	for _, l := range boxLines {
		if w := lipgloss.Width(l); w > bw {
			bw = w
		}
	}
	cw := a.contentWidth()
	// 顶边稳定：固定第 2 行；盒高接近 vl（≥ vl-2）时贴顶；再兜底盒底不越界、不低于 0
	top := 2
	if bh >= vl-2 {
		top = 0
	}
	if top > vl-bh {
		top = vl - bh
	}
	if top < 0 {
		top = 0
	}
	left := (cw - bw) / 2
	if left < 0 {
		left = 0
	}

	logLines := a.buildLogLines(vl)
	out := make([]string, vl)
	for i := 0; i < vl; i++ {
		var plain string
		if i < len(logLines) {
			plain = model.StripANSI(logLines[i])
		}
		if i < top || i >= top+bh {
			// 盒外行：整行暗灰纯文本；空行输出空串（不渲染空串）
			if plain != "" {
				out[i] = DetailDimStyle.Render(plain)
			}
			continue
		}
		bl := boxLines[i-top]
		// 左背景：left 列中留 1 列给左侧留白空格（left==0 时无留白，lw 为 0）；
		// 截断后补空格到 lw 显示宽——日志行短于 lw、空行、CJK 宽字符跨切点时，
		// 靠补齐保证盒左边框逐行落在同一列
		lw := max(0, left-1)
		leftSeg := runewidth.Truncate(plain, lw, "")
		if pad := lw - runewidth.StringWidth(leftSeg); pad > 0 {
			leftSeg += strings.Repeat(" ", pad)
		}
		// 右背景起始列 = 盒行右沿 + 1 列留白空格
		rs := left + lipgloss.Width(bl) + 1
		var b strings.Builder
		if leftSeg != "" {
			b.WriteString(DetailDimStyle.Render(leftSeg))
		}
		if left > 0 {
			b.WriteString(" ")
		}
		b.WriteString(bl)
		if rs <= cw {
			// 盒未贴到右沿：留白空格 + 右背景段（贴到右沿时右侧没有）
			b.WriteString(" ")
			if right := runewidth.Truncate(runewidth.TruncateLeft(plain, rs, ""), cw-rs, ""); right != "" {
				b.WriteString(DetailDimStyle.Render(right))
			}
		}
		out[i] = b.String()
	}
	return out
}
