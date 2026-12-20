// ═══════════════════════════════════════════
// tests/unit/chat-front-rev.test.mjs —— 前端版本自愈
//
// 覆盖（2026-11-08）：
//   ① 首次自检只建基线——不重载
//   ② 构建号（js/frontend-version.json 的 version）变化 → 触发重载（单点出口 frontRevReload）
//   ③ 构建号不变 → 不重载
//   ④ 探测失败 → 不重载、只出声一次
//   ⑤ 载荷缺 version 字段 → 不建基线、不重载（当作没读到）
//
// 边界：本件只测「比对 + 重载出口」；真实重载由浏览器执行（location.reload）
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, flushMicro } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

/// 重置自愈态——每例从「无基线」起
function resetRev() {
    window.frontIdBase = '';
    window.frontIdBusy = false;
    window.frontIdWarned = false;
}

beforeEach(() => {
    resetRev();
});

describe('前端版本自愈——基线 / 变化 / 失败', () => {
    it('首次自检只建基线——不重载', async () => {
        let reloads = 0;
        window.frontRevReload = function () { reloads = reloads + 1; };
        globalThis.fetch = async () => ({ json: async () => ({ version: 600 }) });
        window.frontRevCheck();
        await flushMicro();
        expect(window.frontIdBase).toBe('600');
        expect(reloads).toBe(0);
    });

    it('构建号变化——触发重载', async () => {
        let reloads = 0;
        window.frontRevReload = function () { reloads = reloads + 1; };
        let ver = 600;
        globalThis.fetch = async () => ({ json: async () => ({ version: ver }) });
        window.frontRevCheck();
        await flushMicro();
        expect(reloads).toBe(0);
        ver = 601;
        window.frontRevCheck();
        await flushMicro();
        expect(reloads).toBe(1);
        // 基线已更新——同一构建号再查不重复重载
        window.frontRevCheck();
        await flushMicro();
        expect(reloads).toBe(1);
    });

    it('构建号不变——不重载', async () => {
        let reloads = 0;
        window.frontRevReload = function () { reloads = reloads + 1; };
        globalThis.fetch = async () => ({ json: async () => ({ version: 600 }) });
        window.frontRevCheck();
        await flushMicro();
        window.frontRevCheck();
        await flushMicro();
        expect(reloads).toBe(0);
    });

    it('探测失败——不重载、只出声一次', async () => {
        let reloads = 0;
        let warns = 0;
        const origWarn = window.warn;
        window.frontRevReload = function () { reloads = reloads + 1; };
        window.warn = function () { warns = warns + 1; };
        globalThis.fetch = async () => { throw new Error('网络断了'); };
        window.frontRevCheck();
        await flushMicro();
        window.frontRevCheck();
        await flushMicro();
        window.warn = origWarn;
        expect(reloads).toBe(0);
        expect(warns).toBe(1);
        expect(window.frontIdWarned).toBe(true);
    });

    it('载荷缺 version 字段——当作没读到（不建基线、不重载）', async () => {
        let reloads = 0;
        window.frontRevReload = function () { reloads = reloads + 1; };
        globalThis.fetch = async () => ({ json: async () => ({}) });
        window.frontRevCheck();
        await flushMicro();
        expect(window.frontIdBase).toBe('');
        expect(reloads).toBe(0);
    });
});
