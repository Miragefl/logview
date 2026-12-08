package tui

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/Miragefl/logview/internal/buffer"
	"github.com/Miragefl/logview/internal/encoding"
	"github.com/Miragefl/logview/internal/export"
	"github.com/Miragefl/logview/internal/frp"
	"github.com/Miragefl/logview/internal/model"
	"github.com/Miragefl/logview/internal/parser"
	"github.com/Miragefl/logview/internal/stacktrace"
	"github.com/Miragefl/logview/internal/stream"
)

type App struct {
	stream     stream.LogStream
	parsers    *parser.AutoDetect
	buffer     *buffer.RingBuffer
	fieldAlias map[string]string // custom field -> standard field mapping

	cancelFunc context.CancelFunc
	streamCh   <-chan []model.RawLine

	filteredView []*model.ParsedLine
	stGroups     []stacktrace.Group
	expanded     map[int]bool

	// 加载/内存观测(状态栏徽章):首行到达起算,流结束(EOF)定格;
	// follow 类源无 streamEnd,以"最近一行"间隔区分加载中/实时
	firstLineAt time.Time
	lastLineAt  time.Time
	loadDur     time.Duration
	memBytes    uint64
	tickN       int

	// 搜索查询解析缓存:同一 searchInput 的全量刷新(10 万~数百万行)只 parse 一次,
	// 旧实现每行 currentQuery() 重复解析是 flush 卡顿主热点之一
	queryCache      *SearchQuery
	queryCacheInput string

	// 大视图分帧刷新状态机:搜索 flush 拆片执行,片间让出事件循环(打字/渲染不冻结);
	// 新输入/换源/清屏自增 chunkTok 作废在途分片
	chunkTok        int
	chunkNext       int
	chunkTotal      int
	chunkActive     bool
	chunkHidden     int
	chunkLevels     map[string]int
	chunkCollectLvl bool

	width        int
	height       int
	cursor       int
	offset       int
	autoscroll   bool
	scrollAnchor int // 0=auto, 1=top, 2=center, 3=bottom
	newLogs      int

	searchMode  bool
	searchTab    int // 0=搜索 1=高亮 2=隐藏
	searchWordIdx int // tab1/2 词表光标（keybind-unify-r2 B2：C-d 删除/C-jC-k 导航）
	searchInput string
	cachedQuery SearchQuery

	fieldMask model.FieldMask

	panelFocus  bool
	statsPanel  bool
	fieldCursor int

	exportMode  bool
	exportState ExportState

	visualMode  bool
	visualStart int
	// vim-copy 字符级可视选择:visualChar=v 字符模式(V 行级),visualCol=锚列
	visualChar bool
	visualCol  int

	// 字符光标列(vim-copy):-1=未激活;colWish 列记忆(j/k 跨行 clamp),message rune 域
	cursorCol int
	colWish   int

	pendingKey string
	// vim-count 数字前缀累积(0=无;裸 1-9 起始,0 仅 count>0 并入,clamp 1000)
	countN int
	// 字段域光标(tui-word-field,对齐 fview field-interact 命名):-1=message 域
	// (现状);>=0=可见字段栏索引(左起 0 基,AllFields∩fieldMask 可见序,与
	// renderLineText parts 序一致)。注意与字段显隐面板的 fieldCursor 无关。
	fieldFocus int

	levelFilter string
	wrapMode    bool

	searchCursor int

	helpMode bool
	// markListOpen ' 键标记列表浮层（keybind-unify-r2 A2，fview 书签列表同款）：
	// 非模态——开着 j/k 仍动日志光标，C-j/C-k 导列表；markIdx=markListRows 下标。
	markListOpen bool
	markIdx      int
	// detailMode d 键行详情面板：完整字段 + 消息全文 + 原始行，j/k 联动移动光标
	detailMode bool
	yankMsg    string

	highlights      []string
	highlightInput  string
	highlightCursor int

	hides         []string
	hideInput     string
	hideCursor    int
	hiddenByHides int // recomputeView 统计：当前被 hides 隐藏的行数（供状态栏提示）

	levelCounts  map[string]int // 缓冲内级别统计（标题栏用）
	showKeyHints bool           // 底部快捷键提示栏开关（\ 切换）

	parserName string

	searchMatchCount int
	searchMatchIdx   int

	searchHistory     []string
	currentScope      string   // 当前源词频隔离域(NewApp/ReplaceStream 刷新,空=全局)
	// 字符集生效状态(charset-support):effEnc=当前生效编码(auto=跟随检测),
	// 到达行按行级 Enc 标记校正;curEncKey=当前源记忆标识(手动选择落盘用)。
	// detectedEnc=流级检测结论(首个数据行到达时记录,切回 auto 的重转目标);
	// encConfirming/encPending=大存量切换确认层状态。
	effEnc       encoding.Encoding
	encStore     *encoding.Store
	curEncKey    string
	detectedEnc  encoding.Encoding
	encConfirming bool
	encPending    encoding.Encoding
	encPendingBytes int64
	// 编码选择弹窗(P 呼出,模态):encIdx 为 encPopupItems 下标
	encPopup bool
	encIdx   int
	searchPending     bool     // 搜索输入已变更未应用(防抖期)
	searchDebounceTok int      // 防抖令牌:输入变更/立即应用时自增,在途 tick 携带旧令牌即作废
	searchHistMode    bool     // ctrl+r 历史列表 overlay 是否展开
	keywordHist       []string // 高亮/隐藏 C-r 快照(当前 scope 词频降序,打开时刷新)
	timePresetMode    bool     // ctrl+t 时间快捷片 overlay 是否展开（仅搜索分区）
	timePresetCursor  int      // 快捷片选中索引
	searchHistCursor  int      // 列表选中索引（搜索=最新在前；高亮/隐藏=高频在前）

	ctxInput string     // +x/-x 上下文输入态("+"/"-" 前缀 + 累积数字;空=未激活)
	ctxLines []ctxEntry // 上下文混入快照(nil=纯过滤视图;不随 follow 刷新)
	ctxN     int        // 混入锚数(状态栏指示;0=未混入)
	// ctxAnchors 混入锚集合:每个命中行独立窗口(参数=该行最后一次按键,重复按键覆盖),
	// 多锚累积互不清除,仅 --/++/Esc 全局清空;buildCtxLines 按锚集合全量重建。
	ctxAnchors map[*model.ParsedLine]ctxAnchorParam
	// ctxViewCache 是 ctxLines 的物化视图(viewLines 渲染行集),buildCtxLines 构建、
	// exitCtxView 置空——免 viewLines 每帧重建切片(混入态每行渲染调用一次)。
	ctxViewCache []*model.ParsedLine

	sshPwMode       bool   // SSH 密码输入框展开（密码认证重连）
	sshPwInput      string // 密码（内存暂存，不落盘不进历史）
	sshPwCursor     int
	sshPwHost       string // 待重连的主机
	sshPwPath       string // 待重连的路径
	sshPwFromPicker bool   // 来源：picker 目录浏览（确认后回目录浏览而非 tail）
	sshPwUser       string // frp 场景的 ssh 用户名（密码确认后重拉目录用）
	sshPwFRPPort  int        // >0 = frp 浏览来源的密码框（浏览目标端口，需单独记）
	sshPwFRPHost  string     // frp 浏览来源暂存的目标 host（openSourcePicker 全量重置，确认后回填）
	sshPwFRPConn  *frp.Conn  // frp 浏览来源暂存的连接快照（确认后回填供记录保存）

	sshPasswords map[string]string // host → password 内存缓存（会话内免重输，不落盘）

	showLineNum bool

	sourcePickerMode  bool
	sourceTab         int   // 0=K8s 1=本地 2=SSH 3=FRP
	availableTabs     []int // 能力探测可见 tab 集（NewApp 探测一次；空集防御保留，本地恒在实际到不了）
	pickSourceOnStart bool  // 启动即打开源选择器（picker 子命令）
	bufSize           int   // ring 容量(SSH/FRP gz 装配传给 SSHSource)
	statsDirty        bool  // ring 发生淘汰后流式统计失真,recomputeView 需全量重算 levelCounts

	pickerK8sLevel    int    // K8s 浏览层级：0=context 1=namespace 2=资源
	pickerKubeCtx     string // 已选 kubectl context（空=当前）
	pickerCurCtxCache string // 当前 context 缓存（渲染面包屑用，避免每次渲染跑 kubectl）
	pickerContexts    []sourceCandidate
	pickerNamespaces  []sourceCandidate
	pickerNsInput     string
	pickerNsCursor    int

	pickerLocalDir string // 本地浏览当前目录

	pickerSSHHost      string // SSH 已连接浏览的主机（空=主机层）
	pickerSSHDir       string // 远程浏览当前目录
	pickerSSHRoot      string // 进入浏览时的起始目录（Backspace 到此层再按回主机层）
	pickerDirFilter    string // 目录浏览过滤前缀（本地/SSH 共用）
	pickerFilterCursor int
	k8sUseContextFn    func(string) error // 可注入的 context 切换（测试用）
	pickerHostInput    string
	pickerHostCursor   int
	pickerRemotePath   string
	pickerRemoteCursor int

	pickerFRPLevel      int    // FRP 层级：0=连接列表 1=新建表单 2=远程目录
	pickerFRPStep       int    // 表单步骤（按 type 释义见 pickerFRPFormEnter：0=type 1=serverAddr 2=token 3=secretKey|remotePort 4=serverName|user 5=user(tcp:alias) 6=alias(stcp)）
	pickerFRPInput      string // FRP 搜索/表单输入
	pickerFRPCursor     int
	pickerFRPFormType   string // 表单暂存：连接类型 stcp/tcp
	pickerFRPServerAddr string // 表单暂存：serverAddr（原始输入，含 :port 提交时拆）
	pickerFRPToken      string // 表单暂存：auth.token
	pickerFRPSecretKey  string // 表单暂存：stcp secretKey
	pickerFRPSName      string // 表单暂存：stcp serverName（提供方 proxies name）
	pickerFRPRemotePort int    // 表单暂存：tcp remotePort
	pickerFRPUser       string // 表单暂存/浏览目标：SSH 用户
	pickerFRPAlias      string // 表单暂存：展示别名（可空；空回落 Name，纯展示不进逻辑键）
	pickerFRPDir        string          // 远程浏览当前目录
	pickerFRPConnName   string          // 当前连接名（frpPwKey/breadcrumb/confirm 保存）
	pickerSSHInputMode bool // SSH 主机层新增表单态(keybind-unify-r2 A3:C-a 进,Enter 保存/Esc 退);默认过滤态无框打字(tui-picker-unify)
	pickerFRPErr        string          // L2 目录拉取失败的首行错误（成功回填清空；空列表时显示而非误报"空目录"）
	pickerFRPHost       string          // 浏览目标 host：stcp=127.0.0.1（隧道）；tcp=serverAddr 直连
	pickerFRPPort       int             // 浏览目标端口：stcp=隧道本地端口；tcp=remotePort
	pickerFRPCur        *frp.Conn       // 当前连接完整快照（confirm 保存记录 / 密码框暂存；比零散字段组回可靠）
	pickerFRPTunnel     frpTunnelHandle // stcp 浏览期间常驻隧道（确认后移交 FRPSource）；tcp 直连为 nil

	pickerPathInput  string
	pickerPathCursor int
	pickerCursor     int
	pickerChecked    map[string]bool
	pickerCandidates []sourceCandidate // 当前层候选（k8s 资源层 / ssh 目录层）
	pickerLoading    bool

	sourceColorIdx map[string]int

	// 来源列宽采样(tui-tidy 表头对齐):srcWSeen 记会话内见过的来源→「[标签]」显示宽
	// (去重,ingestLine 热路径命中即返回 O(1)),maxSrcW 为其中的最大值;
	// 随 resetViewState 换源清零,渲染侧经 colWidth/sourceColW 取 clamp 后的列宽
	maxSrcW  int
	srcWSeen map[string]int

	rulesPath string

	bookmarks   map[uint64]bool
	bookmarkSeq []uint64

	// keyUnhandled 当前按键未被本界面处理(键位闭合扫描用):Update 每收到
	// KeyMsg 先清零,处理函数在"这个界面不提供这个键"的路径调 markUnhandled
	// 置位;测试比对"实际生效的键"与键位表登记的键(设计稿 5.6 三条规则)。
	keyUnhandled bool
}

type ExportState struct {
	Scope    int
	Format   int
	FilePath string
	Cursor   int
	Done     bool
	Err      error
	Exported int
}

func newExportState() ExportState {
	return ExportState{
		FilePath: fmt.Sprintf("./logview-export-%s.log", time.Now().Format("20060102")),
	}
}

var overrideFieldMask model.FieldMask
var overrideFieldAlias map[string]string

// SetFieldMask sets the global field mask override (called from config loader).
func SetFieldMask(mask model.FieldMask) {
	overrideFieldMask = mask
}

// SetFieldAlias sets the global field alias mapping (called from config loader).
func SetFieldAlias(aliases map[string]string) {
	overrideFieldAlias = aliases
}

func NewApp(src stream.LogStream, parsers *parser.AutoDetect, bufSize int, hides []string) *App {
	fm := model.DefaultFieldMask()
	if overrideFieldMask != nil {
		fm = overrideFieldMask
	}
	return &App{
		stream:         src,
		parsers:        parsers,
		buffer:         buffer.NewRingBuffer(bufSize),
		bufSize:        bufSize,
		fieldMask:      fm,
		fieldFocus:     -1, // message 域(tui-word-field;0 是合法栏索引不可作默认)
		fieldAlias:     overrideFieldAlias,
		expanded:       make(map[int]bool),
		hides:          hides,
		autoscroll:     true,
		showKeyHints:   true,
		cursorCol:      -1, // 字符光标未激活
		exportState:    newExportState(),
		sshPasswords:   make(map[string]string),
		currentScope:   src.Scope(),
		encStore:       encoding.NewStore(encoding.DefaultStorePath()),
		sourceColorIdx: make(map[string]int),
		srcWSeen:       make(map[string]int),
		bookmarks:      make(map[uint64]bool),
		availableTabs:  availableSourceTabs(),
	}
}

