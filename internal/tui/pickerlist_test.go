package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/Miragefl/logview/internal/frp"
	"github.com/muesli/termenv"
)

// 行语法槽位（期望值的拼装原料，避免手数空格出错）。
const (
	slotCur, slotNoCur   = "▶ ", "  "
	slotHot, slotNoHot   = "★ ", "  "
	slotMark, slotNoMark = "✓ ", "  "
)

// 常用行与不常用行名字起始列一致；★ 只在常用行且列固定（含光标+常用同行）。
func TestCandidateListHotSlotAligned(t *testing.T) {
	cands := []sourceCandidate{
		{label: "prod-web", value: "prod-web", hot: true},
		{label: "测试机", value: "测试机", hot: true},
		{label: "db-master", value: "db-master"},
		{label: "gateway", value: "gateway"},
	}
	got := stripANSI(renderCandidateList(cands, 0, nil, 10, "", 0))
	want := strings.Join([]string{
		slotCur + slotHot + slotNoMark + "prod-web",
		slotNoCur + slotHot + slotNoMark + "测试机",
		slotNoCur + slotNoHot + slotNoMark + "db-master",
		slotNoCur + slotNoHot + slotNoMark + "gateway",
	}, "\n") + "\n"
	if got != want {
		t.Fatalf("★ 槽位行语法不符:\n got=%q\nwant=%q", got, want)
	}
	// ★ 必须经 HotMarkStyle 渲染（暖橙 215 非粗体），而非裸字符
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	raw := renderCandidateList(cands[:1], 0, nil, 10, "", 0)
	if !strings.Contains(raw, HotMarkStyle.Render("★")) {
		t.Fatalf("★ 应经 HotMarkStyle 渲染,got %q", raw)
	}
}

// K8s ctx 列表：当前（✓）且常用（★）同在一行互不挤位，名字列不偏移。
func TestCandidateListMarkHotCoexist(t *testing.T) {
	cands := []sourceCandidate{
		{label: "prod", value: "prod", hot: true},
		{label: "dev", value: "dev"},
	}
	got := stripANSI(renderCandidateListMark(cands, 1, "prod", ""))
	want := strings.Join([]string{
		slotNoCur + slotHot + slotMark + "prod",
		slotCur + slotNoHot + slotNoMark + "dev",
	}, "\n") + "\n"
	if got != want {
		t.Fatalf("★/✓ 共存行语法不符:\n got=%q\nwant=%q", got, want)
	}
}

// boxInterior 取行内弹窗左右粗边框之间的内容(非弹窗行返回空串)。
func boxInterior(line string) string {
	i, j := strings.Index(line, "┃"), strings.LastIndex(line, "┃")
	if i < 0 || j <= i {
		return ""
	}
	return line[i+len("┃") : j] // 按字节长度跳过整个左边框字符(┃ 占 3 字节)
}

// frpTypeCols 收集各行类型词(stcp/tcp)在弹窗内的起始显示列。
func frpTypeCols(view string) []int {
	var cols []int
	for _, l := range strings.Split(view, "\n") {
		inner := boxInterior(l)
		i := strings.Index(inner, " stcp")
		if i < 0 {
			i = strings.Index(inner, " tcp")
		}
		if i < 0 {
			continue
		}
		cols = append(cols, displayWidth(inner[:i+1]))
	}
	return cols
}

func assertTypeCol(t *testing.T, cols []int, want int) {
	t.Helper()
	if len(cols) == 0 {
		t.Fatal("未找到类型列")
	}
	for _, c := range cols {
		if c != want {
			t.Fatalf("类型列错位: %v,均应为 %d", cols, want)
		}
	}
}

