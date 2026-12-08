//go:generate go run ./keymapdoc

package tui

import "strings"

// 本文件是键位表单一事实源(keymap-registry):键 → 动作说明 → 生效界面 → 展示层级,
// 只有这里一份;底部提示条、帮助弹窗、README 的 TUI 键位表与界面文字里的键帽
// 全部从这张表生成,代码里不再有手写的键位清单。
// 触发键写法:单个可见 ASCII 字符写自身;特殊键用 space / ctrl+字母 / esc / enter /
// tab / shift+tab / backspace / delete / up / down / left / right / home / end /
// pgup / pgdown;多键序列写展示形式(zt zz zb yy);模式键用下面三个常量。
// ctrl+i、ctrl+m 在 Bubble Tea 里就是 Tab 与 Enter,不登记。

// Tier 键位层级:决定这个键出现在哪里。
type Tier uint8

const (
	TierCore   Tier = iota // 提示条 + 帮助 + README
	TierAdv                // 帮助 + README
	TierHidden             // 都不展示,只为"表 == 实际生效的键"而登记(别名、输入框编辑键、刻意无动作)
)

// 模式键:一类字符的占位写法,闭合扫描按对应字符集展开比对。
const (
	keyPatternAny    = "<任意字符>" // 可见 ASCII + 空格,打字就是输入
	keyPatternDigit  = "<数字>"   // 0-9,数字前缀 / 数字输入
	keyPatternAnyKey = "<任意键>"  // 全部键,帮助弹窗任意键关闭
)

// Ctx 键位上下文 = 提示条的一种状态(判定顺序见 keyContext)。
type Ctx uint8

const (
	CtxMain         Ctx = iota // 主界面·常态(含字段栏导航、z/y 序列、数字前缀)
	CtxMarkList                // 标记列表浮层(非模态,只登记浮层自己的键)
	CtxStats                   // 统计面板(非模态)
	CtxCtxInput                // 上下文混入的数字输入
	CtxVisual                  // 可视选择(字符 / 行)
	CtxDetail                  // 行详情
	CtxExport                  // 导出
	CtxPanel                   // 字段显示设置
	CtxSearch                  // 搜索弹窗·搜索分区
	CtxWords                   // 搜索弹窗·高亮 / 隐藏分区
	CtxSearchHist              // 搜索弹窗·历史列表
	CtxTimePreset              // 搜索弹窗·时间快捷片
	CtxHelp                    // 帮助弹窗
	CtxPickLocal               // 源选择器·本地
	CtxPickSSHHost             // 源选择器·SSH 主机列表
	CtxPickSSHInput            // 源选择器·SSH 新增主机
	CtxPickSSHDir              // 源选择器·SSH 远程目录
	CtxPickK8sCtx              // 源选择器·K8s context
	CtxPickK8sNS               // 源选择器·K8s 命名空间
	CtxPickK8sRes              // 源选择器·K8s 资源
	CtxPickFRPList             // 源选择器·FRP 连接列表
	CtxPickFRPType             // 源选择器·FRP 表单·选类型(第一步)
	CtxPickFRPForm             // 源选择器·FRP 表单·填表单(其后各步)
	CtxPickFRPDir              // 源选择器·FRP 远程目录
	CtxEncPopup                // 选择字符集
	CtxEncConfirm              // 切换字符集确认
	CtxSSHPw                   // SSH 密码框

	ctxCount // 界面总数(哨兵,遍历与测试用;Ctx 类型使 c < ctxCount 可直接比较)
)

