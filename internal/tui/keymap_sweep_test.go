package tui

import (
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// ===== 界面夹具:每个 Ctx 一个构造函数,供提示条/帮助/闭合扫描的逐界面断言使用 =====

// applySearch 让主界面带一个生效的搜索词(n/N、+/- 才可用)。
func applySearch(a *App) {
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "test" {
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
}

// ctxFixtures 界面 → 构造函数:全部走真实按键/真实入口(与 Update 分发同源),
// 不直接改浮层开关字段,保证夹具落在的界面就是用户按出来的界面。
var ctxFixtures = map[Ctx]func(t *testing.T) *App{
	CtxMain:     func(t *testing.T) *App { a := newTestApp(); applySearch(a); return a },
	CtxMarkList: func(t *testing.T) *App { a := newTestApp(); a.toggleBookmark(); pressKey(a, '\''); return a },
	CtxStats:    func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'S'); return a },
	CtxCtxInput: func(t *testing.T) *App { a := newTestApp(); applySearch(a); pressKey(a, '+'); return a },
	CtxVisual:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'v'); return a },
	CtxDetail:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'd'); return a },
	CtxExport: func(t *testing.T) *App {
		a := newTestApp()
		pressKey(a, 's')
		a.exportState.FilePath = filepath.Join(t.TempDir(), "x.log")
		return a
	},
	CtxPanel:  func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'F'); return a },
	CtxSearch: func(t *testing.T) *App { a := newTestApp(); pressKey(a, '/'); return a },
	CtxWords:  func(t *testing.T) *App { a := newTestApp(); pressKey(a, '/'); a.searchTab = 1; return a },
	CtxSearchHist: func(t *testing.T) *App {
		a := newTestApp()
		a.searchHistory = []string{"ERROR", "WARN"}
		pressKey(a, '/')
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
		return a
	},
	CtxTimePreset: func(t *testing.T) *App {
		a := newTestApp()
		pressKey(a, '/')
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
		return a
	},
	CtxHelp: func(t *testing.T) *App { a := newTestApp(); pressKey(a, '?'); return a },

	CtxPickLocal: func(t *testing.T) *App { a := newTestApp(); a.openSourcePicker(1); return a },
	CtxPickSSHHost: func(t *testing.T) *App {
		t.Cleanup(func() { SetSSHHosts(nil, nil) }) // 包级候选复位,防泄漏后续测试
		SetSSHHosts([]string{"srv1", "srv2"}, nil)
		a := newTestApp()
		a.openSourcePicker(2)
		return a
	},
	CtxPickSSHInput: func(t *testing.T) *App {
		t.Cleanup(func() { SetSSHHosts(nil, nil) }) // 包级候选复位,防泄漏后续测试
		SetSSHHosts([]string{"srv1"}, nil)
		a := newTestApp()
		a.openSourcePicker(2)
		a.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
		a.pickerHostInput = "newhost" // Enter=保存:预填主机名让该键可用(数据级前置条件取典型态)
		return a
	},
	CtxPickSSHDir: pickDir(2, func(a *App) { a.pickerSSHHost, a.pickerSSHDir, a.pickerSSHRoot = "srv1", "/var/log", "/var/log" }),
	CtxPickK8sCtx: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerContexts = []sourceCandidate{{label: "ctx-a", value: "ctx-a"}}
		a.pickerKubeCtx = "ctx-a"                             // C-n 进 ns 层要求已选 context:夹具取该键可用态
		a.k8sUseContextFn = func(string) error { return nil } // 不真跑 kubectl use-context
		return a
	},
	CtxPickK8sNS: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerK8sLevel, a.pickerKubeCtx = 1, "ctx-a"
		a.pickerNamespaces = []sourceCandidate{{label: "ns-a", value: "ns-a"}}
		return a
	},
	CtxPickK8sRes: func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(0)
		a.pickerK8sLevel = 2
		a.pickerKubeCtx = "ctx-a" // C-n 进 ns 层要求已选 context:夹具取该键可用态
		a.pickerCandidates = []sourceCandidate{{label: "pod-a", value: "pod-a"}}
		return a
	},
	CtxPickFRPList: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		return a
	},
	CtxPickFRPType: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		a.pickerFRPLevel, a.pickerFRPStep = 1, 0
		return a
	},
	CtxPickFRPForm: func(t *testing.T) *App {
		setupFRPStore(t, stcpConn("svc"))
		a := newTestApp()
		a.openSourcePicker(3)
		a.pickerFRPLevel, a.pickerFRPStep = 1, 1
		a.pickerFRPInput = "1.2.3.4" // Enter=提交本步:预填 serverAddr 让该键可用(数据级前置条件取典型态)
		return a
	},
	CtxPickFRPDir: pickDir(3, func(a *App) { a.pickerFRPLevel, a.pickerFRPPort = 2, 7000 }),
	CtxEncPopup:   func(t *testing.T) *App { a := newTestApp(); pressKey(a, 'P'); return a },
	CtxEncConfirm: func(t *testing.T) *App { a := newTestApp(); a.encConfirming = true; return a },
	CtxSSHPw:      func(t *testing.T) *App { a := newTestApp(); a.sshPwMode, a.sshPwHost = true, "srv1"; return a },
}

