package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Miragefl/logview/internal/stream"
)

// SSH 密码认证流程：SSHSource 失败且 stderr 含 Permission denied 时，
// 在日志流插入提示行并展开密码输入框；Enter 后带密码重建 SSHSource 热切换。

// handleSSHPwKeys 密码框按键:Enter 重连 / Esc 取消,其余进输入框编辑;
// 编辑键不认的键(up/down/tab 等)标记为未处理(闭合扫描用)。
func (a *App) handleSSHPwKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	input := inputRef{&a.sshPwInput, &a.sshPwCursor}
	switch msg.Type {
	case tea.KeyEscape:
		a.closeSSHPw()
	case tea.KeyEnter:
		return a, a.confirmSSHPw()
	default:
		handled, _ := input.handleEditKeys(msg)
		// 输入框编辑不消费的键(up/down/pgup 等游离键):密码框不提供(规则1);
		// 编辑键即使空输入/光标在边界也返回已消费(数据边界,规则3 不标)
		if !handled {
			a.markUnhandled()
		}
	}
	return a, nil
}

func (a *App) closeSSHPw() {
	a.sshPwMode = false
	a.sshPwInput = ""
	a.sshPwCursor = 0
	a.sshPwFromPicker = false
	if a.sshPwFRPPort > 0 {
		a.sshPwFRPPort = 0
		// 取消：浏览中的隧道一并清理（picker 已关，无人接管）
		if a.pickerFRPTunnel != nil {
			a.pickerFRPTunnel.Cleanup()
			a.pickerFRPTunnel = nil
		}
	}
}

// sshPw 返回主机的缓存密码（无则空串=免密）。
func (a *App) sshPw(host string) string {
	return a.sshPasswords[host]
}

// confirmSSHPw 密码确认分流：frp 浏览 → 存密码回 FRP 目录层；
// picker 目录浏览来源 → 存密码回到 SSH 目录浏览；tail 流来源 → 带密码重连。
func (a *App) confirmSSHPw() tea.Cmd {
	host, path, pw := a.sshPwHost, a.sshPwPath, a.sshPwInput
	fromPicker := a.sshPwFromPicker
	frpPort, frpUser := a.sshPwFRPPort, a.sshPwUser
	frpHost, frpConn := a.sshPwFRPHost, a.sshPwFRPConn
	a.sshPwFRPPort = 0 // 先清标记，防 closeSSHPw 误杀隧道
	a.sshPwFRPConn = nil
	a.closeSSHPw()
	if pw == "" || host == "" {
		return nil
	}
	// 密码入内存缓存（后续同主机连接/浏览免重输）
	if a.sshPasswords == nil {
		a.sshPasswords = make(map[string]string)
	}
	a.sshPasswords[host] = pw

	if frpPort > 0 {
		// frp 浏览来源：重开 FRP 目录层，带密码重拉（隧道复用）
		t := a.pickerFRPTunnel
		a.openSourcePicker(3)
		a.pickerFRPLevel = 2
		a.pickerFRPTunnel = t
		a.pickerFRPHost = frpHost
		a.pickerFRPPort = frpPort
		if frpConn != nil { // 回填：后续 confirmFRPPicker 保存记录用
			a.pickerFRPCur = frpConn
			a.pickerFRPConnName = frpConn.Name
		}
		a.pickerFRPDir = path
		a.pickerFRPUser = frpUser
		a.pickerCandidates = nil
		a.pickerCursor = 0
		a.pickerLoading = true
		return fetchFRPDirCmd(frpUser, frpHost, frpPort, path, pw)
	}
	if fromPicker {
		// 回到 picker 的远程目录层，带密码重拉目录列表（原 SSH 逻辑不变）
		a.openSourcePicker(2)
		a.pickerSSHHost = host
		a.pickerSSHDir = path
		a.pickerSSHRoot = path
		a.pickerCandidates = nil
		a.pickerCursor = 0
		a.pickerLoading = true
		return fetchSSHDirCmd(host, path, pw)
	}
	// frp tail 来源：原源带密码重启（隧道复用，不能走 ReplaceStream 的 Cleanup）
	if strings.HasPrefix(host, "frp:") {
		if src, ok := a.stream.(*stream.FRPSource); ok {
			src.SetPassword(pw)
			return a.restartCurrentStream()
		}
		return nil
	}
	src := stream.NewSSHSource(host, path, 200)
	src.SetBufferLines(a.bufSize) // gz 归档传回行数对齐本地 ring 容量
	src.SetPassword(pw)
	return a.ReplaceStream(src)
}

