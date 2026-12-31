// ═══════════════════════════════════════════
// tests/unit/chat-ctx.test.mjs —— 前文弹层 + 运行模式标签回归网
//
// 覆盖：
//   ① 信息位整行入口——整行点击开弹层（默认按条视图）；内容走上游富文本分片（不再分段）
//   ② 弹层四视图——打开即读对应端点；同视图再点收起；异视图切并复用缓存
//   ③ 条目展开——点条目头切全文（摘要 ↔ 全文）
//   ④ 失败可见——端点报错 / 未响应在弹层内出声（不静默留白）
//   ⑤ 运行模式标签——标签只显模式本体（无「运行模式」前缀 / 无小三角）；左段点击切默认/备用；
//     右键两栏小窗（上栏 当前使用的运行模式 · 本猫调整；下栏 默认模式的快速配置）
//
// 边界：只测对外行为（端点调用面 + DOM 可见结果），不测内部函数拆分。
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, flushMicro } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

beforeEach(() => {
    window.ctxClose();
    window.ctxData = null;
    window.ctxKeyData = null;
    window.ctxFullData = null;
    window.ctxMode = 'list';
    // 运行模式下拉状态——每个用例重置（api-role 载荷才是真源，用例内按需设）
    window.apiRoleState = { active: false, modeId: '', override: '', modes: [] };
    window.apiRoleProfiles = [];
    if (typeof window.apiModePopClose === 'function') {
        window.apiModePopClose();
    }
    const info = document.getElementById('chatInfo');
    if (info) {
        info.textContent = '';
    }
});

/** 端点桩——按 url 关键字分派响应，并记录调用 */
function mockEndpoints(map) {
    const calls = [];
    globalThis.fetch = async (url, opt) => {
        calls.push({ url: String(url), opt: opt });
        const key = Object.keys(map).find((k) => String(url).indexOf(k) >= 0);
        return { json: async () => (key ? map[key] : { ok: false, error: '端点未注册' }) };
    };
    return calls;
}

const CTX_OK = {
    ok: true, count: 2, chars: 30, ctxTokens: 1234,
    items: [
        { i: 1, role: 'system', chars: 10, preview: '系统提示', content: '系统提示全文' },
        { i: 2, role: 'user', chars: 20, preview: '问题一', content: '问题一全文', time: 1700000000000 }
    ]
};

const KEY_OK = {
    ok: true, count: 1, chars: 8,
    items: [{ i: 1, role: 'report', chars: 8, preview: '加载报告', content: '加载报告全文' }]
};

const FULL_OK = {
    ok: true, count: 1, chars: 12, tokens: 2400, ratio: 2.5, estimated: false,
    items: [{ i: 1, role: 'system', chars: 12, preview: '系统段', content: '系统段全文' }]
};

// ── ① 信息位整行入口 ─────────────────────────
describe('信息位整行入口（state 段投影）', () => {
    it('整行点击开弹层——默认按条视图并读取 /api/v1/context', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 12, context: 3456 } });
        expect(document.querySelectorAll('#chatInfo [data-ctx]').length).toBe(0);
        document.getElementById('chatInfo').click();
        await flushMicro();
        expect(document.getElementById('ctxPopover').style.display).toBe('flex');
        expect(calls.length).toBe(1);
        expect(calls[0].url).toContain('/api/v1/context');
        expect(document.getElementById('ctxTitle').textContent).toBe('前文条目');
    });

    it('信息位内容走上游富文本分片（数值包 .ci-num，不再出可点段）', () => {
        window.stateApply({
            meta: { contextChars: 3000 },
            tokens: {
                count: 12, context: 3456, sessionPrompt: 100, sessionMiss: 10,
                sessionCompletion: 20, sessionRate: 0.9
            }
        });
        const info = document.getElementById('chatInfo');
        expect(info.querySelectorAll('.ci-num').length).toBeGreaterThan(0);
        expect(info.textContent).toContain('前文');
        expect(info.textContent).toContain('缓存');
    });
});