// pickDir 打开某个 tab 并摆成一个目录项(光标落在目录上,Enter 不会同步建流)。
func pickDir(tab int, setup func(*App)) func(t *testing.T) *App {
	return func(t *testing.T) *App {
		a := newTestApp()
		a.openSourcePicker(tab)
		setup(a)
		a.pickerCandidates = []sourceCandidate{{label: "logs/", value: "logs", dir: true}}
		return a
	}
}

// ctxFixture 取某界面的夹具实例;没登记构造函数直接 Fatal(表加了界面必须配套加夹具)。
func ctxFixture(t *testing.T, c Ctx) *App {
	t.Helper()
	f, ok := ctxFixtures[c]
	if !ok {
		t.Fatalf("界面 %v 没有夹具", c)
	}
	return f(t)
}

// 夹具确实落在目标界面(keyContext 与 Update 的分发优先级同源,可作代理指标)。
func TestCtxFixturesReachContext(t *testing.T) {
	for c := Ctx(0); c < ctxCount; c++ {
		if got := ctxFixture(t, c).keyContext(); got != c {
			t.Errorf("夹具 %v 的 keyContext = %v", c, got)
		}
	}
}

// ===== 闭合扫描:26 界面 × 全键位,实际生效集合 == 表里登记集合 =====

// sweepKey 扫描用键:name 是我们自己的规范键名(KeySpace.String() 返回空格而非
// "space",不能用它比对),msg 是发进 Update 的按键。
type sweepKey struct {
	name string
	msg  tea.KeyMsg
}

// sweepKeys 键全集:可见 ASCII 94 + 空格 + ctrl+字母(去 i、m)+ 14 个具名键。
func sweepKeys(t *testing.T) []sweepKey {
	t.Helper()
	var ks []sweepKey
	for r := rune(0x21); r <= 0x7E; r++ {
		ks = append(ks, sweepKey{string(r), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}})
	}
	ks = append(ks, sweepKey{"space", tea.KeyMsg{Type: tea.KeySpace}})
	for i := 0; i < 26; i++ {
		if c := rune('a' + i); c != 'i' && c != 'm' {
			msg, ok := keyMsgOf("ctrl+" + string(c))
			if !ok {
				t.Fatalf("keyMsgOf 不认识 ctrl+%c", c)
			}
			ks = append(ks, sweepKey{"ctrl+" + string(c), msg})
		}
	}
	for _, k := range []struct {
		name string
		typ  tea.KeyType
	}{
		{"esc", tea.KeyEscape}, {"enter", tea.KeyEnter}, {"tab", tea.KeyTab}, {"shift+tab", tea.KeyShiftTab},
		{"backspace", tea.KeyBackspace}, {"delete", tea.KeyDelete}, {"up", tea.KeyUp}, {"down", tea.KeyDown},
		{"left", tea.KeyLeft}, {"right", tea.KeyRight}, {"home", tea.KeyHome}, {"end", tea.KeyEnd},
		{"pgup", tea.KeyPgUp}, {"pgdown", tea.KeyPgDown},
	} {
		ks = append(ks, sweepKey{k.name, tea.KeyMsg{Type: k.typ}})
	}
	return ks
}