type batchMsg struct{ lines []model.RawLine }
type tickMsg struct{}
type streamEndMsg struct{} // 流结束(file/gz 读完 EOF 关闭 channel;follow 类源不触发)

// waitForStream 攒批消费:阻塞取首行后非阻塞攒满上限即发。
// 批上限 2 万:大文件加载(数百万行)时渲染事件数 = View() 构建次数随之 1/20,
// 实测数据链 12.7s vs 全链 51s 的差额主要是逐批渲染的构建开销;
// follow 低速场景 channel 立即空、行为不变(仍是小批快发)。
func waitForStream(ch <-chan []model.RawLine) tea.Cmd {
	return func() tea.Msg {
		first, ok := <-ch
		if !ok {
			return streamEndMsg{}
		}
		lines := append([]model.RawLine(nil), first...) // 防御拷贝:批缓冲属发送方复用
	loop:
		for len(lines) < 20000 {
			select {
			case b, ok := <-ch:
				if !ok {
					break loop
				}
				lines = append(lines, b...)
			default:
				break loop
			}
		}
		return batchMsg{lines: lines}
	}
}

func tickEvery() tea.Cmd {
	return tea.Tick(33*time.Millisecond, func(time.Time) tea.Msg {
		return tickMsg{}
	})
}

func (a *App) Init() tea.Cmd {
	return a.openSourcePickerInit()
}

// openSourcePickerInit 预备初始 cmd：启动即打开源选择器（picker 子命令）时附带候选拉取。
func (a *App) openSourcePickerInit() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelFunc = cancel
	ch, err := a.stream.Start(ctx)
	if err != nil {
		cancel()
		return nil
	}
	a.streamCh = ch
	base := tea.Batch(waitForStream(ch), tickEvery())
	if a.pickSourceOnStart {
		a.openSourcePicker(0)
		// K8s tab 隐藏时入口已钳制到其他 tab，此时拉取 context 是死 exec
		if a.sourceTab == 0 {
			return tea.Batch(base, fetchK8sContextsCmd())
		}
		return base
	}
	return base
}

// programSource 程序自身写入行的 Source(切换提示等);不参与来源列宽采样。
const programSource = "logview"

// noteSourceWidth 采样一行来源标签的「[标签]」显示宽,维护会话内最大值;
// 空来源与程序行不计;已知来源 map 命中即返回(ingestLine 热路径去重,O(1))。
func (a *App) noteSourceWidth(src string) {
	if src == "" || src == programSource {
		return
	}
	if _, ok := a.srcWSeen[src]; ok {
		return
	}
	w := displayWidth("[" + src + "]")
	a.srcWSeen[src] = w
	if w > a.maxSrcW {
		a.maxSrcW = w
	}
}

// ReplaceStream 热切换日志源：停旧流、起新流、清屏重置全部视图状态。
// 返回 waitForStream cmd（新流的监听必须重新启动）。
func (a *App) ReplaceStream(src stream.LogStream) tea.Cmd {
	if a.cancelFunc != nil {
		a.cancelFunc()
	}
	a.stream.Cleanup()
	a.stream = src
	a.currentScope = src.Scope()
	// 编码状态随源刷新:记忆里手动选过的源直接预置生效(charset-support)
	a.curEncKey = ""
	a.effEnc = encoding.EncAuto
	a.detectedEnc = encoding.EncAuto
	a.encConfirming = false
	if keyer, ok := src.(stream.EncodingKeyer); ok {
		a.curEncKey = keyer.EncodingKey()
		a.effEnc = a.encStore.LoadFor(a.curEncKey)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelFunc = cancel
	// 无论 Start 成败都按新源重置视图（失败时在干净视图上展示错误行）
	a.resetViewState()

	ch, err := src.Start(ctx)
	if err != nil {
		cancel()
		a.cancelFunc = nil
		a.appendErrorLine(fmt.Sprintf("打开源失败 %s: %v", src.Label(), err))
		return nil
	}
	a.streamCh = ch
	// 切换提示行（非错误，便于确认新源）
	a.processLine(model.RawLine{Text: fmt.Sprintf("-- 已切换到 %s --", src.Label()), Source: programSource})
	a.yankMsg = ""
	return waitForStream(ch)
}

// resetViewState 清屏重置全部视图状态（ReplaceStream/restartCurrentStream 共用）。
func (a *App) resetViewState() {
	a.buffer.Clear()
	a.filteredView = nil
	a.ctxLines = nil // 换源重置即清混入(快照行属旧源,失效)
	a.ctxViewCache = nil
	a.ctxAnchors = nil // 锚集合随视图失效全清(spec:不做部分保留)
	a.ctxN = 0         // 状态栏指示同步清零(否则残留幽灵指示)
	a.stGroups = nil
	a.expanded = make(map[int]bool)
	a.levelCounts = make(map[string]int)
	a.statsDirty = false // 清空后流式从头精确
	// 来源列宽采样随源重置(旧源标签宽对新源无意义)
	a.maxSrcW = 0
	a.srcWSeen = make(map[string]int)
	a.bookmarks = make(map[uint64]bool)
	a.bookmarkSeq = nil
	a.cursor = 0
	a.offset = 0
	a.autoscroll = true
	// 加载/内存观测随源重置(旧源的计时对_new源无意义)
	a.firstLineAt = time.Time{}
	a.lastLineAt = time.Time{}
	a.loadDur = 0
	// 作废在途分帧刷新(其查询条件与行集均已失效)
	a.chunkTok++
	a.chunkActive = false
}

// restartCurrentStream 当前源带新参数重启（frp 密码重连；不 Cleanup 旧源，保留隧道）。
func (a *App) restartCurrentStream() tea.Cmd {
	if a.cancelFunc != nil {
		a.cancelFunc()
	}
	a.resetViewState()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelFunc = cancel
	ch, err := a.stream.Start(ctx)
	if err != nil {
		cancel()
		a.cancelFunc = nil
		a.appendErrorLine(fmt.Sprintf("重启源失败 %s: %v", a.stream.Label(), err))
		return nil
	}
	a.streamCh = ch
	a.yankMsg = ""
	return waitForStream(ch)
}

// appendErrorLine 在日志流顶部插入一条本地错误提示行。
func (a *App) appendErrorLine(msg string) {
	raw := model.RawLine{Text: "ERROR " + msg, Source: programSource}
	a.processLine(raw)
	// SSH 密码认证失败 → 弹密码框重连
	a.maybePromptSSHPassword(msg)
}

func (a *App) shutdown() tea.Cmd {
	SaveSession(SessionState{
		SearchQuery:  a.searchInput,
		LevelFilter:  a.levelFilter,
		HiddenFields: a.hides,
		ShowLineNum:  a.showLineNum,
	})
	if a.cancelFunc != nil {
		a.cancelFunc()
	}
	// 浏览中的 frp 隧道一并释放（未移交的持有者只有这里和 closeSourcePicker）
	if a.pickerFRPTunnel != nil {
		a.pickerFRPTunnel.Cleanup()
		a.pickerFRPTunnel = nil
	}
	a.stream.Cleanup()
	return tea.Quit
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		return a, nil
	case batchMsg:
		a.processBatch(msg.lines)
		return a, waitForStream(a.streamCh)
	case streamEndMsg:
		// 流结束定格加载总时长(file/gz 读完);follow 类源永不触发,状态栏退化显示接收跨度
		if !a.firstLineAt.IsZero() {
			a.loadDur = time.Since(a.firstLineAt)
		}
		// 存量读毕:加载期峰值水位(arena 临时块/批缓冲)已死,强制归还 OS——
		// RSS 立减且与内存徽章(Sys-HeapReleased 口径)联动下降;STW 毫秒级无感
		debug.FreeOSMemory()
		return a, nil
	case tickMsg:
		a.tickN++
		if a.tickN%60 == 1 { // ~2s 采样一次进程内存(ReadMemStats 微秒级 STW,无感)
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			// Sys 是累计申请量(含已 scavenger 归还区,虚高);扣减后贴近真实占用
			a.memBytes = ms.Sys - ms.HeapReleased
		}
		return a, tickEvery()
	case searchDebounceMsg:
		// 防抖到期:令牌仍有效且弹窗开着且确有未应用输入才生效
		//(旧令牌/已关闭/已切分区一律丢弃)
		if a.searchMode && a.searchPending && msg.tok == a.searchDebounceTok {
			return a, a.flushSearch()
		}
	case recomputeChunkMsg:
		return a, a.handleRecomputeChunk(msg)
	case tea.KeyMsg:
		// 未处理标记先清零:本键是否"没被处理"只看本次分发(闭合扫描的判定基础;
		// 置于全局 ctrl+c 判断之前——非选择器界面按 ctrl+c 走 shutdown,标志保持
		// false 即"已处理")
		a.keyUnhandled = false
		// tui-picker-unify:picker 态 C-c 放行进 picker(K8s 直达 ctx 层,fview 面板
		// 同款"面板内消费");picker 外 ctrl+c 退出终端惯例不变
		if msg.String() == "ctrl+c" && !a.sourcePickerMode {
			return a, a.shutdown()
		}
		if a.helpMode {
			return a.handleHelpKeys(msg)
		}
		if a.encConfirming {
			return a.handleEncConfirmKeys(msg)
		}
		if a.encPopup {
			return a.handleEncPopupKeys(msg)
		}
		if a.sshPwMode {
			return a.handleSSHPwKeys(msg)
		}
		if a.detailMode {
			return a.handleDetailKeys(msg)
		}
		if a.exportMode {
			return a.handleExportKeys(msg)
		}
		if a.searchMode {
			return a.handleSearchKeys(msg)
		}
		if a.sourcePickerMode {
			return a.handleSourcePickerKeys(msg)
		}
		if a.panelFocus {
			return a.handlePanelKeys(msg)
		}
		return a.handleNormalKeys(msg)
	case tea.InterruptMsg:
		return a, a.shutdown()
	case candidatesMsg:
		// 候选异步回填（仅当仍停留在选择器对应层）
		if !a.sourcePickerMode || a.sourceTab != msg.tab {
			return a, nil
		}
		switch msg.kind {
		case "contexts":
			if a.pickerK8sLevel == 0 {
				a.pickerContexts = sortCandidatesHot(msg.items, usageK8sCtx, true)
			}
		case "namespaces":
			if a.pickerK8sLevel == 1 {
				a.pickerNamespaces = sortCandidatesHot(msg.items, usageK8sNS, true)
			}
		case "sshdir":
			if a.pickerSSHHost != "" && msg.ns == a.pickerSSHHost+":"+a.pickerSSHDir {
				a.pickerCandidates = msg.items
				// 认证失败 → 关闭 picker 弹密码框（Enter 后带密码重连）
				if msg.err != nil && len(msg.items) == 0 &&
					strings.Contains(strings.ToLower(msg.err.Error()), "permission denied") {
					a.promptSSHPwForHost(msg.ns)
				}
			}
		case "frpdir":
			if a.pickerFRPLevel == 2 && msg.ns == "frp:"+a.pickerFRPDir {
				a.pickerCandidates = msg.items
				a.pickerFRPErr = a.frpDirErrText(msg.err) // 失败原因上屏（成功回填清空）
				if msg.err != nil && len(msg.items) == 0 &&
					strings.Contains(strings.ToLower(msg.err.Error()), "permission denied") {
					a.promptFRPPw()
				}
			}
		default: // resources
			if a.pickerK8sLevel == 2 && msg.ns == a.pickerNsInput {
				a.pickerCandidates = sortCandidatesHot(msg.items, usageK8sRes, true)
			}
		}
		// 回填后总清 loading（空列表也视为完成，UI 显示"无资源"）
		a.pickerLoading = false
		return a, nil
	case frpTunnelMsg:
		if msg.err != nil {
			a.pickerLoading = false
			a.appendErrorLine(fmt.Sprintf("frp 隧道建立失败: %v", msg.err))
			return a, nil
		}
		// 统一进目录浏览（表单新建与已存记录一致）；起始目录取 conn.Path 父目录
		a.sourcePickerMode = true
		// 有意不钳制：本消息只可能来自 FRP tab 可见的建连流程，且下方已完成 FRP 浏览态初始化——钳制回本地 tab 反而会渲染出半初始化状态
		a.sourceTab = 3
		a.pickerFRPLevel = 2
		a.pickerDirFilter = "" // 进目录层清词(tui-picker-unify)
		conn := msg.conn
		cur := conn
		a.pickerFRPCur = &cur
		a.pickerFRPConnName = conn.Name
		a.pickerFRPUser = conn.User
		a.pickerFRPDir = frpBrowseRoot(conn.Path)
		a.pickerCandidates = nil
		a.pickerCursor = 0
		a.pickerLoading = true
		if conn.Type == frp.TypeTCP {
			// tcp 直连：无 frpc/隧道，目标就是 frps 暴露的 remotePort
			a.pickerFRPTunnel = nil
			a.pickerFRPHost = conn.ServerAddr
			a.pickerFRPPort = conn.RemotePort
			return a, fetchFRPDirCmd(conn.User, conn.ServerAddr, conn.RemotePort, a.pickerFRPDir, a.sshPasswords["frp:"+conn.Name])
		}
		// stcp：经隧道本地端口访问
		a.pickerFRPTunnel = msg.tunnel
		a.pickerFRPHost = "127.0.0.1"
		a.pickerFRPPort = msg.tunnel.LocalPort()
		return a, fetchFRPDirCmd(conn.User, a.pickerFRPHost, a.pickerFRPPort, a.pickerFRPDir, a.sshPasswords["frp:"+conn.Name])
	}
	return a, nil
}