// 三列对齐:别名列按最宽别名("+ 新建连接"=10 列)补齐,类型列各行同列;方括号消失。
func TestFRPListThreeColumns(t *testing.T) {
	setupFRPStore(t,
		frp.Conn{Name: "order-prod", Alias: "生产-订单", Type: frp.TypeSTCP, ServerAddr: "frps.example.com", ServerPort: 7000,
			ServerName: "order-prod", SecretKey: "k", User: "root"},
		frp.Conn{Name: "test", Type: frp.TypeTCP, ServerAddr: "1.2.3.4", ServerPort: 7000, RemotePort: 2222},
		frp.Conn{Name: "log", Alias: "x", Type: frp.TypeTCP, ServerAddr: "frp.internal", ServerPort: 7000, RemotePort: 6001},
	)
	app := newTestApp()
	app.openSourcePicker(3)
	view := stripANSI(app.View())
	cols := frpTypeCols(view)
	if len(cols) != 3 {
		t.Fatalf("应有三行带类型词,实际 %d:%s", len(cols), view)
	}
	assertTypeCol(t, cols, 1+6+10+2) // 弹窗内相对列:含 1 列 padding
	for _, want := range []string{"生产-订单", "order-prod@frps.example.com", "1.2.3.4:2222", "frp.internal:6001"} {
		if !strings.Contains(view, want) {
			t.Errorf("View 应含 %q", want)
		}
	}
	for _, l := range strings.Split(view, "\n") {
		if in := boxInterior(l); strings.Contains(in, "stcp") || strings.Contains(in, "tcp") {
			if strings.ContainsAny(in, "[]") {
				t.Errorf("FRP 行不应再有方括号: %q", in)
			}
		}
	}
	// 过滤仍同时覆盖别名与参数(拆列不得丢行);"tcp" 是 "stcp" 的子序列会命中多行,故不拿来当单行过滤词
	for kw, want := range map[string]string{"生产": "order-prod", "1.2.3.4": "test", "6001": "log"} {
		app.pickerDirFilter = kw
		if got := app.visiblePickerCandidates(); len(got) != 1 || got[0].value != want {
			t.Errorf("过滤 %q 应只剩 %s,实际 %+v", kw, want, got)
		}
	}
}

// 别名超上限(26 列)截到 24,类型列不随单个长别名右移。
func TestFRPListLongAliasTruncated(t *testing.T) {
	c := stcpConn("svc")
	c.Name, c.Alias = "long-alias", strings.Repeat("长", 13)
	setupFRPStore(t, c)
	app := newTestApp()
	app.openSourcePicker(3)
	view := stripANSI(app.View())
	assertTypeCol(t, frpTypeCols(view), 1+6+24+2) // 含 1 列 padding
	for _, l := range strings.Split(view, "\n") {
		if in := boxInterior(l); strings.Contains(in, "stcp") {
			if !strings.Contains(in, "…") || strings.Contains(in, strings.Repeat("长", 12)) {
				t.Fatalf("超长别名应截断加 …,实际 %q", in)
			}
		}
	}
}

// 常用行 + 非空过滤词:★ 槽位在位、名字列不偏移、命中段带 FilterHitStyle(label 已纯净)。
func TestCandidateListHotWithFilter(t *testing.T) {
	cands := []sourceCandidate{
		{label: "prod-web", value: "prod-web", hot: true},
		{label: "dev", value: "dev"},
	}
	if want := slotCur + slotHot + slotNoMark + "prod-web"; !strings.Contains(stripANSI(renderCandidateList(cands, 0, nil, 8, "prod", 0)), want) {
		t.Fatalf("常用行过滤后 ★ 槽位/名字列应不变")
	}
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	if raw := renderCandidateList(cands, 0, nil, 8, "prod", 0); !strings.Contains(raw, FilterHitStyle.Render("prod")) {
		t.Fatalf("命中段应带 FilterHitStyle,got %q", raw)
	}
}

// 空列表:输出空串,不 panic(过滤无匹配时每次都会走到)。
func TestCandidateListEmpty(t *testing.T) {
	if out := renderCandidateList(nil, 0, nil, 8, "", 0); out != "" {
		t.Fatalf("空列表应渲染空串,实际 %q", out)
	}
}

