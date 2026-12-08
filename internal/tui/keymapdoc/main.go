// keymapdoc 从键位表生成 README 的"TUI 全量键位表"折叠块:
// 把 README 里 keymap:tui:start / keymap:tui:end 两个标记之间的内容
// 替换成 tui.KeymapMarkdown()(前后各留一个空行),其余部分原样保留,
// 不写任何别的文件。go generate ./internal/tui 的工作目录是 internal/tui,
// 所以 README 路径是 ../../README.md。
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Miragefl/logview/internal/tui"
)

func main() {
	const (
		path  = "../../README.md"
		start = "<!-- keymap:tui:start -->"
		end   = "<!-- keymap:tui:end -->"
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "keymapdoc: 读 README 失败:", err)
		os.Exit(1)
	}
	s := string(raw)
	i, j := strings.Index(s, start), strings.Index(s, end)
	if i < 0 || j < i {
		// 外壳还没插:提示怎么补,go generate 以非零退出码感知失败
		fmt.Println("README 缺少生成块标记:在'完整快捷键表'的 </details> 之后插入折叠块,再运行 go generate ./internal/tui")
		os.Exit(1)
	}
	// 标记之间整体替换为生成结果;标记行与内容之间各留一个空行
	out := s[:i+len(start)] + "\n\n" + tui.KeymapMarkdown() + "\n\n" + s[j:]
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "keymapdoc: 写 README 失败:", err)
		os.Exit(1)
	}
}