// markUnhandled 标记当前按键未被本界面处理:闭合扫描据此把该键排除出
// "实际生效"集合。只应由各按键处理函数在"这个界面不提供这个键"的分支调用
// (switch 兜底 default、层/分区/步骤守卫挡回处;数据边界不标,见设计稿 5.6)。
func (a *App) markUnhandled() { a.keyUnhandled = true }

func (a *App) processBatch(lines []model.RawLine) {
	// 2026-10-12 解析并行化:大文件加载(--all 数百万行)的 CPU 大头是逐行正则
	// 解析(profile:regexp 内部 IndexByte 占 50%),原先在 tea 单线程串行——
	// 5G/3325 万行仅解析就 90s+。批内三段:StripANSI+Detect 串行(探测状态机
	// 须按行序,且 Detect 轻量),Parse 8 worker 子段并行(纯函数,worker 只读
	// 共享 parser 实例),收尾统计串行(buffer/levelCounts/fv 按行序)。
	// 探测升级回灌由批内最后一个非 nil parser 触发一次(原逐行触发幂等,等价)。
	if len(lines) >= 512 && a.parsers != nil {
		now := time.Now()
		if a.firstLineAt.IsZero() {
			a.firstLineAt = now // 加载计时起点(首行到达)
		}
		a.lastLineAt = now
		type job struct {
			raw model.RawLine
			p   parser.Parser
		}
		jobs := make([]job, len(lines))
		var last parser.Parser
		for i, raw := range lines {
			a.correctIncoming(&raw)
			raw.Text = model.StripANSI(raw.Text)
			p := a.parsers.Detect(raw)
			if p != nil {
				a.parserName = p.Name()
				last = p
			}
			jobs[i] = job{raw: raw, p: p}
		}
		if last != nil {
			a.reparsePending(last)
		}
		pls := make([]*model.ParsedLine, len(lines))
		workers := min(runtime.NumCPU(), 8)
		sub := (len(lines) + workers - 1) / workers
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			lo, hi := w*sub, min((w+1)*sub, len(lines))
			if lo >= hi {
				break
			}
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				for i := lo; i < hi; i++ {
					if jobs[i].p != nil {
						pls[i] = jobs[i].p.Parse(jobs[i].raw)
					}
				}
			}(lo, hi)
		}
		wg.Wait()
		for i := range jobs {
			a.ingestLine(jobs[i].raw, pls[i])
		}
	} else {
		for _, raw := range lines {
			a.processLine(raw)
		}
	}
	// 混入态光标是 ctxLines 坐标(快照定长,follow 不增长),不能用 filteredView 长度
	// 钳制——follow 批次增长 fv 会把光标错钳到 dim 插入行跳行(C1);
	// 非混入态 viewLines() 恒等 filteredView,行为不变
	vl := a.viewLines()
	if a.cursor >= len(vl) {
		a.cursor = max(0, len(vl)-1)
	}
	// 堆栈组增量维护:重扫尾部区间+跨区/未终结组回退重扫,单批 O(重扫区+批);
	// 全量 Detect 在滑窗 10 万行 × 数千批下是 O(n²/批),大文件加载直接拖死。
	// 22000 > waitForStream 单批上限 20000(DetectAppend 契约:overlap 必须大于单批行数)
	a.stGroups = stacktrace.DetectAppend(a.filteredView, a.stGroups, 22000)
}

// evictViewHead 视图滑窗淘汰头部一行的联动状态迁移:
// 非混入态光标/偏移跟随行内容前移(混入态光标是 ctxLines 快照坐标,不动;
// autoscroll 时光标由渲染层钉尾,也不动);堆栈组索引整体减位,整组滑出则丢弃;
// expanded 键随组 Start 同步迁移。searchMatchIdx 为展示型统计,滑窗语义模糊,
// 留待下一次搜索交互/重算自愈。
func (a *App) evictViewHead() {
	if len(a.ctxLines) == 0 {
		if !a.autoscroll && a.cursor > 0 {
			a.cursor--
		}
		if a.offset > 0 {
			a.offset--
		}
	}
	w := 0
	for _, g := range a.stGroups {
		g.Start--
		g.End--
		if g.End < 0 {
			continue // 整组滑出窗口,丢弃
		}
		if g.Start < 0 {
			g.Start = 0
		}
		a.stGroups[w] = g
		w++
	}
	a.stGroups = a.stGroups[:w]
	if len(a.expanded) > 0 {
		migrated := make(map[int]bool, len(a.expanded))
		for k, v := range a.expanded {
			if k > 0 {
				migrated[k-1] = v
			}
		}
		a.expanded = migrated
	}
}

// correctIncoming 到达行编码校正(charset-support):effEnc 非默认(手动/记忆)
// 且行非程序行、与生效编码不一致时,按"取回原始字节再按生效编码解释"重转。
// processLine 与 processBatch(≥512 并行段)双入口统一走这里。
func (a *App) correctIncoming(raw *model.RawLine) {
	// 首个数据行记录流级检测结论(校正覆盖行 Enc 前留住,切回 auto 的重转目标);
	// 只升不改:GBK 流前导 ASCII 段直通行标 UTF8,真结论 GB18030 在首个非 ASCII
	// 行才出现——首个 GB18030 标记行升级结论(I1:锁死首行会让切回 auto 整屏乱码)。
	if raw.Enc != encoding.EncAuto && raw.Enc != encoding.EncApp {
		if a.detectedEnc == encoding.EncAuto ||
			(a.detectedEnc == encoding.EncUTF8 && raw.Enc == encoding.EncGB18030) {
			a.detectedEnc = raw.Enc
		}
	}
	if a.effEnc == encoding.EncAuto {
		return // auto:stream 层检测已处理,不校正
	}
	if raw.Enc == encoding.EncAuto || raw.Enc == encoding.EncApp || raw.Enc == a.effEnc {
		return // 程序行旁路 / 已是目标认知
	}
	raw.Text = encoding.Reencode(raw.Text, raw.Enc, a.effEnc)
	raw.Enc = a.effEnc
}

// encConfirmBytes 手动切换的存量文本确认阈值(var 供测试调小):
// GBK 转码行物化堆字符串,超大存量切换堆峰值≈原文本 1.5 倍(spec §约束)。
var encConfirmBytes int64 = 1 << 30

// applyEncoding 切换生效编码:同编码 noop;存量文本超阈值先开确认层;
// 否则重转 buffer 全量(Reencode + 重解析 + 分帧视图重建)并落记忆。
func (a *App) applyEncoding(enc encoding.Encoding) tea.Cmd {
	if enc == a.effEnc {
		return nil
	}
	total := 0
	for i := 0; i < a.buffer.Len(); i++ {
		if pl := a.buffer.Get(i); pl != nil {
			total += len(pl.Raw.Text)
		}
	}
	if int64(total) > encConfirmBytes {
		a.encConfirming = true
		a.encPending = enc
		a.encPendingBytes = int64(total)
		return nil
	}
	return a.rebuildEncoding(enc)
}

// confirmEncoding 确认层放行(y/Enter):按待定编码执行重转。
func (a *App) confirmEncoding() tea.Cmd {
	if !a.encConfirming {
		return nil
	}
	a.encConfirming = false
	return a.rebuildEncoding(a.encPending)
}

// cancelEncoding 确认层取消(n/Esc)。
func (a *App) cancelEncoding() {
	a.encConfirming = false
	a.encPending = encoding.EncAuto
}

// rebuildEncoding 重转 buffer 全量:程序行(Enc 零值)旁路;其余行 Reencode
// 到目标编码后重跑解析(转码改变字节长度,字段 span 必须重建),再分帧重建视图。
// 切回 auto 的目标是流级检测结论(detectedEnc)——恢复"没手切过"的语义。
func (a *App) rebuildEncoding(enc encoding.Encoding) tea.Cmd {
	to := enc
	if enc == encoding.EncAuto {
		to = a.detectedEnc
		if to == encoding.EncAuto || to == encoding.EncApp {
			to = encoding.EncUTF8
		}
	}
	for i := 0; i < a.buffer.Len(); i++ {
		pl := a.buffer.Get(i)
		if pl == nil {
			continue
		}
		raw := pl.Raw
		if raw.Enc == encoding.EncAuto || raw.Enc == encoding.EncApp {
			continue // 程序行旁路
		}
		if raw.Enc != to {
			raw.Text = encoding.Reencode(raw.Text, raw.Enc, to)
		}
		raw.Enc = to
		a.buffer.Set(i, a.parseOne(raw))
	}
	a.effEnc = enc
	a.encStore.Remember(a.curEncKey, enc) // auto/utf-8 删条目,gbk/gb18030 落盘
	return a.startChunkedRecompute()
}

// parseOne 单行解析(重转路径):Detect+Parse,不触发 pending 回灌——
// 重转行均为已见行,探测状态机已稳定,重复 Detect 幂等。
func (a *App) parseOne(raw model.RawLine) *model.ParsedLine {
	if a.parsers != nil {
		if p := a.parsers.Detect(raw); p != nil {
			return p.Parse(raw)
		}
	}
	pl := &model.ParsedLine{Raw: raw}
	pl.InitBase(raw.Text)
	pl.SetStdSpan(model.FieldMessage, 0, len(raw.Text))
	return pl
}

// handleEncPopupKeys 编码弹窗键处理(模态):C-j/C-k/方向键移动、Enter 应用、Esc/q 关闭。
func (a *App) handleEncPopupKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+j", "down":
		a.encIdx = (a.encIdx + 1) % len(encPopupItems)
	case "ctrl+k", "up":
		a.encIdx = (a.encIdx - 1 + len(encPopupItems)) % len(encPopupItems)
	case "enter":
		a.encPopup = false
		return a, a.applyEncoding(encPopupItems[a.encIdx].enc)
	case "esc", "q":
		a.encPopup = false
	default:
		// 字符集弹窗不提供该键(规则1:switch 兜底)
		a.markUnhandled()
	}
	return a, nil
}

// handleEncConfirmKeys 大存量切换确认层:y/Enter 继续,n/Esc/q 取消。
func (a *App) handleEncConfirmKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		return a, a.confirmEncoding()
	case "n", "N", "esc", "q":
		a.cancelEncoding()
	default:
		// 确认层只认 y/Y/Enter 与 n/N/Esc/q(规则1:switch 兜底)
		a.markUnhandled()
	}
	return a, nil
}

// encPopupItems 编码弹窗选项(charset-support)。
var encPopupItems = []struct {
	label string
	enc   encoding.Encoding
}{
	{"auto  自动检测", encoding.EncAuto},
	{"UTF-8", encoding.EncUTF8},
	{"GBK", encoding.EncGBK},
	{"GB18030", encoding.EncGB18030},
}

// encIdxFor 编码对应的弹窗下标(打开弹窗时光标落在当前生效项)。
func encIdxFor(e encoding.Encoding) int {
	for i, it := range encPopupItems {
		if it.enc == e {
			return i
		}
	}
	return 0
}

// openEncPopup P 键呼出弹窗(普通模式)。
func (a *App) openEncPopup() {
	a.encPopup = true
	a.encIdx = encIdxFor(a.effEnc)
}

// buildEncPopup 编码选择弹窗（P 呼出，真模态）：统一 chrome（标题"选择字符集" +
// 通栏分隔线）+ 候选行（沿用 ▸ 光标与 ← 当前 标记）；键位提示沉底部栏，盒内不印。
func (a *App) buildEncPopup(vl int) []string {
	var body []string
	for i, it := range encPopupItems {
		marker := "   "
		if i == a.encIdx {
			marker = " ▸ "
		}
		cur := ""
		if it.enc == a.effEnc {
			cur = "   ← 当前"
		}
		body = append(body, " "+marker+it.label+cur) // 行首 1 空格与各弹窗正文同缩进
	}
	b := strings.Join(body, "\n")
	boxW := a.popupWidth(max(popupContentMax(b), displayWidth(" 选择字符集 ")), 44)
	box := renderPopupBox(popupChrome("选择字符集", boxW)+b, boxW)
	return a.overlayToVL(box, vl, true)
}

// buildEncConfirm 大存量切换确认层：弹窗盒（标题"确认切换" + 通栏分隔线 + 空行，
// 与其它弹窗同款 chrome）+ 一段说明文案。wrap 宽用盒内宽 boxW-2（未封顶时
// boxW=全文宽+2，文案恰好一行不折；封顶时才折满盒内宽）。y/n 键位提示沉底部栏。
func (a *App) buildEncConfirm(vl int) []string {
	text := " 切换到 " + strings.ToUpper(a.encPending.String()) +
		" 将重转全部已载入日志(约 " + humanBytes(uint64(a.encPendingBytes)) +
		",大文件短暂卡顿),继续?"
	boxW := a.popupWidth(max(displayWidth(text), displayWidth(" 确认切换 ")), 56)
	body := strings.Join(wrapAnsiText(text, boxW-2), "\n")
	box := renderPopupBox(popupChrome("确认切换", boxW)+body, boxW)
	return a.overlayToVL(box, vl, true)
}

func (a *App) processLine(raw model.RawLine) {
	a.correctIncoming(&raw)
	now := time.Now()
	if a.firstLineAt.IsZero() {
		a.firstLineAt = now // 加载计时起点(首行到达)
	}
	a.lastLineAt = now
	raw.Text = model.StripANSI(raw.Text)
	var pl *model.ParsedLine
	if a.parsers != nil {
		if p := a.parsers.Detect(raw); p != nil {
			pl = p.Parse(raw)
			a.parserName = p.Name()
			a.reparsePending(p)
		}
	}
	a.ingestLine(raw, pl)
}