// String 界面的中文名:错误消息、README 分节与帮助"弹窗内"清单都用它。
func (c Ctx) String() string {
	switch c {
	case CtxMain:
		return "主界面"
	case CtxMarkList:
		return "标记列表"
	case CtxStats:
		return "统计面板"
	case CtxCtxInput:
		return "上下文混入数字输入"
	case CtxVisual:
		return "可视选择"
	case CtxDetail:
		return "行详情"
	case CtxExport:
		return "导出"
	case CtxPanel:
		return "字段显示设置"
	case CtxSearch:
		return "搜索弹窗·搜索分区"
	case CtxWords:
		return "搜索弹窗·高亮 / 隐藏分区"
	case CtxSearchHist:
		return "搜索弹窗·历史列表"
	case CtxTimePreset:
		return "搜索弹窗·时间快捷片"
	case CtxHelp:
		return "帮助弹窗"
	case CtxPickLocal:
		return "源选择器·本地"
	case CtxPickSSHHost:
		return "源选择器·SSH 主机列表"
	case CtxPickSSHInput:
		return "源选择器·SSH 新增主机"
	case CtxPickSSHDir:
		return "源选择器·SSH 远程目录"
	case CtxPickK8sCtx:
		return "源选择器·K8s context"
	case CtxPickK8sNS:
		return "源选择器·K8s 命名空间"
	case CtxPickK8sRes:
		return "源选择器·K8s 资源"
	case CtxPickFRPList:
		return "源选择器·FRP 连接列表"
	case CtxPickFRPType:
		return "源选择器·FRP 表单·选类型"
	case CtxPickFRPForm:
		return "源选择器·FRP 表单·填表单"
	case CtxPickFRPDir:
		return "源选择器·FRP 远程目录"
	case CtxEncPopup:
		return "选择字符集"
	case CtxEncConfirm:
		return "切换字符集确认"
	case CtxSSHPw:
		return "SSH 密码框"
	}
	return "未知界面"
}

// Binding 一条键位 = 帮助里的一行。
type Binding struct {
	Keys   []string // 触发键,tea.KeyMsg.String() 写法;别名一并列全
	Show   string   // 展示用键帽;空则由 Keys 生成(↓ ← →、C-x、Esc 等缩写在此统一)
	Desc   string   // 一句话说明,提示条用,尽量短
	Long   string   // 帮助弹窗里的补充说明(缩进一行、暗色);空则只有 Desc
	Group  string   // 帮助弹窗分组(主界面用);其他上下文留空
	Action string   // 稳定的动作名,测试与文档引用(本期只做标识,不参与分发)
	Tier   Tier     // 层级:核心 / 进阶 / 隐藏
}

