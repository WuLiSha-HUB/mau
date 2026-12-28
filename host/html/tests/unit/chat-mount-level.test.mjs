// ═══════════════════════════════════════════
// tests/unit/chat-mount-level.test.mjs —— 项目挂载档位切换（普通 1 / 专家 2 / 精通 3）
//
// 覆盖（2026-11-18 Rushiera 定）：
//   ① 三档文案：普通 / 专家（含 token 估值）/ 精通；精通带 master 高亮类
//   ② payload.mountLevel 优先；缺 mountLevel 时回落 mountExpert（兼容旧注入报告）
//   ③ 未挂载 → 不渲染档位按钮
//   ④ 挂载中点一下 → 进下一档（普通→专家→精通→普通），POST body 带 level 数字
//   ⑤ 从未挂载选项目 → 挂载成功后档位按钮补进操作条，默认专家(2)
//   ⑥ 切档后 data-level 属性同步
//
// 边界：清单重算（L3 递归 / skill package 展开）在宿主侧 buildInjectListWithMount；
//       本文件只验前端按钮态与请求载荷。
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

describe('档位按钮——渲染态', () => {
    it('level=1 普通——文案与 data-level', () => {
        const btn = levelBtn(renderMount('Mau', 1, null));
        expect(btn).not.toBeNull();
        expect(btn.textContent).toBe('📄 普通：仅 readme');
        expect(btn.getAttribute('data-level')).toBe('1');
        expect(btn.classList.contains('on')).toBe(false);
        expect(btn.classList.contains('master')).toBe(false);
    });

    it('level=2 专家——带 token 估值', () => {
        const btn = levelBtn(renderMount('Mau', 2, null, 6288));
        expect(btn.textContent).toBe('🧠 专家 +2.0k');
        expect(btn.getAttribute('data-level')).toBe('2');
        expect(btn.classList.contains('on')).toBe(true);
    });

    it('level=3 精通——k 值文案 + master 高亮（缺额外件显示 +0k）', () => {
        const btn = levelBtn(renderMount('Mau', 3, null));
        expect(btn.textContent).toBe('🎓 精通 +0k(缺位)');
        expect(btn.getAttribute('data-level')).toBe('3');
        expect(btn.classList.contains('on')).toBe(true);
        expect(btn.classList.contains('master')).toBe(true);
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
        const btn = levelBtn(row);
        // L3 A-域 1k + skill ACS 1k = 2k；_index 与子目录 sub/X 不计
        expect(btn.textContent).toBe('🎓 精通 +2.0k');
    });

    it('缺 mountLevel 回落 mountExpert=true→专家 / false→普通', () => {
        const expert = levelBtn(renderMount('Mau', null, true));
        expect(expert.getAttribute('data-level')).toBe('2');
        const normal = levelBtn(renderMount('Mau', null, false));
        expect(normal.getAttribute('data-level')).toBe('1');
        // 两者都没有 → 缺省专家
        const def = levelBtn(renderMount('Mau', null, null));
        expect(def.getAttribute('data-level')).toBe('2');
    });

    it('未挂载——不渲染档位按钮', () => {
        expect(levelBtn(renderMount('', null, null))).toBeNull();
    });
});

describe('档位按钮——点击循环落盘', () => {
    async function clickAndInspect(startLevel) {
        const row = renderMount('Mau', startLevel, null);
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
        return { btn, body };
    }

    it('普通 1 → 专家 2', async () => {
        const { btn, body } = await clickAndInspect(1);
        expect(body.level).toBe(2);
        expect(body.expert).toBeUndefined();
        expect(btn.getAttribute('data-level')).toBe('2');
    });

    it('专家 2 → 精通 3（master 高亮）', async () => {
        const { btn, body } = await clickAndInspect(2);
        expect(body.level).toBe(3);
        expect(btn.getAttribute('data-level')).toBe('3');
        expect(btn.classList.contains('master')).toBe(true);
    });

    it('精通 3 → 普通 1（循环回卷）', async () => {
        const { btn, body } = await clickAndInspect(3);
        expect(body.level).toBe(1);
        expect(btn.getAttribute('data-level')).toBe('1');
        expect(btn.textContent).toBe('📄 普通：仅 readme');
    });
});

describe('档位按钮——未挂载起手', () => {
    it('选项目挂载成功后——档位按钮补进操作条，默认专家(2)；挂载请求不带 level（不改写模式档位）', async () => {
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
        expect(levelBtn(row)).toBeNull();
        row.querySelector('[data-ir-mount]').onclick();
        await new Promise((r) => setTimeout(r, 0));
        row.querySelector('.ir-pick').onclick();
        await new Promise((r) => setTimeout(r, 0));
        const btn = levelBtn(row);
        expect(btn).not.toBeNull();
        expect(btn.getAttribute('data-level')).toBe('2');
        const mountCall = calls.find((c) => String(c.url).endsWith('/api/v1/inject/project'));
        expect(mountCall).toBeTruthy();
        const body = JSON.parse(mountCall.opt.body);
        expect(body.project).toBe('Mau');
        expect(body.level).toBeUndefined();
    });
});

describe('挂载回执 level——按宿主实际档位落（不拿旧报告 levelNow）', () => {
    it('旧报告 普通(1) → 选择项目挂载 → 宿主回 level:2 → 补出的档位按钮画专家', async () => {
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            if (String(url).indexOf('/projects') >= 0) {
                return { json: async () => ({ ok: true, projects: [{ name: 'Mau', lastWrite: Date.now() }] }) };
            }
            return {
                json: async () => ({
                    ok: true, msg: '已挂载 Mau——会话重建中 · 专家 +11.3k', rebuilt: true, level: 2
                })
            };
        };
        // 未挂载 + 旧注入报告档位 1（模式已在别处改成专家、旧报告还没刷新）
        const row = renderMount('', 1, null);
        row.querySelector('[data-ir-mount]').onclick();
        await new Promise((r) => setTimeout(r, 0));
        row.querySelector('.ir-pick').onclick();
        await new Promise((r) => setTimeout(r, 0));
        const btn = levelBtn(row);
        expect(btn).not.toBeNull();
        expect(btn.getAttribute('data-level')).toBe('2');
        expect(btn.classList.contains('on')).toBe(true);
    });
});
