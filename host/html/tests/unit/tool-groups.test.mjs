// ═══════════════════════════════════════════
// tests/unit/tool-groups.test.mjs —— 注入报告「已启用工具」区的能力表与行文案
//
// 覆盖：
//   ① 能力表结构（组中文名 / 能力短名非空；工具不跨组重复；显式空组登记在案）
//   ② 行文案三态——全开直出「这一组全开能做什么」一句 / 非全开在该句后追加缺项 / 未登记组回落旧形态并标出
//   ③ 表外工具出声（「另有未登记」）与 HTML 转义
//
// 真源：`mau:Bricks/TOOLS/BRIK-TOOLS-*`（组 → 全量工具）· `Program.Tools.cs::BuildBuiltinToolsJson`（内置 11 件）
// 边界：只测展示翻译，不测授权面——某只猫实际能调什么由宿主 toolNames 裁决
// ═══════════════════════════════════════════

import { beforeAll, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

describe('工具组能力表（groups.js）', () => {
    it('结构健全——组中文名与能力短名均非空', () => {
        const decls = window.TOOL_GROUP_DECL;
        expect(Object.keys(decls).length).toBeGreaterThan(10);
        for (const g of Object.keys(decls)) {
            const d = decls[g];
            expect(String(d.name || '').length, g + ' 组中文名').toBeGreaterThan(0);
            for (const t of Object.keys(d.tools || {})) {
                expect(String(d.tools[t] || '').length, g + '/' + t + ' 能力短名').toBeGreaterThan(0);
            }
        }
    });

    it('工具不跨组重复——同一工具只有一个归属组', () => {
        const seen = new Map();
        const decls = window.TOOL_GROUP_DECL;
        for (const g of Object.keys(decls)) {
            for (const t of Object.keys(decls[g].tools || {})) {
                expect(seen.has(t), t + ' 同时出现在 ' + seen.get(t) + ' 与 ' + g).toBe(false);
                seen.set(t, g);
            }
        }
    });

    it('显式空组——LLMSimpleRequest 登记在案且零工具', () => {
        expect(window.TOOL_GROUP_DECL['LLMSimpleRequest']).toBeTruthy();
        expect(Object.keys(window.TOOL_GROUP_DECL['LLMSimpleRequest'].tools).length).toBe(0);
    });
});

describe('irToolLineHtml——三态行文案', () => {
    it('全开——直出能力串 + M/M 全开标记', () => {
        const html = window.irToolLineHtml({
            group: 'PsCat',
            tools: [{ name: 'powershell' }, { name: 'powershell7' }]
        });
        expect(html).toContain('命令行');
        expect(html).toContain('能在本机跑一条 PowerShell');
        expect(html).not.toContain('缺');
        expect(html).not.toContain('PS 5.1 命令');
    });

    it('非全开——先说能用、再报缺什么 + N/M 计数', () => {
        const html = window.irToolLineHtml({ group: 'PsCat', tools: [{ name: 'powershell' }] });
        expect(html).toContain('能在本机跑一条 PowerShell');
        expect(html).toContain('缺 1 项：');
        expect(html).toContain('PS 7 命令');
        expect(html).toContain('（1/2）');
    });

    it('payload 带表外工具——出声「另有未登记」，不静默丢', () => {
        const html = window.irToolLineHtml({
            group: 'PsCat',
            tools: [{ name: 'powershell' }, { name: 'ps-future' }]
        });
        expect(html).toContain('另有未登记');
        expect(html).toContain('ps-future');
    });

    it('未登记的组——回落旧形态并标出', () => {
        const html = window.irToolLineHtml({ group: 'NoSuchCat', tools: [{ name: 'x-tool' }] });
        expect(html).toContain('NoSuchCat');
        expect(html).toContain('x-tool');
        expect(html).toContain('能力表未登记');
    });

    it('转义——工具名按文本落盘，不注入结构', () => {
        const html = window.irToolLineHtml({ group: 'NoSuchCat', tools: [{ name: '<img src=x>' }] });
        expect(html).not.toContain('<img');
        expect(html).toContain('&lt;img');
    });
});

describe('注入报告挂载行——项目简介', () => {
    it('挂载态带 mountDesc——「已挂载 X —— 描述」', () => {
        const html = window.injectReportHtml({
            files: [],
            mount: 'Mau',
            mountDesc: 'Mau 地基区块——CH4 自举工具箱（私人方言）'
        });
        expect(html).toContain('已挂载 Mau —— Mau 地基区块——CH4 自举工具箱（私人方言）');
    });

    it('旧载荷无 mountDesc——只显示项目名，不编描述', () => {
        const html = window.injectReportHtml({ files: [], mount: 'Mau' });
        expect(html).toContain('已挂载 Mau');
        expect(html).not.toContain('已挂载 Mau ——');
    });

    it('未挂载——提示只带基线', () => {
        const html = window.injectReportHtml({ files: [] });
        expect(html).toContain('未挂载项目——只带基线');
    });
});

describe('工具包能力表（TOOL_PACK_DECL）——其他模式的每个工具干什么', () => {
    it('八家包齐备——每包 name / desc 非空、tools 说明非空', () => {
        const decls = window.TOOL_PACK_DECL;
        expect(Object.keys(decls).length).toBe(8);
        for (const id of Object.keys(decls)) {
            const d = decls[id];
            expect(String(d.name || '').length, id + ' 包展示名').toBeGreaterThan(0);
            expect(String(d.desc || '').length, id + ' 包一句人话').toBeGreaterThan(0);
            for (const t of Object.keys(d.tools || {})) {
                expect(String(d.tools[t] || '').length, id + '/' + t + ' 中文说明').toBeGreaterThan(0);
            }
        }
        // 无工具包——claude-desktop 零工具（无工具模式，留着不带工具跑）
        expect(Object.keys(decls['claude-desktop'].tools).length).toBe(0);
    });

    it('工具包行——包级 desc + 逐工具中文说明（不再只列工具名）', () => {
        const html = window.irToolLineHtml({
            group: '工具包 Claude Code CLI',
            tools: [{ name: 'Agent' }, { name: 'Bash' }]
        });
        expect(html).toContain('Claude Code CLI');
        expect(html).toContain('子代理');
        expect(html).toContain('跑 bash');
        expect(html).toContain('2 件');
    });

    it('未登记的包——回落旧形态（工具名直列）', () => {
        const html = window.irToolLineHtml({ group: '工具包 NoSuchPack', tools: [{ name: 'x-tool' }] });
        expect(html).toContain('x-tool');
        expect(html).toContain('1 件');
    });
});

describe('零工具工具包——选择器仍在（2026-12-19）', () => {
    it('toolPack 存在 + toolGroups 空 → 已启用 0 个工具 + 下拉（可切回）', () => {
        const html = window.injectReportHtml({ files: [], toolPack: 'claude-desktop' });
        expect(html).toContain('已启用 0 个工具');
        expect(html).toContain('ir-pack-sel');
        expect(html).toContain('无工具模式');
    });

    it('旧报告（无 toolPack 字段）零工具 → 工具段不出现（旧行为）', () => {
        const html = window.injectReportHtml({ files: [] });
        expect(html).not.toContain('已启用');
    });
});