// ingestLine 行入库收尾(单行与小批路径的公共段):来源列宽采样、兜底构造、统计、
// 淘汰标记、视图追加与 SSH 认证失败探测;大批路径(processBatch 并行段)Parse 完成后逐行调用。
func (a *App) ingestLine(raw model.RawLine, pl *model.ParsedLine) {
	a.noteSourceWidth(raw.Source) // 来源列宽采样(map 命中即返回,热路径 O(1))
	if pl == nil {
		// 兜底行:Message span 覆盖整个 base(=Raw.Text),零额外驻留;
		// "未解析行"以 Message()==Raw.Text 标识(reparsePending 据此回灌重解析)
		pl = &model.ParsedLine{Raw: raw}
		pl.InitBase(raw.Text)
		pl.SetStdSpan(model.FieldMessage, 0, len(raw.Text))
	}
	a.applyFieldAlias(pl)
	a.buffer.Push(pl)
	// ring 满后每行淘汰旧行,流式 levelCounts 不减失真——标记待全量重算
	if a.buffer.TotalReceived() > uint64(a.bufSize) {
		a.statsDirty = true
	}
	if lv := pl.Get(model.FieldLevel); lv != "" {
		if a.levelCounts == nil {
			a.levelCounts = make(map[string]int)
		}
		a.levelCounts[lv]++
	}
	if len(a.hides) > 0 && a.matchHides(pl) {
		a.hiddenByHides++
	}
	if a.matchLineForFilter(pl) {
		a.filteredView = append(a.filteredView, pl)
		// 视图滑窗:与 ring buffer 同容量边界——否则无过滤时全量行被视图切片引用,
		// ring 覆盖旧行也无法回收,滚动窗口内存边界被击穿(1G 文件 RSS 1.8G 的根因)
		for len(a.filteredView) > a.bufSize {
			a.filteredView = a.filteredView[1:]
			a.evictViewHead()
		}
	}
	if !a.autoscroll {
		a.newLogs++
	}
	// SSH 源认证失败（stderr Permission denied 转成的 ERROR 行）→ 弹密码框
	if raw.Source != "logview" && strings.HasPrefix(raw.Text, "ERROR") {
		a.maybePromptSSHPassword(raw.Text)
	}
}

func (a *App) reparsePending(p parser.Parser) {
	pending := a.parsers.DrainPending()
	if len(pending) == 0 {
		return
	}
	for i := 0; i < a.buffer.Len(); i++ {
		line := a.buffer.Get(i)
		// 未解析行特征:Message==Raw.Text(兜底构造;解析行的 Message 是严格子串)。
		// 注:仅含 message 组的 pattern (?P<message>.*) 理论上会误判重解析,此类规则无实际意义
		if line == nil || line.Message() == line.Raw.Text {
			pl := p.Parse(line.Raw)
			if pl != nil {
				a.buffer.Set(i, pl)
			}
		}
	}
	// 升级重解析会原地改行(buffer.Set),流式 levelCounts 未跟进——标记待全量重算
	a.statsDirty = true
}

// matchQuery 带解析缓存的查询匹配(searchInput 未变时复用 query 树,
// 供流式单行与全量刷新共用;并行分片前须先 ensureQueryCache 预热避免并发解析)。
func (a *App) matchQuery(line *model.ParsedLine) bool {
	a.ensureQueryCache()
	return a.queryCache.MatchLine(line)
}

// ensureQueryCache 主 goroutine 预热解析缓存(并发 worker 只读 queryCache 前必须调用)。
func (a *App) ensureQueryCache() {
	if a.queryCache == nil || a.queryCacheInput != a.searchInput {
		q := a.currentQuery()
		a.queryCache = &q
		a.queryCacheInput = a.searchInput
	}
}

func (a *App) matchLineForFilter(line *model.ParsedLine) bool {
	if a.searchInput != "" {
		if !a.matchQuery(line) {
			return false
		}
	}
	if a.levelFilter != "" {
		if !a.matchLevelFilter(line) {
			return false
		}
	}
	if len(a.hides) > 0 {
		if a.matchHides(line) {
			return false
		}
	}
	return true
}

// recomputeParallelMin 大于此行数的全量重算走并行分片(小视图串行省调度开销)。
const recomputeParallelMin = 100000

// 分帧刷新参数:片大小与启用阈值。片内同步执行(~ms 级),片间让出事件循环——
// 大视图搜索刷新期间打字/渲染不冻结(治"停顿后按键卡住":同步 flush 冻结事件循环)。
const (
	recomputeChunkSize = 50000
	recomputeChunkMin  = 100000
)

// recomputeChunkMsg 分帧刷新的一片(tok 为发起令牌,start 为本片起始行)。
type recomputeChunkMsg struct {
	tok   int
	start int
}

// startChunkedRecompute 大视图分帧刷新入口:小视图同步 recomputeView(调用方
// 后续逻辑依赖即时结果);大视图清空视图后逐片渐进重建(渲染立即可见新命中)。
// 清空必须同步作废全部旧视图坐标结构(混入快照/堆栈组/展开态/游标)——
// 片间会发生渲染帧,旧坐标(664 万级)索引空视图直接越界 panic。
func (a *App) startChunkedRecompute() tea.Cmd {
	n := a.buffer.Len()
	if n < recomputeChunkMin {
		a.recomputeView()
		return nil
	}
	if len(a.ctxLines) > 0 {
		a.exitCtxView() // 过滤条件变化:混入快照锚点失效(与 recomputeView 同语义)
	}
	a.ensureQueryCache()
	a.chunkTok++
	a.chunkNext = 0
	a.chunkTotal = n
	a.chunkActive = true
	a.chunkHidden = 0
	a.chunkCollectLvl = a.statsDirty
	a.chunkLevels = nil
	if a.chunkCollectLvl {
		a.chunkLevels = make(map[string]int)
	}
	// 渐进重建:清空后逐片 append(新命中立即可见);游标归零(auto 不滚时由
	// 用户在部分视图上重新定位,完成帧统一钳制)
	a.filteredView = make([]*model.ParsedLine, 0, min(n, 1<<20))
	a.stGroups = nil
	a.expanded = make(map[int]bool)
	a.cursor = 0
	a.offset = 0
	return a.stepChunk(0)
}

func (a *App) stepChunk(start int) tea.Cmd {
	tok := a.chunkTok
	return func() tea.Msg { return recomputeChunkMsg{tok: tok, start: start} }
}

// handleRecomputeChunk 执行单片并渐进合并;完成时收尾(游标钳制/统计/堆栈组)。
// 堆栈组在完成帧全量 Detect 一次(单帧 ~百 ms,可接受;逐片 DetectAppend 的
// 重扫开销会让总时长翻倍)。
// 2026-10-12 片内并行化:原先单线程逐行,大视图(--all 664 万行)单次全扫 25s+、
// 5G 两分钟,事件循环虽片间让出但总时长不可用;现片内按 worker 分子段并行
// (纯只读共享,与 recomputeShards 同安全模型),单片 8ms→~1.5ms,打字期间
// 输入即作废在途分片(search_model 输入分支 chunkTok++),输入延迟恒为单片级。
func (a *App) handleRecomputeChunk(msg recomputeChunkMsg) tea.Cmd {
	if !a.chunkActive || msg.tok != a.chunkTok || msg.start != a.chunkNext {
		return nil // 在途分片已作废(新输入/换源/清屏)
	}
	end := min(msg.start+recomputeChunkSize, a.chunkTotal)
	n := end - msg.start
	workers := min(runtime.NumCPU(), 8)
	if workers > n {
		workers = max(n, 1)
	}
	type shard struct {
		view   []*model.ParsedLine
		hidden int
		levels map[string]int
	}
	shards := make([]shard, workers)
	var wg sync.WaitGroup
	sub := (n + workers - 1) / workers
	for w := 0; w < workers; w++ {
		lo, hi := msg.start+w*sub, min(msg.start+(w+1)*sub, end)
		if lo >= hi {
			break
		}
		wg.Add(1)
		go func(w, lo, hi int) {
			defer wg.Done()
			s := shard{view: make([]*model.ParsedLine, 0, hi-lo)}
			if a.chunkLevels != nil {
				s.levels = make(map[string]int, 4)
			}
			for i := lo; i < hi; i++ {
				line := a.buffer.Get(i)
				if line == nil {
					continue
				}
				if s.levels != nil {
					if lv := line.Get(model.FieldLevel); lv != "" {
						s.levels[lv]++
					}
				}
				if len(a.hides) > 0 && a.matchHides(line) {
					s.hidden++
					continue
				}
				if a.searchInput != "" {
					if !a.queryCache.MatchLine(line) {
						continue
					}
				}
				if a.levelFilter != "" {
					if !a.matchLevelFilter(line) {
						continue
					}
				}
				s.view = append(s.view, line)
			}
			shards[w] = s
		}(w, lo, hi)
	}
	wg.Wait()
	for _, s := range shards {
		a.filteredView = append(a.filteredView, s.view...)
		a.chunkHidden += s.hidden
		if s.levels != nil && a.chunkLevels != nil {
			for k, v := range s.levels {
				a.chunkLevels[k] += v
			}
		}
	}
	a.chunkNext = end
	if end < a.chunkTotal {
		return a.stepChunk(end)
	}
	// 完成收尾
	a.chunkActive = false
	a.hiddenByHides = a.chunkHidden
	if a.chunkLevels != nil {
		a.levelCounts = a.chunkLevels
		a.statsDirty = false
	}
	a.chunkLevels = nil
	if a.cursor >= len(a.filteredView) {
		a.cursor = max(0, len(a.filteredView)-1)
	}
	a.stGroups = stacktrace.Detect(a.filteredView)
	if a.searchInput == "" {
		a.searchMatchCount = 0
		a.searchMatchIdx = 0
	} else {
		a.searchMatchCount = len(a.filteredView)
		a.searchMatchIdx = max(0, min(a.cursor+1, len(a.filteredView)))
	}
	return nil
}

// recomputeShards 并行分片重算:大视图(--all 数百万行)全量过滤的专属加速。
// worker 只读 App 状态(queryCache 已由调用方预热),局部收集后主 goroutine 按序合并;
// 与 recomputeView 串行路径语义一致(levelCounts 仅 statsDirty 时统计)。
func (a *App) recomputeShards(n int) ([]*model.ParsedLine, int, map[string]int) {
	workers := min(runtime.NumCPU(), 8)
	if workers < 2 {
		workers = 2
	}
	chunk := (n + workers - 1) / workers
	collectLevels := a.statsDirty
	type shard struct {
		view   []*model.ParsedLine
		hidden int
		levels map[string]int
	}
	shards := make([]shard, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo, hi := w*chunk, min((w+1)*chunk, n)
		if lo >= hi {
			break
		}
		wg.Add(1)
		go func(w, lo, hi int) {
			defer wg.Done()
			s := shard{view: make([]*model.ParsedLine, 0, hi-lo)}
			if collectLevels {
				s.levels = make(map[string]int, 4)
			}
			for i := lo; i < hi; i++ {
				line := a.buffer.Get(i)
				if line == nil {
					continue
				}
				if s.levels != nil {
					if lv := line.Get(model.FieldLevel); lv != "" {
						s.levels[lv]++
					}
				}
				if len(a.hides) > 0 && a.matchHides(line) {
					s.hidden++
					continue
				}
				if a.searchInput != "" {
					if !a.queryCache.MatchLine(line) {
						continue
					}
				}
				if a.levelFilter != "" {
					if !a.matchLevelFilter(line) {
						continue
					}
				}
				s.view = append(s.view, line)
			}
			shards[w] = s
		}(w, lo, hi)
	}
	wg.Wait()
	total, hidden := 0, 0
	for _, s := range shards {
		total += len(s.view)
		hidden += s.hidden
	}
	view := make([]*model.ParsedLine, 0, total)
	for _, s := range shards {
		view = append(view, s.view...)
	}
	var levels map[string]int
	if collectLevels {
		levels = make(map[string]int, 8)
		for _, s := range shards {
			for k, v := range s.levels {
				levels[k] += v
			}
		}
	}
	return view, hidden, levels
}

func (a *App) recomputeView() {
	if len(a.ctxLines) > 0 {
		a.exitCtxView() // 过滤条件变化:混入快照锚点失效,自动退出(spec 语义性退出)
	}
	a.ensureQueryCache() // 预热解析缓存:串行/并行 worker 共享同一 query 树
	n := a.buffer.Len()
	// 预分配:省 append 扩容与 GC(10 万行下每键路径的最大头)
	view := make([]*model.ParsedLine, 0, n)
	hiddenByHides := 0
	// levelCounts 仅在 ring 淘汰后失真(statsDirty),无淘汰时流式精确可跳过全量重算
	var levelCounts map[string]int
	if a.statsDirty {
		levelCounts = make(map[string]int)
	}
	if n >= recomputeParallelMin {
		view, hiddenByHides, levelCounts = a.recomputeShards(n)
	} else {
		for i := 0; i < n; i++ {
			line := a.buffer.Get(i)
			if line == nil {
				continue
			}
			if levelCounts != nil {
				if lv := line.Get(model.FieldLevel); lv != "" {
					levelCounts[lv]++
				}
			}
			if len(a.hides) > 0 && a.matchHides(line) {
				hiddenByHides++
				continue
			}
			if a.searchInput != "" {
				if !a.queryCache.MatchLine(line) {
					continue
				}
			}
			if a.levelFilter != "" {
				if !a.matchLevelFilter(line) {
					continue
				}
			}
			view = append(view, line)
		}
	}
	a.hiddenByHides = hiddenByHides
	if levelCounts != nil {
		a.levelCounts = levelCounts
		a.statsDirty = false
	}
	a.filteredView = view
	if a.cursor >= len(a.filteredView) {
		a.cursor = max(0, len(a.filteredView)-1)
	}
	a.stGroups = stacktrace.Detect(view)
	// updateSearchStats 折叠:主循环已用同一 currentQuery 过滤,view 内必是命中行,
	// 无需再对 filteredView 全量 MatchLine 一遍(10 万行约 30ms)——计数=len(view),
	// 光标序号=光标前命中数(全命中即 min(cursor+1, len));searchInput 空则归零。
	if a.searchInput == "" {
		a.searchMatchCount = 0
		a.searchMatchIdx = 0
	} else {
		a.searchMatchCount = len(view)
		a.searchMatchIdx = max(0, min(a.cursor+1, len(view)))
	}
}

