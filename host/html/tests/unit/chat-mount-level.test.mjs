// ═══════════════════════════════════════════
// tests/unit/chat-mount-level.test.mjs —— L3挂载档位下拉（无 0 / 普通 1 / 专家 2 / 精通 3）
//
// 2026-12-28 改「项目挂载」同款下拉（原档位按钮循环退役）：
//   ① 四档选项：无：不携带 / 普通：仅readme / 专家：L3主目录 / 精通：L3全目录+skill
//   ② 已挂项目时档位选项带对应大小（+X.Xk，irExtraK 口径）；未挂项目只显示档名文字
//   ③ payload.mountLevel 优先；缺 mountLevel 时回落 mountExpert（兼容旧注入报告）
//   ④ change → GET /api/v1/api-role + POST /api/v1/llm-modes/edit 整行（mountLevel 覆盖）
//   ⑤ 未挂载选项目挂载的请求不带 level（不改写模式档位）
//
// 边界：清单重算（L3 递归 / skill package 展开）在宿主侧 buildInjectListWithMount；
//       本文件只验前端下拉态与请求载荷。
// ═══════════════════════════════════════════

import { afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

/// 注入报告载荷——level 传数字写 mountLevel（null 表示不写）；expert 传布尔写 mountExpert
function renderMount(mount, level, expert, extraBytes) {
    // 额外 D 段样件（非 readme）——专家 token 估值只累计 L3/<项目>/ 下除 readme.md 外的件
    const files = [{ file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 }];
    if (typeof extraBytes === 'number') {
        files.push({ file: 'ccbp:L3/Mau/A-域.md', status: 'ok', bytes: extraBytes, chars: extraBytes });
    }
    const p = {
        files: files,
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: ''
    };
    if (mount !== null) { p.mount = mount; }
    if (typeof level === 'number') { p.mountLevel = level; }
    if (typeof expert === 'boolean') { p.mountExpert = expert; }
    const row = window.buildInjectReportBlock(p);
    document.getElementById('chatMsgs').appendChild(row);
    return row;
}

function levelSel(row) {
    return row.querySelector('select[data-ir-level]');
}

function optTexts(sel) {
    return Array.from(sel.options).map((o) => o.textContent);
}

/// 模式级编辑 fetch mock——GET api-role 回生效模式（m1）+ POST llm-modes/edit 回 ok
function mockModeEdit(calls) {
    const m = {
        modeId: 'm1', endpointName: 'E', model: 'M', thinking: 'high',
        mountLevel: 2, baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau'
    };
    globalThis.fetch = async (url, opt) => {
        calls.push({ url: String(url), opt: opt });
        if (String(url).indexOf('/api/v1/api-role') >= 0) {
            return { json: async () => ({
                ok: true, active: true, modeId: m.modeId,
                endpointName: m.endpointName, model: m.model, thinking: m.thinking,
                mountLevel: m.mountLevel, baseMountId: m.baseMountId,
                projectMount: m.projectMount, toolPack: m.toolPack, modes: [m]
            }) };
        }
        return { json: async () => ({ ok: true }) };
    };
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

describe('L3挂载档位下拉——渲染态', () => {
    it('四档选项齐——未挂项目只显示档名文字（不带大小），当前值选中', () => {
        const sel = levelSel(renderMount('', null, null));
        expect(sel).not.toBeNull();
        expect(sel.value).toBe('2');
        expect(optTexts(sel)).toEqual(['无：不携带', '普通：仅readme', '专家：L3主目录', '精通：L3全目录+skill']);
    });

    it('level=1 普通——选中 1', () => {
        const sel = levelSel(renderMount('', 1, null));
        expect(sel.value).toBe('1');
    });

    it('已挂项目 level=2 专家——专家 / 精通选项带 token 估值（+2.0k）', () => {
        const sel = levelSel(renderMount('Mau', 2, null, 6288));
        expect(sel.value).toBe('2');
        const txt = optTexts(sel);
        expect(txt[2]).toBe('专家：L3主目录 +2.0k');
        expect(txt[3]).toBe('精通：L3全目录+skill +2.0k');
    });

    it('已挂项目 level=3 精通——缺额外件显示 +0k', () => {
        const sel = levelSel(renderMount('Mau', 3, null));
        expect(sel.value).toBe('3');
        expect(sel.options[3].textContent).toBe('精通：L3全目录+skill +0k');
    });

    it('精通档 k 值含 skill package 本目录件（除 _index）+ L3 件', () => {
        const p = {
            files: [
                { file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 },
                { file: 'ccbp:L3/Mau/A-域.md', status: 'ok', bytes: 1024 * 3.07, chars: 100 },
                { file: 'ccbp:templates/skill package/_index.md', status: 'ok', bytes: 99999, chars: 100 },
                { file: 'ccbp:templates/skill package/ACS.md', status: 'ok', bytes: 1024 * 3.07, chars: 100 },
                { file: 'ccbp:templates/skill package/sub/X.md', status: 'ok', bytes: 99999, chars: 100 },
            ],
            total: 5, ok: 5, missing: 0, failed: 0, toolGroups: [], mountDesc: '',
            mount: 'Mau', mountLevel: 3, mountExpert: true
        };
        const row = window.buildInjectReportBlock(p);
        document.getElementById('chatMsgs').appendChild(row);
        const sel = levelSel(row);
        // L3 A-域 1k + skill ACS 1k = 2k；_index 与子目录 sub/X 不计
        expect(sel.options[3].textContent).toBe('精通：L3全目录+skill +2.0k');
    });

    it('缺 mountLevel 回落 mountExpert=true→专家 / false→普通', () => {
        expect(levelSel(renderMount('Mau', null, true)).value).toBe('2');
        expect(levelSel(renderMount('Mau', null, false)).value).toBe('1');
        // 两者都没有 → 缺省专家
        expect(levelSel(renderMount('Mau', null, null)).value).toBe('2');
    });

    it('未挂载——下拉仍渲染（同项目挂载下拉样子）', () => {
        const row = renderMount('', null, null);
        expect(levelSel(row)).not.toBeNull();
        expect(levelSel(row).value).toBe('2');
    });
});

describe('L3挂载档位下拉——change 走模式级编辑', () => {
    async function changeAndInspect(fromLevel, toLevel) {
        const row = renderMount('Mau', fromLevel, null);
        const calls = [];
        mockModeEdit(calls);
        const sel = levelSel(row);
        sel.value = String(toLevel);
        sel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await new Promise((r) => setTimeout(r, 0));
        const edit = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit.length).toBe(1);
        const body = JSON.parse(edit[0].opt.body);
        return { sel, body };
    }

    it('普通 1 → 专家 2（整行带平字段，mountLevel 覆盖）', async () => {
        const { sel, body } = await changeAndInspect(1, 2);
        expect(body.modeId).toBe('m1');
        expect(body.mountLevel).toBe(2);
        expect(body.endpointName).toBe('E');
        expect(body.model).toBe('M');
        expect(body.thinking).toBe('high');
        expect(body.projectMount).toBe('full');
        expect(body.baseMountId).toBe('mau-default');
        expect(body.toolPack).toBe('mau');
        expect(sel.parentNode.querySelector('[data-ir-mode-hint]').textContent).toContain('新会话生效');
    });

    it('专家 2 → 精通 3', async () => {
        const { body } = await changeAndInspect(2, 3);
        expect(body.mountLevel).toBe(3);
    });

    it('精通 3 → 无 0', async () => {
        const { body } = await changeAndInspect(3, 0);
        expect(body.mountLevel).toBe(0);
    });
});

describe('未挂载起手——选项目挂载不带 level', () => {
    it('选项目挂载成功后——档位下拉仍在；挂载请求不带 level（不改写模式档位）', async () => {
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            return {
                json: async () => (String(url).indexOf('/projects') >= 0
                    ? { ok: true, projects: [{ name: 'Mau', lastWrite: Date.now() }] }
                    : { ok: true, msg: '已挂载 Mau——会话重建中' })
            };
        };
        const row = renderMount('', null, null);
        expect(levelSel(row)).not.toBeNull();
        row.querySelector('[data-ir-mount]').onclick();
        await new Promise((r) => setTimeout(r, 0));
        row.querySelector('.ir-pick').onclick();
        await new Promise((r) => setTimeout(r, 0));
        const mountCall = calls.find((c) => String(c.url).endsWith('/api/v1/inject/project'));
        expect(mountCall).toBeTruthy();
        const body = JSON.parse(mountCall.opt.body);
        expect(body.project).toBe('Mau');
        expect(body.level).toBeUndefined();
    });
});
