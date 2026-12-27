package main

import (
	"cathome5/host/config"
	"cathome5/host/session"
	"cathome5/host/toolpack"
)

// packToolSpecs 本猫 cat.cfg.toolPack → 会话声明面（nil, nil, nil = mau 模式 / 未命中厂商包）。
//
// 兼容旧调用 / 测试；生效面请用 packToolSpecsFor（模式级 toolPack 优先 → 本猫 cat.cfg.toolPack）。
func packToolSpecs(cfg *config.CatCfg) ([]session.ToolSpec, []string, *toolpack.Pack) {
	if cfg == nil {
		return nil, nil, nil
	}
	return packToolSpecsByID(cfg.ToolPack)
}

// packToolSpecsFor 生效工具包（生效运行模式 ToolPack 非空优先 → 本猫 cat.cfg.toolPack）→ 会话声明面。
//
// 包内工具只有 schema 声明、没有执行面（本轮只做工具面声明）——调用方须同时接
// packToolNotice 回执面（SetPackToolNotice），调用时给具名 ERR 而不是进 OA 空等。
func packToolSpecsFor(cfg *config.CatCfg, active *config.LlmModeConfig) ([]session.ToolSpec, []string, *toolpack.Pack) {
	return packToolSpecsByID(config.ResolveToolPackForMode(cfg, active))
}

// packToolSpecsByID 按工具包 id 取声明面（nil, nil, nil = mau 模式 / 未命中厂商包）。
func packToolSpecsByID(id string) ([]session.ToolSpec, []string, *toolpack.Pack) {
	pack, ok := toolpack.Lookup(id)
	if !ok {
		return nil, nil, nil
	}
	specs := make([]session.ToolSpec, 0, len(pack.Tools))
	names := make([]string, 0, len(pack.Tools))
	for _, t := range pack.Tools {
		specs = append(specs, session.ToolSpec{Name: t.Name, Description: t.Description, ParametersJSON: string(t.Parameters)})
		names = append(names, t.Name)
	}
	return specs, names, pack
}

// packToolNotice 工具包模式的工具调用回执——包内工具只有声明，没有执行面（失败必须可见）。
func packToolNotice(pack *toolpack.Pack) func(name string) string {
	packID := pack.ID
	return func(name string) string {
		return "ERR|TOOLPACK_SCHEMA_ONLY|工具包 " + packID + " 的 " + name +
			" 只有声明（schema）、执行面未接入——切回 mau 模式（POST /api/v1/toolpack pack=mau）并新会话后可用真实工具"
	}
}

// storedToolPack 写面归一——mau 落空串（cat.cfg omitempty：旧字节形态不变）。
func storedToolPack(id string) string {
	if id == toolpack.MauID {
		return ""
	}
	return id
}
