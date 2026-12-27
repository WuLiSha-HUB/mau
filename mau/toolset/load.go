// Package toolset 把语料组（corpus/ch4/<组>/<组>.mau）装配成可驱动的运行时图：
// 工具积木映射（93 件）+ 公共十四积木（oa.* 九件 / self.* 两件 / data.box_* 两件 / log.write）+ 组加载门禁。
//
// 分层：bricks（工具执行体）← 本包（积木表 + 组装配）→ graph（图）/ runtime（帧序）。
// 门禁口径：组内引用的积木全部在本包积木表里才注册；缺件组逐条出声跳过（不静默）。
package toolset

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cathome5/mau/bricks"
	"cathome5/mau/db"
	"cathome5/mau/front"
	"cathome5/mau/fs"
	"cathome5/mau/graph"
	"cathome5/mau/runtime"
)

// Group 是一个已装配的语料组（目录名 + 图）。
type Group struct {
	// Name 组名（语料目录名，如 TextCat）
	Name string
	// Path 语料文件绝对路径
	Path string
	// Graph 运行时图（导线表序即文档序）
	Graph *graph.Graph
}

// BrickOptions 是组装配的可选依赖（配置类——nil 即按「未配置」口径回 ERR）。
type BrickOptions struct {
	// PwshPath 读配置 ps.pwsh_path（powershell7 线；nil = 未配置）
	PwshPath func() string
	// Git git 命令执行面（nil = 未注入——git 工具报 GIT_NO_SERVICE）
	Git *bricks.GitService
	// Web web 类积木的配置面（search.* / LLM 池；nil = 全部按未配置口径）
	Web bricks.WebConfig
	// WebFetch 下载服务（nil = web.fetch 报 DOWNLOAD_NO_SERVICE）
	WebFetch *bricks.WebFetchService
	// WebLogf web 类积木的日志出口（nil = 不出声）
	WebLogf func(level int, message string)
	// Browser 浏览器服务（nil = browser-* 报 BROWSER_NO_SERVICE）
	Browser *bricks.BrowserService
	// Vision 视觉识别服务（nil = vision.analyze 报 VISION_NO_SERVICE）
	Vision bricks.VisionService
	// ImageGate 图片通道可用性判定（nil = 不判定——image.inject 照常登记）
	ImageGate bricks.ImageGate
	// Ts ts 服务执行面（nil = ts-* 报 TS_NO_SERVICE）
	Ts *bricks.TsService
	// Proc 进程槽服务执行面（nil = proc-* 报 PROC_NO_SERVICE）
	Proc *bricks.ProcService
	// Config 配置面（config.bridge 的宿主依赖；nil = config-* 报 CONFIG_NO_STORE）
	Config bricks.ConfigService
	// HostCommand 宿主指令服务（catcfg.bridge 的执行底座；nil = 报 HOSTCMD_NO_SERVICE）
	HostCommand func(string) string
	// HostTarget 宿主实际运行区解析（host.restart 回执文案——受控根 mauout5 > 当前实例目录；
	// nil = 回执写「执行时解析」，不写死受控根名）
	HostTarget func() string
	// HostPreflight 重启前置检查（host.restart 登记前）——返回（cwd 持有者名单，扫描失败）；
	// 命中即拒绝登记（必失败的重启在重启前反馈）；nil = 不检查
	HostPreflight func(target string) (string, string)
	// SvcFor 按工具载荷解析猫级文件服务——载荷里的 catId 决定根表（nil / 未命中回退 svc）。
	// 文件类积木（text / file / ts / ps）执行前按本钩子取服务；非文件类积木忽略。
	SvcFor func(argsJSON string) *fs.Service
	// Log 结构化日志出口（log.write 的执行面；nil = 走未接线失败侧）
	Log func(level int, message, category string)
	// Cs cs 桥执行面（csharp.bridge 的宿主依赖；nil = 报 CSHARP_NO_BRIDGE）
	Cs *bricks.CsService
	// DB 条目库服务（db-* / dbAdmin-* 八件的执行面；nil = 报 DB_NO_SERVICE）
	DB *db.Service
	// LLM 一次性 LLM 请求服务（llm.simple_* 三件的执行面；nil = 报 LLM_NO_SERVICE）
	LLM *bricks.LLMSimpleService
	// LLMStream LLM 流式执行面（llm.stream 五件的执行面；nil = 启动走失败侧）
	LLMStream bricks.LLMStreamRuntime
	// Py py 执行服务（py-* 三件的执行面；nil = 报 PY_NO_SERVICE）
	Py *bricks.PyService
	// Go go 工具链执行面（go-* 十件的执行面；nil = 报 GO_NO_SERVICE）
	Go *bricks.GoService
	// Mau Mau 工具链执行面（mau-* 四件的执行面；nil = 报 MAU_NO_SERVICE）
	Mau *bricks.MauService
	// Group 群组服务面（GroupCat 九件的执行面；nil = 报 GROUP_NO_SERVICE）
	Group bricks.GroupService
	// Werewolf 狼人杀本体对接面（WwCat 四件的执行面；nil = 报 WW_NO_SERVICE）
	Werewolf bricks.WerewolfService
}

