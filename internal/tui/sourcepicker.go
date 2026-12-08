package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/Miragefl/logview/internal/frp"
	fview "github.com/Miragefl/logview/internal/fview"
	"github.com/Miragefl/logview/internal/stream"
)

// 源选择器（o 键）：K8s / 本地 / SSH 三 tab，选中后 ReplaceStream 热切换。
// 候选查询（kubectl）异步执行，结果经 candidatesMsg 回填，避免阻塞渲染。

type sourceCandidate struct {
	label     string // 展示文本
	value     string // 提交值（k8s: kind/name；本地：路径；ssh: host）
	dir       bool   // 目录条目（浏览态 Enter 进入而非打开）
	hot       bool   // 常用（衰减分 ≥ 0.99），渲染层据此开 ★ 槽位，不再拼进 label
	secondary string // 右侧暗色辅列（FRP:类型 + 参数）；空 = 该列表单列
	colW      int    // 列表级 label 列宽提示:>0 时渲染层直接采用,0=按当前 cands 计算。FRP 由数据层按未过滤全集预计算,打过滤词时列不跳(picker-align 最终评审)
}

type candidatesMsg struct {
	tab   int
	items []sourceCandidate
	ns    string
	kind  string // contexts / namespaces / 空=资源列表 / sshdir
	err   error
}

// sshHostCandidates 全局注入（loadConfig 时 set）。
var sshHostCandidates []string

// sshRulesHosts/sshDiscoveredSet rules.yaml 手动登记源与 ~/.ssh/config 发现源
// （keybind-unify-r2 A3：C-d 删除只动 rules 源，发现源跳过——fview SSHPanel 同款）。
var (
	sshRulesHosts    []string
	sshDiscoveredSet = map[string]bool{}
)

// SetSSHHosts 注入 SSH 主机候选（rules.yaml ssh_hosts + ~/.ssh/config 发现，配置优先）。
func SetSSHHosts(rules []string, discovered []string) {
	sshRulesHosts = rules
	sshDiscoveredSet = map[string]bool{}
	for _, h := range discovered {
		sshDiscoveredSet[h] = true
	}
	sshHostCandidates = stream.MergeSSHHosts(rules, discovered)
}

// refreshSSHCandidates 新增/删除主机后写回 rules.yaml 并重注入候选（A3；
// Final Review I5：写盘错误上抛由调用方提示，不静默——否则重启后回滚）。
func refreshSSHCandidates(path string) error {
	var err error
	if path != "" {
		err = fview.UpdateSSHHosts(path, sshRulesHosts)
	}
	sshHostCandidates = stream.MergeSSHHosts(sshRulesHosts, discoveredList())
	return err
}

func discoveredList() []string {
	out := make([]string, 0, len(sshDiscoveredSet))
	for h := range sshDiscoveredSet {
		out = append(out, h)
	}
	return out
}

// kubectlTimeout 防止 RBAC/网络问题导致候选查询挂起。
func kubectlOutput(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "kubectl", args...).Output()
}

// withKubeCtx 前插 --context（空 context 原样返回）。
func withKubeCtx(ctxName string, args ...string) []string {
	if ctxName == "" {
		return args
	}
	return append([]string{"--context", ctxName}, args...)
}

// fetchK8sContextsCmd 异步拉取全部 context 名。
func fetchK8sContextsCmd() tea.Cmd {
	return func() tea.Msg {
		out, err := kubectlOutput("config", "get-contexts", "-o", "name")
		if err != nil {
			return candidatesMsg{tab: 0, kind: "contexts", err: err}
		}
		var items []sourceCandidate
		for _, name := range strings.Fields(string(out)) {
			items = append(items, sourceCandidate{label: name, value: name})
		}
		return candidatesMsg{tab: 0, kind: "contexts", items: items}
	}
}