// maybePromptSSHPassword 检查错误行：Permission denied 时展开密码框。
// 由 processLine 对 logview 自产的 ERROR 行调用。
func (a *App) maybePromptSSHPassword(text string) {
	if a.sshPwMode || a.sourcePickerMode {
		return
	}
	if !strings.Contains(strings.ToLower(text), "permission denied") {
		return
	}
	// 从当前 SSH/FRP 源取 host/path 重连
	src, ok := a.stream.(interface {
		Host() string
		Path() string
	})
	if !ok {
		return
	}
	a.sshPwHost = src.Host()
	a.sshPwPath = src.Path()
	a.sshPwFromPicker = false
	a.sshPwMode = true
	a.sshPwInput = ""
	a.sshPwCursor = 0
}

// promptSSHPwForHost 在 picker 内浏览远程目录失败（认证错误）时展开密码框。
// target 为 "host:/path" 形式；Enter 后带密码回到该目录继续浏览。
func (a *App) promptSSHPwForHost(target string) {
	host, path, _ := strings.Cut(target, ":")
	if host == "" {
		return
	}
	if path == "" {
		path = "/"
	}
	a.sshPwHost = host
	a.sshPwPath = path
	a.sshPwFromPicker = true
	a.sshPwMode = true
	a.sshPwInput = ""
	a.sshPwCursor = 0
	a.closeSourcePicker() // 密码框接管渲染；确认后重开定位到目录层
}

// promptFRPPw frp 目录浏览认证失败：弹密码框（隧道保留，确认后继续浏览）。
// user 为空是合法配置(默认 root):不得拦弹框——曾因 user=="" 守卫吞掉密码框,
// 错误上屏却无重输入口(frp-pwd-focus TUI 侧);confirmSSHPw 重拉走
// fetchFRPDirCmd 内的 FRPDefaultUser 兜底,空 user 自洽。
func (a *App) promptFRPPw() {
	if a.pickerFRPPort == 0 {
		return
	}
	// 浏览态三件套先暂存：closeSourcePicker 会清理（tunnel/host/port/快照同待遇）
	t := a.pickerFRPTunnel
	host, port := a.pickerFRPHost, a.pickerFRPPort
	cur := a.pickerFRPCur
	a.pickerFRPTunnel = nil
	a.closeSourcePicker()
	a.pickerFRPTunnel = t
	a.pickerFRPHost = host
	a.pickerFRPPort = port
	a.pickerFRPCur = cur
	a.sshPwHost = a.frpPwKey()
	a.sshPwPath = a.pickerFRPDir
	a.sshPwUser = a.pickerFRPUser
	a.sshPwFRPPort = port
	a.sshPwFRPHost = host
	a.sshPwFRPConn = cur // 暂存：confirmSSHPw 重开 picker 会被 openSourcePicker 清空
	a.sshPwFromPicker = true
	a.sshPwMode = true
	a.sshPwInput = ""
	a.sshPwCursor = 0
}

// buildSSHPwLines 渲染密码输入弹窗（居中，遮罩调暗日志区）：统一 chrome（标题 +
// 通栏分隔线），标题只写"SSH 密码认证"，主机名单独一行。
func (a *App) buildSSHPwLines(vl int) []string {
	// 密码不回显，仅显示掩码长度
	mask := strings.Repeat("*", len([]rune(a.sshPwInput)))
	body := DetailValueStyle.Render(" 主机: "+a.sshPwHost) + "\n\n 密码: " + mask + "█\n"
	boxW := a.popupWidth(max(popupContentMax(body), displayWidth(" SSH 密码认证 ")), 44)
	box := renderPopupBox(popupChrome("SSH 密码认证", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}
