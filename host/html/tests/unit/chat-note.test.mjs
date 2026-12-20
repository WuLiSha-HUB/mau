// ═══════════════════════════════════════════
// tests/unit/chat-note.test.mjs —— Note 完成态展示窗口（2026-11-15）
//
// 覆盖：
//   ① justCompleted 首帧 → 显示「🎉 全部完成」并起 10 秒定时
//   ② 展示窗口过期 → 后续 state 帧（justCompleted 常驻 true）不重开，回落「Note · 空」
//   ③ 重新立计划 → 过期标记复位（下轮完成可再次展示）
//   ④ justCompleted 转 false（Clear）→ 回落空态
//
// 边界：不真等 10 秒——用 noteDoneUntil / noteDoneExpired 直接置位模拟到点
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

function bubble() {
    return document.getElementById('noteBubbleText');
}

beforeEach(() => {
    if (window.noteDoneTimer) {
        clearTimeout(window.noteDoneTimer);
        window.noteDoneTimer = 0;
    }
    window.noteDoneUntil = 0;
    window.noteDoneExpired = false;
});

describe('Note 完成态展示窗口', () => {
    it('justCompleted 首帧显示完成态并起定时', () => {
        window.noteRenderFromState({ tasks: [], current: 0, done: 0, justCompleted: true });
        expect(bubble().textContent).toBe('🎉 全部完成');
        expect(window.noteDoneTimer).toBeTruthy();
    });

    it('展示窗口过期——后续 state 帧不再重开（过期标记）', () => {
        window.noteRenderFromState({ tasks: [], justCompleted: true });
        expect(bubble().textContent).toContain('全部完成');
        // 模拟定时到点（不真等 10s）
        window.noteDoneUntil = 0;
        window.noteDoneExpired = true;
        window.noteRenderFromState({ tasks: [], justCompleted: true });
        expect(bubble().textContent).toBe('Note · 空');
    });

    it('重新立计划——过期标记复位（下轮完成可再次展示）', () => {
        window.noteDoneExpired = true;
        window.noteRenderFromState({ tasks: ['a'], current: 0, done: 0, justCompleted: false });
        expect(window.noteDoneExpired).toBe(false);
        window.noteRenderFromState({ tasks: [], justCompleted: true });
        expect(bubble().textContent).toBe('🎉 全部完成');
    });

    it('justCompleted 转 false（Clear）——回落空态', () => {
        window.noteRenderFromState({ tasks: [], justCompleted: true });
        window.noteRenderFromState({ tasks: [], justCompleted: false });
        expect(bubble().textContent).toBe('Note · 空');
    });
});
