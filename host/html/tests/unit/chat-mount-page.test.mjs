// ═══════════════════════════════════════════
// tests/unit/chat-mount-page.test.mjs —— 挂载随页面销毁（2026-11-09 Rushiera 定）
//
// 语义：挂载跟页面会话同寿——
//   · 同一标签页刷新 / 页内重建 → 不动挂载（cat.cfg 持久，新会话默认带）；
//   · 页签关闭 / 浏览器退出 → 下次打开页面时清空遗留挂载（走取消挂载同一条通道，下次自己挂）。
// 判据：脚本加载时 sessionStorage 里的页面会话键是否还在（在=刷新；不在=新标签页 / 重启过）。
//
// 覆盖：
//   ① 同页承接（mountPageFresh=false）+ 有挂载 → 不发取消请求
//   ② 新页面（mountPageFresh=true）+ 有挂载 → POST /api/v1/inject/project · project 空串 + 按钮回「＋ 选择项目」
//   ③ 新页面 + 未挂载 → 不发请求
//   ④ 同页多次渲染 → 只判一次（仍只一次请求）
//   ⑤ 旧语义退役锁：切走页面 / 窗口失焦放 5 分钟 → 不取消（180 秒计时已删）
// ═══════════════════════════════════════════

import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

let armedAtBoot = '';

beforeAll(async () => {
    await bootChatPage();
    // 脚本加载即写「已启用」标记——给下一次页面加载判新页面用（首跑只建标记、不清挂载）
    armedAtBoot = localStorage.getItem('chat.mountPageArmed') || '';
});

/// 注入报告载荷——mount 给定则带挂载名
function renderMount(mount) {
    const p = {
        files: [{ file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 1200, chars: 1200 }],
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: ''
    };
    if (mount !== null) {
        p.mount = mount;
    }
    const row = window.buildInjectReportBlock(p);
    document.getElementById('chatMsgs').appendChild(row);
    return row;
}

/// 只统计挂载写面——自动识别开关的读请求（/api/v1/inject/auto）不计入
function mountCalls(calls) {
    return calls.filter((c) => String(c.url).indexOf('/api/v1/inject/project') >= 0);
}

function captureFetch(calls) {
    globalThis.fetch = async (url, opt) => {
        calls.push({ url: String(url), opt: opt });
        return { ok: true, json: async () => ({ ok: true, msg: '已取消' }) };
    };
}

/// 等 post 的 then 链跑完（两次 microtask 排空）
function flush() {
    return new Promise((resolve) => setTimeout(resolve, 0));
}

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    sessionStorage.clear();
    window.appState.meta = { catId: 'majordomo', contextCount: 2 };
    // 自动识别态归零——未知态起手（全局 var，用例间必须清）
    globalThis.irAutoState = null;
    globalThis.irAutoFetchedAt = 0;
    // 页面交接复位——缺省按「同一标签页」起手，需要新页面的用例自行置 true
    window.mountPageArmed = false;
    window.mountPageFresh = false;
    window.mountPrefillReset();
    globalThis.fetch = async () => ({ ok: false, json: async () => ({ ok: false }) });
});

afterEach(() => {
    window.mountPageArmed = false;
    window.mountPageFresh = false;
});

describe('页面会话交接', () => {
    it('机制首跑只建启用标记、不清挂载（上线首跳不误杀）', () => {
        expect(armedAtBoot).toBe('1');
    });

    it('同一标签页刷新 + 有挂载 → 不动挂载、不发请求', async () => {
        const calls = [];
        captureFetch(calls);
        const row = renderMount('Mau');
        await flush();
        expect(mountCalls(calls).length).toBe(0);
        expect(row.querySelector('[data-ir-mount]').textContent).toContain('取消 Mau 挂载');
    });

    it('新标签页 / 浏览器重启 + 有挂载 → 清空遗留挂载（project 空串）+ 按钮回「＋ 选择项目」', async () => {
        const calls = [];
        captureFetch(calls);
        window.mountPageFresh = true;
        const row = renderMount('Mau');
        await flush();
        const hit = mountCalls(calls);
        expect(hit.length).toBe(1);
        const body = JSON.parse(hit[0].opt.body);
        expect(body.project).toBe('');
        expect(body.cat).toBe('majordomo');
        expect(row.querySelector('[data-ir-mount]').textContent).toBe('＋ 选择项目');
    });

    it('新页面但没有挂载 → 不发请求', async () => {
        const calls = [];
        captureFetch(calls);
        window.mountPageFresh = true;
        renderMount('');
        await flush();
        expect(mountCalls(calls).length).toBe(0);
    });

    it('同页多次渲染 → 只判一次，不重复清空', async () => {
        const calls = [];
        captureFetch(calls);
        window.mountPageFresh = true;
        renderMount('Mau');
        await flush();
        renderMount('Mau');
        await flush();
        expect(mountCalls(calls).length).toBe(1);
    });

    it('切走页面 / 窗口失焦放 5 分钟 → 不再计时取消（180 秒语义已退役）', async () => {
        vi.useFakeTimers();
        try {
            const calls = [];
            captureFetch(calls);
            renderMount('Mau');
            Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true });
            Object.defineProperty(document, 'hidden', { value: true, configurable: true });
            document.hasFocus = function () { return false; };
            document.dispatchEvent(new Event('visibilitychange'));
            vi.advanceTimersByTime(300000);
            expect(mountCalls(calls).length).toBe(0);
        } finally {
            delete document.hasFocus;
            Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true });
            Object.defineProperty(document, 'hidden', { value: false, configurable: true });
            vi.useRealTimers();
        }
    });
});
