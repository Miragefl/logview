package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// keymap-registry Task 7 行为修复(F1/F4/F5/F7)的回归测试。
// 四处缺陷均为"按了没反应或反应不对",修复前各测试对应 FAIL。

// ===== F1 选择器过滤框可输入空格 =====

// 本地层过滤框可以输入空格(修复前非资源层空格被 KeySpace 分支吞掉)。
func TestPickerFilterAcceptsSpace(t *testing.T) {
	setupLocalBrowseFixture(t)
	app := newTestApp()
	app.openSourcePicker(1)
	for _, r := range "a b" {
		if r == ' ' {
			app.Update(tea.KeyMsg{Type: tea.KeySpace})
		} else {
			pressKey(app, r)
		}
	}
	if app.pickerDirFilter != "a b" {
		t.Fatalf("过滤词应为 %q,实际 %q", "a b", app.pickerDirFilter)
	}
}

// K8s 资源层 Space 仍为勾选光标候选(修复不得破坏多选)。
func TestPickerK8sResourceSpaceToggles(t *testing.T) {
	app := newTestApp()
	app.openSourcePicker(0)
	app.pickerK8sLevel = 2
	app.pickerCandidates = []sourceCandidate{{label: "pods", value: "pods"}, {label: "svc", value: "svc"}}
	app.Update(tea.KeyMsg{Type: tea.KeySpace})
	if !app.pickerChecked["pods"] {
		t.Fatal("K8s 资源层 Space 应勾选光标项")
	}
}

// SSH 新增主机表单空格与 q 均为字面输入(修复前空格被吞)。
func TestPickerFormSpaceAndQLiteral(t *testing.T) {
	SetSSHHosts([]string{"srv1"}, nil)
	t.Cleanup(func() { SetSSHHosts(nil, nil) })
	app := newTestApp()
	app.openSourcePicker(2)
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	for _, r := range "my hostq" {
		if r == ' ' {
			app.Update(tea.KeyMsg{Type: tea.KeySpace})
		} else {
			pressKey(app, r)
		}
	}
	if app.pickerHostInput != "my hostq" {
		t.Fatalf("新增主机输入应为 %q,实际 %q", "my hostq", app.pickerHostInput)
	}
}

// ===== F4 z 后按错键透传 =====

// z 后按错键:序列取消、该键照常生效、跟随不受影响(与 y 序列、fview 相同)。
func TestZWrongKeyPassThrough(t *testing.T) {
	app := newTestApp()
	pressKey(app, 'z')
	pressKey(app, '?')
	if !app.helpMode {
		t.Fatal("z 后按 ? 应打开帮助(错键透传)")
	}
}

// z 后按错键不改变跟随状态(修复前任何第二键都会关掉 autoscroll)。
func TestZWrongKeyKeepsFollow(t *testing.T) {
	app := newTestApp()
	before := app.autoscroll
	pressKey(app, 'z')
	pressKey(app, 'x')
	if app.autoscroll != before {
		t.Fatalf("z 后按错键不应改变跟随: %v → %v", before, app.autoscroll)
	}
}

// 数字打断 z 序列的既有逻辑保持:z 3 j 累积 count 下移 3 行。
func TestZDigitStillBreaksSequence(t *testing.T) {
	app := newTestApp()
	for _, r := range "z3j" {
		pressKey(app, r)
	}
	if app.cursor != 3 {
		t.Fatalf("z 3 j 应下移 3 行,cursor=%d", app.cursor)
	}
}

// y 序列的错键透传为既有行为,作对照不被 F4 波及。
func TestYPrefixStillPassThrough(t *testing.T) {
	app := newTestApp()
	pressKey(app, 'y')
	pressKey(app, '?')
	if !app.helpMode {
		t.Fatal("y 后按 ? 应打开帮助(透传)")
	}
}

// ===== F5 可视选择里快按 yy =====

// 可视选择里快按 yy(终端把两次 y 并成一条消息)与慢按 y 结果相同:
// 复制选区并退出可视选择。修复前 "yy" 落到 switch 兜底,既不复制也不退出。
func TestVisualFastYank(t *testing.T) {
	var got []string
	old := copyToClipboard
	copyToClipboard = func(s string) error { got = append(got, s); return nil }
	defer func() { copyToClipboard = old }()
	slow, fast := newTestApp(), newTestApp()
	for _, a := range []*App{slow, fast} {
		pressKey(a, 'v')
		pressKey(a, 'l')
	}
	pressKey(slow, 'y')
	fast.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y', 'y'}})
	if len(got) != 2 || got[0] == "" || got[1] != got[0] {
		t.Fatalf("快按 yy 应与慢按 y 复制相同内容: %q", got)
	}
	if fast.visualMode {
		t.Fatal("快按 yy 后应退出可视选择")
	}
}

// ===== F7 选择器内非 K8s 页按 C-c 关闭选择器 =====

// C-c 的三种去向:主界面退出程序、选择器非 K8s 页关闭选择器、K8s 页跳 ctx 层。
// 修复前非 K8s 页 C-c 被吞(markUnhandled),用户只能逐层 Esc 或按 q。
func TestCtrlCThreeDestinations(t *testing.T) {
	app := newTestApp()
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("主界面 C-c 应返回退出命令")
	}
	if m := cmd(); m == nil {
		t.Fatal("主界面 C-c 的命令应产出消息")
	} else if _, ok := m.(tea.QuitMsg); !ok {
		t.Fatalf("主界面 C-c 应退出程序,实际消息 %T", m)
	}

	app2 := newTestApp()
	app2.openSourcePicker(1)
	app2.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if app2.sourcePickerMode {
		t.Fatal("本地页 C-c 应关闭选择器")
	}

	app3 := newTestApp()
	app3.openSourcePicker(0)
	app3.pickerK8sLevel = 2
	app3.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !app3.sourcePickerMode || app3.pickerK8sLevel != 0 {
		t.Fatalf("K8s 页 C-c 应跳到 ctx 层: mode=%v level=%d", app3.sourcePickerMode, app3.pickerK8sLevel)
	}
}
