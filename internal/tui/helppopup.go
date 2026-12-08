package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type helpSection struct {
	title string
	items []helpItem
}

func helpSections() []helpSection {
	return []helpSection{
		{"导航", []helpItem{
			{"k/↑", "上移"},
			{"j/↓", "下移"},
			{"数字+移动键", "count 前缀:3j/5w/10G/2C-d"},
			{"h/l/w/b/e", "字符移动(词前进/后退/词尾)"},
			{"h(列首再按)", "跳入字段栏(h/l 栏间,yy 复制栏位值)"},
			{"0/^/$", "消息首/首个非空白/消息尾"},
			{"g", "顶部"},
			{"G", "底部"},
			{"C-u/C-d", "上/下半页"},
			{"C-b/C-f", "上/下翻页(PgUp/PgDn 同,可乘 count)"},
			{"H/M/L", "屏顶/屏中/屏底"},
			{"zt/zz/zb", "当前行置顶/居中/置底"},
		}},
		{"搜索", []helpItem{
			{"f或/", "打开搜索"},
			{"P", "选择字符集(GBK/GB18030 乱码修复)"},
			{"n/N", "下一个/上一个匹配"},
			{"C-r", "搜索历史"},
			{"Tab/S-Tab", "切换分区(搜索/高亮/隐藏)"},
			{"C-j/C-k", "历史/词表导航"},
			{"C-d", "删词(高亮/隐藏词表)"},
			{"Enter", "确认"},
			{"Esc", "取消"},
			{"+/-", "上下文混入(过滤命中行,Enter 生效/-- 关)"},
		}},
		{"选择与复制", []helpItem{
			{"v", "字符级可视选择"},
			{"V", "行级可视选择"},
			{"yy", "复制当前行"},
			{"选择中 y", "复制选区"},
		}},
		{"日志级别", []helpItem{
			{"E", "仅ERROR"},
			{"W", "ERROR+WARN"},
			{"I", "INFO及以上"},
			{"D", "仅DEBUG"},
			{"A", "全部级别(取消过滤)"},
		}},
		{"标记与工具", []helpItem{
			{"m", "标记/取消标记"},
			{"'", "开关标记列表(C-j/C-k 选中,Enter 跳转)"},
			{"#", "切换行号"},
			{"S", "统计面板"},
			{"C", "清屏"},
		}},
		{"源选择器", []helpItem{
			{"直接打字", "过滤列表(子序列:hde→hardware)"},
			{"C-a", "新增(FRP 表单/SSH 主机表单)"},
			{"C-d / C-e", "删除(FRP 连接/SSH 主机) / 编辑(FRP)"},
			{"C-c / C-n", "K8s 直达 ctx / ns 层(C-n 需已选 ctx)"},
			{"C-h", "目录层回上级(词非空也回)"},
			{"Enter /路径", "目录层路径直达"},
			{"Esc", "逐级退出:清词 → 回层 → 关"},
			{"Space 多选", "K8s 多资源,Enter 合流"},
		}},
		{"其他", []helpItem{
			{"F", "字段设置"},
			{"s", "导出日志"},
			{"C-e", "展开/折叠堆栈"},
			{"o", "切换日志源(k8s/本地/SSH)"},
			{"C-h", "高亮关键词(带光标/选区词)"},
			{"C-x", "隐藏关键词(带光标/选区词)"},
			{"C-w", "换行"},
			{"d", "行详情"},
			{"\\", "收起/展开提示栏"},
			{"?", "帮助"},
			{"q", "打开/关闭源选择器"}, {"C-c", "退出"},
		}},
	}
}

// sectionHeight 一个分组渲染后的行数（标题 + 条目；分组间不留空行，标题行即分隔）。
func sectionHeight(sec helpSection) int {
	return 1 + len(sec.items)
}

// renderHelpSection 渲染单个分组（标题 + 条目，末尾不带空行）。
func renderHelpSection(sec helpSection) string {
	var b strings.Builder
	b.WriteString(DetailLabelStyle.Render(sec.title) + "\n")
	for _, it := range sec.items {
		b.WriteString(fmt.Sprintf("  %s %s\n", HelpKeyStyle.Render(it.key), HelpStyle.Render(it.desc)))
	}
	return b.String()
}

// renderHelpSections 依序渲染一组分组（完整内容，不截断、不带提示）。
func renderHelpSections(secs []helpSection) string {
	var b strings.Builder
	for _, sec := range secs {
		b.WriteString(renderHelpSection(sec))
	}
	return b.String()
}

// helpKept 一栏在预算内按序保留的分组数与保留行数（单一事实源，切分与渲染共用）：
// 该栏总高 ≤ budget → 全留；首组本体都放不下 → 保留 0 组；否则首组必留，其后逐组累加，
// 给提示行预留 1 行：已留高 + 该组高 + 1 > budget 即停（因此 n ≥ 2 时 keptH ≤ budget-1，
// n=1 且首组恰填满预算时 keptH 可等于 budget，“首组恰好填满预算”的省略场景即首组高 == budget）。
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

// helpSplitIndex 预算感知的双栏切分点（左栏组数）：遍历切分点，代价 = 两栏被丢弃行数之和
// （各栏总高 − helpKept 保留行数），取代价最小者——丢整组的损失最小；并列取两栏原始高度
// 较大者更小者（越均衡越好）；再并列取靠前。两栏都装得下时代价全为 0，退化为均衡切分。
// len(secs) < 2 时返回 len(secs)（调用方走单栏）。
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

// renderHelpColumn 按预算渲染一栏（组为单位保持分组完整，含截断提示）：
// budget == 0 → 返回空串（只画 chrome，不出正文与提示行）；该栏总高 ≤ budget → 全量渲染；
// n == 0（连首组都放不下）→ 只输出提示行；
// n ≥ 1 且保留高 + 1 > budget（首组恰好填满预算）→ 省略提示行；否则追加提示行。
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

// buildHelpPopup 宽终端双栏切分（预算感知，按丢弃损失选切分点）；高度按预算
// （vl-4：标题 + 分隔线 + 上下边框，下限 0 = 只画 chrome）控制，装不下时按分组边界
// 截断并提示。双栏条件内容驱动：切分后两栏完整内容 + 中缝 2 + padding 2 + 边框 2 +
// 余量 4 放不进终端宽（即 a.width < lw+rw+10）时退回单栏——避免 lipgloss 对超宽行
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
		// 双栏：左右栏各按预算渲染；宽度 = 两栏完整内容 + 中缝 2 列
		left := renderHelpColumn(sections[:k], budget)
		right := renderHelpColumn(sections[k:], budget)
		boxW = a.popupWidth(lw+2+rw, 52)
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			strings.TrimRight(left, "\n"), "  ", strings.TrimRight(right, "\n")) + "\n"
	} else {
		// 单栏：全部分组按预算渲染，装不下时提示
		single := renderHelpColumn(sections, budget)
		boxW = a.popupWidth(popupContentMax(single), 52)
		body = single
	}

	box := renderPopupBox(popupChromeCompact("快捷键", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}
