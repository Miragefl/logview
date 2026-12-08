package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// helpEntry 帮助弹窗里的一行:key 为空表示"弹窗内"清单的续行(渲染时只有缩进,
// 不带键帽),long 非空时在条目行下多渲染一行缩进的暗色补充。
type helpEntry struct {
	key  string // 展示键帽(主界面条目取 keyLabel);续行为空
	desc string // 一句话说明;"弹窗内"清单为若干"键帽 + 说明"部件的拼接
	long string // 补充说明(取自 Binding.Long);空则不渲染补充行
}

// helpSection 帮助弹窗的一个分组:标题 + 若干行。
type helpSection struct {
	title string      // 分组标题
	items []helpEntry // 该组的条目与续行
}

// helpGroupOrder 主界面进阶键的帮助分组与顺序:帮助弹窗按它归组,表里的
// Group 字段须取这里的值才会出现(未知分组的条目不展示,加组先加这里)。
var helpGroupOrder = []string{"导航", "搜索与过滤", "选择与复制", "标记与工具", "源与面板"}

// helpSections 帮助弹窗的全部分组:常用(主界面核心键,与提示条同一批同序)→
// 进阶键按 Group 归组 → 弹窗内(各弹窗核心键的固定清单)。
func helpSections() []helpSection {
	secs := make([]helpSection, 0, 2+len(helpGroupOrder))
	secs = append(secs, helpSection{title: "常用"})
	for _, g := range helpGroupOrder {
		secs = append(secs, helpSection{title: g})
	}
	for _, b := range bindings(CtxMain) {
		e := helpEntry{key: keyLabel(b), desc: b.Desc, long: b.Long}
		switch b.Tier {
		case TierCore:
			secs[0].items = append(secs[0].items, e)
		case TierAdv:
			for i, g := range helpGroupOrder {
				if b.Group == g {
					secs[i+1].items = append(secs[i+1].items, e)
					break
				}
			}
		} // TierHidden 不展示(只为闭合登记)
	}
	secs = append(secs, helpSection{title: "弹窗内", items: popupHelpLines()})
	return secs
}

// popupDesc 界面表里触发键为 key 的那条绑定的说明;takeLong 时取补充说明 Long。
// 表里没有该键时返回带 ? 的占位符——TestHelpGeneratedComplete 会断言"弹窗内"清单
// 逐部件键帽与主界面条目完整出现,占位符与静默消失都在那里红。
func popupDesc(c Ctx, key string, takeLong bool) string {
	for _, b := range bindings(c) {
		for _, k := range b.Keys {
			if k == key {
				if takeLong {
					return b.Long
				}
				return b.Desc
			}
		}
	}
	return "?" + key
}

// popupPart "弹窗内"清单的一个部件:键帽(经 keycapOf 从表取)+ 空格 + 该绑定说明;
// takeLong 时说明换成 Long(如 K8s ctx 层 C-n 的生效条件)。
func popupPart(c Ctx, key string, takeLong bool) string {
	return keycapOf(c, key) + " " + popupDesc(c, key, takeLong)
}

// popupHelpRows "弹窗内"清单的正本:每行 = 名称 + 该弹窗(或该类操作)涉及的
// 触发键部件。只用表里已有的键与说明,不在这里写说明字面量;某一层到底有哪些键,
// 以该层提示条为准。
var popupHelpRows = []struct {
	name  string          // 行首名称
	parts []popupPartSpec // 部件:哪个界面的哪个触发键,说明是否取 Long
}{
	{"行详情", []popupPartSpec{{CtxDetail, "ctrl+j", false}, {CtxDetail, "y", false}, {CtxDetail, "esc", false}}},
	{"导出", []popupPartSpec{{CtxExport, "enter", false}, {CtxExport, "left", false}, {CtxExport, "esc", false}}},
	{"字段设置", []popupPartSpec{{CtxPanel, "ctrl+j", false}, {CtxPanel, "space", false}, {CtxPanel, "esc", false}}},
	{"搜索弹窗", []popupPartSpec{{CtxSearch, "enter", false}, {CtxSearch, "tab", false}, {CtxSearch, "ctrl+r", false}, {CtxSearch, "ctrl+t", false}, {CtxSearch, "esc", false}}},
	{"高亮 / 隐藏", []popupPartSpec{{CtxWords, "enter", false}, {CtxWords, "tab", false}, {CtxWords, "ctrl+j", false}, {CtxWords, "ctrl+d", false}, {CtxWords, "ctrl+r", false}}},
	{"历史 / 时间片列表", []popupPartSpec{{CtxSearchHist, "up", false}, {CtxSearchHist, "enter", false}, {CtxSearchHist, "esc", false}}},
	{"选择字符集", []popupPartSpec{{CtxEncPopup, "ctrl+j", false}, {CtxEncPopup, "enter", false}, {CtxEncPopup, "esc", false}}},
	{"SSH 密码框", []popupPartSpec{{CtxSSHPw, "enter", false}, {CtxSSHPw, "esc", false}}},
	{"源选择器·通用", []popupPartSpec{{CtxPickLocal, "enter", false}, {CtxPickLocal, "tab", false}, {CtxPickLocal, "down", false}, {CtxPickLocal, "esc", false}}},
	{"源选择器·增删改", []popupPartSpec{{CtxPickSSHHost, "ctrl+a", false}, {CtxPickFRPList, "ctrl+e", false}, {CtxPickFRPList, "ctrl+d", false}}},
	{"源选择器·目录与多选", []popupPartSpec{{CtxPickLocal, "backspace", false}, {CtxPickK8sRes, "space", false}}},
	{"源选择器·K8s", []popupPartSpec{{CtxPickK8sCtx, "ctrl+n", true}}},
}

