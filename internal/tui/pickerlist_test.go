package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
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
	got := stripANSI(renderCandidateList(cands, 0, nil, 10, ""))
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
	raw := renderCandidateList(cands[:1], 0, nil, 10, "")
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
