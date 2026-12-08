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
