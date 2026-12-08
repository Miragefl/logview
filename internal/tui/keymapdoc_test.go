package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// README 里的生成块与表同步。
func TestREADMEKeymapInSync(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	const start, end = "<!-- keymap:tui:start -->", "<!-- keymap:tui:end -->"
	i, j := strings.Index(string(raw), start), strings.Index(string(raw), end)
	if i < 0 || j < i {
		t.Fatalf("README 缺少生成块标记:在'完整快捷键表'的 </details> 之后插入折叠块,再运行 go generate ./internal/tui")
	}
	if got, want := strings.TrimSpace(string(raw[i+len(start):j])), strings.TrimSpace(KeymapMarkdown()); got != want {
		t.Fatalf("README 的 TUI 键位表与 keymap.go 不同步;运行 go generate ./internal/tui\n--- README ---\n%s\n--- 表 ---\n%s", got, want)
	}
}

func TestKeymapMarkdownShape(t *testing.T) {
	md := KeymapMarkdown()
	for _, want := range []string{"#### 全局", "| `C-c` | 退出 |", "#### 主界面", "| `/` · `f` | 搜索 |", "#### 源选择器·FRP 表单·选类型"} {
		if !strings.Contains(md, want) {
			t.Errorf("生成块应含 %q:\n%s", want, md)
		}
	}
	// 全局节唯一 + 全局键不被各界面节重复:一节一标题、C-c 只在"全局"出现一次
	for _, want := range []string{"#### 全局", "| `C-c` | 退出 |"} {
		if n := strings.Count(md, want); n != 1 {
			t.Errorf("生成块里 %q 应只出现 1 次,实际 %d 次", want, n)
		}
	}
	// 模式键是比对用内部记号,不给读者看:按键列渲染 Show,不露记号本身
	for _, bad := range []string{keyPatternAny, keyPatternDigit, keyPatternAnyKey} {
		if strings.Contains(md, bad) {
			t.Errorf("生成块不应露出模式键内部记号 %q:\n%s", bad, md)
		}
	}
}