func (a *App) SetRulesPath(path string) {
	a.rulesPath = path
}

// OpenSourcePickerOnStart 标记启动即打开源选择器（logview picker 子命令）。
func (a *App) OpenSourcePickerOnStart() {
	a.pickSourceOnStart = true
}

// recountLevels 重算缓冲内级别统计（recomputeView 内已同步维护，此函数供特殊路径调用）。
func (a *App) recountLevels() {
	counts := make(map[string]int)
	for i := 0; i < a.buffer.Len(); i++ {
		line := a.buffer.Get(i)
		if line == nil {
			continue
		}
		if lv := line.Get(model.FieldLevel); lv != "" {
			counts[lv]++
		}
	}
	a.levelCounts = counts
}

// markListRows 标记列表行：过滤视图序收集（A2 浮层与跳转数据源；原 jumpBookmark
// 环绕跳转随 ' 改开关列表退役）。
func (a *App) markListRows() []int {
	var rows []int
	for i, line := range a.filteredView {
		if a.bookmarks[line.Raw.Seq] {
			rows = append(rows, i)
		}
	}
	return rows
}

func (a *App) streamLabel() string {
	label := a.stream.Label()
	if label == "file" {
		return "只读"
	}
	return "跟踪中"
}

func (a *App) matchLevelFilter(line *model.ParsedLine) bool {
	lv := strings.ToUpper(line.Level())
	switch a.levelFilter {
	case "ERROR":
		return lv == "ERROR" || lv == "ERR" || lv == "FATAL"
	case "WARN":
		return lv == "ERROR" || lv == "ERR" || lv == "FATAL" || lv == "WARN" || lv == "WARNING"
	case "INFO":
		return lv == "ERROR" || lv == "ERR" || lv == "FATAL" || lv == "WARN" || lv == "WARNING" || lv == "INFO"
	case "DEBUG":
		return true
	}
	return true
}

// applyFieldAlias maps custom field names to standard fields.
// e.g. if config has "th" maps_to "thread", thread 取值改用 Fields["th"].
// 列存后标准字段以 Fields map 覆盖写入(stdOrMap/Get 均优先查 map),span 不动。
func (a *App) applyFieldAlias(pl *model.ParsedLine) {
	if a.fieldAlias == nil || pl.Fields == nil {
		return
	}
	for custom, standard := range a.fieldAlias {
		v, ok := pl.Fields[model.Field(custom)]
		if !ok || v == "" {
			continue
		}
		switch f := model.Field(standard); f {
		case model.FieldTime:
			if t, err := time.Parse("2006-01-02 15:04:05.000", v); err == nil {
				pl.SetUnixMs(t.UnixMilli())
			}
			pl.Fields[f] = v
		case model.FieldLevel, model.FieldThread, model.FieldTraceID, model.FieldLogger, model.FieldMessage:
			pl.Fields[f] = v
		}
	}
}

func (a *App) handlePanelKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		a.panelFocus = false
	case "up", "ctrl+k":
		if a.fieldCursor > 0 {
			a.fieldCursor--
		}
	case "down", "ctrl+j":
		if a.fieldCursor < len(model.AllFields)-1 {
			a.fieldCursor++
		}
	case "enter", " ":
		field := model.AllFields[a.fieldCursor]
		a.fieldMask.Toggle(field)
	default:
		// 字段设置面板不提供该键(规则1:switch 兜底)
		a.markUnhandled()
	}
	return a, nil
}

// ctxEntry 混合视图条目:dim=插入的原始上下文行(未命中过滤);过滤命中行 dim=false。
type ctxEntry struct {
	pl  *model.ParsedLine
	dim bool
}

// ctxAnchorParam 单锚窗口参数:before=true 前向 [bi-n, bi),false 后向 (bi, bi+n]。
type ctxAnchorParam struct {
	before bool
	n      int
}

// viewLines 渲染用行集:混入态返回快照物化缓存(buildCtxLines 构建,与 ctxLines 同生共死),否则过滤视图。
func (a *App) viewLines() []*model.ParsedLine {
	if a.ctxViewCache != nil {
		return a.ctxViewCache
	}
	return a.filteredView
}

// ctxDim viewLines 第 idx 行是否暗色(插入的未命中上下文行)。
func (a *App) ctxDim(idx int) bool {
	if len(a.ctxLines) == 0 || idx < 0 || idx >= len(a.ctxLines) {
		return false
	}
	return a.ctxLines[idx].dim
}

// ctxToFv 混入态光标索引换算为 filteredView 索引;插入行(dim)取其后最近命中行。
func (a *App) ctxToFv(cx int) int {
	for i := cx; i < len(a.ctxLines); i++ {
		if a.ctxLines[i].dim {
			continue
		}
		for j, l := range a.filteredView {
			if l == a.ctxLines[i].pl {
				return j
			}
		}
	}
	return min(cx, max(0, len(a.filteredView)-1)) // 理论不可达兜底
}

// fvToCtx filteredView 索引换算为 ctxLines 索引;行不在快照内(follow 增量追加的命中行,
// "过滤列表全保留"不变量被增量路径打破)返回 -1,调用方须退出混入后直接用 fv 索引落点。
func (a *App) fvToCtx(fv int) int {
	if fv < 0 || fv >= len(a.filteredView) {
		return -1 // 越界防御(当前调用方均传合法索引,顺手设防)
	}
	pl := a.filteredView[fv]
	for i, e := range a.ctxLines {
		if !e.dim && e.pl == pl {
			return i
		}
	}
	return -1 // 快照外
}

// jumpToFv 跳到 filteredView 索引 m 处:混入态先换算回混入坐标;目标行不在快照内
// (follow 追加的命中行)则先退出混入再直接用 fv 索引——用户要看的行不在快照,
// 就得退出快照去看(与"锚点失效必须退"的 spec 精神一致,不静默停错行)。
func (a *App) jumpToFv(m int) {
	if len(a.ctxLines) == 0 {
		a.cursor = m
		return
	}
	if cx := a.fvToCtx(m); cx >= 0 {
		a.cursor = cx
		return
	}
	a.exitCtxView()
	a.cursor = m
}

// hasActiveFilter 是否有过滤(无过滤时全量视图即原始流,+/- 无意义)。
func (a *App) hasActiveFilter() bool {
	return a.searchInput != "" || a.levelFilter != "" || len(a.hides) > 0
}

// buildCtxLines 构建插入式混合视图:过滤列表完整保留,锚集合中每行的窗口内
// 未命中过滤的行按流序混排插入(dim);同行重复按键参数覆盖为最后一次。
func (a *App) buildCtxLines(before bool, n int) {
	// 校验先行、换算后置(M4):若先 nearestFvCursor 换算成 fv 坐标再 early-return,
	// 会留下"fv 坐标光标 + 旧混入快照仍在渲染"的错位窗口
	if !a.hasActiveFilter() || len(a.filteredView) == 0 {
		return
	}
	if len(a.ctxLines) > 0 {
		a.cursor = a.nearestFvCursor() // 混入坐标:先回最近过滤行做锚行
	}
	if a.cursor < 0 || a.cursor >= len(a.filteredView) {
		return
	}
	anchorPl := a.filteredView[a.cursor]
	// 一次扫描:buffer 行 → bufferIdx 映射
	idxOf := make(map[*model.ParsedLine]int, a.buffer.Len())
	for i := 0; i < a.buffer.Len(); i++ {
		idxOf[a.buffer.Get(i)] = i
	}
	if _, ok := idxOf[anchorPl]; !ok {
		return // 锚不在 buffer(ring 淘汰防御):不加锚不重建
	}
	if a.ctxAnchors == nil {
		a.ctxAnchors = make(map[*model.ParsedLine]ctxAnchorParam)
	}
	a.ctxAnchors[anchorPl] = ctxAnchorParam{before: before, n: n}
	// 锚窗口合并:窗口内 buffer 行标记(交叠自然去重)
	inWindow := make([]bool, a.buffer.Len())
	for pl, p := range a.ctxAnchors {
		bi, ok := idxOf[pl]
		if !ok {
			continue
		}
		lo, hi := bi, bi
		if p.before {
			lo = max(0, bi-p.n)
		} else {
			hi = min(a.buffer.Len()-1, bi+p.n)
		}
		for i := lo; i <= hi; i++ {
			inWindow[i] = true
		}
	}
	var lines []ctxEntry
	newAnchor := -1
	// emitted=已混排到的 buffer 位:逐命中行推进,窗口未命中行按流序插位
	emitted := 0
	insertUpto := func(upto int) { // 输出 [emitted, upto) 内的窗口未命中行(dim)
		for i := emitted; i < upto; i++ {
			if inWindow[i] && !filterHit(a, a.buffer.Get(i)) {
				lines = append(lines, ctxEntry{pl: a.buffer.Get(i), dim: true})
			}
		}
		if upto > emitted {
			emitted = upto
		}
	}
	for _, pl := range a.filteredView {
		insertUpto(idxOf[pl])
		lines = append(lines, ctxEntry{pl: pl, dim: false})
		if pl == anchorPl {
			newAnchor = len(lines) - 1
		}
	}
	insertUpto(a.buffer.Len()) // 兜底:末个命中行之后的窗口行按流序补尾
	a.autoscroll = false
	a.ctxLines = lines
	a.ctxViewCache = make([]*model.ParsedLine, len(lines))
	for i, e := range lines {
		a.ctxViewCache[i] = e.pl
	}
	a.ctxN = len(a.ctxAnchors)
	if newAnchor >= 0 {
		a.cursor = newAnchor
		// 视口跟随锚行(2026-10-12 用户反馈"混入不显示"根因之一):大文件过滤后
		// fv 上万行,锚/插入行落在视口外时用户完全看不到混入效果;借 zz 的
		// scrollAnchor=2 居中锚行一次,后续移动键经 moveCursor 统一重置为 auto
		a.scrollAnchor = 2
	}
	// 窗口内无未命中行(如连续 ERROR 段)时没有可插入内容——给一行反馈,
	// 避免用户误以为按键失效(锚已生效,状态栏"混入 ×K"仍在)
	inserted := 0
	for _, e := range lines {
		if e.dim {
			inserted++
		}
	}
	if inserted == 0 {
		a.yankMsg = "锚点窗口内无可混入的未命中行(连续命中段)"
	}
}

// filterHit 行是否命中当前过滤(与 recomputeView 的判定一致,供插入式混入区分命中/未命中行)。
func filterHit(a *App, line *model.ParsedLine) bool {
	if len(a.hides) > 0 && a.matchHides(line) {
		return false
	}
	if a.searchInput != "" && !a.currentQuery().MatchLine(line) {
		return false
	}
	if a.levelFilter != "" && !a.matchLevelFilter(line) {
		return false
	}
	return true
}

// nearestFvCursor 混入态光标换算为“距当前行最近过滤行(前后取近,相等取前)”的
// filteredView 索引;理论不可达时兜底回锚。
func (a *App) nearestFvCursor() int {
	best := -1
	for d := 0; a.cursor-d >= 0 || a.cursor+d < len(a.ctxLines); d++ {
		if a.cursor-d >= 0 && !a.ctxLines[a.cursor-d].dim {
			best = a.cursor - d
			break
		}
		if a.cursor+d < len(a.ctxLines) && !a.ctxLines[a.cursor+d].dim {
			best = a.cursor + d
			break
		}
	}
	var keep *model.ParsedLine
	if best >= 0 {
		keep = a.ctxLines[best].pl
	}
	if keep != nil {
		for i, l := range a.filteredView {
			if l == keep {
				return i
			}
		}
	}
	// 理论不可达兜底(keep 未命中 filteredView):钳到合法 fv 索引,不裸返混入坐标
	return min(a.cursor, max(0, len(a.filteredView)-1))
}

// exitCtxView 退出混入:清空全部锚,光标回距当前行最近的过滤行(前后取近,相等取前)。
func (a *App) exitCtxView() {
	if len(a.ctxLines) == 0 {
		// 防御:ctxLines 已被外部清空但指示残留时,退出键仍要消除指示
		a.ctxN = 0
		a.ctxAnchors = nil
		return
	}
	a.cursor = a.nearestFvCursor()
	a.ctxLines = nil
	a.ctxViewCache = nil
	a.ctxN = 0
	a.ctxAnchors = nil
}