// 过滤词跨别名与参数两段:行保留(拆列不得丢行)。
func TestFRPFilterCrossesLabelAndSecondary(t *testing.T) {
	setupFRPStore(t, frp.Conn{Name: "x", Type: frp.TypeTCP, ServerAddr: "frp.internal", ServerPort: 7000, RemotePort: 6001})
	got := frpConnCandidates("xp") // x 在别名,p 只在参数 tcp
	if len(got) != 1 || got[0].value != "x" {
		t.Fatalf("跨段过滤词应保留该行,实际 %+v", got)
	}
}

// 过滤命中参数段:secondary 内的命中字符带 FilterHitStyle。
func TestFRPFilterHighlightsSecondary(t *testing.T) {
	setupFRPStore(t, frp.Conn{Name: "client-b", Type: frp.TypeTCP, ServerAddr: "frps.example.com", ServerPort: 7000, RemotePort: 6000})
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	app := newTestApp()
	app.openSourcePicker(3)
	app.pickerDirFilter = "tcp"
	if raw := app.View(); !strings.Contains(raw, FilterHitStyle.Render("tcp")) {
		t.Fatalf("参数列命中段应带 FilterHitStyle,got %q", stripANSI(raw))
	}
}

// 跨段过滤词两列都要高亮:别名 x、参数 tcp,过滤 xp → 别名列的 x 与参数列的 p 各带 FilterHitStyle。
func TestFRPFilterCrossHighlight(t *testing.T) {
	setupFRPStore(t, frp.Conn{Name: "x", Type: frp.TypeTCP, ServerAddr: "frp.internal", ServerPort: 7000, RemotePort: 6001})
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	app := newTestApp()
	app.openSourcePicker(3)
	app.pickerDirFilter = "xp"
	raw := app.View()
	if !strings.Contains(raw, FilterHitStyle.Render("x")) || !strings.Contains(raw, FilterHitStyle.Render("p")) {
		t.Fatalf("跨段过滤词应在两列各有高亮,got %q", stripANSI(raw))
	}
}

// 过滤态列宽稳定:类型列按未过滤全集定宽,滤掉长别名行也不左移。
func TestFRPListColumnStableUnderFilter(t *testing.T) {
	setupFRPStore(t,
		frp.Conn{Name: "x", Type: frp.TypeTCP, ServerAddr: "frp.internal", ServerPort: 7000, RemotePort: 6001},
		frp.Conn{Name: "order", Alias: "生产-订单服务", Type: frp.TypeSTCP, ServerAddr: "frps.example.com", ServerPort: 7000,
			ServerName: "order", SecretKey: "k", User: "root"},
	)
	app := newTestApp()
	app.openSourcePicker(3)
	unfiltered := frpTypeCols(stripANSI(app.View()))
	app.pickerDirFilter = "6001" // 只剩 x 行
	filtered := frpTypeCols(stripANSI(app.View()))
	if len(filtered) != 1 {
		t.Fatalf("过滤后应只剩 x 行,实际 %d 行带类型词", len(filtered))
	}
	assertTypeCol(t, filtered, unfiltered[0])
}

// 别名截断后的高亮:命中落在保留段内照常高亮;落在被截掉的尾部(含被 … 顶替的那一格)不高亮,但行保留、列不乱。
func TestFRPListHighlightSurvivesTruncation(t *testing.T) {
	c := stcpConn("svc")
	c.Name, c.Alias = "long", "abcdefghijklmnopqrstuvwxy" // 25 列,截到 24(23 字母 + …)
	setupFRPStore(t, c)
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	app := newTestApp()
	app.openSourcePicker(3)
	app.pickerDirFilter = "w" // 第 23 个字母,保留段内
	raw := app.View()
	if !strings.Contains(raw, FilterHitStyle.Render("w")) {
		t.Fatalf("保留段内的命中应高亮,got %q", stripANSI(raw))
	}
	assertTypeCol(t, frpTypeCols(stripANSI(raw)), 1+6+24+2)
	app.pickerDirFilter = "y" // 第 25 个字母,已被截掉
	raw = app.View()
	if strings.Contains(raw, FilterHitStyle.Render("y")) {
		t.Fatalf("被截掉的命中不应高亮,got %q", stripANSI(raw))
	}
	assertTypeCol(t, frpTypeCols(stripANSI(raw)), 1+6+24+2)
	app.pickerDirFilter = "x" // 第 24 个字母:恰好是被 … 顶替的那一格
	raw = app.View()
	if strings.Contains(raw, FilterHitStyle.Render("…")) {
		t.Fatalf("命中落在被 … 顶替的格子上时 … 不应染成命中色,got %q", stripANSI(raw))
	}
	assertTypeCol(t, frpTypeCols(stripANSI(raw)), 1+6+24+2)
}