// popupPartSpec 一个部件的取数说明:界面 + 触发键 + 说明是否取 Long。
type popupPartSpec struct {
	ctx      Ctx    // 部件取自哪个界面
	key      string // 触发键(tea.KeyMsg.String() 写法)
	takeLong bool   // true 时说明取该绑定的 Long
}

// popupHelpLineWidthMax 弹窗内清单的单行渲染宽上限;与帮助弹窗 64 列口径一致,
// 两栏模式在 160 列终端下放得下(64 + 64 + 中缝与边框 10)。
const popupHelpLineWidthMax = 64

// popupHelpLines "弹窗内"分组的固定清单:每行名称与部件先按 popupHelpRows 拼出
// 完整序列,再由 wrapPopupRow 做宽度驱动的折行(不写死哪行折、在哪折)。
func popupHelpLines() []helpEntry {
	entries := make([]helpEntry, 0, len(popupHelpRows)+1)
	for _, r := range popupHelpRows {
		parts := make([]string, 0, len(r.parts))
		for _, p := range r.parts {
			parts = append(parts, popupPart(p.ctx, p.key, p.takeLong))
		}
		entries = append(entries, wrapPopupRow(r.name, parts)...)
	}
	// 路径直达:取目录层 Enter 绑定的 Long,不拼键帽(路径直达与打开是同一键的两个分支)
	entries = append(entries, helpEntry{key: "源选择器·路径直达", desc: popupDesc(CtxPickLocal, "enter", true)})
	return entries
}

// wrapPopupRow 弹窗内一行的装配:名称 + 若干部件以 " · " 连接;整行渲染宽
// (缩进 2 + 名称 + 空格 + 部件序列)不超过 popupHelpLineWidthMax 时原样一行,
// 超出则在部件边界折成首行 + 续行——首行放名称与放得下的部件,余下依次进续行
// (续行 key 为空,渲染时只有缩进)。折行是宽度驱动的:表里文字变了这里自己
// 重新算。单个部件本身就超宽时无条件放入当前行兜底,保证可见,由
// TestHelpLineWidth 报警(说明该部件的文案需要拆短)。
func wrapPopupRow(name string, parts []string) []helpEntry {
	line, w := "", displayWidth("  "+name+" ") // 首行前缀:缩进 2 + 名称 + 间隔空格
	const contW = 3                            // 续行前缀:缩进 2 + 空 key + 间隔空格
	var rows []string
	flush := func() {
		rows = append(rows, line)
		line, w = "", contW
	}
	for _, raw := range parts {
		p := raw
		if line != "" {
			p = " · " + raw
		}
		if line != "" && w+displayWidth(p) > popupHelpLineWidthMax {
			flush()
			p = raw // 折到新行,分隔符不跟过去
		}
		line += p
		w += displayWidth(p)
	}
	rows = append(rows, line)
	out := make([]helpEntry, 0, len(rows))
	for i, r := range rows {
		if i == 0 {
			out = append(out, helpEntry{key: name, desc: r})
			continue
		}
		out = append(out, helpEntry{desc: r})
	}
	return out
}

// sectionHeight 一个分组渲染后的实际行数(标题 1 行;条目各 1 行,有 long 的再加
// 补充行;续行本身也是一行,自然计入;分组间不留空行,标题行即分隔)。
func sectionHeight(sec helpSection) int {
	h := 1
	for _, it := range sec.items {
		h++
		if it.long != "" {
			h++
		}
	}
	return h
}

// renderHelpSection 渲染单个分组(标题 + 条目,末尾不带空行):条目行为两列缩进 +
// 键帽 + 空格 + 说明(key 为空的续行键帽处是空串,只有缩进);long 非空的条目
// 在其下多渲染一行缩进 4 列的暗色补充。
func renderHelpSection(sec helpSection) string {
	var b strings.Builder
	b.WriteString(DetailLabelStyle.Render(sec.title) + "\n")
	for _, it := range sec.items {
		b.WriteString(fmt.Sprintf("  %s %s\n", HelpKeyStyle.Render(it.key), HelpStyle.Render(it.desc)))
		if it.long != "" {
			b.WriteString("    " + HelpStyle.Render(it.long) + "\n")
		}
	}
	return b.String()
}

// renderHelpSections 依序渲染一组分组(完整内容,不截断、不带提示)。
func renderHelpSections(secs []helpSection) string {
	var b strings.Builder
	for _, sec := range secs {
		b.WriteString(renderHelpSection(sec))
	}
	return b.String()
}