// handleCtxInputKeys +x/-x 数字输入态:数字累积,Enter 生效(空=5),Esc 取消,其余忽略。
func (a *App) handleCtxInputKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEscape:
		a.ctxInput = ""
		a.yankMsg = ""
	case tea.KeyEnter:
		n := 5
		if digits := a.ctxInput[1:]; digits != "" {
			n = 0
			for _, r := range digits {
				n = n*10 + int(r-'0')
			}
			if n > 1000 {
				n = 1000 // 上限防呆
			}
		}
		before := a.ctxInput[0] == '-' // 二修换向:- 往前(上侧),+ 往后(下侧)
		a.ctxInput = ""
		a.yankMsg = ""
		a.buildCtxLines(before, n)
	case tea.KeyRunes:
		handled := false
		for _, r := range msg.Runes {
			if r == '+' || r == '-' {
				// 第二个符号:混入态即关闭(--/++ 任一符号),纯输入态等价取消
				a.ctxInput = ""
				a.yankMsg = ""
				a.exitCtxView()
				return a, nil
			}
			if r >= '0' && r <= '9' {
				a.ctxInput += string(r)
				handled = true
			}
		}
		if !handled {
			// 字母等非数字字符:混入输入态只收数字与 +/- 符号(规则2:守卫挡回)
			a.markUnhandled()
		}
		// 提示里的键帽取自键位表(keymap-registry),与帮助同源;三处装配同款
		a.yankMsg = "上下文 " + a.ctxInput + " (" + keycapOf(CtxCtxInput, "enter") + " 确认/" + keycapOf(CtxCtxInput, "esc") + " 取消)"
	case tea.KeyBackspace:
		if len(a.ctxInput) > 1 {
			a.ctxInput = a.ctxInput[:len(a.ctxInput)-1]
			a.yankMsg = "上下文 " + a.ctxInput + " (" + keycapOf(CtxCtxInput, "enter") + " 确认/" + keycapOf(CtxCtxInput, "esc") + " 取消)"
		}
	default:
		// 数字输入态的其他编辑键/导航键一概不提供(规则1:switch 兜底)
		a.markUnhandled()
	}
	return a, nil
}

// isCountDigit 键串是否进 count 累积:1-9 恒真;'0' 仅已有 count 时并入
// (无 count 时 0=行首,vim 标准)。
func isCountDigit(key string, countN int) bool {
	if len(key) != 1 {
		return false
	}
	c := key[0]
	return (c >= '1' && c <= '9') || (c == '0' && countN > 0)
}

// eatCountRunes 从 runes 头部吃数字进 count(clamp 1000),返回余下 runes。
// 0 仅在已吃数字后并入;首 rune 非数字时原样返回(不消费)。
func (a *App) eatCountRunes(runes []rune) ([]rune, int) {
	n := a.countN
	i := 0
	for ; i < len(runes); i++ {
		c := runes[i]
		if c >= '0' && c <= '9' && (c != '0' || n > 0 || i > 0) {
			n = min(1000, n*10+int(c-'0'))
			continue
		}
		break
	}
	return runes[i:], n
}

func (a *App) handleNormalKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	a.yankMsg = ""
	if a.handlePendingKey(msg) {
		return a, nil
	}
	if a.ctxInput != "" {
		return a.handleCtxInputKeys(msg)
	}
	// vim-count:数字前缀累积(连按合并拆解——"10j" 单条 KeyRunes 先吃头部
	// 数字,余下 rune 重组 KeyMsg 继续按序处理,与 +/- 分流同款套路)。
	// 纯数字 return 不清(累积态要跨按键存活);n 快照后立即清零——任何
	// 动作键发出即清,防 count 态卡死污染后续按键。
	if msg.Type == tea.KeyRunes && !msg.Alt && len(msg.Runes) > 0 &&
		((msg.Runes[0] >= '1' && msg.Runes[0] <= '9') || (msg.Runes[0] == '0' && a.countN > 0)) {
		rest, cn := a.eatCountRunes(msg.Runes)
		a.countN = cn
		if len(rest) == 0 {
			a.yankMsg = fmt.Sprintf("count %d", cn)
			return a, nil
		}
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: rest}
	}
	n := a.countN
	a.countN = 0
	if a.visualMode {
		return a.handleVisualKeys(msg, n)
	}

	// 合并输入分流:终端快速连按时 bubbletea 把一个 read chunk 内的连续字符
	// 报成单条 KeyRunes("+10"/"++"),单字符 case 匹配不到会静默丢弃——
	// 用户实测"+5 生效后另一行连按 +10 无反应"即此路径。首符号作 ctx 输入
	// 入口,余下 runes 交输入态统一处理(数字累积/第二符号关闭)。
	if msg.Type == tea.KeyRunes && !msg.Alt && len(msg.Runes) > 1 &&
		(msg.Runes[0] == '+' || msg.Runes[0] == '-') {
		if a.hasActiveFilter() && len(a.filteredView) > 0 {
			a.ctxInput = string(msg.Runes[0])
			a.handleCtxInputKeys(tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes[1:]})
		}
		return a, nil
	}

	switch msg.String() {
	case "q":
		// 日志页按 q：打开源选择器（再按 q 退出）
		a.openSourcePicker(0)
		// K8s tab 隐藏时入口已钳制到其他 tab，此时拉取 context 是死 exec
		if a.sourceTab == 0 {
			return a, fetchK8sContextsCmd()
		}
	case "C":
		a.clearScreen()
	case "esc":
		if len(a.ctxLines) > 0 {
			a.exitCtxView()
			return a, nil
		}
		a.escapeToNormal()
	case "/", "f":
		a.openSearch()
	case "v", "V":
		if len(a.ctxLines) > 0 {
			// 键帽取自键位表(keymap-registry);--/++ 是连按序列字面量,不是单键键帽
			a.yankMsg = "混入态不可视选择(--/++ 或 " + keycapOf(CtxMain, "esc") + " 退出后再用)"
			return a, nil
		}
		a.beginVisual(msg.String() == "v")
	case "y":
		// vim-copy:单按 y 进序列等第二键(yy=复制行);连按合并的 "yy" 直达
		a.pendingKey = "y"
	case "yy":
		// tui-word-field:字段域连按 yy(合并形态)同走栏位复制——快慢打字同结果
		if a.fieldFocus >= 0 {
			a.yankFieldAt(a.fieldFocus)
		} else {
			a.yankLines(a.cursor, a.cursor)
		}
	case "F":
		a.panelFocus = true
		a.fieldCursor = 0
	case "?":
		a.helpMode = true
	case "h":
		a.moveCursorColN(MotionLeft, n)
	case "l":
		a.moveCursorColN(MotionRight, n)
	case "w":
		a.moveCursorColN(MotionWordFwd, n)
	case "b":
		a.moveCursorColN(MotionWordBack, n)
	case "e":
		a.moveCursorColN(MotionWordEnd, n)
	case "0":
		a.moveCursorCol(MotionStart)
	case "^":
		a.moveCursorCol(MotionFirstNonBlank)
	case "$":
		a.moveCursorCol(MotionEnd)
	case "ctrl+w": // 换行开关(vim-copy:原 w 让给词前进)
		a.wrapMode = !a.wrapMode
	case "ctrl+h": // 高亮关键词(vim-copy:原 h 让给光标左移)
		a.openUnifiedPopup(1)
	case "ctrl+x": // 隐藏关键词(r2:原 x 裸键退役,对齐 fview)
		a.openUnifiedPopup(2)
	case "ctrl+e": // 折叠堆栈(vim-copy:原 e 让给词尾)
		if len(a.ctxLines) > 0 {
			a.yankMsg = "混入态不可折叠"
			return a, nil
		}
		a.toggleFold()
	case "\\":
		a.showKeyHints = !a.showKeyHints
	case "o":
		a.openSourcePicker(0)
		// K8s tab 隐藏时入口已钳制到其他 tab，此时拉取 context 是死 exec
		if a.sourceTab == 0 {
			return a, fetchK8sContextsCmd()
		}
	case "s":
		a.exportMode = true
	case "d":
		a.detailMode = true
	case "n":
		a.jumpSearchMatch(1)
	case "N":
		a.jumpSearchMatch(-1)
	case "#":
		a.showLineNum = !a.showLineNum
	case "S":
		a.statsPanel = !a.statsPanel
	case "m":
		a.toggleBookmark()
		if a.markListOpen { // A2：删标记后列表缩短，光标钳制
			if rows := len(a.markListRows()); a.markIdx > rows-1 {
				a.markIdx = max(0, rows-1)
			}
		}
	case "'":
		// A2：' 开关标记列表浮层（fview 书签列表同款，原环绕跳转退役）
		a.markListOpen = !a.markListOpen
		if a.markListOpen {
			a.markIdx = 0 // 光标落第一项（fview 同款）
		}
	case "enter":
		// A2：列表开着且有选中=跳转（居中锚定一次——Final Review I4 对齐 fview
		// gotoBookmark 居中；跳转即关列表——fview 准绳，Final Declined#2）；空列表
		// 无动作不关（fview bookmarkActivate 同款）；关着无动作
		if a.markListOpen {
			if rows := a.markListRows(); len(rows) > 0 {
				a.scrollAnchor = 2 // 混入锚定同款居中机制（app.go:1383）
				a.jumpToFv(rows[min(a.markIdx, len(rows)-1)])
				a.autoscroll = false
				a.markListOpen = false
			}
			return a, nil
		}
		a.markUnhandled() // 列表关着主界面不提供 Enter(规则2:刻意无绑定,D6)
	case "ctrl+j":
		// A2：标记列表导航（fview 同款：列表关着=被吞无动作）
		if a.markListOpen {
			if a.markIdx < len(a.markListRows())-1 {
				a.markIdx++
			}
			return a, nil
		}
		a.markUnhandled() // 列表关着主界面不提供 C-j(规则2:刻意无绑定,D6)
		return a, nil
	case "ctrl+k":
		if a.markListOpen {
			if a.markIdx > 0 {
				a.markIdx--
			}
			return a, nil
		}
		a.markUnhandled() // 列表关着主界面不提供 C-k(规则2:刻意无绑定,D6)
		return a, nil
	case "z":
		a.pendingKey = "z"
	case "I":
		a.toggleLevelFilter("INFO")
	case "D":
		a.toggleLevelFilter("DEBUG")
	case "E":
		a.toggleLevelFilter("ERROR")
	case "P":
		a.openEncPopup()
	case "W":
		a.toggleLevelFilter("WARN")
	case "A":
		a.toggleLevelFilter("")
	case "g", "G", "H", "M", "L",
		"ctrl+d", "ctrl+f", "ctrl+u", "ctrl+b",
		"up", "k", "down", "j", "pgup", "pgdown":
		// 迭代 3:主日志界面移动键改 vim 风格 j/k(方向键保留),C-j/C-k 在主界面无绑定
		a.moveCursor(msg.String(), n)
	case "+", "-":
		if a.hasActiveFilter() && len(a.filteredView) > 0 {
			a.ctxInput = msg.String()
			a.yankMsg = "上下文 " + a.ctxInput + " (" + keycapOf(CtxCtxInput, "enter") + " 确认/" + keycapOf(CtxCtxInput, "esc") + " 取消)"
		}
	default:
		// 主 switch 兜底:这个字符/键不在主界面键位里(规则1)。
		// 标记必须放这里——上面多数 case 做完动作会落到函数末尾的 return,
		// 放函数末尾会把已处理的键误标。
		a.markUnhandled()
	}
	return a, nil
}

// handlePendingKey 处理 zt/zz/zb 等多键序列的第二键；返回 true 表示已消费。
func (a *App) handlePendingKey(msg tea.KeyMsg) bool {
	if a.pendingKey == "" {
		return false
	}
	key := msg.String()
	// vim-count:数字打断 z/y 序列(序列不吃 count,透传回主流程累积,
	// 对齐 fview keymap 数字分支)
	if isCountDigit(key, a.countN) {
		a.pendingKey = ""
		return false
	}
	switch a.pendingKey {
	case "z":
		// zt/zz/zb:设锚点并关跟随、消费该键。其余键清序列并透传(与 y 序列
		// 同款,vim 手感不弹提示)——错键不再误关 autoscroll,数字打断的既有
		// 逻辑在本 switch 之前,保持不动。
		switch key {
		case "t":
			a.scrollAnchor = 1
			a.autoscroll = false
			a.pendingKey = ""
			return true
		case "z":
			a.scrollAnchor = 2
			a.autoscroll = false
			a.pendingKey = ""
			return true
		case "b":
			a.scrollAnchor = 3
			a.autoscroll = false
			a.pendingKey = ""
			return true
		}
		a.pendingKey = ""
		return false
	case "y":
		// vim-copy y 序列:yy=复制当前行;其他键透传(清 pending 返回 false,
		// 键继续走主 switch,vim 手感不弹提示)
		if key == "y" {
			a.pendingKey = ""
			if a.fieldFocus >= 0 {
				a.yankFieldAt(a.fieldFocus) // tui-word-field:字段域 yy 复制栏位
				return true
			}
			a.yankLines(a.cursor, a.cursor)
			return true
		}
		a.pendingKey = ""
		return false
	}
	a.pendingKey = ""
	return true
}

func (a *App) clearScreen() {
	a.buffer.Clear()
	a.filteredView = nil
	a.ctxLines = nil // 清屏即清混入(快照行已随 buffer 失效)
	a.ctxViewCache = nil
	a.ctxAnchors = nil // 锚集合随视图失效全清(spec:不做部分保留)
	a.ctxN = 0         // 状态栏指示同步清零(否则残留幽灵指示)
	a.stGroups = nil
	a.expanded = make(map[int]bool)
	a.levelCounts = make(map[string]int)
	a.statsDirty = false // 清空后流式从头精确
	a.cursor = 0
	a.offset = 0
	a.newLogs = 0
	a.yankMsg = "屏幕已清空"
}

