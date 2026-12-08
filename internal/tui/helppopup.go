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

// helpSplitIndex 双栏切分点（左栏组数，≥1 且 <len）：遍历 k，取 max(前 k 组高, 总高-前 k 组高)
// 最小者，并列取靠前——两栏高度差最小的分组边界。
func helpSplitIndex(secs []helpSection) int {
	total := 0
	for _, sec := range secs {
		total += sectionHeight(sec)
	}
	best, bestMax := 1, -1
	acc := 0
	for k := 1; k < len(secs); k++ {
		acc += sectionHeight(secs[k-1])
		if m := max(acc, total-acc); bestMax < 0 || m < bestMax {
			best, bestMax = k, m
		}
	}
	return best
}

// renderHelpColumn 按预算累加分组（组为单位，保持分组完整），返回（内容, 是否被截断）。
// 全部装下 → (内容, false)；装不下时停在其一组前并追加提示行——提示行本身也放不下
// （acc+1 > budget）时从末尾丢组直到放得下（至少保留首组）。
func renderHelpColumn(secs []helpSection, budget int) (string, bool) {
	n, acc := 0, 0 // n = 完整放入的组数，acc = 其高度和
	for n < len(secs) {
		h := sectionHeight(secs[n])
		if acc+h > budget {
			break
		}
		acc += h
		n++
	}
	if n == len(secs) {
		var b strings.Builder
		for _, sec := range secs {
			b.WriteString(renderHelpSection(sec))
		}
		return b.String(), false
	}
	// 提示行放不下时从末尾丢组（至少保留首组）
	for n > 1 && acc+1 > budget {
		n--
		acc -= sectionHeight(secs[n])
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(renderHelpSection(secs[i]))
	}
	b.WriteString(keycapHint(" 放大终端查看更多") + "\n")
	return b.String(), true
}

// buildHelpPopup 宽终端（≥100 列）双栏均衡切分；高度按预算（vl-4：标题 + 分隔线 + 上下边框）
// 控制，装不下时按分组边界截断并提示。
func (a *App) buildHelpPopup(vl int) []string {
	sections := helpSections()

	budget := vl - 4
	if budget < 6 {
		budget = 6
	}

	var body string
	var boxW int
	if a.width >= 100 {
		// 双栏：均衡切分点，左右栏各按预算渲染；宽度 = 两栏内容 + 中缝 2 列
		k := helpSplitIndex(sections)
		left, _ := renderHelpColumn(sections[:k], budget)
		right, _ := renderHelpColumn(sections[k:], budget)
		boxW = a.popupWidth(popupContentMax(left)+2+popupContentMax(right), 52)
		body = lipgloss.JoinHorizontal(lipgloss.Top,
			strings.TrimRight(left, "\n"), "  ", strings.TrimRight(right, "\n")) + "\n"
	} else {
		// 单栏：全部分组按预算渲染，装不下时提示
		single, _ := renderHelpColumn(sections, budget)
		boxW = a.popupWidth(popupContentMax(single), 52)
		body = single
	}

	box := renderPopupBox(popupChromeCompact("快捷键", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}