// keymap 键位表正本:每个上下文一条有序切片,顺序即提示条与帮助的显示顺序。
// 各层通用约定:移动键 C-j/C-k 与方向键同效;Esc 层级回退 / 清词 / 关闭;
// 有输入框的层登记隐藏的 <任意字符>("输入")与"输入框编辑"(该层核心已占用的
// 编辑键从中剔除,避免触发键重复)。
var keymap = map[Ctx][]Binding{
	CtxMain: {
		// —— 核心:提示条 6 项(顺序即提示条顺序)——
		{Keys: []string{"/", "f"}, Show: "/", Desc: "搜索", Long: "自动带入光标处的词或选区", Tier: TierCore, Group: "搜索与过滤"},
		{Keys: []string{"o", "q"}, Show: "o", Desc: "切换源", Long: "选择器内再按 q 关闭", Tier: TierCore, Group: "源与面板"},
		// Group 只被进阶键消费(核心条目固定进"常用"组不看 Group);这里不填,
		// 填了也不会进帮助分组,只会误导读者以为有条目按组展示
		{Keys: []string{"E", "W", "I", "D", "A"}, Desc: "级别过滤", Long: "E 仅 ERROR · W +WARN · I INFO 及以上 · D 全部 · A 取消", Tier: TierCore},
		{Keys: []string{"d"}, Desc: "行详情", Tier: TierCore, Group: "源与面板"},
		{Keys: []string{"s"}, Desc: "导出", Tier: TierCore, Group: "源与面板"},
		{Keys: []string{"?"}, Desc: "帮助", Tier: TierCore, Group: "源与面板"},
		// —— 进阶:按帮助分组排列 ——
		{Keys: []string{"j", "down"}, Desc: "下移", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"k", "up"}, Desc: "上移", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"h", "l"}, Desc: "左移 / 右移", Long: "字段栏内按栏移动;行首再按 h 跳入字段栏", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"w", "b", "e"}, Desc: "按词移动", Long: "w 下一词首 · b 上一词首 · e 词尾", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"0", "^", "$"}, Desc: "行首 / 首个非空白 / 行尾", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"g", "G"}, Desc: "顶部 / 底部", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"ctrl+u", "ctrl+d"}, Desc: "上半页 / 下半页", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"ctrl+b", "ctrl+f", "pgup", "pgdown"}, Show: "C-b/C-f", Desc: "上翻页 / 下翻页", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"H", "M", "L"}, Desc: "屏顶 / 屏中 / 屏底", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"zt", "zz", "zb"}, Desc: "当前行置顶 / 居中 / 置底", Tier: TierAdv, Group: "导航"},
		{Keys: []string{keyPatternDigit}, Show: "数字+移动键", Desc: "重复移动", Long: "3j 下移 3 行、5w、10G 到第 10 行、2C-d,上限 1000", Tier: TierAdv, Group: "导航"},
		{Keys: []string{"n", "N"}, Desc: "下一个 / 上一个匹配", Long: "搜索或高亮的命中", Tier: TierAdv, Group: "搜索与过滤"},
		{Keys: []string{"ctrl+h"}, Desc: "高亮关键词", Long: "自动带入光标处的词或选区", Tier: TierAdv, Group: "搜索与过滤"},
		{Keys: []string{"ctrl+x"}, Desc: "隐藏关键词", Long: "自动带入光标处的词或选区", Tier: TierAdv, Group: "搜索与过滤"},
		{Keys: []string{"+", "-"}, Desc: "上下文混入", Long: "+N 当前行之后、-N 之前 N 行;Enter 生效,需先有搜索或过滤", Tier: TierAdv, Group: "搜索与过滤"},
		{Keys: []string{"esc"}, Desc: "退出混入 / 关闭浮层", Long: "有混入先退混入,否则依次关闭统计、标记列表", Tier: TierAdv, Group: "搜索与过滤"},
		{Keys: []string{"v", "V"}, Desc: "字符选择 / 行选择", Tier: TierAdv, Group: "选择与复制"},
		{Keys: []string{"yy"}, Show: "yy", Desc: "复制当前行", Long: "在字段栏内复制该栏的值", Tier: TierAdv, Group: "选择与复制"},
		// 单按 y 只是进入 yy 序列不复制:README 列全部触发键会误导,拆成隐藏条目登记
		{Keys: []string{"y"}, Desc: "yy 序列首键,单独按不复制", Tier: TierHidden},
		{Keys: []string{"m", "'"}, Desc: "标记当前行 / 标记列表", Long: "列表里 C-j/C-k 选择、Enter 跳转", Tier: TierAdv, Group: "标记与工具"},
		{Keys: []string{"S"}, Desc: "统计面板", Tier: TierAdv, Group: "标记与工具"},
		{Keys: []string{"#"}, Desc: "行号开关", Tier: TierAdv, Group: "标记与工具"},
		{Keys: []string{"C"}, Desc: "清屏", Tier: TierAdv, Group: "标记与工具"},
		{Keys: []string{"P"}, Desc: "选择字符集", Long: "日志乱码时切换 GBK / GB18030", Tier: TierAdv, Group: "标记与工具"},
		{Keys: []string{"F"}, Desc: "字段显示设置", Tier: TierAdv, Group: "源与面板"},
		{Keys: []string{"ctrl+e"}, Desc: "展开 / 折叠堆栈", Tier: TierAdv, Group: "源与面板"},
		{Keys: []string{"ctrl+w"}, Desc: "自动换行开关", Tier: TierAdv, Group: "源与面板"},
		{Keys: []string{"\\"}, Desc: "收起提示条", Long: "收起后按 \\ 再显示", Tier: TierAdv, Group: "源与面板"},
		// —— 隐藏:刻意无动作的键(D6),只为闭合登记 ——
		{Keys: []string{"ctrl+j", "ctrl+k"}, Desc: "仅标记列表打开时生效", Action: "noop", Tier: TierHidden},
		{Keys: []string{"enter"}, Desc: "仅标记列表打开时跳转", Action: "noop", Tier: TierHidden},
	},
	CtxMarkList: {
		// 非模态浮层:只登记浮层自己的键,主界面键仍然生效(提示条先浮层后主界面)
		{Keys: []string{"enter"}, Desc: "跳到选中标记", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k"}, Desc: "选择标记", Tier: TierCore},
		{Keys: []string{"m"}, Desc: "标记 / 取消标记", Tier: TierCore},
		{Keys: []string{"esc", "'"}, Show: "Esc", Desc: "关闭列表", Tier: TierCore},
	},
	CtxStats: {
		{Keys: []string{"S", "esc"}, Desc: "关闭统计", Tier: TierCore},
	},
	CtxCtxInput: {
		// 混入数字输入:字母被忽略,数字输入由 <数字> 声明
		{Keys: []string{"enter"}, Desc: "生效", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "取消", Tier: TierCore},
		{Keys: []string{keyPatternDigit}, Show: "数字", Desc: "行数,默认 5,上限 1000", Tier: TierCore},
		{Keys: []string{"+", "-"}, Desc: "再按一次关闭混入", Tier: TierAdv},
		{Keys: []string{"backspace"}, Desc: "删一位", Tier: TierAdv},
	},
	CtxVisual: {
		{Keys: []string{"j", "k", "down", "up"}, Show: "j/k", Desc: "移动选区", Long: "可加数字", Tier: TierCore},
		{Keys: []string{"y", "yy"}, Show: "y", Desc: "复制选中", Long: "字符选择复制所选文字,行选择复制整行", Tier: TierCore},
		{Keys: []string{"esc", "v", "V"}, Show: "Esc", Desc: "退出选择", Tier: TierCore},
		{Keys: []string{"g", "G"}, Desc: "顶部 / 底部", Tier: TierAdv},
		{Keys: []string{"h", "l", "w", "b", "e"}, Desc: "按字符 / 词移动", Tier: TierAdv},
		{Keys: []string{"0", "^", "$"}, Desc: "行首 / 首个非空白 / 行尾", Tier: TierAdv},
		{Keys: []string{"/", "f", "ctrl+h", "ctrl+x"}, Show: "/ C-h C-x", Desc: "带着选区去搜索 / 高亮 / 隐藏", Tier: TierAdv},
		// 数字在分派到可视选择之前已被 count 前缀吃掉(handleNormalKeys 数字分支)
		{Keys: []string{keyPatternDigit}, Desc: "数字前缀", Tier: TierHidden},
	},
	CtxDetail: {
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "上下换行", Tier: TierCore},
		{Keys: []string{"y"}, Desc: "复制该行", Tier: TierCore},
		{Keys: []string{"esc", "d", "enter", "q"}, Show: "Esc/d", Desc: "关闭", Tier: TierCore},
	},
	CtxExport: {
		{Keys: []string{"ctrl+k", "up", "ctrl+j", "down"}, Show: "C-k/↑ C-j/↓", Desc: "移动", Tier: TierCore},
		{Keys: []string{"left", "h", "right", "l"}, Show: "←/h →/l", Desc: "切换选项", Tier: TierCore},
		{Keys: []string{"enter"}, Desc: "导出", Tier: TierCore},
		{Keys: []string{"esc", "q"}, Show: "Esc/q", Desc: "关闭", Tier: TierCore},
	},
	CtxPanel: {
		{Keys: []string{"ctrl+k", "up", "ctrl+j", "down"}, Show: "C-k/↑ C-j/↓", Desc: "移动", Tier: TierCore},
		{Keys: []string{"space", "enter"}, Show: "Space/Enter", Desc: "切换显示", Tier: TierCore},
		{Keys: []string{"esc", "q"}, Show: "Esc/q", Desc: "关闭", Tier: TierCore},
	},
	CtxSearch: {
		// 搜索分区:C-j/C-k、C-d 只在高亮/隐藏分区有效,这里登记为隐藏(D6)
		{Keys: []string{"enter"}, Desc: "确认", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换分区", Tier: TierCore},
		{Keys: []string{"ctrl+r"}, Desc: "历史", Tier: TierCore},
		{Keys: []string{"ctrl+t"}, Desc: "时间片", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "取消", Tier: TierCore},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Show: "输入框编辑", Desc: "移动光标 / 行首行尾 / 清空 / 删字符", Tier: TierAdv},
		{Keys: []string{"space"}, Desc: "空格并立即生效", Tier: TierAdv},
		{Keys: []string{"ctrl+j", "ctrl+k"}, Desc: "仅高亮/隐藏分区生效", Action: "noop", Tier: TierHidden},
		{Keys: []string{"ctrl+d"}, Desc: "仅高亮/隐藏分区生效", Action: "noop", Tier: TierHidden},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
	},
	CtxWords: {
		// 高亮 / 隐藏分区:C-t 只在搜索分区有效,这里登记为隐藏(D6)
		{Keys: []string{"enter"}, Desc: "确认", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换分区", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k"}, Show: "C-j/C-k", Desc: "词表上下", Tier: TierCore},
		{Keys: []string{"ctrl+d"}, Desc: "删词", Tier: TierCore},
		{Keys: []string{"ctrl+r"}, Desc: "历史", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "取消", Tier: TierCore},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Show: "输入框编辑", Desc: "移动光标 / 行首行尾 / 清空 / 删字符", Tier: TierAdv},
		{Keys: []string{"space"}, Desc: "输入空格", Tier: TierAdv},
		{Keys: []string{"ctrl+t"}, Desc: "仅搜索分区生效", Action: "noop", Tier: TierHidden},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
	},
	CtxSearchHist: {
		// 历史列表:字符与 Tab 等未识别键会关列表转发回分区输入框,自身无输入框;
		// j/k、C-r、C-d 刻意无动作(D6)
		{Keys: []string{"up", "down", "ctrl+j", "ctrl+k"}, Show: "↑/↓", Desc: "选择", Tier: TierCore},
		{Keys: []string{"enter"}, Desc: "填入", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "关闭列表", Tier: TierCore},
		{Keys: []string{"j", "k"}, Desc: "导航统一 C-j/C-k,裸键退役", Action: "noop", Tier: TierHidden},
		{Keys: []string{"ctrl+r"}, Desc: "列表内再按无操作", Action: "noop", Tier: TierHidden},
		{Keys: []string{"ctrl+d"}, Desc: "历史态不删词", Action: "noop", Tier: TierHidden},
		// 其余键(字符/Tab 等)关列表转发回分区输入框,是执行了动作的路径
		{Keys: []string{keyPatternAnyKey}, Desc: "关列表并回到输入框", Tier: TierHidden},
	},
	CtxTimePreset: {
		// 时间快捷片:j/k、C-t 刻意无动作(D6)
		{Keys: []string{"up", "down", "ctrl+j", "ctrl+k"}, Show: "↑/↓", Desc: "选择", Tier: TierCore},
		{Keys: []string{"enter"}, Desc: "插入", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "关闭列表", Tier: TierCore},
		{Keys: []string{"j", "k"}, Desc: "导航统一 C-j/C-k,裸键退役", Action: "noop", Tier: TierHidden},
		{Keys: []string{"ctrl+t"}, Desc: "列表内再按无操作", Action: "noop", Tier: TierHidden},
		// 其余键(字符/Tab 等)关列表转发回搜索分区输入框,是执行了动作的路径
		{Keys: []string{keyPatternAnyKey}, Desc: "关列表并回到输入框", Tier: TierHidden},
	},
	CtxHelp: {
		// 帮助开着时无并行操作,任意键即关(keybind-unify-r2 A8)
		{Keys: []string{keyPatternAnyKey}, Show: "任意键", Desc: "关闭", Tier: TierCore},
	},
	CtxPickLocal: {
		// 本地层:Enter 打开候选;过滤框输入存在的路径时同一 Enter 直达(见 Long)。
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc:fitHelpItems 从第一个
		// 放不下的项起截断,80 列下 Tab/移动/Esc 必须保住,进阶特有键排在后面让位
		{Keys: []string{"enter"}, Desc: "打开", Long: "过滤框输入 / 开头的路径后按 Enter 直达", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"backspace"}, Desc: "删词/上级", Tier: TierCore},
		{Keys: []string{"ctrl+h"}, Desc: "上级", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "清词/关闭", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		// Backspace 已由核心"删词/上级"占用,编辑条目不再重复登记
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickSSHHost: {
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "连接", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"ctrl+a"}, Desc: "新增主机", Tier: TierCore},
		{Keys: []string{"ctrl+d"}, Desc: "删除", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "清词/关闭", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		// C-a 已由核心"新增主机"占用,编辑条目不再重复登记
		{Keys: []string{"left", "right", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickSSHInput: {
		// SSH 新增主机表单:q 是正常输入不关选择器,过滤词/打字全进主机输入框。
		// 表单态下方仍渲染主机候选列表,移动键只改高亮(Enter 保存的是输入框内容)
		{Keys: []string{"enter"}, Desc: "保存", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动候选高亮", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "取消", Tier: TierCore},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickSSHDir: {
		// SSH 远程目录:Enter 打开目录项;过滤框以 / 开头时同一 Enter 路径直达。
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "打开", Long: "过滤框输入 / 开头的路径后按 Enter 直达", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"backspace"}, Desc: "删词/上级", Tier: TierCore},
		{Keys: []string{"ctrl+h"}, Desc: "上级", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "返回", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		// Backspace 已由核心"删词/上级"占用,编辑条目不再重复登记
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickK8sCtx: {
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "切换", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"ctrl+n"}, Desc: "到命名空间层", Long: "到命名空间层(需已选 context)", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "清词/关闭", Tier: TierCore},
		// ctx 层 C-c 只清词(与 Esc 第一步相同),登记为隐藏(A.6)
		{Keys: []string{"ctrl+c"}, Desc: "清词", Tier: TierHidden},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickK8sNS: {
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "选择并进资源层", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"ctrl+c", "ctrl+n"}, Show: "C-c/C-n", Desc: "跳到 ctx/ns 层", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "返回", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickK8sRes: {
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "打开", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"space"}, Desc: "勾选", Long: "可多选", Tier: TierCore},
		{Keys: []string{"ctrl+c", "ctrl+n"}, Show: "C-c/C-n", Desc: "跳到 ctx/ns 层", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "返回", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickFRPList: {
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "连接", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"ctrl+a"}, Desc: "新增", Tier: TierCore},
		{Keys: []string{"ctrl+e"}, Desc: "编辑", Tier: TierCore},
		{Keys: []string{"ctrl+d"}, Desc: "删除", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "关闭", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		// C-a/C-e/C-d 已由核心占用,编辑条目不再重复登记
		{Keys: []string{"left", "right", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickFRPType: {
		// FRP 表单第一步选类型:候选列表 + 输入行;q 是正常输入不关选择器。
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "下一步", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"up", "down", "ctrl+j", "ctrl+k"}, Show: "↑/↓", Desc: "选类型", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "回退一步", Tier: TierCore},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickFRPForm: {
		// FRP 表单其后各步:纯输入框,Enter 即提交;C-u 核心占用,编辑条目剔除。
		// 本步不渲染候选列表、无移动键(up/down/C-j/C-k 不生效,表里也无登记)。
		// 核心键顺序统一 Enter → Tab → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "下一步/提交", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+u"}, Desc: "清空", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "回退一步", Tier: TierCore},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxPickFRPDir: {
		// FRP 远程目录:Enter 打开目录项;过滤框以 / 开头时同一 Enter 路径直达。
		// 核心键顺序统一 Enter → Tab → 移动 → 特有键 → Esc(见 CtxPickLocal 注释)
		{Keys: []string{"enter"}, Desc: "打开", Long: "过滤框输入 / 开头的路径后按 Enter 直达", Tier: TierCore},
		{Keys: []string{"tab", "shift+tab"}, Show: "Tab", Desc: "切换类别", Tier: TierCore},
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"backspace"}, Desc: "删词/上级", Tier: TierCore},
		{Keys: []string{"ctrl+h"}, Desc: "上级", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "返回", Tier: TierCore},
		{Keys: []string{"q"}, Desc: "关闭", Tier: TierAdv},
		{Keys: []string{"ctrl+c"}, Show: "C-c", Desc: "关闭", Tier: TierAdv},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
		// Backspace 已由核心"删词/上级"占用,编辑条目不再重复登记
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
	},
	CtxEncPopup: {
		{Keys: []string{"ctrl+j", "ctrl+k", "down", "up"}, Show: "C-j/C-k", Desc: "移动", Tier: TierCore},
		{Keys: []string{"enter"}, Desc: "应用", Tier: TierCore},
		{Keys: []string{"esc", "q"}, Show: "Esc/q", Desc: "关闭", Tier: TierCore},
	},
	CtxEncConfirm: {
		// 大存量切换确认:y/Enter 继续,n/Esc/q 取消
		{Keys: []string{"y", "Y", "enter"}, Show: "y/Enter", Desc: "继续", Tier: TierCore},
		{Keys: []string{"n", "N", "esc", "q"}, Show: "n/Esc", Desc: "取消", Tier: TierCore},
	},
	CtxSSHPw: {
		{Keys: []string{"enter"}, Desc: "重连", Tier: TierCore},
		{Keys: []string{"esc"}, Desc: "取消", Tier: TierCore},
		{Keys: []string{"left", "right", "ctrl+a", "ctrl+e", "ctrl+u", "backspace", "delete", "home", "end"}, Desc: "编辑输入", Tier: TierHidden},
		{Keys: []string{keyPatternAny}, Desc: "输入", Tier: TierHidden},
	},
}

// globalBindings 对所有非选择器界面生效的键——Update 在分发前就拦截 C-c 退出。
// 提示条从不显示它;帮助里只出现一次;README 单列"全局"一节。
func globalBindings() []Binding {
	return []Binding{
		{Keys: []string{"ctrl+c"}, Desc: "退出", Long: "选择器内非 K8s 页为关闭选择器,不退出程序", Tier: TierAdv, Group: "源与面板"},
	}
}

// isPickerCtx 源选择器各层:选择器内的 C-c 归各层自己登记(直达/关闭语义不同),
// 不并全局键。
func isPickerCtx(c Ctx) bool {
	return c >= CtxPickLocal && c <= CtxPickFRPDir
}

// bindings 该界面的键位表(有序切片);非选择器界面末尾并全局键。
// 每次返回拷贝,避免调用方追加污染表正本。
func bindings(c Ctx) []Binding {
	global := globalBindings()
	if isPickerCtx(c) {
		global = nil
	}
	bs := make([]Binding, 0, len(keymap[c])+len(global))
	bs = append(bs, keymap[c]...)
	return append(bs, global...)
}

// keycapName 单个触发键的展示缩写:ctrl+x → C-x,方向键 → 箭头,特殊键 → 首字母
// 大写或惯用名;单字符、多键序列与模式键原样。
func keycapName(k string) string {
	switch k {
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "esc":
		return "Esc"
	case "enter":
		return "Enter"
	case "tab":
		return "Tab"
	case "shift+tab":
		return "S-Tab"
	case "space":
		return "Space"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Delete"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "pgup":
		return "PgUp"
	case "pgdown":
		return "PgDn"
	}
	if strings.HasPrefix(k, "ctrl+") && len(k) == len("ctrl+x") {
		return "C-" + k[len(k)-1:] // ctrl 字母保持小写:C-j、C-k
	}
	return k
}

// keyLabel 绑定的展示键帽:Show 非空取 Show,否则把 Keys 逐个缩写后用 / 连接。
func keyLabel(b Binding) string {
	if b.Show != "" {
		return b.Show
	}
	parts := make([]string, 0, len(b.Keys))
	for _, k := range b.Keys {
		parts = append(parts, keycapName(k))
	}
	return strings.Join(parts, "/")
}

// keycapOf 界面文字里引用的键帽:表内触发键为 key 的那条绑定的键帽;
// 表里没有时返回带 ? 标记的占位符,测试据此报警(说明文案与表漂移了)。
func keycapOf(c Ctx, key string) string {
	for _, b := range bindings(c) {
		for _, k := range b.Keys {
			if k == key {
				return keyLabel(b)
			}
		}
	}
	return "?" + key
}

// hasPatternKey 触发键里是否含模式记号(<任意字符>/<数字>/<任意键>)。
func hasPatternKey(keys []string) bool {
	for _, k := range keys {
		switch k {
		case keyPatternAny, keyPatternDigit, keyPatternAnyKey:
			return true
		}
	}
	return false
}

// KeymapMarkdown 生成 README"TUI 全量键位表"折叠块的内容:
// "#### 全局"一节(全局键)+ 按常量顺序每个界面一节;每节一张两列表,
// 只列核心与进阶(TierHidden 不列——隐藏条目是闭合登记,不是用户按键)。
// 键位列 = 该绑定全部触发键逐个经 keycapName 缩写、单独加反引号、用 · 连接
// (不用提示条的紧凑 Show:README 要的是全量,多键序列如 zt 原样);
// 功能列取 Desc。全局键只在"全局"一节出现一次,各界面节取 keymap[c]
// 本层登记的键,不并 bindings(c) 尾部的全局键(与帮助"只出现一次"同口径)。
// 例外:模式键条目的按键列直接渲染 Show(如"数字+移动键"),
// 内部记号不给读者看。keymapdoc 生成器与同步守卫测试共用本函数,
// 它是 README 键位表的单一事实源。
func KeymapMarkdown() string {
	var sb strings.Builder
	// section 写出一节:标题 + 两列表;表尾自带换行,节间空行由调用侧补
	section := func(title string, bs []Binding) {
		sb.WriteString("#### " + title + "\n\n")
		sb.WriteString("| 按键 | 功能 |\n")
		sb.WriteString("|---|---|\n")
		for _, b := range bs {
			if b.Tier == TierHidden {
				continue
			}
			// 模式键条目(<数字>/<任意字符>/<任意键>)是比对用内部记号,
			// 按键列渲染它的 Show(如"数字+移动键"),不给读者露记号
			if hasPatternKey(b.Keys) {
				sb.WriteString("| " + b.Show + " | " + b.Desc + " |\n")
				continue
			}
			keys := make([]string, 0, len(b.Keys))
			for _, k := range b.Keys {
				keys = append(keys, "`"+keycapName(k)+"`")
			}
			sb.WriteString("| " + strings.Join(keys, " · ") + " | " + b.Desc + " |\n")
		}
	}
	section("全局", globalBindings())
	for c := Ctx(0); c < ctxCount; c++ {
		sb.WriteString("\n") // 节与节之间留一个空行
		// 界面节只取本层登记的键;全局键已单列"全局"一节,不再逐节重复
		// (bindings(c) 会在非选择器层尾部并全局键,这里不用它)
		section(c.String(), keymap[c])
	}
	return strings.TrimRight(sb.String(), "\n")
}

// keyContext 按 Update 的分发优先级判定当前界面(app.go KeyMsg 分支的同一顺序),
// 保证提示条说的就是按键实际去的地方:帮助 → 编码确认 → 编码选择 → 密码框 →
// 行详情 → 导出 → 搜索(先历史/时间片,再按分区)→ 源选择器(tab × 层级 × 输入态,
// FRP 表单按是否第一步)→ 字段面板 → 混入数字输入 → 可视选择 → 标记列表 →
// 统计面板 → 主界面。
func (a *App) keyContext() Ctx {
	switch {
	case a.helpMode:
		return CtxHelp
	case a.encConfirming:
		return CtxEncConfirm
	case a.encPopup:
		return CtxEncPopup
	case a.sshPwMode:
		return CtxSSHPw
	case a.detailMode:
		return CtxDetail
	case a.exportMode:
		return CtxExport
	case a.searchMode:
		switch {
		case a.searchHistMode:
			return CtxSearchHist
		case a.timePresetMode:
			return CtxTimePreset
		case a.searchTab == 1 || a.searchTab == 2:
			return CtxWords
		}
		return CtxSearch
	case a.sourcePickerMode:
		switch a.sourceTab {
		case 0: // K8s:context → namespace → 资源三级浏览
			switch a.pickerK8sLevel {
			case 1:
				return CtxPickK8sNS
			case 2:
				return CtxPickK8sRes
			}
			return CtxPickK8sCtx
		case 1:
			return CtxPickLocal
		case 2: // SSH:目录浏览(已连主机)→ 新增表单 → 主机列表
			switch {
			case a.pickerSSHInputMode:
				return CtxPickSSHInput
			case a.pickerSSHHost != "":
				return CtxPickSSHDir
			}
			return CtxPickSSHHost
		case 3: // FRP:远程目录 → 表单(第一步选类型,其后填表单)→ 连接列表
			switch a.pickerFRPLevel {
			case 1:
				if a.pickerFRPStep == 0 {
					return CtxPickFRPType
				}
				return CtxPickFRPForm
			case 2:
				return CtxPickFRPDir
			}
			return CtxPickFRPList
		}
	case a.panelFocus:
		return CtxPanel
	case a.ctxInput != "":
		return CtxCtxInput
	case a.visualMode:
		return CtxVisual
	case a.markListOpen:
		return CtxMarkList
	case a.statsPanel:
		return CtxStats
	}
	return CtxMain
}