// escapeToNormal：Esc 逐层退出（详情面板 → 统计面板 → 标记列表）。
// esc-keep-search:不清搜索词——fview 全链 Esc 不清词(keybind-unify-r2 以 fview 为准),
// 清词出口=搜索弹窗内清空输入+Enter/Esc(空查询经防抖 flush 生效)。
func (a *App) escapeToNormal() {
	if a.detailMode {
		a.detailMode = false
		return
	}
	if a.statsPanel {
		a.statsPanel = false
		return
	}
	if a.markListOpen { // A2：标记列表浮层（Esc 逐级）
		a.markListOpen = false
		return
	}
}

func (a *App) openSearch() {
	a.openUnifiedPopup(0)
}

func (a *App) beginVisual(charMode bool) {
	a.fieldFocus = -1 // 字段域进 visual:清字段态(锚回落 message,双态不并存;fview startVisual 同款)
	a.visualMode = true
	a.visualStart = a.cursor
	a.visualChar = charMode
	if charMode && a.cursorCol < 0 {
		a.cursorCol = 0
		a.colWish = 0
	}
	a.visualCol = a.cursorCol // 锚列在 cursorCol<0 修复之后取值(Final Review I2)
	a.autoscroll = false
}

// openUnifiedPopup 打开统一弹窗（搜索/高亮/隐藏三 tab），tab 指定直达分区。
func (a *App) openUnifiedPopup(tab int) {
	a.searchMode = true
	a.searchTab = tab
	a.searchHistMode = false
	// tui-word-field:光标词(含 visual 选区词/字段域值)直达预填——输入为空才
	// 灌入,非空不覆盖;优先于 tab1/2 的已有词 join(fview WordsPopup seed 同序)。
	w := a.cursorWord()
	if tab == 0 {
		if a.searchInput == "" && w != "" {
			a.searchInput = w
		}
		a.searchCursor = len([]rune(a.searchInput))
	} else if tab == 1 {
		if a.highlightInput == "" && w != "" {
			a.highlightInput = w
		} else if a.highlightInput == "" && len(a.highlights) > 0 {
			a.highlightInput = strings.Join(a.highlights, ", ")
		}
		a.highlightCursor = len([]rune(a.highlightInput))
	} else {
		if a.hideInput == "" && w != "" {
			a.hideInput = w
		} else if a.hideInput == "" && len(a.hides) > 0 {
			a.hideInput = strings.Join(a.hides, ", ")
		}
		a.hideCursor = len([]rune(a.hideInput))
	}
}

func (a *App) toggleBookmark() {
	vl := a.viewLines()
	if len(vl) > 0 && a.cursor >= 0 && a.cursor < len(vl) {
		seq := vl[a.cursor].Raw.Seq
		if a.bookmarks[seq] {
			delete(a.bookmarks, seq)
		} else {
			a.bookmarks[seq] = true
			a.bookmarkSeq = append(a.bookmarkSeq, seq)
		}
	}
}

// toggleFold 展开或折叠光标所在的堆栈组。
func (a *App) toggleFold() {
	for _, g := range a.stGroups {
		if a.cursor >= g.Start && a.cursor <= g.End {
			a.expanded[g.Start] = !a.expanded[g.Start]
			return
		}
	}
}

// moveCursor 统一处理光标移动键族（gg/G/H/M/L/半页/整页/上下/pgup/pgdown）。
// n = vim-count(0/1=单步);g/G 跳第 n 行,翻页倍乘,j/k 步进;H/M/L/pg 系不吃
// (vim 冷门语义,YAGNI)。
func (a *App) moveCursor(key string, n int) {
	last := len(a.viewLines()) - 1
	steps := max(1, n)
	switch key {
	case "g":
		if n > 0 {
			a.cursor = min(n-1, max(0, last))
			a.autoscroll = false
		} else {
			a.cursor = 0
			a.autoscroll = false
		}
		a.cursor = a.skipFolded(a.cursor, 1)
		a.scrollAnchor = 0
	case "G":
		if n > 0 {
			a.cursor = min(n-1, max(0, last))
			a.cursor = a.skipFolded(a.cursor, 1)
		} else {
			a.cursor = max(0, last)
		}
		// count+G 不开跟随:autoscroll 下 buildLogLines 每帧把光标钉回末行,
		// 跳行会被当帧摧毁(Final Review C1);裸 G 到底保持跟随
		a.autoscroll = n <= 0
		a.scrollAnchor = 0
	case "H":
		a.cursor = a.offset
		a.autoscroll = false
		a.scrollAnchor = 0
	case "M":
		a.cursor = a.offset + a.visibleLines()/2
		if a.cursor > last {
			a.cursor = last
		}
		a.autoscroll = false
		a.scrollAnchor = 0
	case "L":
		a.cursor = a.offset + a.visibleLines() - 1
		if a.cursor > last {
			a.cursor = last
		}
		a.autoscroll = false
		a.scrollAnchor = 0
	case "ctrl+d":
		a.cursor += a.visibleLines() / 2 * steps
		if a.cursor > last {
			a.cursor = max(0, last)
		}
		a.cursor = a.skipFolded(a.cursor, 1)
		a.autoscroll = (a.cursor == last)
	case "ctrl+f":
		a.cursor += a.visibleLines() * steps
		if a.cursor > last {
			a.cursor = last
		}
		a.cursor = a.skipFolded(a.cursor, 1)
		a.autoscroll = (a.cursor == last)
	case "ctrl+u":
		a.cursor -= a.visibleLines() / 2 * steps
		if a.cursor < 0 {
			a.cursor = 0
		}
		a.cursor = a.skipFolded(a.cursor, -1)
		a.autoscroll = false
	case "ctrl+b":
		a.cursor -= a.visibleLines() * steps
		if a.cursor < 0 {
			a.cursor = 0
		}
		a.cursor = a.skipFolded(a.cursor, -1)
		a.autoscroll = false
	case "up", "k": // vim 风格 k 上移(原 C-k,迭代 3 改)
		if a.cursor > 0 {
			a.cursor -= steps
			if a.cursor < 0 {
				a.cursor = 0
			}
			a.cursor = a.skipFolded(a.cursor, -1)
			a.autoscroll = false
		}
	case "down", "j": // vim 风格 j 下移(原 C-j,迭代 3 改)
		if a.cursor < last {
			a.cursor += steps
			a.cursor = a.skipFolded(a.cursor, 1)
			if a.cursor > last {
				a.cursor = last
			}
		}
		a.autoscroll = (a.cursor == last)
	case "pgup":
		a.cursor -= a.visibleLines() * steps // tui-picker-unify 顺手:pg 系乘 count(对齐 fview,清 deferred#3)
		if a.cursor < 0 {
			a.cursor = 0
		}
		a.cursor = a.skipFolded(a.cursor, -1)
		a.autoscroll = false
	case "pgdown":
		a.cursor += a.visibleLines() * steps
		if a.cursor > last {
			a.cursor = last
		}
		a.cursor = a.skipFolded(a.cursor, 1)
		a.autoscroll = (a.cursor == last)
	}
	if len(a.ctxLines) > 0 {
		a.autoscroll = false // 混入态冻结跟随:follow 新行不进快照,滚动无意义
	}
	// vim-copy:行切换保持列记忆(colWish clamp 到新行消息长)。tui-word-field:
	// fieldFocus 跨行保持(fview 同款——字段域 j 逐行扫一列是核心用法,栏索引
	// 是 AllFields 全局序非行内坐标,不存在错乱)。
	if a.cursorCol >= 0 {
		a.cursorCol = a.clampColWish()
	}
}

// clampColWish 列记忆 clamp:光标行消息 rune 长(空消息 0)。
func (a *App) clampColWish() int {
	vl := a.viewLines()
	if a.cursor < 0 || a.cursor >= len(vl) {
		return 0
	}
	n := len([]rune(vl[a.cursor].Message()))
	if n == 0 {
		return 0
	}
	return min(a.colWish, n-1)
}

// moveCursorCol h/l/w/b/e/0/$/^ 字符光标移动(message rune 域;光标行越界防御)。
// moveCursorColN 词族移动 ×n(vim-count;逐步走,首尾停住天然 clamp)。
func (a *App) moveCursorColN(m Motion, n int) {
	for i := 0; i < max(1, n); i++ {
		a.moveCursorCol(m)
	}
}

func (a *App) moveCursorCol(m Motion) {
	vl := a.viewLines()
	if a.cursor < 0 || a.cursor >= len(vl) {
		return
	}
	// tui-word-field:字段域栏间移动(对齐 fview field-interact)——h/l 走栏,
	// message motion(0/^/$/w/b/e)回跳 message from=0;最右栏 l 回 message col0。
	if a.fieldFocus >= 0 {
		nf := a.visibleFieldCount()
		switch m {
		case MotionLeft:
			if a.fieldFocus > 0 {
				a.fieldFocus--
			}
			return // 最左栏停住
		case MotionRight:
			if a.fieldFocus < nf-1 {
				a.fieldFocus++
				return
			}
			a.fieldFocus = -1 // 最右栏 → 回 message col0
			a.cursorCol = 0
			a.colWish = 0
			return
		}
		a.fieldFocus = -1 // 0/^/$/w/b/e 回 message
	} else if m == MotionLeft && a.cursorCol == 0 && a.visibleFieldCount() > 0 {
		// message 最左列再按 h:跳入字段域最右栏(对齐 fview)
		a.fieldFocus = a.visibleFieldCount() - 1
		a.cursorCol = -1
		return
	}
	from := a.cursorCol
	if from < 0 {
		from = 0
	}
	a.cursorCol = ApplyMotion(vl[a.cursor].Message(), from, m)
	a.colWish = a.cursorCol
}

// visibleFieldCount 可见字段栏数(不含 message;h 跳入/两端停的域边界)。
func (a *App) visibleFieldCount() int {
	n := 0
	for _, f := range model.AllFields {
		if f != model.FieldMessage && a.fieldMask.IsVisible(f) {
			n++
		}
	}
	return n
}

func (a *App) handleVisualKeys(msg tea.KeyMsg, n int) (tea.Model, tea.Cmd) {
	clampCol := func() { // 行切换后列记忆 clamp(字符选区端点跟随)
		if a.cursorCol >= 0 {
			a.cursorCol = a.clampColWish()
		}
	}
	switch msg.String() {
	case "/", "f":
		// tui-word-field:选区词直达(fview 工作流对齐——visual 下 / 进搜索带选区词)
		a.openUnifiedPopup(0)
	case "ctrl+h":
		a.openUnifiedPopup(1)
	case "ctrl+x":
		a.openUnifiedPopup(2)
	case "y", "yy":
		// vim-copy:字符选区复制子串(所见 message),行级保持 raw 行区间;y 后
		// 退出。yy 是快按 y 时终端把两键并成的一条消息(F5:此前落到兜底既不
		// 复制也不退出),与慢按 y 同语义。
		if a.visualChar {
			a.yankCharSel()
		} else {
			a.yankLines(a.visualStart, a.cursor)
		}
	case "esc", "v", "V": // Esc/再按 v|V 退出(vim 习惯)
		a.visualMode = false
		a.visualChar = false
	case "up", "k": // 可视模式同主界面 vim 风格 j/k(迭代 3 改,C-j/C-k 无绑定)
		if a.cursor > 0 {
			a.cursor -= max(1, n)
			if a.cursor < 0 {
				a.cursor = 0
			}
		}
		clampCol()
	case "down", "j":
		if a.cursor < len(a.filteredView)-1 {
			a.cursor += max(1, n)
			if a.cursor > len(a.filteredView)-1 {
				a.cursor = len(a.filteredView) - 1
			}
		}
		clampCol()
	case "G":
		if n > 0 {
			a.cursor = min(n-1, max(0, len(a.filteredView)-1))
		} else {
			a.cursor = max(0, len(a.filteredView)-1)
		}
		clampCol()
	case "g":
		if n > 0 {
			a.cursor = min(n-1, max(0, len(a.filteredView)-1))
		} else {
			a.cursor = 0
		}
		clampCol()
	case "h":
		a.moveCursorColN(MotionLeft, n)
	case "l":
		a.moveCursorColN(MotionRight, n)
	case "w":
		a.moveCursorColN(MotionWordFwd, n)
	case "b":
		a.moveCursorColN(MotionWordBack, n)
	case "e":
		a.moveCursorColN(MotionWordEnd, n)
	case "0":
		a.moveCursorCol(MotionStart)
	case "^":
		a.moveCursorCol(MotionFirstNonBlank)
	case "$":
		a.moveCursorCol(MotionEnd)
	default:
		// 可视选择不提供该键(规则1:switch 兜底;数字前缀在上游 count 分支已消化)
		a.markUnhandled()
	}
	return a, nil
}

// charSelRowRange 字符选区某行的 rune 列区间(端点 inclusive,to=-1 到行尾);
// 非选区行/折叠隐藏行 ok=false。行序小端为首行、大端为尾行(锚/光标自动归一)。
// cursorWord 光标取词(tui-word-field,对齐 fview LogView.cursorWord):visual 选区
// 优先(char=选区首行子串/line=锚行 message),字段域取整字段原始值,否则 message
// 光标词(wordAt 同 w/b/e 词口径);空词返回 ""(调用方保持原行为)。
func (a *App) cursorWord() string {
	vl := a.viewLines()
	if a.visualMode {
		if a.visualChar {
			lo := min(a.visualStart, a.cursor)
			if lo >= 0 && lo < len(vl) {
				from, to, ok := a.charSelRowRange(lo)
				if ok {
					r := []rune(vl[lo].Message())
					if from < 0 || from >= len(r) {
						return ""
					}
					if to < 0 || to >= len(r) {
						to = len(r) - 1
					}
					if from <= to {
						return string(r[from : to+1])
					}
				}
			}
			return ""
		}
		if a.visualStart >= 0 && a.visualStart < len(vl) {
			return vl[a.visualStart].Message()
		}
		return ""
	}
	if a.fieldFocus >= 0 {
		if a.cursor >= 0 && a.cursor < len(vl) {
			if f, ok := a.visibleFieldAt(a.fieldFocus); ok {
				return vl[a.cursor].Get(f)
			}
		}
		return ""
	}
	if a.cursorCol < 0 || a.cursor < 0 || a.cursor >= len(vl) {
		return ""
	}
	return wordAt(vl[a.cursor].Message(), a.cursorCol)
}

