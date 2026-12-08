package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/Miragefl/logview/internal/encoding"
	"github.com/Miragefl/logview/internal/model"
	"github.com/mattn/go-runewidth"
)

type helpItem struct {
	key  string
	desc string
}

// shortcutItems 返回当前界面的快捷键提示（学习用，可隐藏）：
// 按 keyContext() 判定界面，从键位表取该界面 TierCore 条目，按表序生成
// 键帽与说明——键帽/说明一律取自表，本函数不出现任何字面量。
// 标记列表 / 统计面板是非模态浮层（主界面键仍生效），先浮层自身核心键，
// 再接主界面核心键。
func (a *App) shortcutItems() []helpItem {
	ctx := a.keyContext()
	var items []helpItem
	add := func(c Ctx) {
		for _, b := range bindings(c) {
			if b.Tier == TierCore {
				items = append(items, helpItem{keyLabel(b), b.Desc})
			}
		}
	}
	add(ctx)
	if ctx == CtxMarkList || ctx == CtxStats {
		add(CtxMain)
	}
	return items
}

// statusItems 返回常驻状态徽章（运行时反馈，不可隐藏）。
func (a *App) statusItems() []helpItem {
	var items []helpItem
	if a.searchMode && a.searchTab == 0 && a.searchInput != "" {
		items = append(items, helpItem{"", fmt.Sprintf("[匹配: %d条]", len(a.filteredView))})
	}
	if a.levelFilter != "" {
		items = append(items, helpItem{"", LevelStyle(a.levelFilter).Render(fmt.Sprintf("[过滤: %s]", a.levelFilter))})
	}
	if len(a.hides) > 0 {
		items = append(items, helpItem{"", HideMarkStyle.Render(fmt.Sprintf("[隐藏:%d词]", len(a.hides)))})
	}
	if !a.searchMode && a.searchInput != "" {
		items = append(items, helpItem{"", fmt.Sprintf("[搜索: %s]", runewidth.Truncate(a.searchInput, 20, "…"))})
	}
	if a.yankMsg != "" {
		items = append(items, helpItem{"", NewLogStyle.Render(a.yankMsg)})
	}
	if a.ctxN > 0 {
		// Esc 键帽取自键位表(keymap-registry);-- 是连按序列不是键帽,不进表,保留字面量
		items = append(items, helpItem{"", NewLogStyle.Render(fmt.Sprintf("混入 ×%d(%s/-- 关闭)", a.ctxN, keycapOf(CtxMain, "esc")))})
	}
	if a.memBytes > 0 {
		items = append(items, helpItem{"", HelpStyle.Render("[内存: " + humanBytes(a.memBytes) + "]")})
	}
	if lb := a.loadBadge(); lb != "" {
		items = append(items, helpItem{"", HelpStyle.Render(lb)})
	}
	if eb := a.encBadge(); eb != "" {
		items = append(items, helpItem{"", HelpStyle.Render(eb)})
	}
	return items
}

// encBadge 编码徽章:非 UTF-8 编码生效时显示(charset-support)。
func (a *App) encBadge() string {
	switch a.effEnc {
	case encoding.EncGBK:
		return "[GBK]"
	case encoding.EncGB18030:
		return "[GB18030]"
	}
	return ""
}

// loadBadge 加载时长徽章:流结束(EOF)后定格总时长;未结束时按最近一行间隔区分——
// 3s 内有新行为"加载中"(活跃接收),否则为"实时"(follow 类源存量读毕后的静默态)。
func (a *App) loadBadge() string {
	if a.firstLineAt.IsZero() {
		return "" // 首行未到,无从计起
	}
	if a.loadDur > 0 {
		return "[加载: " + fmtDur(a.loadDur) + "]"
	}
	span := a.lastLineAt.Sub(a.firstLineAt)
	if span <= 0 {
		return ""
	}
	if time.Since(a.lastLineAt) < 3*time.Second {
		return "[加载中: " + fmtDur(span) + "]"
	}
	return "[实时: " + fmtDur(span) + "]"
}

// fmtDur 时长展示:1 分钟内保留 1 位小数,超时切换 m/s 形式。
func fmtDur(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}

