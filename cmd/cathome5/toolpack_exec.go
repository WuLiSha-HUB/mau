package main

import (
	"encoding/json"

	"cathome5/host/config"
	"cathome5/host/llm"
	"cathome5/host/packexec"
	"cathome5/host/session"
	"cathome5/host/toolpack"
	"cathome5/mau/bricks"
	"cathome5/mau/fs"
)

// makePackToolExec 构造本猫本包的原生执行器（一包一个独立执行面——换包走新会话重新装配）。
//
// 返回 nil = 非工具包（mau 模式）。本猫 cat.cfg.toolPack 口径——模式级覆盖见 makePackToolExecFor。
func makePackToolExec(workspace *config.WorkspaceConfig, cfg *config.CatCfg, store *config.Store,
	schema *config.Schema, llmStore *config.LlmAPIStore, catID string, client *llm.Client,
	notify func(text string), rootsLive *rootsLive) func(name, argsJSON string) (string, bool) {
	if cfg == nil {
		return nil
	}
	return makePackToolExecFor(cfg.ToolPack, workspace, cfg, store, schema, llmStore, catID, client, notify, rootsLive)
}

// makePackToolExecFor 工具包原生执行器（显式生效包 id——模式级 toolPack 优先解析后传入）。
//
// 返回 nil = 非工具包（mau 模式）。执行器自持全部会话态（cwd / 已读集 / 任务 / 目标 / 进程簿），
// 不同包互不可见；文件面复用本猫受控根表（同一份 enabledRoots 过滤结果）。
func makePackToolExecFor(packID string, workspace *config.WorkspaceConfig, cfg *config.CatCfg, store *config.Store,
	schema *config.Schema, llmStore *config.LlmAPIStore, catID string, client *llm.Client,
	notify func(text string), rootsLive *rootsLive) func(name, argsJSON string) (string, bool) {
	if cfg == nil {
		return nil
	}
	packID = toolpack.Normalize(packID)
	if packID == toolpack.MauID {
		return nil
	}
	var svc *fs.Service
	base := ""
	if workspace != nil {
		svc = buildFileServiceFromRoots(config.FilterRoots(workspace.FSRoots(), cfg.EnabledRoots))
		if svc != nil {
			base = svc.BasePath()
			// 根表热更新——受控根保存 / 受控根外地址登记后按同猫 enabledRoots 立即重算
			if rootsLive != nil {
				enabled := append([]string(nil), cfg.EnabledRoots...)
				rootsLive.Add(func(roots []fs.Root) {
					svc.SetRoots(config.FilterRoots(roots, enabled))
				})
			}
		}
	}
	pwsh := func() string {
		if store == nil {
			return ""
		}
		return store.Resolve(schema, "ps.pwsh_path").Value
	}
	searchRunner := bricks.NewWebSearchRunner(&webConfigAdapter{store: store, schema: schema, llm: llmStore}, nil, nil)
	search := func(query string) string {
		args, err := json.Marshal(map[string]string{"query": query})
		if err != nil {
			return "ERR|BAD_ARGS|" + err.Error()
		}
		res, _ := searchRunner.WebSearch(string(args))
		return res
	}
	var ex *packexec.Executor
	sub := packSubagentLoop(client, packID, func(name, argsJSON string) (string, bool) {
		if ex == nil {
			return "", false
		}
		return ex.Exec(name, argsJSON)
	})
	ex = packexec.New(packexec.Config{
		Pack:     packID,
		FS:       svc,
		Base:     base,
		Pwsh:     pwsh,
		Search:   search,
		Subagent: sub,
		Notify:   notify,
		CatID:    catID,
		Log: func(level int, message string) {
			session.Logf("PACKEXEC", level, message, "TOOL")
		},
	})
	return func(name, argsJSON string) (string, bool) {
		return ex.Exec(name, argsJSON)
	}
}
