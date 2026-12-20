// ═══════════════════════════════════════════
// tests/unit/chat-mount-prefill.test.mjs —— 项目挂载预填与挂载按钮态
//
// 覆盖（2026-11-08）：
//   ① 已挂载 → 输入框预填「上工<项目名>」；按钮文案带项目名（「✕ 取消 X 挂载」）
//   ② 用户 backspace 掉后，同会话重建重放不回填；新会话复位后重放重新预填
//   ③ 未挂载 → 不预填、不覆盖用户手打内容
//   ④ 取消挂载 → 输入框预填一并清掉、按钮回「＋ 选择项目」
//   ⑤ 挂载新项目 → 输入框换「上工<新项目>」、按钮跟手
//   ⑥ payload.mount 空串 = 明确未挂载——不按前文明细里的 ccbp:Project/* 行反推
//
// 边界：只测前端展示与预填联动；挂载落盘 / 会话重建在宿主侧（ApplyInjectProject）
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas, flushMicro } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

/// 注入报告载荷——mount 为 null 时省略键（旧载荷形态）
function mountPayload(mount, files) {
    const p = {
        files: files || [{ file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 1200, chars: 1200 }],
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: mount ? 'Mau 地基区块——CH4 自举工具箱' : ''
    };
    if (mount !== null) {
        p.mount = mount;
    }
    return p;
}

function renderMountBlock(mount, files) {
    const row = window.buildInjectReportBlock(mountPayload(mount, files));
    document.getElementById('chatMsgs').appendChild(row);
    return row;
}

function inputBox() {
    return document.getElementById('chatSendInput');
}

function mountBtn(row) {
    return row.querySelector('[data-ir-mount]');
}

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    window.appState.meta = null;
    inputBox().value = '';
    // 页面会话交接复位——本件不测挂载销毁，按「同一标签页」起手（防遗留挂载清理请求串场）
    window.mountPageArmed = false;
    window.mountPageFresh = false;
    window.mountPrefillReset();
    globalThis.fetch = async () => ({ ok: true, json: async () => ({ ok: true }) });
});

describe('挂载预填——会话首开 / 新会话重建', () => {
    it('已挂载 Mau——输入框「上工Mau」，按钮「✕ 取消 Mau 挂载」', () => {
        const row = renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
        expect(mountBtn(row).textContent).toContain('取消 Mau 挂载');
        expect(row.querySelector('.ir-hint').textContent).toContain('已挂载 Mau');
    });

    it('用户 backspace 掉后，同会话重放不回填', () => {
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
        inputBox().value = '';
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('');
    });

    it('新会话复位后，重放重新预填一次', () => {
        renderMountBlock('Mau');
        inputBox().value = '';
        window.mountPrefillReset();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
    });

    it('未挂载——不预填，按钮「＋ 选择项目」', () => {
        const row = renderMountBlock('');
        expect(inputBox().value).toBe('');
        expect(mountBtn(row).textContent).toContain('选择项目');
    });

    it('用户已有手打内容——不被预填覆盖', () => {
        inputBox().value = '帮我看下构建';
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('帮我看下构建');
    });

    it('payload.mount 空串不按前文明细反推（取消挂载后旧明细仍含 Project 行）', () => {
        const row = renderMountBlock('', [
            { file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 1200, chars: 1200 }
        ]);
        expect(inputBox().value).toBe('');
        expect(mountBtn(row).textContent).toContain('选择项目');
    });

    it('旧载荷缺 mount 键——按明细行推断（向后兼容）', () => {
        const row = renderMountBlock(null);
        expect(inputBox().value).toBe('上工Mau');
        expect(mountBtn(row).textContent).toContain('取消 Mau 挂载');
    });
});