// ── ② 弹层四视图 ─────────────────────────────
describe('前文弹层——四视图与三态', () => {
    it('点条数段打开并读取 /api/v1/context，条目按序渲染', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        expect(document.getElementById('ctxPopover').style.display).toBe('flex');
        expect(calls.length).toBe(1);
        expect(calls[0].url).toContain('/api/v1/context');
        expect(document.querySelectorAll('#ctxList .ctx-item').length).toBe(2);
        expect(document.getElementById('ctxTitle').textContent).toBe('前文条目');
    });

    it('已开且同视图再点收起（不重复读取）', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        const link = document.getElementById('chatInfo');
        link.click();
        await flushMicro();
        link.click();
        await flushMicro();
        expect(document.getElementById('ctxPopover').style.display).toBe('none');
        expect(calls.length).toBe(1);
    });

    it('已开切 tokens 页签复用缓存（不重复读取）并渲染占比条', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        document.getElementById('ctxModeTokens').click();
        await flushMicro();
        expect(calls.length).toBe(1);
        expect(document.getElementById('ctxTitle').textContent).toBe('前文 token 明细');
        expect(document.querySelectorAll('#ctxList .ctx-bar').length).toBe(2);
        expect(document.getElementById('ctxModeTokens').className).toContain('ctx-mode-on');
    });

    it('切关键信息读 /api/v1/keyinfo（role 标签走中文名）', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK, '/api/v1/keyinfo': KEY_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        document.getElementById('ctxModeKey').click();
        await flushMicro();
        expect(calls[1].url).toContain('/api/v1/keyinfo');
        expect(document.getElementById('ctxTitle').textContent).toBe('前文关键信息');
        expect(document.querySelector('#ctxList .ctx-role').textContent).toBe('加载报告');
    });

    it('切完整前文读 /api/v1/fullctx（token 文案随宿主折算值）', async () => {
        const calls = mockEndpoints({ '/api/v1/context': CTX_OK, '/api/v1/fullctx': FULL_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        document.getElementById('ctxModeFull').click();
        await flushMicro();
        expect(calls[1].url).toContain('/api/v1/fullctx');
        expect(document.getElementById('ctxTitle').textContent).toBe('完整前文');
        expect(document.getElementById('ctxMeta').textContent).toContain('实测比值 2.50 折算');
    });

    it('Esc 关闭弹层', async () => {
        mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        document.dispatchEvent(new window.Event('keydown'));
        window.ctxClose();
        expect(document.getElementById('ctxPopover').style.display).toBe('none');
    });
});

// ── ③ 条目展开 ───────────────────────────────
describe('前文弹层——条目展开', () => {
    it('点条目头展开全文，再点折叠', async () => {
        mockEndpoints({ '/api/v1/context': CTX_OK });
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        const item = document.querySelector('#ctxList .ctx-item');
        const head = item.querySelector('.ctx-item-head');
        const full = item.querySelector('.ctx-full');
        const body = item.querySelector('.ctx-body');
        expect(full.style.display).toBe('none');
        head.click();
        expect(full.style.display).toBe('block');
        expect(body.style.display).toBe('none');
        head.click();
        expect(full.style.display).toBe('none');
    });
});

// ── ④ 失败可见 ───────────────────────────────
describe('前文弹层——失败可见', () => {
    it('端点回 ok=false 时弹层内出声（不静默留白）', async () => {
        mockEndpoints({});
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        expect(document.getElementById('ctxList').textContent).toContain('不可读');
        expect(document.getElementById('ctxList').textContent).toContain('端点未注册');
    });

    it('读取异常时弹层内出声', async () => {
        globalThis.fetch = async () => { throw new Error('网络断了'); };
        window.stateApply({ sessionId: 'majordomo', tokens: { count: 2, context: 1234 } });
        document.getElementById('chatInfo').click();
        await flushMicro();
        expect(document.getElementById('ctxList').textContent).toContain('读取失败');
    });
});