// keptRunes 与真实截断(尾串 …)同口径:保留数不含 …,也不含被 … 顶替的那一格;未截断按原长。
func TestKeptRunes(t *testing.T) {
	cases := []struct {
		text string
		w    int
		want int
	}{
		{"abcdefghijklmnopqrstuvwxy", 24, 23}, // 25 字母截到 24 列:23 个 + …
		{strings.Repeat("长", 13), 24, 11},     // 中文 2 列:11 个(22 列)+ …
		{"abc", 24, 3},                        // 未触发截断
		{"", 24, 0},
	}
	for _, c := range cases {
		if got := keptRunes(c.text, c.w); got != c.want {
			t.Fatalf("keptRunes(%q, %d) = %d, want %d", c.text, c.w, got, c.want)
		}
	}
}

// 参数列截断的同一缺陷:命中恰好落在被 … 顶替的那一格时,参数列的 … 不染命中色;保留段内的命中照常高亮。
func TestCandidateSecondaryEllipsisNotHighlighted(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI256)
	defer lipgloss.SetColorProfile(old)
	cands := []sourceCandidate{{label: "ab", value: "ab", secondary: "0123456789abcdef"}}
	// maxRowW=20:colW=2,avail=20-6-2-2=10 → 参数列保留 9 格 + …;过滤词 "9" 命中下标 9,正是 … 那一格
	if raw := renderCandidateList(cands, 0, nil, 8, "9", 20); strings.Contains(raw, FilterHitStyle.Render("…")) {
		t.Fatalf("… 不应染成命中色,got %q", stripANSI(raw))
	}
	// 对照:下标 8 在保留段内,照常高亮
	if raw := renderCandidateList(cands, 0, nil, 8, "8", 20); !strings.Contains(raw, FilterHitStyle.Render("8")) {
		t.Fatalf("保留段内的命中应高亮,got %q", stripANSI(raw))
	}
}

// borderedOf 统计 View 里带左右双边框(┃…┃)的弹窗行数。
func borderedOf(view string) int {
	n := 0
	for _, l := range strings.Split(view, "\n") {
		if strings.Count(l, "┃") == 2 {
			n++
		}
	}
	return n
}

// 窄终端(80 列)+ 超长参数:行不折行(弹窗带双边框的行数不变),参数列截断加 …。
func TestFRPListNarrowNoWrap(t *testing.T) {
	c := stcpConn("very-long-service-name")
	c.Name, c.Alias = "long", strings.Repeat("长", 13)
	c.ServerAddr = "very-long-frps-server-name.example.internal"
	setupFRPStore(t, c)
	app := newTestApp()
	app.width = 80
	app.openSourcePicker(3)
	view := stripANSI(app.View())
	assertTypeCol(t, frpTypeCols(view), 1+6+24+2) // 含 1 列 padding
	for _, l := range strings.Split(view, "\n") {
		if in := boxInterior(l); strings.Contains(in, "stcp") {
			if !strings.HasSuffix(strings.TrimRight(in, " "), "…") {
				t.Fatalf("超宽参数应以 … 截断,实际 %q", in)
			}
		}
	}
	// 防折行:窄屏下"带双边框的弹窗行数"必须与宽屏(200 列)相同——折行会多出行
	// (不写死行数:弹窗既有首部分隔空行也有尾部空行,与对齐无关)
	appWide := newTestApp()
	appWide.width = 200
	appWide.openSourcePicker(3)
	if n, wide := borderedOf(view), borderedOf(stripANSI(appWide.View())); n != wide {
		t.Fatalf("窄屏弹窗行数 %d != 宽屏 %d(发生折行)", n, wide)
	}
}