// currentK8sContext 返回当前 context（kubectl 不可用时为空）。
func currentK8sContext() string {
	out, err := exec.Command("kubectl", "config", "current-context").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// useK8sContext 切换默认 context（全局生效）。
func useK8sContext(name string) error {
	return exec.Command("kubectl", "config", "use-context", name).Run()
}

// fetchK8sNamespacesCmd 异步拉取 namespace 列表（ctxName 空=当前 context）。
func fetchK8sNamespacesCmd(ctxName string) tea.Cmd {
	return func() tea.Msg {
		out, err := kubectlOutput(withKubeCtx(ctxName, "get", "namespaces", "-o", "jsonpath={.items[*].metadata.name}")...)
		if err != nil {
			return candidatesMsg{tab: 0, kind: "namespaces", err: err}
		}
		var items []sourceCandidate
		for _, name := range strings.Fields(string(out)) {
			items = append(items, sourceCandidate{label: name, value: name})
		}
		return candidatesMsg{tab: 0, kind: "namespaces", items: items}
	}
}

// fetchK8sCandidatesCmd 异步拉取 namespace 下的 deploy/sts/pod 列表。
func fetchK8sCandidatesCmd(ctxName, ns string) tea.Cmd {
	return func() tea.Msg {
		var items []sourceCandidate
		var lastErr error
		for _, kind := range []string{"deployment", "statefulset", "pod"} {
			out, err := kubectlOutput(withKubeCtx(ctxName, "get", kind, "-n", ns, "-o", "jsonpath={.items[*].metadata.name}")...)
			if err != nil {
				lastErr = err
				continue // 无该资源类型/无权限时跳过，其余 kind 仍可用
			}
			for _, n := range strings.Fields(string(out)) {
				items = append(items, sourceCandidate{
					label: fmt.Sprintf("%s/%s", shortKind(kind), n),
					value: fmt.Sprintf("%s/%s", kind, n),
				})
			}
		}
		return candidatesMsg{tab: 0, kind: "resources", items: items, ns: ns, err: lastErr}
	}
}

func shortKind(kind string) string {
	switch kind {
	case "deployment":
		return "deploy"
	case "statefulset":
		return "sts"
	}
	return kind
}

// localEntry 本地目录条目（目录或日志文件）。
type localEntry struct {
	name  string
	isDir bool
}

// listLocalDir 列出 dir 的内容：目录在前（/ 后缀）、文件在后，按名排序。
// 显示全部文件（日志文件排最前，其余文件靠后），showHidden=false 时隐藏 . 开头条目。
func listLocalDir(dir string, showHidden bool) []localEntry {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var dirs, logs, others []localEntry
	for _, e := range entries {
		name := e.Name()
		if name == "." || name == ".." {
			continue
		}
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, localEntry{name: name, isDir: true})
			continue
		}
		if strings.Contains(strings.ToLower(name), "log") {
			logs = append(logs, localEntry{name: name})
		} else {
			others = append(others, localEntry{name: name})
		}
	}
	sortBy := func(s []localEntry) {
		sort.Slice(s, func(i, j int) bool { return s[i].name < s[j].name })
	}
	sortBy(dirs)
	sortBy(logs)
	sortBy(others)
	return append(append(dirs, logs...), others...)
}

// loadLocalCandidates 旧接口保留：供输入框路径过滤场景（非浏览态）。
func loadLocalCandidates(dir string) []sourceCandidate {
	var items []sourceCandidate
	for _, e := range listLocalDir(dir, false) {
		if e.isDir {
			continue
		}
		items = append(items, sourceCandidate{label: e.name, value: filepath.Join(dir, e.name)})
	}
	return items
}

// sshCandidates 合并全局主机候选为选择器条目（按使用频次降序，常用在前）。
func sshCandidates() []sourceCandidate {
	var items []sourceCandidate
	for _, h := range sshHostCandidates {
		items = append(items, sourceCandidate{label: h, value: h})
	}
	return sortCandidatesHot(items, usageSSHHost, true)
}

// fetchSSHDirCmd 异步拉取远程目录列表（password 非空走密码认证）。
func fetchSSHDirCmd(host, path, password string) tea.Cmd {
	return func() tea.Msg {
		entries, err := stream.SSHListDir(host, path, password)
		if err != nil {
			return candidatesMsg{tab: 2, kind: "sshdir", ns: host + ":" + path, err: err}
		}
		var items []sourceCandidate
		for _, e := range entries {
			if e.IsDir {
				items = append(items, sourceCandidate{label: e.Name + "/", value: e.Name, dir: true})
			} else {
				items = append(items, sourceCandidate{label: e.Name, value: e.Name})
			}
		}
		return candidatesMsg{tab: 2, kind: "sshdir", ns: host + ":" + path, items: items}
	}
}

// frpStoreRef 全局注入（loadConfig 时 set；测试用 SetFRPStore 覆盖）。
var frpStoreRef *frp.Store

// SetFRPStore 注入 frp 连接存储。
func SetFRPStore(s *frp.Store) { frpStoreRef = s }

func frpStore() *frp.Store {
	if frpStoreRef == nil {
		return frp.LoadStore()
	}
	return frpStoreRef
}

// frpTunnelHandle tui 侧隧道句柄（*frp.Tunnel / 测试 fake 均实现）。
type frpTunnelHandle interface {
	LocalPort() int
	Cleanup() error
}

// startFRPTunnel 可注入的隧道启动（测试替换；生产走 AcquireTunnel 复用同参数存活隧道）。
var startFRPTunnel = func(c frp.Conn) (frpTunnelHandle, error) {
	return frp.AcquireTunnel(c)
}