// humanBytes 字节数自适应展示(MB/GB)。
func humanBytes(b uint64) string {
	const mb = 1 << 20
	if b < 1<<30 {
		return fmt.Sprintf("%dMB", b/mb)
	}
	return fmt.Sprintf("%.1fGB", float64(b)/(1<<30))
}

// renderFooter 渲染底部：状态栏常驻 + 快捷键栏（showKeyHints 控制显隐，
// 快捷键栏按终端宽度装配，保证 ? 帮助 可见且每行不超宽）。
func (a *App) renderFooter() string {
	status := joinHelpItems(a.statusItems())
	if !a.showKeyHints {
		if status == "" {
			return HelpStyle.Render(" " + keycapOf(CtxMain, "\\") + "显示快捷键")
		}
		return status + "  " + HelpStyle.Render(keycapOf(CtxMain, "\\")+"显示快捷键")
	}
	hints := fitHelpItems(a.shortcutItems(), a.width)
	if hints == "" {
		return status
	}
	if status == "" {
		return hints
	}
	return status + "\n" + hints
}

func joinHelpItems(items []helpItem) string {
	var parts []string
	for _, it := range items {
		if it.key == "" {
			parts = append(parts, it.desc)
		} else {
			parts = append(parts, fmt.Sprintf("%s %s", KeyCapStyle.Render(it.key), HelpStyle.Render(it.desc)))
		}
	}
	return strings.Join(parts, "  ")
}

// fitHelpItems 按显示宽度装配提示条：关键项保证保留，装不下的项从该处截断
// （不跳过保留后面的项）。关键项 = 第一个 key 含 ? 的项；该分支没有 ? 项时取
// 第一个 key 含 Esc 的项（各弹窗态的提示基本以 Esc 收尾）。规则：关键项之前的
// 项按原序累加（首项无间隔，其后每项 +2 间隔），同时为关键项预留 关键项宽+2，
// 遇第一个装不下即停；关键项自身放不下（itemW > w）时不追加；其后的项继续按
// 原序累加（不再预留），同样遇装不下即停。
func fitHelpItems(items []helpItem, w int) string {
	criticalIdx := -1
	for i, it := range items {
		if strings.Contains(it.key, "?") {
			criticalIdx = i
			break
		}
	}
	if criticalIdx < 0 { // 无 ? 项的模式（搜索弹窗等）：Esc 取消类提示兜底保留
		for i, it := range items {
			if strings.Contains(it.key, "Esc") {
				criticalIdx = i
				break
			}
		}
	}
	itemW := func(it helpItem) int {
		if it.key == "" { // 纯状态徽章无 key 前缀，与 joinHelpItems 输出一致
			return displayWidth(it.desc)
		}
		return displayWidth(it.key + " " + it.desc)
	}
	reserve := 0
	if criticalIdx >= 0 {
		reserve = itemW(items[criticalIdx]) + 2
	}
	var kept []helpItem
	used := 0
	add := func(it helpItem) bool {
		need := used + itemW(it)
		if len(kept) > 0 {
			need += 2 // 间隔
		}
		if need+reserve > w {
			return false
		}
		used = need
		kept = append(kept, it)
		return true
	}
	for i := 0; i < criticalIdx; i++ { // 关键项之前的项（含预留）
		if !add(items[i]) {
			break
		}
	}
	if criticalIdx >= 0 && itemW(items[criticalIdx]) <= w { // 关键项放不下则不追加
		used += itemW(items[criticalIdx])
		if len(kept) > 0 {
			used += 2
		}
		kept = append(kept, items[criticalIdx])
	}
	reserve = 0 // 关键项之后的项不再预留
	for i := criticalIdx + 1; i < len(items); i++ {
		if !add(items[i]) {
			break
		}
	}
	return joinHelpItems(kept)
}

// footerHeight 返回底部占用行数（状态栏 + 可选快捷键栏）。
func (a *App) footerHeight() int {
	h := 1 // status line (may be empty but reserve the line)
	if a.showKeyHints {
		h++
	}
	return h
}

func displayWidth(s string) int {
	return runewidth.StringWidth(model.StripANSI(s))
}
