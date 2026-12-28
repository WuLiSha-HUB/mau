// ═══════════════════════════════════════════
// tests/unit/chat-mount-expert.test.mjs —— 项目挂载档位：旧 mountExpert 载荷兼容
//
// 三档切换的主测试在 chat-mount-level.test.mjs。本文件专测向后兼容：
//   ① 旧注入报告只有 mountExpert（无 mountLevel）时按钮态回落正确（true→专家 2 / false→普通 1）
//   ② 三档档位按钮沿用 data-ir-expert 稳定选择器（旧引用不失效）
//   ③ 点击档位按钮发出的 POST 带 level 数字，不再带布尔 expert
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

function levelBtn(row) {
    return row.querySelector('[data-ir-expert]');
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
        const btn = levelBtn(renderMount('Mau', null));
        expect(btn).not.toBeNull();
        expect(btn.getAttribute('data-level')).toBe('2');
        expect(btn.classList.contains('on')).toBe(true);
    });

    it('payload.mountExpert=false——回落普通 1（不高亮）', () => {
        const btn = levelBtn(renderMount('Mau', false));
        expect(btn.getAttribute('data-level')).toBe('1');
        expect(btn.classList.contains('on')).toBe(false);
        expect(btn.textContent).toBe('📄 普通：仅 readme');
    });

    it('未挂载——不渲染档位按钮', () => {
        const row = renderMount('', null);
        expect(levelBtn(row)).toBeNull();
        expect(row.querySelector('[data-ir-mount]').textContent).toBe('＋ 选择项目');
    });

    it('点档位按钮——POST 带 level 数字，不带布尔 expert', async () => {
        const row = renderMount('Mau', true); // 旧载荷 true → 专家 2
        // fetch 捕获在渲染之后设——渲染时会拉一次前文方案池（/api/v1/inject-profiles），不计入点击断言
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            return { json: async () => ({ ok: true, msg: '已生效' }) };
        };
        const btn = levelBtn(row);
        btn.onclick();
        await new Promise((r) => setTimeout(r, 0));
        expect(calls.length).toBe(1);
        expect(String(calls[0].url)).toContain('/api/v1/inject/project');
        const body = JSON.parse(calls[0].opt.body);
        expect(body.cat).toBe('majordomo');
        expect(body.project).toBe('Mau');
        expect(body.level).toBe(3); // 专家 2 → 精通 3
        expect(body.expert).toBeUndefined();
        expect(btn.getAttribute('data-level')).toBe('3');
    });
});