// lineCol 返回 stripped 行里 substr 首次出现的显示列(找不到返回 -1)。
func lineCol(line, substr string) int {
	i := strings.Index(line, substr)
	if i < 0 {
		return -1
	}
	return displayWidth(line[:i])
}

// FRP 表单各步输入起始列一致(标签定宽 12 + 1),说明文字为输入行下方的独立行。
func TestFRPFormInputColumnFixed(t *testing.T) {
	setupFRPStore(t)
	app := newTestApp()
	app.openSourcePicker(3)
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // +new → step0
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // stcp → step1 serverAddr

	var cols []int
	for step := 1; step <= 5; step++ { // serverAddr/token/secretKey/serverName/user
		typeRunes(app, "z")
		if step == 1 {
			old := lipgloss.ColorProfile()
			lipgloss.SetColorProfile(termenv.ANSI256)
			raw := app.View()
			lipgloss.SetColorProfile(old)
			if !strings.Contains(raw, DetailDimStyle.Render(" frps 地址,host[:port],默认端口 7000")) {
				t.Fatal("说明行应经 DetailDimStyle 暗色渲染")
			}
		}
		zc, lc, hint := -1, -1, false
		for _, l := range strings.Split(stripANSI(app.View()), "\n") {
			start := strings.Index(l, "┃")
			if c := lineCol(boxInterior(l), "z"); c >= 0 {
				zc = displayWidth(l[:start+len("┃")]) + c
				if step == 1 {
					lc = displayWidth(l[:start+len("┃")]) + lineCol(boxInterior(l), "serverAddr")
				}
			}
			// 说明必须是独立于标签行的暗色行(改动前它裹在标签括号里,与标签同行)
			if in := boxInterior(l); step == 1 && strings.Contains(in, "frps 地址") && !strings.Contains(in, "serverAddr") {
				hint = true
			}
		}
		if zc < 0 {
			t.Fatalf("step %d 未找到输入字符", step)
		}
		if step == 1 && !hint {
			t.Fatal("serverAddr 步应有独立说明行")
		}
		if step == 1 && (lc < 0 || zc-lc != 13) {
			t.Fatalf("输入列应 = 标签列 + 13,实际 z=%d label=%d", zc, lc)
		}
		cols = append(cols, zc)
		app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	}
	for _, c := range cols {
		if c != cols[0] {
			t.Fatalf("各步输入列不一致: %v", cols)
		}
	}
}

// step0(连接类型)无说明行:标签行后恰一个空行即类型候选。
func TestFRPFormStep0NoHint(t *testing.T) {
	setupFRPStore(t)
	app := newTestApp()
	app.openSourcePicker(3)
	app.Update(tea.KeyMsg{Type: tea.KeyEnter}) // +new → step0
	lines := strings.Split(stripANSI(app.View()), "\n")
	for i, l := range lines {
		if lineCol(l, "连接类型") >= 0 {
			if strings.TrimSpace(boxInterior(lines[i+1])) != "" {
				t.Fatalf("step0 标签后应为空行,实际 %q", boxInterior(lines[i+1]))
			}
			if !strings.Contains(boxInterior(lines[i+2]), "加密点对点") {
				t.Fatalf("step0 类型候选应紧跟空行,实际 %q", boxInterior(lines[i+2]))
			}
			return
		}
	}
	t.Fatal("未找到 连接类型 标签行")
}

// 新增主机表单与 FRP 表单同规:标签到输入列距 13。
func TestSSHFormLabelAligned(t *testing.T) {
	app := newTestApp()
	app.openSourcePicker(2)
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	for _, l := range strings.Split(stripANSI(app.View()), "\n") {
		lc, pc := lineCol(l, "新增主机"), lineCol(l, "user@host[:port]")
		if lc < 0 || pc < 0 {
			continue
		}
		if d := pc - lc; d != 13 {
			t.Fatalf("标签到输入列距 = %d, want 13", d)
		}
		return
	}
	t.Fatal("未找到新增主机表单行")
}