type frpTunnelMsg struct {
	conn   frp.Conn
	tunnel frpTunnelHandle // tcp 直连为 nil
	err    error
}

// fetchFRPTunnelCmd 异步建隧道（阻塞最长 10s，必须异步）。
// 已存记录与表单新建统一进目录浏览（起始目录取 conn.Path 父目录）；
// tcp 零配置直连——不建隧道直接进浏览。
func fetchFRPTunnelCmd(conn frp.Conn) tea.Cmd {
	return func() tea.Msg {
		if conn.Type == frp.TypeTCP {
			return frpTunnelMsg{conn: conn}
		}
		t, err := startFRPTunnel(conn)
		return frpTunnelMsg{conn: conn, tunnel: t, err: err}
	}
}

// fetchFRPDirCmd 异步拉取 frp 远端目录（stcp 经隧道 127.0.0.1:port；tcp 直连 serverAddr:remotePort）。
func fetchFRPDirCmd(user, host string, port int, path, password string) tea.Cmd {
	return func() tea.Msg {
		entries, err := stream.SSHListDirWithPort(stream.FRPDefaultUser(user)+"@"+host, port, path, password)
		if err != nil {
			return candidatesMsg{tab: 3, kind: "frpdir", ns: "frp:" + path, err: err}
		}
		var items []sourceCandidate
		for _, e := range entries {
			if e.IsDir {
				items = append(items, sourceCandidate{label: e.Name + "/", value: e.Name, dir: true})
			} else {
				items = append(items, sourceCandidate{label: e.Name, value: e.Name})
			}
		}
		return candidatesMsg{tab: 3, kind: "frpdir", ns: "frp:" + path, items: items}
	}
}

// frpNewRowLabel FRP L0 新建连接行文案(picker-align 最终评审:抽常量,列宽预计算与建行共用)。
const frpNewRowLabel = "+ 新建连接"

// frpConnCandidates FRP L0 候选：+ 新建连接 恒在首位，其后已存记录（频次降序）。
// label：展示别名（空回落 name）；secondary：类型补齐 4 列 + 两空格 + 关键参数
// （frp 官方字段，所见即 frpc 参数），渲染层拆三列按最宽别名定宽对齐（picker-align）。
// 列宽 colW 按**未过滤全集**（全部连接 + 新建行）预计算、封顶 24，随候选带下
// （picker-align 最终评审）：打过滤词滤掉长别名行时类型列不左移。
// frp-path-hide：日志路径不进列表——超长路径撑爆弹窗，路径仅在 C-e 编辑回填时可见。
func frpConnCandidates(filter string) []sourceCandidate {
	var conns []sourceCandidate
	for _, c := range frpStore().Conns {
		var typ, param string
		if c.Type == frp.TypeTCP {
			typ = "tcp"
			param = c.ServerAddr + ":" + fmt.Sprintf("%d", c.RemotePort)
		} else {
			typ = "stcp"
			param = c.ServerName + "@" + c.ServerAddr
		}
		disp := c.Alias
		if disp == "" {
			disp = c.Name
		}
		conns = append(conns, sourceCandidate{
			label:     disp,
			value:     c.Name,
			secondary: fmt.Sprintf("%-4s  %s", typ, param),
		})
	}
	conns = sortCandidatesHot(conns, usageFRPConn, true)
	// 列宽按未过滤全集求（过滤在后排，词态隐藏 +new 不影响此处取宽），封顶 24
	colW := displayWidth(frpNewRowLabel)
	for _, c := range conns {
		if w := displayWidth(c.label); w > colW {
			colW = w
		}
	}
	if colW > 24 {
		colW = 24
	}
	f := strings.TrimSpace(filter)
	out := []sourceCandidate{}
	if f == "" {
		out = append(out, sourceCandidate{label: frpNewRowLabel, value: "+new", colW: colW}) // 词态隐藏 +new(在找不新建)
	}
	for _, c := range conns {
		// 子序列(tui-picker-unify),picker-align:过滤域跨别名与参数两段,拆列不得丢行
		if f == "" || isSubseq(c.label+"  "+c.secondary, f) {
			c.colW = colW // 每一行都带同一个列表级列宽(picker-align 最终评审)
			out = append(out, c)
		}
	}
	return out
}

// frpTypeCandidates 表单 step0 候选：连接类型（stcp 加密点对点 / tcp 服务器端口直连）。
func frpTypeCandidates() []sourceCandidate {
	return []sourceCandidate{
		{label: "stcp  加密点对点（需 serverName + secretKey，拉 visitor）", value: frp.TypeSTCP},
		{label: "tcp   frps 端口直连（需 remotePort，零配置不拉 frpc）", value: frp.TypeTCP},
	}
}