describe('挂载按钮——取消 / 换挂联动输入框', () => {
    it('点取消——预填清掉、按钮回选择态', async () => {
        const row = renderMountBlock('Mau');
        const btn = mountBtn(row);
        expect(inputBox().value).toBe('上工Mau');
        btn.click();
        await flushMicro();
        expect(inputBox().value).toBe('');
        expect(btn.textContent).toContain('选择项目');
        expect(btn.classList.contains('on')).toBe(false);
    });

    it('换挂新项目——先取消再选：输入框换「上工CH4」、按钮跟手', async () => {
        const row = renderMountBlock('Mau');
        const btn = mountBtn(row);
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/inject/projects') >= 0) {
                return { json: async () => ({ ok: true, projects: [{ name: 'CH4', lastWrite: new Date().toISOString() }] }) };
            }
            return { json: async () => ({ ok: true, msg: '会话重建中' }) };
        };
        // 挂载态点击 = 取消（先回未挂载态）
        btn.click();
        await flushMicro();
        expect(btn.textContent).toContain('选择项目');
        // 再点 = 拉项目清单
        btn.click();
        await flushMicro();
        const pick = row.querySelector('.ir-pick');
        expect(pick).toBeTruthy();
        pick.click();
        await flushMicro();
        expect(inputBox().value).toBe('上工CH4');
        expect(btn.textContent).toContain('取消 CH4 挂载');
    });

    it('取消挂载不碰用户手打内容', async () => {
        const row = renderMountBlock('Mau');
        inputBox().value = '我自己写的';
        mountBtn(row).click();
        await flushMicro();
        expect(inputBox().value).toBe('我自己写的');
    });
});

describe('预填删除标记——前文条数分档（2026-11-08 Rushiera 定）', () => {
    /// 模拟刷新——页面重载后脚本内存态归零（localStorage 保留）
    function simulateReload() {
        window.mountPrefillDone = false;
        window.mountPrefillText = '';
        inputBox().value = '';
    }

    /// 删空预填——走真实 input 事件（draftSync 内置标记位）
    function dismissPrefill() {
        inputBox().value = '';
        inputBox().dispatchEvent(new Event('input'));
    }

    it('删过预填 + 前文未开始（≤10）——刷新重放照填回来', () => {
        window.appState.meta = { contextCount: 4 };
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
        dismissPrefill();
        expect(localStorage.getItem('chat.prefillOff')).toBe('1');
        simulateReload();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
        // 照填即清标记——不留下次刷新的后账
        expect(localStorage.getItem('chat.prefillOff')).toBeNull();
    });

    it('删过预填 + 前文已开始（>10）——刷新重放不回填', () => {
        window.appState.meta = { contextCount: 20 };
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
        dismissPrefill();
        simulateReload();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('');
        expect(localStorage.getItem('chat.prefillOff')).toBe('1');
    });

    it('前文条数恰好 10——按未开始处理（照填）', () => {
        window.appState.meta = { contextCount: 10 };
        localStorage.setItem('chat.prefillOff', '1');
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
    });

    it('取消挂载清删除标记——再挂载重新预填', () => {
        window.appState.meta = { contextCount: 20 };
        localStorage.setItem('chat.prefillOff', '1');
        renderMountBlock('');
        expect(localStorage.getItem('chat.prefillOff')).toBeNull();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
    });

    it('新会话复位清删除标记——重放重新预填', () => {
        window.appState.meta = { contextCount: 20 };
        localStorage.setItem('chat.prefillOff', '1');
        window.mountPrefillReset();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('上工Mau');
    });

    it('刷新由草稿恢复的预填串被认领——删空后已开始不回填（判例 2026-11-08）', () => {
        window.appState.meta = { contextCount: 20 };
        // 刷新现场：chat.draft 存着上次预填串，draftRestore 先把它灌回输入框
        localStorage.setItem('chat.draft', '上工Mau');
        window.draftRestore();
        expect(inputBox().value).toBe('上工Mau');
        // 注入报告块渲染——认领（不重写值，只补内存态）
        renderMountBlock('Mau');
        expect(window.mountPrefillDone).toBe(true);
        expect(window.mountPrefillText).toBe('上工Mau');
        expect(inputBox().value).toBe('上工Mau');
        // 删空 → 删除标记置位（认领前这里恒不置位，故刷新照样填回来）
        dismissPrefill();
        expect(localStorage.getItem('chat.prefillOff')).toBe('1');
        // 刷新加载序：先草稿（已删键 → 不动），再注入报告块 → 不回填
        simulateReload();
        window.draftRestore();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('');
    });
});