// sweepSkip 豁免:同步建流并启动外部命令的键(不执行返回的 Cmd 也躲不开)。
var sweepSkip = map[Ctx]map[string]bool{
	CtxPickK8sRes: {"enter": true}, // confirmSourcePicker → 流启动 → kubectl
	CtxSSHPw:      {"enter": true}, // 重连 → ssh
}

// sequenceFirstKey 多键序列取首键("zt"→"z"、"yy"→"y"),单键原样。
func sequenceFirstKey(k string) string {
	switch k {
	case "zt", "zz", "zb":
		return "z"
	case "yy":
		return "y"
	}
	return k
}

// documentedKeys 表里登记的键:模式键按对应集合展开(<任意字符> = 可见 ASCII + 空格,<数字> = 0-9,<任意键> = 全集),多键序列取首键。
// 非模态浮层(标记列表、统计面板)的按键落到主界面,已登记集合 = 本界面表 ∪ 主界面表。
// Action == "noop" 的条目是刻意无动作:不计入已登记,并把它们占的键从模式键的展开里扣掉;
// 浮层并入主界面表时不采纳主界面的 noop(例如标记列表打开时,主界面"无动作"的 C-j/C-k 正是列表导航键)。
func documentedKeys(c Ctx, universe []sweepKey) map[string]bool {
	doc, noop := map[string]bool{}, map[string]bool{}
	add := func(c Ctx, collectNoop bool) {
		for _, b := range bindings(c) {
			if b.Action == "noop" {
				if collectNoop {
					for _, k := range b.Keys {
						noop[sequenceFirstKey(k)] = true
					}
				}
				continue
			}
			for _, k := range b.Keys {
				switch k {
				case keyPatternAnyKey:
					for _, u := range universe {
						doc[u.name] = true
					}
				case keyPatternAny:
					for _, u := range universe {
						if u.msg.Type == tea.KeyRunes || u.name == "space" {
							doc[u.name] = true
						}
					}
				case keyPatternDigit:
					for r := '0'; r <= '9'; r++ {
						doc[string(r)] = true
					}
				default:
					doc[sequenceFirstKey(k)] = true
				}
			}
		}
	}
	add(c, true)
	if c == CtxMarkList || c == CtxStats {
		add(CtxMain, false)
	}
	for k := range noop {
		delete(doc, k)
	}
	return doc
}

// 闭合:每个界面 × 全部键,实际生效集合 == 表里登记集合(豁免键除外,但豁免键必须在表里)。
func TestKeymapClosure(t *testing.T) {
	old := copyToClipboard
	copyToClipboard = func(string) error { return nil }
	defer func() { copyToClipboard = old }()
	universe := sweepKeys(t)
	for c := Ctx(0); c < ctxCount; c++ {
		t.Run(c.String(), func(t *testing.T) {
			consumed := map[string]bool{}
			for _, k := range universe {
				if sweepSkip[c][k.name] {
					continue
				}
				app := ctxFixture(t, c)
				app.Update(k.msg)
				if !app.keyUnhandled {
					consumed[k.name] = true
				}
			}
			doc := documentedKeys(c, universe)
			for k := range sweepSkip[c] {
				if !doc[k] {
					t.Errorf("豁免键 %q 必须登记在表里", k)
				}
			}
			for k := range consumed {
				if !doc[k] {
					t.Errorf("生效但不在表里: %q", k)
				}
			}
			for k := range doc {
				if !consumed[k] && !sweepSkip[c][k] {
					t.Errorf("表里有但不生效: %q", k)
				}
			}
		})
	}
}