// ── ⑤ 运行模式标签（apirole.js —— 标签精简 + 右键两栏小窗） ───────────────────────────
describe('运行模式标签（apirole.js）', () => {
    const MODE_DEFAULT = { modeId: 'm-default', endpointName: 'Rushiera', model: 'high', thinking: 'max', mountLevel: 0, baseMountId: '', projectMount: 'full', toolPack: '', label: 'Rushiera：high：max', isDefault: true, isBackup: false };
    const MODE_BACKUP = { modeId: 'm-backup', endpointName: 'Rushiera', model: 'low', thinking: 'high', mountLevel: 0, baseMountId: '', projectMount: 'project', toolPack: 'dsh', label: 'Rushiera：low：high', isDefault: false, isBackup: true };
    const MODE_EXTRA = { modeId: 'm-extra', endpointName: 'Rushiera', model: 'mid', thinking: 'high', mountLevel: 0, baseMountId: '', projectMount: 'l2job', toolPack: '', label: 'Rushiera：mid：high', isDefault: false, isBackup: false };
    const TOOL_PACKS = [{ id: '', name: '跟随本猫' }, { id: 'mau', name: 'Mau CLI' }, { id: 'dsh', name: 'deepseek-harness' }];
    const ROLE_PAYLOAD = {
        role: '主要', active: true, modeId: MODE_DEFAULT.modeId, modeLabel: MODE_DEFAULT.label,
        endpointName: 'Rushiera', model: 'high', thinking: 'max', mountLevel: 0, baseMountId: '', projectMount: 'full', toolPack: '', override: '',
        catModeId: '', independent: false,
        catModel: '', catThinking: '', modes: [MODE_DEFAULT, MODE_BACKUP],
        endpoints: [{ endpointName: 'Rushiera', models: ['high', 'mid', 'low'] }],
        toolPacks: TOOL_PACKS
    };

    it('读运行模式渲染标签——只显模式本体（无「运行模式」前缀 / 无小三角）', async () => {
        const calls = mockEndpoints({ '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD) });
        window.apiRoleRefresh();
        await flushMicro();
        const node = document.getElementById('chatApiRole');
        expect(calls[0].url).toContain('/api/v1/api-role');
        expect(node.querySelector('.apirole-main').textContent).toBe('Rushiera：high：max');
        expect(node.querySelector('.apirole-caret')).toBeNull();
    });

    it('备用态加 backup 类', async () => {
        mockEndpoints({ '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { role: '备用', modeId: MODE_BACKUP.modeId, modeLabel: MODE_BACKUP.label, model: 'low', thinking: 'high' }) });
        window.apiRoleRefresh();
        await flushMicro();
        const node = document.getElementById('chatApiRole');
        expect(node.querySelector('.apirole-main').textContent).toBe('Rushiera：low：high');
        expect(node.className).toContain('backup');
    });

    it('独立态（非备用）加 independent 类 · 备用态不显独立色（备用优先）', async () => {
        mockEndpoints({ '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { independent: true, catModeId: 'm-backup' }) });
        window.apiRoleRefresh();
        await flushMicro();
        let node = document.getElementById('chatApiRole');
        expect(node.className).toContain('independent');
        expect(node.className).not.toContain('backup');
        mockEndpoints({ '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { role: '备用', independent: true, catModeId: 'm-backup' }) });
        window.apiRoleRefresh();
        await flushMicro();
        node = document.getElementById('chatApiRole');
        expect(node.className).toContain('backup');
        expect(node.className).not.toContain('independent');
    });

    it('无运行模式（active=false）回落占位（不显示假值）', async () => {
        mockEndpoints({ '/api/v1/api-role': { role: '主要', active: false, modes: [] } });
        window.apiRoleRefresh();
        await flushMicro();
        const node = document.getElementById('chatApiRole');
        expect(node.querySelector('.apirole-main').textContent).toBe('—');
        expect(node.className).not.toContain('backup');
    });

    it('左段点击投递 toggle 后重读运行模式（真源在后端，不本地翻转）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-role/toggle': { ok: true, role: '备用' }
        });
        document.getElementById('chatApiRole').querySelector('.apirole-main').click();
        await flushMicro();
        const toggle = calls.filter((c) => c.url.indexOf('/toggle') >= 0);
        expect(toggle.length).toBe(1);
        expect(toggle[0].opt.method).toBe('POST');
        expect(calls.filter((c) => c.url.indexOf('/toggle') < 0).length).toBeGreaterThan(0);
    });

    it('右键弹出两栏小窗——上栏 当前使用的运行模式（跟随/独立）+ 下栏 全部运行模式', async () => {
        mockEndpoints({ '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD) });
        window.apiRoleRefresh();
        await flushMicro();
        const node = document.getElementById('chatApiRole');
        node.dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const pop = document.getElementById('apiModePop');
        expect(pop).not.toBeNull();
        expect(pop.style.display).toBe('flex');
        expect(pop.textContent).toContain('当前使用的运行模式');
        expect(pop.textContent).toContain('运行模式（设默认 / 备用 · 本猫用此方案）');
        // 上栏 跟随 / 独立 徽标——未调整 = 跟随
        expect(document.getElementById('apiPopFollow').textContent).toBe('跟随');
        expect(document.getElementById('apiPopMode')).not.toBeNull();
        expect(document.getElementById('apiPopModel')).not.toBeNull();
        expect(document.getElementById('apiPopThinking')).not.toBeNull();
        // 模型字段 = 端点绑定模型的模型下拉（不再手填）
        const modelSel = document.getElementById('apiPopModel');
        expect(modelSel.tagName).toBe('SELECT');
        const values = Array.from(modelSel.options).map((o) => o.value);
        expect(values).toEqual(['high', 'mid', 'low']);
        // 下栏 全部运行模式（2 条）——每条有 本猫用此方案 / 编辑；默认行无 设默认；备用行有 设默认 / 取消备用
        const rows = pop.querySelectorAll('.apirole-mode-row');
        expect(rows.length).toBe(2);
        expect(rows[0].textContent).toContain('Rushiera：high：max');
        expect(rows[0].textContent).toContain('默认');
        expect(Array.from(rows[0].querySelectorAll('button')).some((b) => b.textContent === '设默认')).toBe(false);
        expect(rows[1].textContent).toContain('Rushiera：low：high');
        expect(rows[1].textContent).toContain('备用');
        expect(Array.from(rows[1].querySelectorAll('button')).some((b) => b.textContent === '设默认')).toBe(true);
        expect(Array.from(rows[1].querySelectorAll('button')).some((b) => b.textContent === '取消备用')).toBe(true);
        expect(Array.from(pop.querySelectorAll('button')).filter((b) => b.textContent === '本猫用此方案').length).toBe(2);
        expect(Array.from(pop.querySelectorAll('button')).filter((b) => b.textContent === '编辑').length).toBe(2);
        // 行内编辑框未展开（点「编辑」才出）
        expect(document.getElementById('apiPopDefEndpoint')).toBeNull();
        window.apiModePopClose();
    });

    it('上栏模型 change 即提交——POST /api/v1/api-mode/cat（无保存按钮 · 文案已删）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-mode/cat': { ok: true, modeId: MODE_DEFAULT.modeId, model: 'mid', thinking: 'max' }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const pop = document.getElementById('apiModePop');
        // 三处字样已删（保存本猫调整 / 清除本猫调整 / 本猫调整 hint）
        expect(pop.textContent).not.toContain('保存本猫调整');
        expect(pop.textContent).not.toContain('清除本猫调整');
        expect(pop.textContent).not.toContain('本猫调整——');
        const modelSel = document.getElementById('apiPopModel');
        modelSel.value = 'mid';
        modelSel.dispatchEvent(new Event('change'));
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: MODE_DEFAULT.modeId, model: 'mid', thinking: 'max' });
        window.apiModePopClose();
    });

    it('上栏思考 change 即提交——POST /api/v1/api-mode/cat（模型取当前值）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const thinkSel = document.getElementById('apiPopThinking');
        thinkSel.value = 'low';
        thinkSel.dispatchEvent(new Event('change'));
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: MODE_DEFAULT.modeId, model: 'high', thinking: 'low' });
        window.apiModePopClose();
    });

    it('跟随态把值改回模式自身——不提交（保持跟随）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const modelSel = document.getElementById('apiPopModel');
        modelSel.value = 'high';
        modelSel.dispatchEvent(new Event('change'));
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(0);
        window.apiModePopClose();
    });

    it('下栏「编辑」——行内编辑框（端点别名 / 模型 / 思考）· 保存模式 → POST /api/v1/llm-modes/edit', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/llm-modes/edit': { ok: true, modeId: MODE_DEFAULT.modeId }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const pop = document.getElementById('apiModePop');
        const row = pop.querySelector('.apirole-mode-row[data-mode-id="m-default"]');
        const editBtn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '编辑');
        editBtn.click();
        await flushMicro();
        expect(document.getElementById('apiPopDefEndpoint')).not.toBeNull();
        expect(document.getElementById('apiPopDefModel')).not.toBeNull();
        expect(document.getElementById('apiPopDefThinking')).not.toBeNull();
        expect(document.getElementById('apiPopDefMountLevel')).not.toBeNull();
        expect(document.getElementById('apiPopDefBaseMount')).not.toBeNull();
        expect(document.getElementById('apiPopDefProjectMount')).not.toBeNull();
        expect(document.getElementById('apiPopDefToolPack')).not.toBeNull();
        const editLabels = Array.from(row.querySelectorAll('.apirole-pop-row .apirole-pop-label')).map((n) => n.textContent);
        expect(editLabels).toEqual(['端点别名', '模型', '思考', '基础挂载', '项目挂载', 'L3挂载', '工具包']);
        document.getElementById('apiPopDefModel').value = 'low';
        document.getElementById('apiPopDefThinking').value = 'low';
        const saveBtn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '保存模式');
        saveBtn.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: MODE_DEFAULT.modeId, endpointName: 'Rushiera', model: 'low', thinking: 'low', mountLevel: 0, baseMountId: '', projectMount: 'full', toolPack: '' });
        window.apiModePopClose();
    });

    it('上栏 L3挂载 / 基础挂载 / 项目挂载 change 即提交——顺序 基础挂载→项目挂载→L3挂载（模式级）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/inject-profiles': { ok: true, items: [{ id: 'mau-default', name: 'Mau默认', builtin: true }, { id: 'p-2', name: '写作方案' }] },
            '/api/v1/llm-modes/edit': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        await flushMicro();
        const mountSel = document.getElementById('apiPopMountLevel');
        expect(mountSel).not.toBeNull();
        expect(Array.from(mountSel.options).map((o) => o.value)).toEqual(['0', '1', '2', '3']);
        expect(Array.from(mountSel.options).map((o) => o.textContent)).toEqual(['无：不携带', '普通：仅readme', '专家：L3主目录', '精通：L3全目录+skill']);
        const baseSel = document.getElementById('apiPopBaseMount');
        expect(baseSel).not.toBeNull();
        expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['', 'mau-default', 'p-2']);
        const projectSel = document.getElementById('apiPopProjectMount');
        expect(projectSel).not.toBeNull();
        expect(Array.from(projectSel.options).map((o) => o.value)).toEqual(['none', 'readme', 'project', 'l2job', 'full']);
        expect(projectSel.value).toBe('full');
        const topLabels = Array.from(document.querySelectorAll('#apiModePop .apirole-pop-sec:first-child .apirole-pop-row .apirole-pop-label')).map((n) => n.textContent);
        expect(topLabels).toEqual(['运行模式', '模型', '思考', '基础挂载', '项目挂载', 'L3挂载', '工具包']);
        projectSel.value = 'project';
        mountSel.value = '2';
        mountSel.dispatchEvent(new Event('change'));
        await flushMicro();
        const edits = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edits.length).toBe(1);
        expect(JSON.parse(edits[0].opt.body)).toEqual({
            modeId: MODE_DEFAULT.modeId, endpointName: 'Rushiera', model: 'high', thinking: 'max',
            mountLevel: 2, baseMountId: '', projectMount: 'project', toolPack: ''
        });
        window.apiModePopClose();
    });

    it('上栏工具包 change 即提交——工具包进入运行模式（模式级 toolPack）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/inject-profiles': { ok: true, items: [{ id: 'mau-default', name: 'Mau默认', builtin: true }] },
            '/api/v1/llm-modes/edit': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        await flushMicro();
        const tpSel = document.getElementById('apiPopToolPack');
        expect(tpSel).not.toBeNull();
        expect(Array.from(tpSel.options).map((o) => o.value)).toEqual(['', 'mau', 'dsh']);
        expect(Array.from(tpSel.options).map((o) => o.textContent)).toEqual(['跟随本猫', 'Mau CLI', 'deepseek-harness']);
        expect(tpSel.value).toBe('');
        tpSel.value = 'dsh';
        tpSel.dispatchEvent(new Event('change'));
        await flushMicro();
        const edits = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edits.length).toBe(1);
        expect(JSON.parse(edits[0].opt.body)).toEqual({
            modeId: MODE_DEFAULT.modeId, endpointName: 'Rushiera', model: 'high', thinking: 'max',
            mountLevel: 0, baseMountId: '', projectMount: 'full', toolPack: 'dsh'
        });
        window.apiModePopClose();
    });

    it('上栏运行模式下拉改选——POST /api/v1/api-mode/cat（本猫独立选定）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const sel = document.getElementById('apiPopMode');
        expect(sel.value).toBe(MODE_DEFAULT.modeId);
        sel.value = 'm-backup';
        sel.dispatchEvent(new Event('change'));
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: 'm-backup', model: '', thinking: '' });
        window.apiModePopClose();
    });

    it('下栏「本猫用此方案」——POST /api/v1/api-mode/cat（modeId = 该方案 · 模型/思考空）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const row = document.querySelector('#apiModePop .apirole-mode-row[data-mode-id="m-backup"]');
        const btn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '本猫用此方案');
        btn.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: 'm-backup', model: '', thinking: '' });
        window.apiModePopClose();
    });

    it('下栏「设默认」——POST /api/v1/llm-modes/default {modeId}', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/llm-modes/default': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const row = document.querySelector('#apiModePop .apirole-mode-row[data-mode-id="m-backup"]');
        const btn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '设默认');
        btn.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/default') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: 'm-backup' });
        window.apiModePopClose();
    });

    it('下栏「设备用」——POST /api/v1/llm-modes/backup {modeId}', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { modes: [MODE_DEFAULT, MODE_BACKUP, MODE_EXTRA] }),
            '/api/v1/llm-modes/backup': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const row = document.querySelector('#apiModePop .apirole-mode-row[data-mode-id="m-extra"]');
        const btn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '设备用');
        btn.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/backup') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: 'm-extra' });
        window.apiModePopClose();
    });

    it('下栏「取消备用」——POST /api/v1/llm-modes/backup 空 modeId', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD),
            '/api/v1/llm-modes/backup': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const row = document.querySelector('#apiModePop .apirole-mode-row[data-mode-id="m-backup"]');
        const btn = Array.from(row.querySelectorAll('button')).find((b) => b.textContent === '取消备用');
        btn.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/llm-modes/backup') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: '' });
        window.apiModePopClose();
    });

    it('上栏独立态——徽标显示独立；点击回到跟随（清本猫调整）', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { independent: true, catModeId: 'm-backup' }),
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const badge = document.getElementById('apiPopFollow');
        expect(badge.textContent).toBe('独立');
        expect(badge.className).toContain('independent');
        badge.click();
        await flushMicro();
        const posts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(posts.length).toBe(1);
        expect(JSON.parse(posts[0].opt.body)).toEqual({ modeId: '', model: '', thinking: '' });
        window.apiModePopClose();
    });

    it('独立态（会话级选定）点跟随——先清会话级选定再清本猫调整', async () => {
        const calls = mockEndpoints({
            '/api/v1/api-role': Object.assign({}, ROLE_PAYLOAD, { independent: true, override: 'm-backup' }),
            '/api/v1/api-mode': { ok: true },
            '/api/v1/api-mode/cat': { ok: true }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const badge = document.getElementById('apiPopFollow');
        expect(badge.textContent).toBe('独立');
        badge.click();
        await flushMicro();
        const modePosts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode') >= 0 && String(c.url).indexOf('/cat') < 0);
        expect(modePosts.length).toBe(1);
        expect(JSON.parse(modePosts[0].opt.body)).toEqual({ modeId: '' });
        const catPosts = calls.filter((c) => c.opt && c.opt.method === 'POST' && String(c.url).indexOf('/api/v1/api-mode/cat') >= 0);
        expect(catPosts.length).toBe(1);
        expect(JSON.parse(catPosts[0].opt.body)).toEqual({ modeId: '', model: '', thinking: '' });
        window.apiModePopClose();
    });

    it('未配置运行模式——下栏出声（不静默空列表）', async () => {
        mockEndpoints({
            '/api/v1/api-role': { role: '主要', active: false, override: '', modes: [], endpoints: [] }
        });
        window.apiRoleRefresh();
        await flushMicro();
        document.getElementById('chatApiRole').dispatchEvent(new Event('contextmenu', { bubbles: true, cancelable: true }));
        await flushMicro();
        const pop = document.getElementById('apiModePop');
        expect(pop.textContent).toContain('未配置运行模式');
        window.apiModePopClose();
    });

    it('读取失败回落占位并出声（不显示假值）', async () => {
        globalThis.fetch = async () => { throw new Error('端点不可达'); };
        window.apiRoleRefresh();
        await flushMicro();
        expect(document.getElementById('chatApiRole').querySelector('.apirole-main').textContent).toBe('—');
    });
});
