// ═══════════════════════════════════════════
// tests/unit/chat-mount-auto.test.mjs —— 项目挂载·自动识别开关
//
// 覆盖（2026-11-09 Rushiera 定）：
//   ① payload.mountAuto=true → 按钮亮，文案「开」
//   ② payload.mountAuto=false → 按钮灭，文案「关」
//   ③ payload 缺 mountAuto 且未知态 → 显示待取态「…」（不显示假值）
//   ④ 未挂载也渲染开关（常驻「选择项目」右侧）
//   ⑤ 点击 → POST /api/v1/inject/auto，载荷 cat + 取反后的 on，回执为准
//   ⑥ 渲染后异步刷新——宿主回执优先于 payload 初值
//
// 边界：开关的实际作用（自动挂载 / 空闲自动取消）在宿主 AdminService；
//       本文件只验前端按钮态与请求载荷
// ═══════════════════════════════════════════

import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

/// 注入报告载荷——mountAuto 传布尔才写该键（undefined = 模拟旧载荷缺键）
function renderAuto(mountAuto) {
    const p = {
        files: [{ file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 }],
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: '',
        mount: ''
    };
    if (typeof mountAuto === 'boolean') {
        p.mountAuto = mountAuto;
    }
    const row = window.buildInjectReportBlock(p);
    document.getElementById('chatMsgs').appendChild(row);
    return row;
}

function autoBtn(row) {
    return row.querySelector('[data-ir-auto]');
}

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    window.appState.meta = { catId: 'majordomo', contextCount: 2 };
    // 自动识别态归零——未知态起手（全局 var，用例间必须清）
    globalThis.irAutoState = null;
    globalThis.irAutoFetchedAt = 0;
    window.mountPageArmed = false;
    window.mountPageFresh = false;
    window.mountPrefillReset();
    // 默认宿主不可达——渲染态不被异步刷新覆盖（各例按需换桩）
    globalThis.fetch = async () => ({ ok: false, json: async () => ({ ok: false }) });
});

afterEach(() => {
    window.mountPageArmed = false;
    window.mountPageFresh = false;
});

describe('自动识别开关', () => {
    it('payload.mountAuto=true → 按钮亮，文案「开」', () => {
        const row = renderAuto(true);
        const btn = autoBtn(row);
        expect(btn).not.toBeNull();
        expect(btn.classList.contains('on')).toBe(true);
        expect(btn.textContent).toBe('🤖 自动识别：开');
    });

    it('payload.mountAuto=false → 按钮灭，文案「关」', () => {
        const row = renderAuto(false);
        const btn = autoBtn(row);
        expect(btn.classList.contains('on')).toBe(false);
        expect(btn.textContent).toBe('🤖 自动识别：关');
    });

    it('payload 缺 mountAuto 且未知态 → 显示待取态', () => {
        const row = renderAuto(undefined);
        expect(autoBtn(row).textContent).toBe('🤖 自动识别 …');
    });

    it('未挂载也渲染开关（常驻「选择项目」右侧）', () => {
        const row = renderAuto(false);
        const mountBtn = row.querySelector('[data-ir-mount]');
        expect(mountBtn.textContent).toContain('选择项目');
        expect(autoBtn(row)).not.toBeNull();
    });

    it('点击 → POST /api/v1/inject/auto，载荷 cat + 取反后的 on，回执为准', async () => {
        let posted = null;
        globalThis.fetch = async (url, opt) => {
            if (String(url).indexOf('/api/v1/inject/auto') === 0 && opt && opt.method === 'POST') {
                posted = JSON.parse(opt.body);
                return { ok: true, json: async () => ({ ok: true, cat: 'majordomo', on: posted.on }) };
            }
            return { ok: false, json: async () => ({ ok: false }) };
        };
        const row = renderAuto(false);
        const btn = autoBtn(row);
        btn.onclick();
        await new Promise((r) => setTimeout(r, 0));
        expect(posted).toEqual({ cat: 'majordomo', on: true });
        expect(btn.textContent).toBe('🤖 自动识别：开');
    });

    it('渲染后异步刷新——宿主回执优先于 payload 初值', async () => {
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/inject/auto') === 0) {
                return { ok: true, json: async () => ({ ok: true, cat: 'majordomo', on: false }) };
            }
            return { ok: false, json: async () => ({ ok: false }) };
        };
        const row = renderAuto(true);
        await new Promise((r) => setTimeout(r, 0));
        expect(autoBtn(row).textContent).toBe('🤖 自动识别：关');
    });
});
