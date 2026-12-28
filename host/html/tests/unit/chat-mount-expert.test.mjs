// ═══════════════════════════════════════════
// tests/unit/chat-mount-expert.test.mjs —— L3挂载档位：旧 mountExpert 载荷兼容
//
// 档位下拉主测试在 chat-mount-level.test.mjs（2026-12-28 改下拉）。本文件专测向后兼容：
//   ① 旧注入报告只有 mountExpert（无 mountLevel）时下拉选中回落正确（true→专家 2 / false→普通 1）
//   ② 档位下拉沿用 select[data-ir-level] 选择器；未挂载也渲染（档名文字、不带大小）
//   ③ change 走 /api/v1/llm-modes/edit（mountLevel 数字）——不再向 /api/v1/inject/project 递 level
//
// 宿主侧兼容：body 里只有 expert 布尔（老前端）时后端仍解析（admin.parseMountLevelField / http.mountLevelFromFields）。
// ═══════════════════════════════════════════

import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

function renderMount(mount, expert) {
    const p = {
        files: [{ file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 }],
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: ''
    };
    if (mount !== null) { p.mount = mount; }
    if (typeof expert === 'boolean') { p.mountExpert = expert; }
    const row = window.buildInjectReportBlock(p);
    document.getElementById('chatMsgs').appendChild(row);
    return row;
}

function levelSel(row) {
    return row.querySelector('select[data-ir-level]');
}

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    window.appState.meta = { catId: 'majordomo', contextCount: 2 };
    window.mountPageArmed = false;
    window.mountPageFresh = false;
    window.mountPrefillReset();
    globalThis.fetch = async () => ({ json: async () => ({ ok: true }) });
});

afterEach(() => {
    window.mountPageArmed = false;
    window.mountPageFresh = false;
});

describe('旧 mountExpert 载荷兼容', () => {
    it('payload 无 mountLevel / 专家缺省——回落专家 2', () => {
        const sel = levelSel(renderMount('Mau', null));
        expect(sel).not.toBeNull();
        expect(sel.value).toBe('2');
    });

    it('payload.mountExpert=false——回落普通 1', () => {
        const sel = levelSel(renderMount('Mau', false));
        expect(sel.value).toBe('1');
    });

    it('未挂载——下拉仍渲染（档名文字）；挂载按钮在运行模式外区', () => {
        const row = renderMount('', null);
        const sel = levelSel(row);
        expect(sel).not.toBeNull();
        expect(Array.from(sel.options).map((o) => o.textContent)).toEqual([
            '无：不携带', '普通：仅readme', '专家：L3主目录', '精通：L3全目录+skill'
        ]);
        expect(row.querySelector('[data-ir-mount]').textContent).toBe('＋ 选择项目');
    });

    it('change 档位 → POST /api/v1/llm-modes/edit（mountLevel 数字）——不走 inject/project', async () => {
        const row = renderMount('Mau', true); // 旧载荷 true → 专家 2
        const sel = levelSel(row);
        expect(sel.value).toBe('2');
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            if (String(url).indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({
                    ok: true, active: true, modeId: 'm1',
                    endpointName: 'E', model: 'M', thinking: 'high', mountLevel: 2,
                    baseMountId: '', projectMount: 'full', toolPack: '',
                    modes: [{ modeId: 'm1', endpointName: 'E', model: 'M', thinking: 'high',
                        mountLevel: 2, baseMountId: '', projectMount: 'full', toolPack: '' }]
                }) };
            }
            return { json: async () => ({ ok: true }) };
        };
        sel.value = '3'; // 专家 2 → 精通 3
        sel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await new Promise((r) => setTimeout(r, 0));
        const edit = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit.length).toBe(1);
        expect(JSON.parse(edit[0].opt.body).mountLevel).toBe(3);
        expect(calls.filter((c) => c.url.indexOf('/api/v1/inject/project') >= 0).length).toBe(0);
    });
});