// BuildBrickSet 构造积木表——119 件积木 = 工具 105（text 7 / file 9 / ps 1 / git 6 / http 3 / web 4 / browser 6 / vision 2 / ts 5 / proc 4 / config 2 / cs 1 / db 8 / llm 8 / py 3 / go 10 / mau 4 / temp 2 / host 3 / probe 3 / group 9 / sh 1 / werewolf 4）+ 公共十四积木。
//
// 工具积木名与语料一致（text.read / file.tree / ps.exec …），参数是语料求值后的字符串切片：
// 单动作积木取 args[0]（整包工具参数 JSON）；公共积木按各自签名取参。
func BuildBrickSet(svc *fs.Service, oa *runtime.OA, db *runtime.DataBox, opts BrickOptions) graph.BrickSet {
	// 猫级文件服务解析——载荷 catId 命中即用该猫根表；未命中回退全局 svc（单猫形态 / 旧载荷无 catId）。
	svcOf := func(argsJSON string) *fs.Service {
		if opts.SvcFor != nil {
			if catSvc := opts.SvcFor(argsJSON); catSvc != nil {
				return catSvc
			}
		}
		return svc
	}
	// 运行模式标记——host.restart 的闸门数据源（本宿主恒常驻交互形态；无常驻主循环的形态不调用）
	bricks.SetInteractiveRunMode(db)
	// 积木侧日志出口——category 固定 LLM（对齐 C# LogStore.Add("LLM", …) 的模块名口径）
	llmLog := func(level int, message string) {
		if opts.Log != nil {
			opts.Log(level, message, "LLM")
		}
	}
	set := graph.BrickSet{
		// ── OA 公共积木（语料每组必用）──
		"oa.is_open": func(args []string) (string, bool) {
			return bricks.OaIsOpen(oa, argAt(args, 0), argAt(args, 1))
		},
		"oa.claim_next_simple": func(args []string) (string, bool) {
			return bricks.OaClaimNextSimple(oa, runtime.CurrentFlowID, argAt(args, 0), argAt(args, 1))
		},
		"oa.get_str": func(args []string) (string, bool) {
			return bricks.OaGetStr(oa, argAt(args, 0), argAt(args, 1))
		},
		"oa.complete_str": func(args []string) (string, bool) {
			return bricks.OaCompleteStr(oa, runtime.CurrentFlowID, argAt(args, 0), argAt(args, 1))
		},
		// ── OA 增量面（无组引用件五件——P4 余量；语义与 C# Bricks/OA 五件逐字对齐）──
		"oa.post": func(args []string) (string, bool) {
			return bricks.OaPost(oa, runtime.CurrentFlowID, argAt(args, 0), argAt(args, 1), argAt(args, 2))
		},
		"oa.set_str": func(args []string) (string, bool) {
			return bricks.OaSetStr(oa, runtime.CurrentFlowID, argAt(args, 0), argAt(args, 1), argAt(args, 2))
		},
		"oa.is_closed": func(args []string) (string, bool) {
			return bricks.OaIsClosed(oa, argAt(args, 0))
		},
		"oa.is_done": func(args []string) (string, bool) {
			return bricks.OaIsDone(oa, argAt(args, 0))
		},
		"oa.get_result_str": func(args []string) (string, bool) {
			return bricks.OaGetResultStr(oa, argAt(args, 0))
		},
		// ── DATA / SELF / LOG 增量面（无组引用件四件——P4 余量；对齐 C# Bricks/DATA·SELF·LOG）──
		"data.box_set_str": func(args []string) (string, bool) {
			return bricks.DataBoxSetStr(db, argAt(args, 0), argAt(args, 1), argAt(args, 2))
		},
		"data.box_get_str": func(args []string) (string, bool) {
			return bricks.DataBoxGetStr(db, argAt(args, 0), argAt(args, 1))
		},
		"self.desc.add": func(args []string) (string, bool) {
			return bricks.SelfDescAdd(db, runtime.CurrentFlowID, args...)
		},
		"log.write": func(args []string) (string, bool) {
			return bricks.LogWrite(opts.Log, argAt(args, 0), argAt(args, 1), argAt(args, 2))
		},
		"self.desc": func(args []string) (string, bool) {
			return bricks.SelfDesc(db, runtime.CurrentFlowID, args...)
		},
		// ── HOST（Majordomo 五条认领线——重启登记 / 管理指令 / 全猫统计）──
		// 特权面由工具定义积木组级 privileged 声明承担；host.restart 只落盒不执行（进程动作归宿主闸门）
		"host.restart": func(args []string) (string, bool) {
			return bricks.HostRestart(db, argAt(args, 0), argAt(args, 1), opts.HostTarget, opts.HostPreflight)
		},
		"host.command": func(args []string) (string, bool) {
			return bricks.HostCommand(opts.HostCommand, argAt(args, 0))
		},
		"host.catinfo": func(args []string) (string, bool) {
			return bricks.HostCatInfo(opts.HostCommand, argAt(args, 0))
		},
		// ── TEMP（TempToolCat 两件——临时工具注册表生产空表；Key 分发 str→str，异常回收 ERR|TEMP_EXEC）──
		"temp.exec": func(args []string) (string, bool) {
			return bricks.TempExec(bricks.DefaultTempRegistry, argAt(args, 0))
		},
		"temp.keys": func(args []string) (string, bool) {
			return bricks.TempKeys(bricks.DefaultTempRegistry)
		},
		// ── Config（ConfigCat 六条认领线——配置自改 + 每猫配置读写）──
		"config.bridge": func(args []string) (string, bool) {
			return bricks.ConfigBridge(opts.Config, argAt(args, 0), argAt(args, 1))
		},
		"catcfg.bridge": func(args []string) (string, bool) {
			return bricks.CatCfgBridge(opts.HostCommand, argAt(args, 0), argAt(args, 1))
		},
		// ── CSHARP（CsCat 13 条认领线共用——method / args 原样透传桥，语义归服务层）──
		"csharp.bridge": func(args []string) (string, bool) {
			return bricks.CSharpBridge(opts.Cs, argAt(args, 0), argAt(args, 1))
		},
		// ── DB（DbCat 三件 + DbAdmin 五件——授权判定与落盘归服务层）──
		"db.put": func(args []string) (string, bool) {
			return bricks.DbPut(opts.DB, argAt(args, 0))
		},
		"db.search": func(args []string) (string, bool) {
			return bricks.DbSearch(opts.DB, argAt(args, 0))
		},
		"db.get": func(args []string) (string, bool) {
			return bricks.DbGet(opts.DB, argAt(args, 0))
		},
		"dbAdmin.libs": func(args []string) (string, bool) {
			return bricks.DbAdminLibs(opts.DB, argAt(args, 0))
		},
		"dbAdmin.stats": func(args []string) (string, bool) {
			return bricks.DbAdminStats(opts.DB, argAt(args, 0))
		},
		"dbAdmin.update": func(args []string) (string, bool) {
			return bricks.DbAdminUpdate(opts.DB, argAt(args, 0))
		},
		"dbAdmin.delete": func(args []string) (string, bool) {
			return bricks.DbAdminDelete(opts.DB, argAt(args, 0))
		},
		"dbAdmin.reindex": func(args []string) (string, bool) {
			return bricks.DbAdminReindex(opts.DB, argAt(args, 0))
		},
		// ── LLM（LLMSimpleRequest 三条认领线——一次性调用：HTTP 在服务层后台，主线程零阻塞）──
		"llm.simple_request": func(args []string) (string, bool) {
			return bricks.LLMSimpleRequest(opts.LLM, argAt(args, 0), argAt(args, 1), argAt(args, 2), argAt(args, 3), argAt(args, 4), argAt(args, 5))
		},
		"llm.simple_ready": func(args []string) (string, bool) {
			return bricks.LLMSimpleReady(opts.LLM, argAt(args, 0))
		},
		"llm.simple_read": func(args []string) (string, bool) {
			return bricks.LLMSimpleRead(opts.LLM, argAt(args, 0))
		},
		// ── LLM 流式（BRIK-LLM-002..006 五件——无组引用的流式执行面；flowId 取当前驱动上下文）──
		"llm.stream": func(args []string) (string, bool) {
			return bricks.LLMStreamStart(opts.LLMStream, db, runtime.CurrentFlowID, argAt(args, 0), argAt(args, 1), llmLog)
		},
		"llm.chunk_ready": func(args []string) (string, bool) {
			return bricks.LLMChunkReady(db, runtime.CurrentFlowID)
		},
		"llm.done_ready": func(args []string) (string, bool) {
			return bricks.LLMDoneReady(db, runtime.CurrentFlowID)
		},
		"llm.reply_read": func(args []string) (string, bool) {
			return bricks.LLMReplyRead(db, runtime.CurrentFlowID)
		},
		"llm.chunk_read": func(args []string) (string, bool) {
			return bricks.LLMChunkRead(db, runtime.CurrentFlowID)
		},
		// ── TEST 探针（BRIK-TEST-001..003 三件——数据流绑定验证，无组引用）──
		"probe.source": func(args []string) (string, bool) {
			return bricks.ProbeSource(argAt(args, 0))
		},
		"probe.sink": func(args []string) (string, bool) {
			return bricks.ProbeSink(argAt(args, 0), argAt(args, 1))
		},
		"probe.sink_slow": func(args []string) (string, bool) {
			return bricks.ProbeSinkSlow(argAt(args, 0), argAt(args, 1))
		},
		// ── GROUP（GroupCat 九件认领线共用——权限与业务语义归宿主服务层，积木只做服务寻址）──
		"group.info": func(args []string) (string, bool) {
			return bricks.GroupInfo(opts.Group, argAt(args, 0))
		},
		"group.inbox": func(args []string) (string, bool) {
			return bricks.GroupInbox(opts.Group, argAt(args, 0))
		},
		"group.say": func(args []string) (string, bool) {
			return bricks.GroupSay(opts.Group, argAt(args, 0))
		},
		"group.send": func(args []string) (string, bool) {
			return bricks.GroupSend(opts.Group, argAt(args, 0))
		},
		"group.new_session": func(args []string) (string, bool) {
			return bricks.GroupNewSession(opts.Group, argAt(args, 0))
		},
		"group.catinfo": func(args []string) (string, bool) {
			return bricks.GroupCatInfo(opts.Group, argAt(args, 0))
		},
		"group.catcfg_get": func(args []string) (string, bool) {
			return bricks.GroupCatCfgGet(opts.Group, argAt(args, 0))
		},
		"group.catcfg_set": func(args []string) (string, bool) {
			return bricks.GroupCatCfgSet(opts.Group, argAt(args, 0))
		},
		"group.clear": func(args []string) (string, bool) {
			return bricks.GroupClear(opts.Group, argAt(args, 0))
		},
		// ── SH（ShCat 一件——Linux bash -lc；Windows 侧 Available=false 具名 ERR）──
		"sh.exec": func(args []string) (string, bool) {
			return bricks.ShellExec(argAt(args, 0))
		},
		// ── WEREWOLF（WwCat 四件——本体 HTTP 对接，零业务判断；凭证由服务层注入 catId）──
		"werewolf.state": func(args []string) (string, bool) {
			return bricks.WerewolfState(opts.Werewolf, argAt(args, 0))
		},
		"werewolf.whoami": func(args []string) (string, bool) {
			return bricks.WerewolfWhoAmI(opts.Werewolf, argAt(args, 0))
		},
		"werewolf.events": func(args []string) (string, bool) {
			return bricks.WerewolfEvents(opts.Werewolf, argAt(args, 0))
		},
		"werewolf.act": func(args []string) (string, bool) {
			return bricks.WerewolfAct(opts.Werewolf, argAt(args, 0))
		},
		// ── PowerShell（PsCat 两条解释器线共用——shell 由语料第二参给）──
		"ps.exec": func(args []string) (string, bool) {
			return bricks.PsExec(svcOf(argAt(args, 0)), opts.PwshPath, argAt(args, 0), argAt(args, 1))
		},
		// ── Git（GitCat 六条认领线共用——进程外 git.exe，路径边界在服务层）──
		"git.status": func(args []string) (string, bool) {
			return bricks.GitStatus(opts.Git, argAt(args, 0))
		},
		"git.log": func(args []string) (string, bool) {
			return bricks.GitLog(opts.Git, argAt(args, 0))
		},
		"git.diff": func(args []string) (string, bool) {
			return bricks.GitDiff(opts.Git, argAt(args, 0))
		},
		"git.show": func(args []string) (string, bool) {
			return bricks.GitShow(opts.Git, argAt(args, 0))
		},
		"git.commit": func(args []string) (string, bool) {
			return bricks.GitCommit(opts.Git, argAt(args, 0))
		},
		"git.push": func(args []string) (string, bool) {
			return bricks.GitPush(opts.Git, argAt(args, 0))
		},
		// ── Web（WebCat 七条认领线共用——HTTP 执行面 + 搜索 + 下载）──
		"http.get": func(args []string) (string, bool) {
			return bricks.HTTPGet(argAt(args, 0))
		},
		"http.post": func(args []string) (string, bool) {
			return bricks.HTTPPost(argAt(args, 0))
		},
		"http.probe": func(args []string) (string, bool) {
			return bricks.HTTPProbe(argAt(args, 0))
		},
		"web.ds.search": func(args []string) (string, bool) {
			return bricks.WebDSSearch(opts.Web, argAt(args, 0))
		},
		"web.fetch": func(args []string) (string, bool) {
			return bricks.WebFetch(opts.WebFetch, argAt(args, 0))
		},
		"web.fetch.jobs": func(args []string) (string, bool) {
			return bricks.WebFetchJobs(opts.WebFetch, argAt(args, 0))
		},
		// ── Browser（BrowserCat 六条认领线共用——本地浏览器 CDP 执行面）──
		"browser.open": func(args []string) (string, bool) {
			return bricks.BrowserOpen(opts.Browser, argAt(args, 0))
		},
		"browser.read": func(args []string) (string, bool) {
			return bricks.BrowserRead(opts.Browser, argAt(args, 0))
		},
		"browser.eval": func(args []string) (string, bool) {
			return bricks.BrowserEval(opts.Browser, argAt(args, 0))
		},
		"browser.shot": func(args []string) (string, bool) {
			return bricks.BrowserShot(opts.Browser, argAt(args, 0))
		},
		"browser.tabs": func(args []string) (string, bool) {
			return bricks.BrowserTabs(opts.Browser, argAt(args, 0))
		},
		"browser.headful": func(args []string) (string, bool) {
			return bricks.BrowserHeadful(opts.Browser, argAt(args, 0))
		},
		// ── Vision（VisionCat 两条认领线——识图 + 图片插入登记）──
		"vision.analyze": func(args []string) (string, bool) {
			return bricks.ImageAnalyze(opts.Vision, argAt(args, 0))
		},
		"image.inject": func(args []string) (string, bool) {
			return bricks.ImageInject(opts.ImageGate, argAt(args, 0))
		},
		// ── TS（TsCat 五条认领线——node stdio 服务，进程与协议归服务层）──
		"ts.check": func(args []string) (string, bool) {
			return bricks.TsCheck(svcOf(argAt(args, 0)), opts.Ts, argAt(args, 0))
		},
		"ts.list": func(args []string) (string, bool) {
			return bricks.TsList(svcOf(argAt(args, 0)), opts.Ts, argAt(args, 0))
		},
		"ts.read": func(args []string) (string, bool) {
			return bricks.TsRead(svcOf(argAt(args, 0)), opts.Ts, argAt(args, 0))
		},
		"ts.findRef": func(args []string) (string, bool) {
			return bricks.TsFindRef(svcOf(argAt(args, 0)), opts.Ts, argAt(args, 0))
		},
		"ts.patch": func(args []string) (string, bool) {
			return bricks.TsPatch(svcOf(argAt(args, 0)), opts.Ts, argAt(args, 0))
		},
		// ── Proc（ProcCat 四条认领线——进程槽：参数面 / 路径边界 / 台账归服务层）──
		"proc.run": func(args []string) (string, bool) {
			return bricks.ProcRun(opts.Proc, argAt(args, 0))
		},
		"proc.start": func(args []string) (string, bool) {
			return bricks.ProcStart(opts.Proc, argAt(args, 0))
		},
		"proc.stop": func(args []string) (string, bool) {
			return bricks.ProcStop(opts.Proc, argAt(args, 0))
		},
		"proc.list": func(args []string) (string, bool) {
			return bricks.ProcList(opts.Proc, argAt(args, 0))
		},
		// ── PY（PyCat 十二条认领线——执行面 py.run / py.run_async / py.list / py.get；
		//     书写面 py.info / py.check / py.symbols / py.read / py.find_ref / py.patch / py.docstring / py.lint）──
		"py.run": func(args []string) (string, bool) {
			return bricks.PyRun(opts.Py, argAt(args, 0))
		},
		"py.run_async": func(args []string) (string, bool) {
			return bricks.PyRunAsync(opts.Py, argAt(args, 0))
		},
		"py.list": func(args []string) (string, bool) {
			return bricks.PyList(opts.Py, argAt(args, 0))
		},
		"py.get": func(args []string) (string, bool) {
			return bricks.PyGet(opts.Py, argAt(args, 0))
		},
		"py.info": func(args []string) (string, bool) {
			return bricks.PyInfo(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.check": func(args []string) (string, bool) {
			return bricks.PyCheck(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.symbols": func(args []string) (string, bool) {
			return bricks.PySymbols(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.read": func(args []string) (string, bool) {
			return bricks.PyRead(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.find_ref": func(args []string) (string, bool) {
			return bricks.PyFindRef(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.patch": func(args []string) (string, bool) {
			return bricks.PyPatch(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.docstring": func(args []string) (string, bool) {
			return bricks.PyDocstring(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		"py.lint": func(args []string) (string, bool) {
			return bricks.PyLint(svcOf(argAt(args, 0)), opts.Py, argAt(args, 0))
		},
		// ── GO（GoCat 十条认领线——go 工具链判定面 build / test / vet / fmt + 读写面 info / list / read / findRef / patch / check）──
		"go.build": func(args []string) (string, bool) {
			return bricks.GoBuild(opts.Go, argAt(args, 0))
		},
		"go.test": func(args []string) (string, bool) {
			return bricks.GoTest(opts.Go, argAt(args, 0))
		},
		"go.vet": func(args []string) (string, bool) {
			return bricks.GoVet(opts.Go, argAt(args, 0))
		},
		"go.fmt": func(args []string) (string, bool) {
			return bricks.GoFmt(opts.Go, argAt(args, 0))
		},
		"go.info": func(args []string) (string, bool) {
			return bricks.GoInfo(opts.Go, argAt(args, 0))
		},
		"go.list": func(args []string) (string, bool) {
			return bricks.GoList(opts.Go, argAt(args, 0))
		},
		"go.read": func(args []string) (string, bool) {
			return bricks.GoRead(opts.Go, argAt(args, 0))
		},
		"go.findRef": func(args []string) (string, bool) {
			return bricks.GoFindRef(opts.Go, argAt(args, 0))
		},
		"go.patch": func(args []string) (string, bool) {
			return bricks.GoPatch(opts.Go, argAt(args, 0))
		},
		"go.check": func(args []string) (string, bool) {
			return bricks.GoCheck(opts.Go, argAt(args, 0))
		},
		// ── MAU（MauCat 四条认领线——verify 走原生 front / gen·proj 经 cs 桥 / setup 起 SetUp.exe）──
		"mau.verify": func(args []string) (string, bool) {
			return bricks.MauVerify(opts.Mau, argAt(args, 0))
		},
		"mau.gen": func(args []string) (string, bool) {
			return bricks.MauGen(opts.Mau, argAt(args, 0))
		},
		"mau.proj": func(args []string) (string, bool) {
			return bricks.MauProj(opts.Mau, argAt(args, 0))
		},
		"mau.setup": func(args []string) (string, bool) {
			return bricks.MauSetup(opts.Mau, argAt(args, 0))
		},
	}
	// web.search 需要进程级节流状态——构造执行体后闭包捕获
	searchRunner := bricks.NewWebSearchRunner(opts.Web, opts.Browser, opts.WebLogf)
	set["web.search"] = func(args []string) (string, bool) {
		return searchRunner.WebSearch(argAt(args, 0))
	}
	if svc == nil && opts.SvcFor == nil {
		return set
	}
	// ── 工具积木（text 7 + file 9）——单参：整包工具参数 JSON ──
	tools := map[string]func(*fs.Service, string) (string, bool){
		"text.read":         bricks.TextRead,
		"text.write":        bricks.TextWrite,
		"text.append":       bricks.TextAppend,
		"text.replace":      bricks.TextReplace,
		"text.read_lines":   bricks.TextReadLines,
		"text.read_between": bricks.TextReadBetween,
		"text.grep":         bricks.TextGrep,
		"file.tree":         bricks.FileTree,
		"file.find":         bricks.FileFind,
		"file.move":         bricks.FileMove,
		"file.delete":       bricks.FileDelete,
		"file.copy":         bricks.FileCopy,
		"file.version":      bricks.FileVersion,
		"file.stat":         bricks.FileStat,
		"file.hash":         bricks.FileHash,
		"file.diff":         bricks.FileDiff,
	}
	for name, fn := range tools {
		run := fn
		set[name] = func(args []string) (string, bool) {
			if len(args) < 1 {
				return "ERR|BAD_ARGS|缺参数 args（工具载荷缺失）", false
			}
			return run(svcOf(args[0]), args[0])
		}
	}
	return set
}

// LoadGroups 扫描语料目录并装配组——只注册「语法零诊断 + 引用积木全齐」的组。
//
// 返回值：groups 按目录名升序（注册顺序稳定）；skipped 是逐条跳过原因（已出声）。
// brickIndexPath 为空时跳过语义校验（只用运行时积木表做可执行门禁）。
func LoadGroups(corpusDir, brickIndexPath string, set graph.BrickSet, logf func(level int, message string)) (groups []Group, skipped []string) {
	report := func(level int, message string) {
		if logf != nil {
			logf(level, message)
		}
	}
	entries, err := os.ReadDir(corpusDir)
	if err != nil {
		report(2, "语料目录不可读："+corpusDir+"（"+err.Error()+"）")
		return nil, []string{corpusDir}
	}
	var table *front.BrickTable
	if brickIndexPath != "" {
		loaded, indexErr := front.LoadBrickIndex(brickIndexPath)
		if indexErr != nil {
			report(2, "积木索引不可读："+brickIndexPath+"（"+indexErr.Error()+"）——语义校验降级为运行时门禁")
		} else {
			table = loaded
		}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		group, reason := loadOneGroup(corpusDir, name, table, set, report)
		if reason != "" {
			skipped = append(skipped, reason)
			continue
		}
		groups = append(groups, group)
	}
	return groups, skipped
}

// loadOneGroup 装配单个语料组——三条门禁（语料存在 / 语法零诊断 / 引用积木全齐）全过才产图。
//
// 返回 (组, 跳过原因)：原因非空即未产图（已出声）；组为零值时不得使用。
func loadOneGroup(corpusDir, name string, table *front.BrickTable, set graph.BrickSet, report func(level int, message string)) (Group, string) {
	path := findCorpusFile(filepath.Join(corpusDir, name))
	if path == "" {
		report(1, "语料组跳过 "+name+"：目录内无 .mau 语料")
		return Group{}, name + "（目录内无 .mau 语料）"
	}
	src, readErr := os.ReadFile(path)
	if readErr != nil {
		report(2, "语料组跳过 "+name+"：读取失败 "+readErr.Error())
		return Group{}, name + "（语料不可读）"
	}
	tokens, lexDiags := front.Lex(string(src))
	doc := front.Parse(tokens)
	doc.Diags = append(lexDiags, doc.Diags...)
	if table != nil {
		front.Validate(doc, table)
	}
	if len(doc.Diags) > 0 {
		diag := doc.Diags[0]
		report(2, "语料组跳过 "+name+"：诊断 "+diag.Code+" 行 "+itoa(diag.Line)+" "+diag.Msg)
		return Group{}, name + "（诊断 " + diag.Code + " 行 " + itoa(diag.Line) + "）"
	}
	if missing := missingBricks(doc, set); len(missing) > 0 {
		report(1, "语料组跳过 "+name+"：缺积木 "+strings.Join(missing, ", "))
		return Group{}, name + "（缺积木 " + strings.Join(missing, ",") + "）"
	}
	return Group{Name: name, Path: path, Graph: graph.Build(doc, set)}, ""
}

// LoadGroup 装配单个语料组——热重载入口，与 LoadGroups 同一套门禁（失败即不产图，调用方保持现状）。
//
// 与 LoadGroups 的差别只有两条：不扫目录（按名精确取）；索引读失败时降级为运行时门禁（与全量加载同口径）。
func LoadGroup(corpusDir, name, brickIndexPath string, set graph.BrickSet, logf func(level int, message string)) (Group, string) {
	report := func(level int, message string) {
		if logf != nil {
			logf(level, message)
		}
	}
	var table *front.BrickTable
	if brickIndexPath != "" {
		loaded, indexErr := front.LoadBrickIndex(brickIndexPath)
		if indexErr != nil {
			report(2, "积木索引不可读："+brickIndexPath+"（"+indexErr.Error()+"）——语义校验降级为运行时门禁")
		} else {
			table = loaded
		}
	}
	return loadOneGroup(corpusDir, name, table, set, report)
}

// findCorpusFile 取目录内的语料文件——优先进同名 snake_case，其次目录内唯一 .mau。
func findCorpusFile(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	candidates := make([]string, 0, 2)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".mau") {
			continue
		}
		candidates = append(candidates, filepath.Join(dir, entry.Name()))
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	sort.Strings(candidates)
	for _, path := range candidates {
		if strings.EqualFold(filepath.Base(path), snakeCase(filepath.Base(dir))+".mau") {
			return path
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

// missingBricks 收集组内引用但积木表缺的积木名（去重 + 升序）。
func missingBricks(doc *front.Doc, set graph.BrickSet) []string {
	seen := map[string]bool{}
	check := func(name string) {
		if name == "" || set[name] != nil {
			return
		}
		seen[name] = true
	}
	for _, wire := range doc.Wires {
		for _, action := range wire.Actions {
			check(action.BrickName)
		}
	}
	for _, sensor := range doc.Sensors {
		check(sensor.BrickName)
		for _, action := range sensor.TrueActions {
			check(action.BrickName)
		}
		for _, action := range sensor.FalseActions {
			check(action.BrickName)
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// snakeCase 目录名转蛇形（TextCat → text_cat；LLMSimpleRequest → llm_simple_request）。
func snakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if r >= 'A' && r <= 'Z' {
			prevLower := i > 0 && runes[i-1] >= 'a' && runes[i-1] <= 'z'
			prevUpper := i > 0 && runes[i-1] >= 'A' && runes[i-1] <= 'Z'
			nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
			if i > 0 && (prevLower || (prevUpper && nextLower)) {
				b.WriteByte('_')
			}
			b.WriteRune(r - 'A' + 'a')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// argAt 取第 n 个参数（越界为空串）。
func argAt(args []string, n int) string {
	if n < len(args) {
		return args[n]
	}
	return ""
}

// itoa 十进制渲染（本包专用，避免引入 strconv 之外的依赖面歧义）。
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