// visibleFieldAt 可见字段栏索引(左起 0 基,不含 message)→字段名;越界 false。
// 渲染注入与移动/取词共用,保证栏序单一来源。
func (a *App) visibleFieldAt(i int) (model.Field, bool) {
	n := 0
	for _, f := range model.AllFields {
		if f == model.FieldMessage || !a.fieldMask.IsVisible(f) {
			continue
		}
		if n == i {
			return f, true
		}
		n++
	}
	return model.FieldMessage, false
}

func (a *App) charSelRowRange(lineIdx int) (from, to int, ok bool) {
	if !a.visualMode || !a.visualChar {
		return 0, 0, false
	}
	lo, hi := min(a.visualStart, a.cursor), max(a.visualStart, a.cursor)
	if lineIdx < lo || lineIdx > hi {
		return 0, 0, false
	}
	if g := a.foldedGroup(lineIdx); g != nil && lineIdx != g.Start {
		return 0, 0, false // 折叠组隐藏行不可见,不进选区(所见即所选)
	}
	firstCol := a.visualCol
	lastCol := a.cursorCol
	if a.visualStart > a.cursor { // 锚行序大:小端是光标行
		firstCol, lastCol = a.cursorCol, a.visualCol
	}
	switch {
	case lo == hi:
		return min(firstCol, lastCol), max(firstCol, lastCol), true
	case lineIdx == lo:
		return firstCol, -1, true
	case lineIdx == hi:
		return 0, lastCol, true
	default:
		return 0, -1, true
	}
}

// charSelMsgs 字符选区复制组装:可见行 message 集+首行 from/尾行 to(端点列)。
func (a *App) charSelMsgs() (msgs []string, from, to int, ok bool) {
	if !a.visualMode || !a.visualChar {
		return nil, 0, 0, false
	}
	lo, hi := min(a.visualStart, a.cursor), max(a.visualStart, a.cursor)
	vl := a.viewLines()
	for i := lo; i <= hi && i < len(vl); i++ {
		if g := a.foldedGroup(i); g != nil && i != g.Start {
			continue
		}
		msgs = append(msgs, vl[i].Message())
	}
	if len(msgs) == 0 {
		return nil, 0, 0, false
	}
	firstCol, lastCol := a.visualCol, a.cursorCol
	if a.visualStart > a.cursor {
		firstCol, lastCol = a.cursorCol, a.visualCol
	}
	if lo == hi {
		return msgs, min(firstCol, lastCol), max(firstCol, lastCol), true
	}
	return msgs, firstCol, lastCol, true
}

// yankCharSel 字符选区复制:所见 message 子串 \n 拼接 → 剪贴板;复制后退出选区。
func (a *App) yankCharSel() {
	msgs, from, to, ok := a.charSelMsgs()
	if !ok {
		a.yankMsg = "无字符选区"
		return
	}
	text, chars := CharSelText(msgs, from, to)
	if err := copyToClipboard(text); err != nil {
		a.yankMsg = fmt.Sprintf("复制失败: %v", err)
	} else {
		a.yankMsg = fmt.Sprintf("已复制 %d 字符", chars)
	}
	a.visualMode = false
	a.visualChar = false
}

func (a *App) handleHelpKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// keybind-unify-r2 A8：任意键关闭（fview HelpModal 同款）——帮助开着时无并行
	// 操作，按键即关并吞（原四键 ?/Esc/q/Enter 为其子集）。
	a.helpMode = false
	return a, nil
}

func (a *App) handleExportKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		a.exportMode = false
	case "up", "ctrl+k":
		if a.exportState.Cursor > 0 {
			a.exportState.Cursor--
		}
	case "down", "ctrl+j":
		if a.exportState.Cursor < 2 {
			a.exportState.Cursor++
		}
	case "left", "h":
		switch a.exportState.Cursor {
		case 0:
			a.exportState.Scope = 0
		case 1:
			a.exportState.Format = 0
		}
	case "right", "l":
		switch a.exportState.Cursor {
		case 0:
			a.exportState.Scope = 1
		case 1:
			a.exportState.Format = 1
		}
	case "enter":
		a.doExport()
	default:
		// 导出弹窗不提供该键(规则1:switch 兜底)
		a.markUnhandled()
	}
	return a, nil
}

func (a *App) toggleLevelFilter(level string) {
	if a.levelFilter == level {
		a.levelFilter = ""
	} else {
		a.levelFilter = level
	}
	a.recomputeView()
}

func (a *App) doExport() {
	s := &a.exportState
	var lines []*model.ParsedLine
	if s.Scope == 0 {
		lines = a.filteredView
	} else {
		for i := 0; i < a.buffer.Len(); i++ {
			if l := a.buffer.Get(i); l != nil {
				lines = append(lines, l)
			}
		}
	}
	format := export.FormatRaw
	if s.Format == 1 {
		format = export.FormatJSON
	}
	n, err := export.ToFile(lines, s.FilePath, format)
	s.Done = true
	s.Err = err
	s.Exported = n
}

func (a *App) visibleLines() int {
	// fixed lines: 上下边框 2 行;搜索/匹配栏仅弹窗关闭且搜索生效时占 1 行;plus footer
	fixed := 2
	if !a.searchMode && a.searchInput != "" {
		fixed++
	}
	vl := a.height - fixed - a.footerHeight()
	if vl < 1 {
		vl = 1
	}
	return vl
}

// followBadge 跟随模式徽章（autoscroll 开启时显示）。
func (a *App) followBadge() string {
	if !a.autoscroll {
		return ""
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("114")).Bold(true).Render("●跟随")
}

// levelBadge 返回标题栏级别统计（E:3 W:30 形式），无统计时为空。
func (a *App) levelBadge() string {
	e := a.levelCounts["ERROR"] + a.levelCounts["ERR"] + a.levelCounts["FATAL"]
	w := a.levelCounts["WARN"] + a.levelCounts["WARNING"]
	var parts []string
	if e > 0 {
		parts = append(parts, fmt.Sprintf(" E:%d", e))
	}
	if w > 0 {
		parts = append(parts, fmt.Sprintf(" W:%d", w))
	}
	if len(parts) == 0 {
		return ""
	}
	return " ─" + strings.Join(parts, "")
}

// scrollPercent 返回光标位置百分比（" ─ 62%"），无内容时为空。
// 混入态分母用 viewLines()(快照行数)——fv 长度会让 ctx 坐标光标算出超 100%(M1)。
func (a *App) scrollPercent() string {
	n := len(a.viewLines())
	if n == 0 {
		return ""
	}
	pct := (a.cursor + 1) * 100 / n
	return fmt.Sprintf(" ─ %d%%", pct)
}

func (a *App) View() string {
	if a.width == 0 {
		return "Loading..."
	}

	w := a.width
	cw := a.contentWidth()

	pLabel := a.parserName
	if pLabel == "" {
		pLabel = "raw"
	}

	vl := a.visibleLines()
	var logLines []string
	if a.sshPwMode {
		logLines = a.buildSSHPwLines(vl)
	} else if a.detailMode {
		logLines = a.buildDetailPanel(vl)
	} else if a.searchMode {
		logLines = a.buildSearchModeLines(vl)
	} else if a.sourcePickerMode {
		logLines = a.buildSourcePickerLines(vl)
	} else if a.helpMode {
		logLines = a.buildHelpPopup(vl)
	} else if a.encConfirming {
		logLines = a.buildEncConfirm(vl)
	} else if a.encPopup {
		logLines = a.buildEncPopup(vl)
	} else if a.exportMode {
		logLines = a.buildExportPopup(vl)
	} else if a.panelFocus {
		logLines = a.buildPopupLines(vl)
	} else if a.statsPanel {
		logLines = a.buildStatsPanel(vl)
	} else {
		// 普通日志模式：sticky 表头行占 1 行预算
		if vl > 1 {
			logLines = append([]string{a.renderHeaderLine()}, a.buildLogLines(vl-1)...)
		} else {
			logLines = a.buildLogLines(vl)
		}
	}

	// 圆角边框盒：顶行嵌标题、底行嵌统计，内容行左右 │ 包裹对齐
	trunc := lipgloss.NewStyle().MaxWidth(cw)
	frameLines := make([]string, 0, vl+2)
	frameLines = append(frameLines, a.frameTop(fmt.Sprintf(" %s ─ %s [%s] ",
		TitleBarStyle.Render("LogView"), a.streamLabel(), pLabel)))
	for _, l := range logLines {
		frameLines = append(frameLines,
			FrameStyle.Render("│ ")+padDisplayWidth(trunc.Render(l), cw)+FrameStyle.Render(" │"))
	}
	var statsParts []string
	trimDash := func(s string) string {
		return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "─"))
	}
	if lb := trimDash(a.levelBadge()); lb != "" {
		statsParts = append(statsParts, lb)
	}
	statsParts = append(statsParts, fmt.Sprintf("%d条", a.buffer.Len()))
	if sp := trimDash(a.scrollPercent()); sp != "" {
		statsParts = append(statsParts, sp)
	}
	if fb := trimDash(a.followBadge()); fb != "" {
		statsParts = append(statsParts, fb)
	}
	frameLines = append(frameLines, a.frameBottom(" "+strings.Join(statsParts, " ─ ")+" "))

	// 底部搜索/匹配栏只在搜索激活时出现，平时整行让给日志区
	allLines := frameLines
	if bar := a.renderSearchBar(); bar != "" {
		allLines = append(allLines, lipgloss.NewStyle().MaxWidth(w).Render(bar))
	}
	// 页脚按行截断：窄终端下超宽行硬截不折行，避免顶歪整体布局
	for _, l := range strings.Split(a.renderFooter(), "\n") {
		allLines = append(allLines, lipgloss.NewStyle().MaxWidth(w).Render(l))
	}
	out := strings.Join(allLines, "\n")
	// A2：标记列表浮层，右上叠加（非模态，不抢日志键）
	if a.markListOpen {
		if ov := a.markListOverlay(cw); ov != "" {
			if first := strings.Split(ov, "\n"); len(first) > 0 {
				out = overlayRightTop(out, ov, max(0, w-displayWidth(first[0])-4), 1)
			}
		}
	}
	if AppBgSeq != "" {
		reset := "\x1b[0m"
		out = strings.ReplaceAll(out, reset, reset+AppBgSeq)
		out = AppBgSeq + out + reset
	}
	return out
}

// buildSearchModeLines 渲染搜索模式下的日志区：搜索/高亮/隐藏弹窗居中显示（带遮罩），
// 与其它弹窗统一（实时视图：盒外日志行保留原色，只遮被盒盖住的行）。
// （starFields 字段建议已随第九轮验收退役,弹窗高度不再预扣其预算。）
func (a *App) buildSearchModeLines(vl int) []string {
	box := strings.Join(a.buildSearchPopup(), "\n")
	return a.overlayToVL(box, vl, false)
}

// yankFieldAt 字段域 yy:复制光标行指定栏原始值(未 pad/未样式,对齐 fview)。
func (a *App) yankFieldAt(fi int) {
	vl := a.viewLines()
	if a.cursor < 0 || a.cursor >= len(vl) {
		return
	}
	f, ok := a.visibleFieldAt(fi)
	if !ok {
		return
	}
	v := vl[a.cursor].Get(f)
	if v == "" {
		a.yankMsg = fmt.Sprintf("字段 %s 为空,未复制", f) // fview fieldYank 同款:空值不进剪贴板防误导
		return
	}
	if err := copyToClipboard(v); err != nil {
		a.yankMsg = "复制失败: " + err.Error()
		return
	}
	a.yankMsg = fmt.Sprintf("已复制字段 %s=%s", f, v)
}

func (a *App) yankLines(start, end int) {
	if start > end {
		start, end = end, start
	}
	var buf strings.Builder
	vl := a.viewLines()
	for i := start; i <= end && i < len(vl); i++ {
		buf.WriteString(vl[i].Raw.Text)
		buf.WriteByte('\n')
	}
	if err := copyToClipboard(buf.String()); err != nil {
		a.yankMsg = fmt.Sprintf("复制失败: %v", err)
	} else {
		a.yankMsg = fmt.Sprintf("已复制 %d 行", end-start+1)
	}
	a.visualMode = false
}

// copyToClipboard 剪贴板写入,包级变量以便测试替换替身(闭合扫描每键一次
// 复制动作,不替换会覆盖真实剪贴板;生产行为不变,调用点照旧)。
var copyToClipboard = func(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		if p, _ := exec.LookPath("wl-copy"); p != "" {
			cmd = exec.Command("wl-copy")
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		}
	default:
		cmd = exec.Command("pbcopy")
	}
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clipboard command %s: %w", cmd.Path, err)
	}
	return nil
}

func (a *App) ApplySession(s *SessionState) {
	if s.SearchQuery != "" {
		a.searchInput = s.SearchQuery
		a.searchCursor = len([]rune(s.SearchQuery))
	}
	if s.LevelFilter != "" {
		a.levelFilter = s.LevelFilter
	}
	if len(s.HiddenFields) > 0 {
		a.hides = s.HiddenFields
	}
	a.showLineNum = s.ShowLineNum
	a.recomputeView()
	a.recountLevels()
}
