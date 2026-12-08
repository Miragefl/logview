package tui

import (
	"reflect"
	"strings"
	"testing"
)

// helpText 把帮助弹窗的全部分组拼成一整段纯文本,供文案断言用:
// 每组一行标题,每个条目一行"键帽 说明",long 非空的条目再补一行。
func helpText() string {
	var b strings.Builder
	for _, sec := range helpSections() {
		b.WriteString(sec.title + "\n")
		for _, it := range sec.items {
			b.WriteString(it.key + " " + it.desc + "\n")
			if it.long != "" {
				b.WriteString(it.long + "\n")
			}
		}
	}
	return b.String()
}

// 文案:该有的有,漂移与开发者词汇没有。
func TestHelpGeneratedWording(t *testing.T) {
	s := helpText()
	for _, want := range []string{"级别过滤", "D 全部", "切换类别", "需已选 context", "上下文混入", "删词", "上级", "标记列表", "路径直达", "重复移动", "需先有搜索或过滤"} {
		if !strings.Contains(s, want) {
			t.Errorf("帮助应含 %q:\n%s", want, s)
		}
	}
	for _, bad := range []string{"count 前缀", "子序列", "starFields", "pending", "handler", "切分类", "仅DEBUG", "q 退出", "前后各 N 行"} {
		if strings.Contains(s, bad) {
			t.Errorf("帮助不应含 %q", bad)
		}
	}
}

// 生成层的两条静默漂移路径都要能红:弹窗内清单部件引用失效会渲染成 "?键名" 占位;
// 主界面进阶键 Group 拼错/留空/分组未登记 helpGroupOrder 会让条目静默消失。
func TestHelpGeneratedComplete(t *testing.T) {
	// (a) 弹窗内清单逐部件:段首键帽不得带 ? 占位(keycapOf 没找到时的报警形态)
	for _, e := range popupHelpLines() {
		for _, part := range strings.Split(e.desc, " · ") {
			cap := part
			if i := strings.IndexByte(part, ' '); i >= 0 {
				cap = part[:i]
			}
			if strings.HasPrefix(cap, "?") {
				t.Errorf("弹窗内 %q 的部件键帽 %q 带 ? 占位:引用的键或说明与表漂移了", e.key, cap)
			}
		}
	}
	// (b) 主界面全部非隐藏条目(核心 + 进阶)必须出现在"弹窗内"之前的分组里,
	// 以提示条同款格式逐条比对——任何一条因分组名写错而消失都要红。
	secs := helpSections()
	var b strings.Builder
	for _, sec := range secs[:len(secs)-1] {
		b.WriteString(sec.title + "\n")
		for _, it := range sec.items {
			b.WriteString(it.key + " " + it.desc + "\n")
			if it.long != "" {
				b.WriteString(it.long + "\n")
			}
		}
	}
	body := b.String()
	for _, bnd := range bindings(CtxMain) {
		if bnd.Tier == TierHidden {
			continue
		}
		line := keyLabel(bnd) + " " + bnd.Desc
		if !strings.Contains(body, line) {
			t.Errorf("主界面条目 %q 没出现在帮助里:Group 拼错/留空或未登记 helpGroupOrder(Tier=%d)", line, bnd.Tier)
		}
	}
}

// 每个分组渲染后的每一行显示宽 ≤ 64。
func TestHelpLineWidth(t *testing.T) {
	for _, sec := range helpSections() {
		for i, l := range strings.Split(stripANSI(renderHelpSection(sec)), "\n") {
			if w := displayWidth(l); w > 64 {
				t.Errorf("分组 %q 第 %d 行宽 %d > 64: %q", sec.title, i, w, l)
			}
		}
	}
}

// 分组固定;常用组 = 提示条那 6 项;弹窗内含源选择器三行。
func TestHelpSectionsShape(t *testing.T) {
	secs := helpSections()
	var titles []string
	for _, s := range secs {
		titles = append(titles, s.title)
	}
	if strings.Join(titles, "|") != "常用|导航|搜索与过滤|选择与复制|标记与工具|源与面板|弹窗内" {
		t.Fatalf("分组 = %v", titles)
	}
	var barKeys []string
	for _, it := range newTestApp().shortcutItems() {
		barKeys = append(barKeys, it.key)
	}
	var helpKeys []string
	for _, it := range secs[0].items {
		helpKeys = append(helpKeys, it.key)
	}
	if !reflect.DeepEqual(helpKeys, barKeys) {
		t.Fatalf("常用组键帽 %v != 提示条 %v", helpKeys, barKeys)
	}
	s := helpText()
	for _, want := range []string{"源选择器·通用", "源选择器·增删改", "源选择器·目录与多选"} {
		if !strings.Contains(s, want) {
			t.Errorf("弹窗内应含 %q", want)
		}
	}
}

// 弹窗内清单的折行是宽度驱动的:放得下原样一行;放不下在" · "部件边界折成
// 首行 + 续行,续行不带键帽,折行不得丢改任何部件,每行渲染宽 ≤ 64。
func TestPopupRowWrap(t *testing.T) {
	// 整行放得下:原样一行,名称在 key 上
	if got := wrapPopupRow("SSH 密码框", []string{"Enter 重连", "Esc 取消"}); len(got) != 1 ||
		got[0].key != "SSH 密码框" || got[0].desc != "Enter 重连 · Esc 取消" {
		t.Fatalf("放得下应原样一行,实得 %+v", got)
	}
	// 放不下(高亮 / 隐藏 实宽 80 列):折多行,只断不变量,不写死断点位置
	parts := []string{"Enter 确认", "Tab 切换分区", "C-j/C-k 词表上下", "C-d 删词", "C-r 历史"}
	got := wrapPopupRow("高亮 / 隐藏", parts)
	if len(got) < 2 {
		t.Fatalf("超宽应折成多行,实得 %d 行: %+v", len(got), got)
	}
	if got[0].key != "高亮 / 隐藏" {
		t.Fatalf("首行应保留名称,实得 %+v", got[0])
	}
	for i, e := range got {
		if i > 0 && e.key != "" {
			t.Fatalf("续行不应带键帽: %+v", e)
		}
		if w := displayWidth("  " + e.key + " " + e.desc); w > 64 {
			t.Fatalf("第 %d 行渲染宽 %d 超 64: %+v", i, w, e)
		}
	}
	// 折行只发生在部件边界:各行 desc 用 " · " 重新拼接后与原文一致
	rebuild := got[0].desc
	for _, e := range got[1:] {
		rebuild += " · " + e.desc
	}
	if want := strings.Join(parts, " · "); rebuild != want {
		t.Fatalf("折行不得丢改部件: got %q want %q", rebuild, want)
	}
	// 单个部件本身就超宽(表文字未来可能变):兜底保持一行可见,由 TestHelpLineWidth 报警
	if got := wrapPopupRow("X", []string{strings.Repeat("长", 40)}); len(got) != 1 {
		t.Fatalf("单部件超宽应保持一行兜底,实得 %+v 行", len(got))
	}
}