// helpKept 一栏在预算内按序保留的分组数与保留行数(单一事实源,切分与渲染共用):
// 该栏总高 ≤ budget → 全留;首组本体都放不下 → 保留 0 组;否则首组必留,其后逐组累加,
// 给提示行预留 1 行:已留高 + 该组高 + 1 > budget 即停(因此 n ≥ 2 时 keptH ≤ budget-1,
// n=1 且首组恰填满预算时 keptH 可等于 budget,“首组恰好填满预算”的省略场景即首组高 == budget)。
func helpKept(secs []helpSection, budget int) (n, keptH int) {
	total := 0
	for _, sec := range secs {
		total += sectionHeight(sec)
	}
	if total <= budget {
		return len(secs), total
	}
	first := sectionHeight(secs[0])
	if first > budget {
		return 0, 0
	}
	n, keptH = 1, first
	for n < len(secs) {
		h := sectionHeight(secs[n])
		if keptH+h+1 > budget {
			break
		}
		keptH += h
		n++
	}
	return n, keptH
}

// helpSplitIndex 预算感知的双栏切分点(左栏组数):遍历切分点,代价 = 两栏被丢弃行数之和
// (各栏总高 − helpKept 保留行数),取代价最小者——丢整组的损失最小;并列取两栏原始高度
// 较大者更小者(越均衡越好);再并列取靠前。两栏都装得下时代价全为 0,退化为均衡切分。
// len(secs) < 2 时返回 len(secs)(调用方走单栏)。
func helpSplitIndex(secs []helpSection, budget int) int {
	if len(secs) < 2 {
		return len(secs)
	}
	heights := make([]int, len(secs))
	sum := 0
	for i, sec := range secs {
		heights[i] = sectionHeight(sec)
		sum += heights[i]
	}
	best, bestCost, bestMax := 1, -1, -1
	for k := 1; k < len(secs); k++ {
		lt := 0
		for i := 0; i < k; i++ {
			lt += heights[i]
		}
		rt := sum - lt
		_, lh := helpKept(secs[:k], budget)
		_, rh := helpKept(secs[k:], budget)
		cost := (lt - lh) + (rt - rh)
		m := max(lt, rt)
		if bestCost < 0 || cost < bestCost || (cost == bestCost && m < bestMax) {
			best, bestCost, bestMax = k, cost, m
		}
	}
	return best
}

// renderHelpColumn 按预算渲染一栏(组为单位保持分组完整,含截断提示):
// budget == 0 → 返回空串(只画 chrome,不出正文与提示行);该栏总高 ≤ budget → 全量渲染;
// n == 0(连首组都放不下)→ 只输出提示行;
// n ≥ 1 且保留高 + 1 > budget(首组恰好填满预算)→ 省略提示行;否则追加提示行。
func renderHelpColumn(secs []helpSection, budget int) string {
	if budget == 0 {
		return ""
	}
	total := 0
	for _, sec := range secs {
		total += sectionHeight(sec)
	}
	n, keptH := helpKept(secs, budget)
	body := renderHelpSections(secs[:n])
	if total > budget && (n == 0 || keptH+1 <= budget) {
		body += keycapHint(" 放大终端查看更多") + "\n"
	}
	return body
}

// buildHelpPopup 宽终端双栏切分(预算感知,按丢弃损失选切分点);高度按预算
// (vl-4:标题 + 分隔线 + 上下边框,下限 0 = 只画 chrome)控制,装不下时按分组边界
// 截断并提示。双栏条件内容驱动:切分后两栏完整内容 + 中缝 2 + padding 2 + 边框 2 +
// 余量 4 放不进终端宽(即 a.width < lw+rw+10)时退回单栏——避免 lipgloss 对超宽行
// 强制折行把盒撑高。
func (a *App) buildHelpPopup(vl int) []string {
	sections := helpSections()

	budget := vl - 4
	if budget < 0 {
		budget = 0
	}

	var body string
	var boxW int
	k := helpSplitIndex(sections, budget)
	lw := popupContentMax(renderHelpSections(sections[:k]))
	rw := popupContentMax(renderHelpSections(sections[k:]))
	// budget > 0:预算 0 时两栏都是空串,JoinHorizontal 仍会拼出中缝行,把盒撑过 vl
	if budget > 0 && a.width >= lw+rw+10 {
		// 双栏:左右栏各按预算渲染;宽度 = 两栏完整内容 + 中缝 2 列
		left := renderHelpColumn(sections[:k], budget)
		right := renderHelpColumn(sections[k:], budget)
		boxW = a.popupWidth(lw+2+rw, 52)
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			strings.TrimRight(left, "\n"), "  ", strings.TrimRight(right, "\n")) + "\n"
	} else {
		// 单栏:全部分组按预算渲染,装不下时提示
		single := renderHelpColumn(sections, budget)
		boxW = a.popupWidth(popupContentMax(single), 52)
		body = single
	}

	box := renderPopupBox(popupChromeCompact("快捷键", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}
