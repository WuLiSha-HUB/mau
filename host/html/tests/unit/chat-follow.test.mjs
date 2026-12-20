// ═══════════════════════════════════════════
// tests/unit/chat-follow.test.mjs —— 跳底按钮跟随开关（2026-11-15）
//
// 覆盖：
//   ① 贴底 → 自动点亮（jumpSticky=true）+ followWanted=true
//   ② 滚轮离开底部 → 熄灭 + 解除跟随（followWanted=false，即使 gap < 80 也不跟）
//   ③ 点击 → 点亮 + 持续跟随（远离底部仍 true）
//   ④ 滚回最底 → 再次点亮
//
// 边界：jsdom 无布局——用实例属性覆盖 scrollHeight / clientHeight 造几何
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

function btn() {
    return document.getElementById('chatJumpBottom');
}

function box() {
    return document.getElementById('chatMsgs');
}

/// 造几何——scrollHeight / clientHeight 用实例属性覆盖，scrollTop 直接赋值
function setGeom(scrollHeight, clientHeight, scrollTop) {
    Object.defineProperty(box(), 'scrollHeight', { value: scrollHeight, configurable: true });
    Object.defineProperty(box(), 'clientHeight', { value: clientHeight, configurable: true });
    box().scrollTop = scrollTop;
}

beforeEach(() => {
    clearAreas();
    window.jumpSticky = false;
    window.jumpFollowSync();
    setGeom(0, 0, 0);
});

describe('跳底按钮跟随开关（2026-11-15）', () => {
    it('贴底——自动点亮（滚动到底即恢复跟随）', () => {
        setGeom(1000, 400, 600);   // gap 0
        window.jumpFollowScroll();
        expect(window.jumpSticky).toBe(true);
        expect(btn().classList.contains('on')).toBe(true);
        expect(window.followWanted(box())).toBe(true);
    });

    it('滚轮离开底部——熄灭并解除跟随', () => {
        setGeom(1000, 400, 200);   // gap 400
        window.jumpFollowScroll();
        expect(window.jumpSticky).toBe(false);
        expect(btn().classList.contains('on')).toBe(false);
        expect(window.followWanted(box())).toBe(false);
    });

    it('点击——点亮 + 持续跟随（远离底部也跟）', () => {
        setGeom(1000, 400, 0);     // gap 600
        expect(window.followWanted(box())).toBe(false);
        window.jumpFollowClick();
        expect(window.jumpSticky).toBe(true);
        expect(btn().classList.contains('on')).toBe(true);
        expect(window.followWanted(box())).toBe(true);
    });

    it('滚回最底——再次点亮', () => {
        setGeom(1000, 400, 0);
        window.jumpFollowScroll();
        expect(window.jumpSticky).toBe(false);
        setGeom(1000, 400, 600);
        window.jumpFollowScroll();
        expect(window.jumpSticky).toBe(true);
        expect(btn().classList.contains('on')).toBe(true);
    });

    it('渐进揭示期——即使 sticky 点亮也不跟随（防 append 抢视口 / 滚轮没反应）', () => {
        setGeom(1000, 400, 600);
        window.jumpSticky = true;
        expect(window.followWanted(box())).toBe(true);   // 常态：sticky 亮 → 跟随
        window.chatRevealing = true;
        try {
            expect(window.followWanted(box())).toBe(false);   // 揭示期：强制不跟随
        } finally {
            window.chatRevealing = false;
        }
        expect(window.followWanted(box())).toBe(true);   // 解除标志 → 恢复常态
    });
});
