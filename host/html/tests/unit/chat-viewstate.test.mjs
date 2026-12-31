// ═══════════════════════════════════════════
// tests/unit/chat-viewstate.test.mjs —— 浏览态留存 + 视图模式适配器（2026-11-08 / 2026-11-15）
//
// 覆盖：
//   ① 草稿逐键写盘（draftSync）——空内容即删键（不留「空草稿」）
//   ② 刷新重建后草稿恢复（draftRestore）；输入框已有内容时不覆盖
//   ③ 草稿优先于挂载预填——注入报告重放不冲掉恢复的草稿
//   ④ 发送后草稿清空（chatSend 清盘）
//   ⑤ 视图模式落盘（viewModeSwap）——全显示即删键；旧键 chat.coreOnly 迁移为只看回复
//   ⑥ 刷新恢复（viewModeRestore）——替代视图容器 / 按钮名 / body 类三处同源
//   ⑦ 视图层适配器渲染（2026-11-15）——filter 档按 rows / need / lastRound 过滤；
//      rebuild 档按专用视觉语言重排（台账表格）；替代视图不挂节点操作条
//   ⑧ Think 折叠开关（2026-11-15）——默认展开；点一下全局折叠 / 再点回展开；挂载钩子沿用当前态；刷新恢复
//
// 边界：只测前端 localStorage 读写、态恢复与适配器渲染；滚动带几何归 fx/scroll（另有用例）
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { bootChatPage, clearAreas, captureFetch, flushMicro } from './chat-env.mjs';

const VIEW_KEY = 'chat.viewMode';
const CORE_KEY = 'chat.coreOnly';
const THINK_KEY = 'chat.thinkCollapse';
const DRAFT_KEY = 'chat.draft';

/// 键盘事件——jsdom 有 KeyboardEvent 就用它（带 key），否则手写属性兜底
function keyEvent(key) {
    if (typeof window.KeyboardEvent === 'function') {
        return new window.KeyboardEvent('keydown', { key: key, bubbles: true, cancelable: true });
    }
    const e = new window.Event('keydown', { bubbles: true, cancelable: true });
    e.key = key;
    return e;
}

beforeAll(async () => {
    await bootChatPage();
});

function inputBox() {
    return document.getElementById('chatSendInput');
}

function viewHead() {
    return document.getElementById('chatViewModes');
}

function viewCur() {
    return document.getElementById('chatViewCur');
}

function altBox() {
    return document.getElementById('chatViewAlt');
}

function thinkToggle() {
    return document.getElementById('chatThinkToggle');
}

function thinkLabel() {
    return document.getElementById('chatThinkLabel');
}

function msgs() {
    return document.getElementById('chatMsgs');
}

/// 挂一条 reason 块——走 persistAppend 真挂载路（默认档应用在挂载层，不走 buildReasonBlock 直造）
function renderReason(text, msgIndex) {
    window.persistAppend([{
        type: 'reason',
        msgIndex: msgIndex || 1,
        payload: { text: text, chars: text.length, durMs: 1000, cps: 5 }
    }]);
    const rows = msgs().querySelectorAll('.chat-row[data-type="reason"]');
    return rows[rows.length - 1];
}

/// 挂一条持久条目（走 persistAppend——同时进 vmItems 缓存，替代视图可重排）
function appendItem(item) {
    window.persistAppend([item]);
}

/// 代码档（v10 四档合并）——把三项开关设成指定组合再切档
/// 映射沿用原四档语义：纯代码 = (false,false,false) · 带工具 = (true,false,false) ·
/// 带工具+首行 = (true,true,false) · 全开 = (true,true,true)（缺省即全开）
function codeMode(tools, head, reply) {
    window.vmCodeOptsSet({ tools: tools, head: head, reply: reply });
    window.viewModeSwap('code');
}

/// 注入报告块（挂载预填的触发面）
function renderMountBlock(mount) {
    const row = window.buildInjectReportBlock({
        files: [{ file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 1200, chars: 1200 }],
        total: 1,
        ok: 1,
        missing: 0,
        failed: 0,
        toolGroups: [],
        mountDesc: 'Mau 地基区块——CH4 自举工具箱',
        mount: mount
    });
    msgs().appendChild(row);
    return row;
}

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    inputBox().value = '';
    // 页面会话交接复位——本件不测挂载销毁，按「同一标签页」起手（防遗留挂载清理请求串场）
    window.mountPageArmed = false;
    window.mountPageFresh = false;
    window.mountPrefillReset();
    // 视图层复位——缓存清空 + 回「全部」（防用例间残留）
    window.vmIndexReset();
    if (window.vmFullCtxTimer) {
        clearTimeout(window.vmFullCtxTimer);
        window.vmFullCtxTimer = 0;
    }
    window.vmFullCtxLastAt = 0;
    window.VM_FULLCTX_MIN_GAP = 1200;
    window.vmFullCtxCache = { at: 0, sig: '', data: null, error: '' };
    window.viewModeSwap('all');
    window.vmCodeOptsSet({ tools: true, head: true, reply: true });   // 代码档三项开关复位（v10 缺省全开）
    window.vmAltLiveApply('empty', '');   // 流式段复位（防上一例残留）
    window.thinkCollapseSwap(false);
    globalThis.fetch = async () => ({ ok: true, json: async () => ({ ok: true }) });
});

describe('输入草稿——写盘 / 删除', () => {
    it('draftSync 把输入框现值写入 localStorage', () => {
        inputBox().value = '帮我看下构建';
        window.draftSync();
        expect(localStorage.getItem(DRAFT_KEY)).toBe('帮我看下构建');
    });

    it('清空输入框后 draftSync 删键（不留空草稿）', () => {
        inputBox().value = 'x';
        window.draftSync();
        expect(localStorage.getItem(DRAFT_KEY)).toBe('x');
        inputBox().value = '';
        window.draftSync();
        expect(localStorage.getItem(DRAFT_KEY)).toBeNull();
    });

    it('input 事件逐键落盘（绑定在 #chatSendInput 上）', () => {
        inputBox().value = '半句话';
        inputBox().dispatchEvent(new Event('input'));
        expect(localStorage.getItem(DRAFT_KEY)).toBe('半句话');
    });
});

describe('输入草稿——刷新恢复', () => {
    it('draftRestore 把上次草稿填回输入框', () => {
        localStorage.setItem(DRAFT_KEY, '没发出去的一句');
        inputBox().value = '';
        window.draftRestore();
        expect(inputBox().value).toBe('没发出去的一句');
    });

    it('输入框已有内容时不覆盖（程序预填 / 浏览器自带恢复）', () => {
        localStorage.setItem(DRAFT_KEY, '旧草稿');
        inputBox().value = '新写的';
        window.draftRestore();
        expect(inputBox().value).toBe('新写的');
    });

    it('无草稿时不动输入框', () => {
        inputBox().value = '';
        window.draftRestore();
        expect(inputBox().value).toBe('');
    });

    it('草稿优先于挂载预填——重放注入报告不冲掉恢复内容', () => {
        localStorage.setItem(DRAFT_KEY, '我的草稿');
        window.draftRestore();
        renderMountBlock('Mau');
        expect(inputBox().value).toBe('我的草稿');
    });
});

describe('输入草稿——发送后清盘', () => {
    it('chatSend 投递后清空输入框并删键', async () => {
        inputBox().value = '要发的';
        window.draftSync();
        window.chatSend();
        await new Promise((r) => setTimeout(r, 0));
        expect(inputBox().value).toBe('');
        expect(localStorage.getItem(DRAFT_KEY)).toBeNull();
    });
});

describe('视图模式——落盘', () => {
    it('切只看回复写 "core"；切回全部删键（缺省态不落盘）', () => {
        window.viewModeSwap('core');
        expect(localStorage.getItem(VIEW_KEY)).toBe('core');
        window.viewModeSwap('all');
        expect(localStorage.getItem(VIEW_KEY)).toBeNull();
    });

    it('切代码写 "code" + 替代视图容器生效（body.vm-alt / data-view / 按钮名）', () => {
        window.viewModeSwap('code');
        expect(localStorage.getItem(VIEW_KEY)).toBe('code');
        expect(document.body.classList.contains('vm-alt')).toBe(true);
        expect(altBox().getAttribute('data-view')).toBe('code');
        expect(viewCur().textContent).toBe('代码');
        expect(viewHead().classList.contains('on')).toBe(true);
    });

    it('面板条目点击 = 切模式 + 关面板', () => {
        window.chatViewPanelToggle();
        expect(document.getElementById('chatViewPanel').style.display).toBe('block');
        window.chatViewModePick('report');
        expect(document.getElementById('chatViewPanel').style.display).toBe('none');
        expect(viewCur().textContent).toBe('报告');
        expect(localStorage.getItem(VIEW_KEY)).toBe('report');
    });
});

describe('视图模式——刷新恢复', () => {
    it('viewModeRestore 恢复只看回复——替代视图容器 / 按钮名 / body 类三处同源', () => {
        localStorage.setItem(VIEW_KEY, 'core');
        window.viewModeRestore();
        expect(document.body.classList.contains('vm-alt')).toBe(true);
        expect(altBox().getAttribute('data-view')).toBe('core');
        expect(viewCur().textContent).toBe('只看回复');
    });

    it('旧键 chat.coreOnly="1" 迁移为只看回复（无新键时）', () => {
        localStorage.setItem(CORE_KEY, '1');
        window.viewModeRestore();
        expect(altBox().getAttribute('data-view')).toBe('core');
        expect(viewCur().textContent).toBe('只看回复');
    });

    it('无记录时保持全部（无替代视图）', () => {
        window.viewModeRestore();
        expect(document.body.classList.contains('vm-alt')).toBe(false);
        expect(viewCur().textContent).toBe('全部');
    });
});

describe('视图模式——替代视图渲染（2026-11-15）', () => {
    /// 一份小样本：用户输入 → 思考 → 工具卡（成功）→ 正文（含代码块）→ 工具卡（失败）
    function seedMixed() {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '看一下构建' } });
        appendItem({ type: 'reason', msgIndex: 2, payload: { text: '先读日志', chars: 4, durMs: 1000, cps: 4 } });
        appendItem({
            type: 'toolcard', msgIndex: 3,
            payload: { name: 'text-read', arguments: '{"path":"ccbp:L1/00-ROUTE.md"}', result: '{"ok":true,"items":1}', durMs: 12 }
        });
        appendItem({
            type: 'text', msgIndex: 4,
            payload: { text: '结论：编译通过。\n\n```go\nfunc main() {}\n```\n\n后续看表格：\n\n| 项 | 值 |\n|:--|:--|\n| 编译 | 0 错 |' }
        });
        appendItem({
            type: 'toolcard', msgIndex: 5,
            payload: { name: 'text-write', arguments: '{"path":"mau:tools/x.py","content":"..."}', result: 'ERR|BAD_PATH|不存在', durMs: 3 }
        });
        appendItem({ type: 'text', msgIndex: 6, payload: { text: '补充一句不含代码的说明。' } });
    }

    it('只看回复：只渲染 user / text（思考与工具卡不进替代视图）', () => {
        seedMixed();
        window.viewModeSwap('core');
        const rows = altBox().querySelectorAll('.chat-row');
        expect(rows.length).toBe(3);   // user + 两段 text（含代码那段与纯文段）
        expect(altBox().querySelector('[data-type="user"]')).not.toBeNull();
        expect(altBox().querySelector('[data-type="text"]')).not.toBeNull();
        expect(altBox().querySelector('[data-type="toolcard"]')).toBeNull();
        expect(altBox().querySelector('[data-type="reason"]')).toBeNull();
    });

    it('只看回复：注入报告工具包下拉（运行模式内）——跟随本猫 + 各包 · 不显示工具明细', () => {
        window.toolPackState.packs = [
            { id: 'mau', name: 'Mau CLI', toolCount: 84 },
            { id: 'dsh', name: 'deepseek-harness', toolCount: 24 }
        ];
        window.toolPackState.loaded = true;
        appendItem({
            type: 'inject_report', msgIndex: 1,
            payload: {
                files: [{ file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 1200, chars: 1200 }],
                total: 1, ok: 1, missing: 0, failed: 0,
                toolGroups: [{ group: 'TextCat', tools: [{ name: 'text-read', desc: '' }] }],
                toolPack: 'mau'
            }
        });
        window.viewModeSwap('core');
        const line = altBox().querySelector('.ir-toolpack-line');
        expect(line).not.toBeNull();
        const sel = line.querySelector('select[data-ir-pack]');
        expect(sel).not.toBeNull();
        expect(sel.value).toBe('mau');
        expect(sel.options.length).toBe(3);
        expect(sel.options[0].textContent).toContain('跟随本猫');
        expect(sel.options[1].textContent).toBe('Mau CLI');
        expect(sel.options[2].textContent).toBe('deepseek-harness');
        expect(line.textContent).not.toContain('text-read');
    });

    it('注入报告重排——运行模式内 / 外两区（模式内：运行模式/基础挂载/项目挂载/L3挂载/工具包；模式外：挂载项目/自动识别）', () => {
        window.toolPackState.packs = [{ id: 'mau', name: 'Mau CLI', toolCount: 84 }];
        window.toolPackState.loaded = true;
        const row = window.buildInjectReportBlock({
            files: [{ file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 }],
            total: 1, ok: 1, missing: 0, failed: 0, toolGroups: [],
            mount: 'Mau', mountLevel: 2, mountAuto: true, mountDesc: '一句话',
            toolPack: 'mau', modeLabel: 'Rushiera：high：max',
            baseMountId: 'mau-default', baseMountName: 'Mau默认', projectMount: 'full'
        });
        document.getElementById('chatMsgs').appendChild(row);
        const zone = row.querySelector('.ir-zone-mode');
        expect(zone).not.toBeNull();
        const modeText = zone.textContent;
        expect(modeText).toContain('运行模式内');
        // 区头第一排：运行模式（端点）/ 当前模型 两个下拉（替代原 modeLabel 纯文本；缺 endpointName/model 键从 modeLabel 拆段）
        expect(zone.querySelector('.ir-zone-head [data-ir-endpoint]').value).toBe('Rushiera');
        expect(zone.querySelector('.ir-zone-head [data-ir-model]').value).toBe('high');
        expect(modeText).toContain('Mau默认');
        expect(modeText).toContain('完整：档案+Job');
        expect(modeText).toContain('专家');
        const out = row.querySelector('.ir-zone-out');
        expect(out).not.toBeNull();
        expect(out.textContent).toContain('运行模式外');
        expect(out.querySelector('[data-ir-mount]')).not.toBeNull();
        expect(out.querySelector('[data-ir-auto]')).not.toBeNull();
        // 档位下拉在运行模式内区
        expect(zone.querySelector('select[data-ir-level]')).not.toBeNull();
        // 工具包选择器在运行模式内区（工具组头不再重复）
        expect(zone.querySelector('select[data-ir-pack]')).not.toBeNull();
        expect(row.querySelectorAll('.ir-tools-head [data-ir-pack]').length).toBe(0);
    });

    it('代码：终端风格——代码段直接拼接、无气泡无头行（v10：三项全关 = 纯代码）', () => {
        seedMixed();
        appendItem({ type: 'text', msgIndex: 6, payload: { text: '这一段没有代码' } });
        codeMode(false, false, false);
        expect(altBox().querySelector('.vx-cmd')).not.toBeNull();
        expect(altBox().querySelector('.chat-bubble')).toBeNull();
        expect(altBox().querySelector('.vx-cmd-think')).toBeNull();   // 首行关：Think 无代码不出内容
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(1);
        expect(altBox().textContent).toContain('func main()');
        // v6（2026-11-15 用户要求）——reply 叙述也进白名单：叙述行以 ⏺ 起头，代码段仍是 <pre>
        expect(altBox().textContent).toContain('结论：编译通过');
        const says = altBox().querySelectorAll('.vx-cmd-say:not(.vx-cmd-think)');
        expect(says.length).toBeGreaterThan(0);
        // v9：⏺ 前缀改 CSS 伪元素（编辑文本不含装饰），DOM 文本只留正文
        expect(says[0].classList.contains('vx-cmd-reply')).toBe(true);
        expect(says[0].textContent).not.toContain('⏺');
    });

    it('代码：用户输入也进来（v7——`❯` 提示符不再带「你」标签）', () => {
        seedMixed();
        codeMode(false, false, false);
        const u = altBox().querySelector('.vx-cmd-user');
        expect(u).not.toBeNull();
        expect(u.textContent).toContain('看一下构建');
        expect(u.textContent).not.toContain('❯');   // v9：❯ 由 CSS 伪元素出（编辑文本不含）
        expect(u.textContent).not.toContain('你');
    });

    it('工具开关：用户输入进视图，工具命令行同时保留（v10：工具 = 开）', () => {
        seedMixed();
        codeMode(true, false, false);
        expect(altBox().querySelector('.vx-cmd-user').textContent).toContain('看一下构建');
        expect(altBox().textContent).toContain('❯ text-read');
        expect(altBox().querySelector('.vx-cmd-out')).not.toBeNull();
    });

    it('工具决策持久块：工具开关开 → 命令行 `⚒ 工具决策 <名> · N 字符`；关 → 不显示', () => {
        appendItem({ type: 'toolcalls', ts: 1, msgIndex: -1, payload: { calls: [{ name: 'text-write', chars: 5000, tail: 'abcdef' }] } });
        codeMode(true, false, false);
        const line = altBox().querySelector('.vx-cmd-line');
        expect(line).not.toBeNull();
        expect(line.textContent).toContain('工具决策');
        expect(line.textContent).toContain('text-write');
        expect(line.textContent).toContain('5000 字符');
        codeMode(false, false, false);
        expect(altBox().textContent).not.toContain('工具决策');
    });

    it('代码：工具决策持久块到达即收口 live toolcallsse（不留两份）', () => {
        codeMode(true, false, false);
        window.vmAltLiveApply('toolcallsse', JSON.stringify({ calls: [{ name: 'time', chars: 2, tail: '{}' }] }));
        expect(altBox().querySelector('.vm-live')).not.toBeNull();
        appendItem({ type: 'toolcalls', ts: 2, msgIndex: -1, payload: { calls: [{ name: 'time', chars: 2, tail: '{}' }] } });
        expect(altBox().querySelector('.vm-live')).toBeNull();
        window.vmRenderAlt();
        expect(altBox().textContent).toContain('工具决策');
    });

    it('代码：正文没围栏的缩进代码段也进视图（2026-11-15 v4 放宽）', () => {
        appendItem({
            type: 'text', msgIndex: 1,
            payload: { text: '构建如下：\n\n    function f() {\n        return 1;\n    }\n\n完。' }
        });
        codeMode(false, false, false);
        const pres = altBox().querySelectorAll('.vx-cmd-code');
        expect(pres.length).toBe(1);
        expect(pres[0].textContent).toContain('function f()');
        // v6：前后叙述同样显示（代码段与叙述按原文顺序并排）
        expect(altBox().textContent).toContain('构建如下');
        expect(altBox().textContent).toContain('完。');
    });

    it('代码：正文里的 markdown 标题不当代码（宽松判据的误报防护）', () => {
        appendItem({ type: 'text', msgIndex: 1, payload: { text: '## 小标题\n\n正文一段。' } });
        codeMode(false, false, false);
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(0);
    });

    it('代码：流式代码就地打印（节点身份保持 + 逐字增长 + 段结束移除）', () => {
        codeMode(false, false, false);
        window.vmAltLiveApply('replysse', '```js\nlet a = 1;\n```');
        const pres = altBox().querySelectorAll('[data-vmlive]');
        expect(pres.length).toBe(1);
        expect(pres[0].textContent).toBe('let a = 1;');
        // 第二帧增长——同一节点身份（不重建），文本变长
        window.vmAltLiveApply('replysse', '```js\nlet a = 1;\nlet b = 2;\n```');
        const pres2 = altBox().querySelectorAll('[data-vmlive]');
        expect(pres2.length).toBe(1);
        expect(pres2[0]).toBe(pres[0]);
        expect(pres2[0].textContent).toBe('let a = 1;\nlet b = 2;');
        expect(altBox().querySelector('.vx-cmd-live-tail')).not.toBeNull();
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);
        expect(altBox().querySelector('.vx-cmd-live-tail')).toBeNull();
    });

    it('代码：叙述阶段流式出叙述块（v6——reply 叙述进 cmd 视图）', () => {
        codeMode(false, false, false);
        window.vmAltLiveApply('replysse', '我先想一下这个问题该怎么写。');
        const say = altBox().querySelector('.vx-cmd-say[data-vmlive]');
        expect(say).not.toBeNull();
        expect(say.textContent).toContain('我先想一下');
        expect(altBox().querySelector('.vx-cmd-live-tail')).not.toBeNull();
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);
    });

    it('实时文本前缀增量——新帧只追加差值（与全部视图打字机同思路）', () => {
        window.viewModeSwap('core');
        window.vmAltLiveApply('replysse', 'abc');
        const body = altBox().querySelector('.vm-live-body');
        expect(body.textContent).toBe('abc');
        expect(body.childNodes.length).toBe(1);
        window.vmAltLiveApply('replysse', 'abcdef');
        expect(body.textContent).toBe('abcdef');
        expect(body.childNodes.length).toBe(2);   // 只 append 了 'def'，没重写整段
        // 回退（非前缀）→ 全量重写
        window.vmAltLiveApply('replysse', 'xy');
        expect(body.textContent).toBe('xy');
        expect(body.childNodes.length).toBe(1);
        window.vmAltLiveApply('empty', '');
    });

    it('代码：Think 里的代码段也进视图（围栏 + 松散行 + 注释保留）', () => {
        appendItem({
            type: 'reason', msgIndex: 1,
            payload: { text: '先想一下：\n\n```js\n// 注释保留\nconst a = 1;\n```\n\n然后松散代码：\n\n    function f() {\n        return a;\n    }\n\n收尾说明。', chars: 60, durMs: 1000, cps: 5 }
        });
        codeMode(false, false, false);
        const pres = altBox().querySelectorAll('.vx-cmd-code');
        expect(pres.length).toBe(2);
        expect(pres[0].textContent).toContain('// 注释保留');
        expect(pres[1].textContent).toContain('function f()');
        expect(altBox().textContent).not.toContain('收尾说明');
        expect(altBox().textContent).not.toContain('Think');
    });

    it('代码：Think 无代码段时不出内容（首行关 / 无工具 = 终端空态）', () => {
        appendItem({ type: 'reason', payload: { text: '先想一下，没有代码。', chars: 9, durMs: 10, cps: 1 } });
        codeMode(false, false, false);
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(0);
        expect(altBox().textContent).toContain('没有可显示的内容');
    });

    it('工具开 + 首行关：Think 无代码段仍不出首行（v10 开关组合）', () => {
        appendItem({ type: 'reason', payload: { text: '先想一下，没有代码。', chars: 9, durMs: 10, cps: 1 } });
        codeMode(true, false, false);
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(0);
        expect(altBox().querySelector('.vx-cmd-think')).toBeNull();
    });

    it('首行开：Think 无代码露首行（首行够长只露一行）', () => {
        appendItem({
            type: 'reason',
            payload: { text: '这是一段足够长的思考首行。\n第二行不该出现。', chars: 24, durMs: 10, cps: 1 }
        });
        codeMode(true, true, false);
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(0);
        const head = altBox().querySelector('.vx-cmd-think');
        expect(head).not.toBeNull();
        expect(head.textContent).toContain('💭 这是一段足够长的思考首行。');
        expect(head.textContent).not.toContain('第二行不该出现');
        expect(altBox().textContent).not.toContain('没有可显示的内容');
    });

    it('首行开：首行 <10 字露两行——第二行为空时找下一非空行', () => {
        appendItem({
            type: 'reason',
            payload: { text: '先看。\n\n\n第二行内容在这里。\n第三行不该出现。', chars: 30, durMs: 10, cps: 1 }
        });
        codeMode(true, true, false);
        const head = altBox().querySelector('.vx-cmd-think');
        expect(head).not.toBeNull();
        expect(head.textContent).toContain('先看。');
        expect(head.textContent).toContain('第二行内容在这里。');
        expect(head.textContent).not.toContain('第三行不该出现');
    });

    it('代码：散文单行与行内代码不误判（真链路三样本）', () => {
        appendItem({
            type: 'reason',
            payload: {
                text: '也许更好的解释：diffs/files 档现在只显示代码块和工具卡\n'
                    + '好，代码块结构：`<div class="md-copy"><pre><code>`\n'
                    + '原数组从 `var VIEW_SPECS = [` 到 `];`（462 行）',
                chars: 90, durMs: 1000, cps: 5
            }
        });
        codeMode(false, false, false);
        expect(altBox().querySelectorAll('.vx-cmd-code').length).toBe(0);
    });

    it('代码：Think 里的单行注释保留（注释格式也要显示）', () => {
        appendItem({
            type: 'reason',
            payload: { text: '先记一笔：\n\n// 下一轮改这里\n', chars: 20, durMs: 1000, cps: 5 }
        });
        codeMode(false, false, false);
        const pres = altBox().querySelectorAll('.vx-cmd-code');
        expect(pres.length).toBe(1);
        expect(pres[0].textContent).toContain('// 下一轮改这里');
    });

    it('改动面：写操作卡 + 代码 + 回复摘要行与回执首行（统计已独立成档）', () => {
        seedMixed();
        window.viewModeSwap('diffs');
        expect(altBox().querySelectorAll('.chat-row[data-type="toolcard"]').length).toBe(1);
        expect(altBox().querySelectorAll('.vm-say').length).toBeGreaterThan(0);
        expect(altBox().querySelectorAll('.vm-receipt').length).toBe(1);
        expect(altBox().textContent).toContain('结论');
        expect(altBox().querySelector('.vx-sep')).toBeNull();
    });

    it('改动统计：卡片 + 按目标聚合表（独立档）', () => {
        seedMixed();
        window.viewModeSwap('diffsStats');
        expect(altBox().querySelectorAll('.vx-card').length).toBe(6);
        expect(altBox().textContent).toContain('改动统计');
        expect(altBox().textContent).toContain('目标文件');
        expect(altBox().textContent).toContain('mau:tools/x.py');
        expect(altBox().textContent).toContain('text-write');
        expect(altBox().textContent).toContain('失败');
    });

    it('文件面：文件类工具卡带回执首行 + 正文摘要行（统计已独立成档）', () => {
        seedMixed();
        window.viewModeSwap('files');
        expect(altBox().querySelectorAll('.chat-row[data-type="toolcard"]').length).toBe(2);
        expect(altBox().querySelectorAll('.vm-receipt').length).toBe(2);
        expect(altBox().querySelectorAll('.vm-say').length).toBeGreaterThan(0);
        expect(altBox().querySelector('.vx-sep')).toBeNull();
    });

    it('文件统计：四类分布 + 工具 / 文件两张表（独立档）', () => {
        seedMixed();
        window.viewModeSwap('filesStats');
        expect(altBox().querySelectorAll('.vx-card').length).toBe(10);
        expect(altBox().textContent).toContain('文件统计');
        expect(altBox().textContent).toContain('读');
        expect(altBox().textContent).toContain('写');
        expect(altBox().textContent).toContain('ccbp:L1/00-ROUTE.md');
        expect(altBox().querySelectorAll('.vx-table').length).toBe(2);
    });

    // ── v6（2026-11-15）——reply 白名单 / 终端输入条 / 轮末块不显示 / 完整补回复 / 目标精确化 ──
    it('代码：回复叙述与代码段同序（v6——reply 进白名单）', () => {
        appendItem({ type: 'text', msgIndex: 1, payload: { text: '先说明一句。\n\n```js\nconst a = 1;\n```\n\n结论：好。' } });
        codeMode(false, false, false);
        // v9：片段包进 .vx-cmd-text（编辑面容器）——同序判据看它
        const box = altBox().querySelector('.vx-cmd-text');
        expect(box).not.toBeNull();
        const kinds = [];
        for (let i = 0; i < box.children.length; i++) {
            const c = box.children[i];
            if (c.classList.contains('vx-cmd-code')) { kinds.push('code'); }
            if (c.classList.contains('vx-cmd-say')) { kinds.push('say'); }
        }
        expect(kinds).toEqual(['say', 'code', 'say']);
        expect(box.children[0].textContent).toContain('先说明一句');
        expect(box.children[2].textContent).toContain('结论：好');
    });

    it('终端输入条：代码档隐藏大输入框（body.vm-cmd），草稿随切档迁移；旧档 id 迁移到合并档（v10）', () => {
        expect(document.getElementById('chatCmdBar')).not.toBeNull();
        expect(document.getElementById('chatCmdInput')).not.toBeNull();
        inputBox().value = '看下构建';
        window.viewModeSwap('code');
        expect(document.body.classList.contains('vm-cmd')).toBe(true);
        expect(document.getElementById('chatCmdInput').value).toBe('看下构建');
        expect(viewCur().textContent).toBe('代码');
        // 旧档 id（v10 前存储的 codetool*）——按原组合迁移到 code + 三项开关
        window.viewModeSwap('codetoolhead');
        expect(document.body.classList.contains('vm-cmd')).toBe(true);
        expect(viewCur().textContent).toBe('代码');
        expect(window.vmCodeOpts).toEqual({ tools: true, head: true, reply: false });
        window.viewModeSwap('all');
        expect(document.body.classList.contains('vm-cmd')).toBe(false);
        expect(inputBox().value).toBe('看下构建');
    });

    it('终端输入条：Enter 发送走同一 Chat 前缀通道（v6）', async () => {
        const calls = captureFetch();
        window.viewModeSwap('code');
        const cmd = document.getElementById('chatCmdInput');
        cmd.value = '上工 Mau';
        cmd.dispatchEvent(keyEvent('Enter'));
        await flushMicro();
        expect(calls.length).toBe(1);
        expect(calls[0].url).toBe('/api/v1/command');
        expect(JSON.parse(calls[0].opt.body).text).toBe('Chat 上工 Mau');
        expect(cmd.value).toBe('');
        expect(inputBox().value).toBe('');
    });

    it('轮末块不显示——roundsum / roundsummary 不挂 DOM（全部里也不显示），数据仍在（v6）', () => {
        window.persistAppend([
            { type: 'user', payload: { text: '问题' } },
            { type: 'roundsum', payload: { data: { prompt: 10, completion: 5, elapsedMs: 1000 } } },
            { type: 'roundsummary', payload: { text: '一句话总结' } }
        ]);
        expect(msgs().querySelectorAll('.chat-row[data-type="roundsum"]').length).toBe(0);
        expect(msgs().querySelectorAll('.chat-row[data-type="roundsummary"]').length).toBe(0);
        expect(msgs().textContent).not.toContain('📊 Round');
        expect(window.vmItems.length).toBe(3);   // 数据照常进索引（轮览 / 简报 / 统计消费）
        window.viewModeSwap('rounds');
        expect(altBox().textContent).toContain('问题');
    });

    it('完整：本轮回复补在尾部并标注「未入档」（v6——下一轮将发出）', async () => {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '这轮问题' } });
        appendItem({ type: 'text', msgIndex: 2, payload: { text: '本轮回复正文（尚未落档）' } });
        globalThis.fetch = async () => ({
            ok: true,
            json: async () => ({
                ok: true, count: 2, chars: 20, tokens: 5, estimated: true, path: 'x.txt',
                items: [
                    { i: 1, role: 'system', chars: 3, time: 0, truncated: false, content: 'sys' },
                    { i: 2, role: 'user', chars: 4, time: 0, truncated: false, content: '这轮问题' }
                ]
            })
        });
        window.vmFullCtxCache = { at: 0, data: null, error: '' };
        window.viewModeSwap('full');
        await new Promise((r) => setTimeout(r, 0));
        expect(altBox().textContent).toContain('未入档（下一轮将发出）');
        expect(altBox().textContent).toContain('本轮回复正文（尚未落档）');
    });

    it('完整：留档已含回复则不重复补（v6 去重）', async () => {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '这轮问题' } });
        appendItem({ type: 'text', msgIndex: 2, payload: { text: '本轮回复正文' } });
        globalThis.fetch = async () => ({
            ok: true,
            json: async () => ({
                ok: true, count: 3, chars: 30, tokens: 5, estimated: true, path: 'x.txt',
                items: [
                    { i: 1, role: 'system', chars: 3, time: 0, truncated: false, content: 'sys' },
                    { i: 2, role: 'user', chars: 4, time: 0, truncated: false, content: '这轮问题' },
                    { i: 3, role: 'assistant', chars: 6, time: 0, truncated: false, content: '本轮回复正文' }
                ]
            })
        });
        window.vmFullCtxCache = { at: 0, data: null, error: '' };
        window.viewModeSwap('full');
        await new Promise((r) => setTimeout(r, 0));
        expect(altBox().textContent).not.toContain('未入档');
    });

    it('改动统计：目标按工具语义提取（file-move src → dest / 配置键不是路径）（v6）', () => {
        appendItem({ type: 'toolcard', payload: { name: 'file-move', arguments: '{"src":"mauout:html/a.js","dest":"mauout:html/b.js"}', result: 'ok' } });
        appendItem({ type: 'toolcard', payload: { name: 'text-replace', arguments: '{"path":"D:\\\\Mau\\\\MauOut\\\\html\\\\js\\\\chat\\\\view-alt.js","old":"a","new":"b"}', result: 'ok' } });
        appendItem({ type: 'toolcard', payload: { name: 'config-set', arguments: '{"key":"ui.chat_font_size","value":"14"}', result: 'ok' } });
        window.viewModeSwap('diffsStats');
        expect(altBox().textContent).toContain('mauout:html/a.js → mauout:html/b.js');
        expect(altBox().textContent).toContain('D:/Mau/MauOut/html/js/chat/view-alt.js');
        expect(altBox().textContent).toContain('ui.chat_font_size');
        expect(altBox().textContent).not.toContain('(未标路径)');
    });

    it('文件统计：目录类目标标目录、路径归一（同一文件不同斜杠写法合并）（v6）', () => {
        appendItem({ type: 'toolcard', payload: { name: 'text-grep', arguments: '{"dir":"mauout:html","keyword":"x"}', result: 'a.js:1' } });
        appendItem({ type: 'toolcard', payload: { name: 'text-read', arguments: '{"path":"D:\\\\Mau\\\\MauOut\\\\html\\\\a.js"}', result: 'x' } });
        appendItem({ type: 'toolcard', payload: { name: 'file-stat', arguments: '{"path":"D:/Mau/MauOut/html/a.js"}', result: 'ok' } });
        window.viewModeSwap('filesStats');
        const text = altBox().textContent;
        expect(text).toContain('mauout:html/');
        expect(text).toContain('目录');
        const tables = altBox().querySelectorAll('.vx-table');
        const rows = tables[tables.length - 1].querySelectorAll('tbody tr');
        const names = [];
        for (let i = 0; i < rows.length; i++) {
            names.push(rows[i].querySelector('td').textContent);
        }
        const hit = names.filter((n) => n.indexOf('MauOut/html/a.js') >= 0);
        expect(hit.length).toBe(1);
        expect(hit[0]).toContain('文件');
    });

    it('完整：拉 /api/v1/fullctx 渲染全量条目（角色 / 序号 / 全文 pre）', async () => {
        globalThis.fetch = async () => ({
            ok: true,
            json: async () => ({
                ok: true, count: 2, chars: 12, tokens: 5, estimated: true, path: 'x.txt',
                items: [
                    { i: 1, role: 'system', chars: 3, time: 0, truncated: false, content: 'sys' },
                    { i: 2, role: 'user', chars: 9, time: 1700000000000, truncated: true, content: 'hello world' }
                ]
            })
        });
        window.viewModeSwap('full');
        await new Promise((r) => setTimeout(r, 0));
        expect(altBox().querySelector('.vx-raw')).not.toBeNull();
        expect(altBox().querySelectorAll('.vx-raw').length).toBe(1);
        expect(altBox().textContent).toContain('hello world');
        expect(altBox().textContent).toContain('已截断');
        expect(altBox().textContent).toContain('[#1 系统');
    });

    it('完整：新块到达 → 指纹变 → 先画旧快照 + 延时确认拉一次并重画（v11）', async () => {
        window.VM_FULLCTX_MIN_GAP = 0;   // 关掉节流窗口——延时确认立即到点
        let calls = 0;
        globalThis.fetch = async () => {
            calls += 1;
            return {
                ok: true,
                json: async () => ({
                    ok: true, count: 1, chars: 3, tokens: 1, estimated: false, path: 'x.txt',
                    items: [{ i: 1, role: 'user', chars: 3, time: 0, truncated: false, content: 'abc' }]
                })
            };
        };
        window.viewModeSwap('full');
        await new Promise((r) => setTimeout(r, 0));
        expect(calls).toBe(1);
        expect(altBox().textContent).toContain('abc');
        // 指纹未变——重绘直接用缓存，不重复请求（切档来回也不打请求）
        window.vmRenderAlt();
        await new Promise((r) => setTimeout(r, 0));
        expect(calls).toBe(1);
        // 新块到达——指纹变 → 旧快照立刻重画（尾部「未入档」按本地条目算）→ 延时确认再拉一次
        appendItem({ type: 'user', payload: { text: '问一句' } });   // 未入档条以「最后一条 user」为界
        appendItem({ type: 'text', payload: { text: '新回复正文' } });
        window.vmRenderAlt();
        expect(altBox().textContent).toContain('新回复正文');
        await new Promise((r) => setTimeout(r, 0));
        expect(calls).toBe(2);
        // 连续两批新块——延时确认合并成一次请求
        appendItem({ type: 'text', payload: { text: '第二批' } });
        window.vmRenderAlt();
        appendItem({ type: 'text', payload: { text: '第三批' } });
        window.vmRenderAlt();
        await new Promise((r) => setTimeout(r, 0));
        expect(calls).toBe(3);
    });

    it('环境：state 段运行态一屏（运行态 / tokens / 连接 / 队列）', () => {
        window.stateApply({
            runState: 'idle', requests: 3,
            tokens: { context: 1200, count: 5, prompt: 100, completion: 50, sessionRate: 0.5 },
            meta: { contextChars: 2400, sessionId: 's-1' },
            conn: { clients: 1 },
            note: { entries: [{}, {}] },
            pending: { entries: [{}] },
            delay: { entries: [] }
        });
        window.viewModeSwap('env');
        expect(altBox().querySelectorAll('.vx-card').length).toBe(6);
        expect(altBox().textContent).toContain('idle');
        expect(altBox().textContent).toContain('token 面');
        expect(altBox().textContent).toContain('Note');
    });

    it('报告：叙述 + 思考（Think 里的代码段剔除，不放出代码）', () => {
        appendItem({
            type: 'reason', msgIndex: 2,
            payload: { text: '想一下：\n\n```js\nconst a = 1;\n```\n\n结论是 A。', chars: 30, durMs: 1, cps: 1 }
        });
        appendItem({ type: 'text', msgIndex: 3, payload: { text: '正文一段' } });
        window.viewModeSwap('report');
        const think = altBox().querySelector('.chat-think');
        expect(think).not.toBeNull();
        expect(think.textContent).toContain('结论是 A');
        expect(think.textContent).not.toContain('const a = 1');
        expect(altBox().textContent).toContain('正文一段');
    });

    it('旧档已删：只看我 / 只看回复 / 只看思考 / 只看工具 / 纯文本 / 表格 不再是档位', () => {
        expect(window.viewSpecOf('mine')).toBeNull();
        expect(window.viewSpecOf('reply')).toBeNull();
        expect(window.viewSpecOf('think')).toBeNull();
        expect(window.viewSpecOf('tools')).toBeNull();
        expect(window.viewSpecOf('plain')).toBeNull();     // 2026-11-15 v11：报告面删「纯文本」
        expect(window.viewSpecOf('tables')).toBeNull();    // 2026-11-15 v11：报告面删「表格」
        // 已知旧档 id 传入 → 回落「全部」，不落替代视图
        window.viewModeSwap('mine');
        expect(document.body.classList.contains('vm-alt')).toBe(false);
        expect(window.viewMode).toBe('all');
        // 存量脏键（删掉的档）刷新后回落「全部」并把键清掉（不留无效值）
        localStorage.setItem(VIEW_KEY, 'tables');
        window.viewModeSwap('all');
        window.viewModeRestore();
        expect(window.viewMode).toBe('all');
        expect(localStorage.getItem(VIEW_KEY)).toBeNull();
    });

    it('错误：只留失败工具卡', () => {
        seedMixed();
        window.viewModeSwap('error');
        const rows = altBox().querySelectorAll('.chat-row[data-type="toolcard"]');
        expect(rows.length).toBe(1);
        expect(rows[0].classList.contains('err')).toBe(true);
    });

    it('简报：一轮一行 + 汇总卡 + 会话用量', () => {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '第一轮' } });
        appendItem({ type: 'text', msgIndex: 2, payload: { text: '回复一' } });
        appendItem({ type: 'roundsum', msgIndex: 3, payload: { data: { prompt: 100, completion: 20, elapsedMs: 3000, toolCount: 1 } } });
        appendItem({ type: 'user', msgIndex: 4, payload: { text: '第二轮' } });
        appendItem({ type: 'roundsum', msgIndex: 5, payload: { data: { prompt: 50, completion: 10, elapsedMs: 1000, toolCount: 0 } } });
        window.stateApply({ tokens: { sessionPrompt: 900, sessionCompletion: 90, sessionRate: 0.25 } });
        window.viewModeSwap('brief');
        expect(altBox().querySelectorAll('.vx-card').length).toBe(6);
        expect(altBox().textContent).toContain('总用时');
        expect(altBox().textContent).toContain('会话用量');
        expect(altBox().textContent).toContain('第二轮');
    });

    it('图片：只留含图片包裹的段（.chat-imgs）', () => {
        appendItem({ type: 'text', payload: { text: '无图一段' } });
        appendItem({ type: 'text', payload: { text: '[image-open]\n图片1-1：D:/a.png\n[image-end]\n正文' } });
        window.viewModeSwap('img');
        const rows = altBox().querySelectorAll('.chat-row');
        expect(rows.length).toBe(1);
        expect(rows[0].querySelector('.chat-imgs')).not.toBeNull();
    });

    it('待办：只留含任务清单的段（- [ ] 标记）', () => {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '普通一句' } });
        appendItem({ type: 'user', msgIndex: 2, payload: { text: '- [ ] 待做\n- [x] 已做' } });
        window.viewModeSwap('todo');
        const rows = altBox().querySelectorAll('.chat-row');
        expect(rows.length).toBe(1);
        expect(rows[0].textContent).toContain('待做');
    });

    it('本轮：只渲染最后一个 user 起的内容', () => {
        appendItem({ type: 'user', msgIndex: 1, payload: { text: '第一轮' } });
        appendItem({ type: 'text', msgIndex: 2, payload: { text: '第一轮回复' } });
        appendItem({ type: 'user', msgIndex: 3, payload: { text: '第二轮' } });
        appendItem({ type: 'text', msgIndex: 4, payload: { text: '第二轮回复' } });
        window.viewModeSwap('round');
        const rows = altBox().querySelectorAll('.chat-row');
        expect(rows.length).toBe(2);
        expect(altBox().textContent).toContain('第二轮');
        expect(altBox().textContent).not.toContain('第一轮回复');
    });

    it('工具台账：顶部先统计 + 一行一次调用', () => {
        seedMixed();
        window.viewModeSwap('ledger');
        expect(altBox().textContent).toContain('统计');
        expect(altBox().querySelector('.vx-sep')).not.toBeNull();
        const wraps = altBox().querySelectorAll('.vx-wrap');
        const table = wraps[wraps.length - 1].querySelector('.vx-table');
        const rows = table.querySelectorAll('tbody tr');
        expect(rows.length).toBe(2);
        expect(altBox().textContent).toContain('text-read');
        expect(altBox().textContent).toContain('text-write');
    });

    it('统计：块数 / 轮数 / 工具数 / 失败数 + 前文面 + 用量（9 卡）', () => {
        seedMixed();
        window.stateApply({ tokens: { context: 1500, count: 6, prompt: 120, completion: 40, sessionRate: 0.3 }, meta: { contextChars: 3000 } });
        window.viewModeSwap('stats');
        const cards = altBox().querySelectorAll('.vx-card');
        expect(cards.length).toBe(9);
        expect(altBox().textContent).toContain('工具调用');
        expect(altBox().textContent).toContain('思考总量');
        expect(altBox().textContent).toContain('平均回复');
        expect(altBox().textContent).toContain('失败');
        expect(altBox().textContent).toContain('前文面');
        expect(altBox().textContent).toContain('前文 tokens');
        expect(altBox().textContent).toContain('会话命中率');
    });

    it('文本流：正文连成文档（引用块 + MD 渲染）', () => {
        seedMixed();
        window.viewModeSwap('flow');
        const flow = altBox().querySelector('.vx-flow');
        expect(flow).not.toBeNull();
        expect(flow.querySelector('blockquote').textContent).toContain('看一下构建');
        expect(flow.querySelector('pre')).not.toBeNull();
    });

    it('替代视图也挂节点操作条（v9——回滚 / 编辑在替代视图同样可用）', () => {
        seedMixed();
        window.viewModeSwap('core');
        expect(window.nodeActionsSuppressed).toBe(false);
        // 操作条默认零 DOM（点击才浮出）——判据取块上的绑定与浮出行为
        expect(altBox().querySelector('.node-actions')).toBeNull();
        const bubble = altBox().querySelector('.chat-bubble');
        expect(bubble).not.toBeNull();
        bubble.click();
        const bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-rollback').length).toBe(1);
        expect(bar.querySelectorAll('.node-btn-edit').length).toBe(1);
        window.hideNodeActions();
        expect(document.body.querySelector('.node-actions-float')).toBeNull();
    });

    it('代码档：每条 item 挂操作条——user / text 可编辑，Think / 工具行只挂回滚（v9）', () => {
        seedMixed();
        codeMode(true, true, false);   // 首行开：Think 无代码时露首行（reason 行出现在视图里）
        // user 行——操作条含 ⟲ + ✎；编辑目标 = data-vm-edit 正文容器（不含 ❯ 前缀）
        const urow = altBox().querySelector('.vx-cmd-user').closest('.vx-cmd-item');
        expect(urow).not.toBeNull();
        urow.click();
        let bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-rollback').length).toBe(1);
        expect(bar.querySelectorAll('.node-btn-edit').length).toBe(1);
        const editBody = urow.querySelector('[data-vm-edit]');
        expect(editBody).not.toBeNull();
        expect(editBody.textContent).toContain('看一下构建');
        expect(editBody.textContent).not.toContain('❯');
        window.hideNodeActions();
        // Think 行——裁剪渲染面：只挂回滚
        const rbody = altBox().querySelector('.vx-cmd-think-body');
        expect(rbody).not.toBeNull();
        rbody.closest('.vx-cmd-item').click();
        bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-rollback').length).toBe(1);
        expect(bar.querySelectorAll('.node-btn-edit').length).toBe(0);
        window.hideNodeActions();
        // 工具行——只挂回滚
        const crow = altBox().querySelector('.vx-cmd-line').closest('.vx-cmd-item');
        crow.click();
        bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-edit').length).toBe(0);
        window.hideNodeActions();
    });

    it('表格档也挂回滚——台账行 / 轮览行（聚合行不挂编辑，v9）', () => {
        seedMixed();
        window.viewModeSwap('ledger');
        // 台账顶部嵌统计表——取最后一张表（台账本体）的首行
        const tables = altBox().querySelectorAll('.vx-table');
        const tr = tables[tables.length - 1].querySelector('tbody tr');
        expect(tr).not.toBeNull();
        tr.click();
        let bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-rollback').length).toBe(1);
        expect(bar.querySelectorAll('.node-btn-edit').length).toBe(0);
        window.hideNodeActions();
        window.viewModeSwap('rounds');
        const round = altBox().querySelector('.vx-round');
        expect(round).not.toBeNull();
        round.click();
        bar = document.body.querySelector('.node-actions-float');
        expect(bar).not.toBeNull();
        expect(bar.querySelectorAll('.node-btn-rollback').length).toBe(1);
        window.hideNodeActions();
    });

    it('全量重绘后替代视图立即重建（不等防抖）', () => {
        window.viewModeSwap('core');
        window.persistFull([
            { type: 'user', msgIndex: 1, payload: { text: '全量一' } },
            { type: 'text', msgIndex: 2, payload: { text: '全量二' } }
        ]);
        expect(altBox().querySelectorAll('.chat-row').length).toBe(2);
        expect(altBox().textContent).toContain('全量二');
    });

    it('实时尾块：live 段只更新末尾块（不重建整屏），空段即移除', () => {
        seedMixed();
        window.viewModeSwap('core');
        const before = altBox().querySelectorAll('.chat-row').length;
        window.vmAltLiveApply('replysse', '正在写的一半');
        expect(altBox().querySelector('.vm-live')).not.toBeNull();
        expect(altBox().textContent).toContain('正在写的一半');
        expect(altBox().querySelectorAll('.chat-row').length).toBe(before);
        window.vmAltLiveApply('replysse', '正在写的后半');
        expect(altBox().querySelector('.vm-live').textContent).toContain('正在写的后半');
        expect(altBox().querySelector('.vm-live').textContent).not.toContain('正在写的一半');
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelector('.vm-live')).toBeNull();
    });

    it('实时尾块：工具运行中直接显示工具名与参数摘要（v3.1）', () => {
        window.viewModeSwap('core');
        window.vmAltLiveApply('toolrun', JSON.stringify([
            { name: 'text-read', arguments: '{"path":"ccbp:L1/00-ROUTE.md"}' },
            { name: 'text-grep', arguments: '{"dir":"mauout:html","keyword":"vm-live"}' }
        ]));
        const live = altBox().querySelector('.vm-live');
        expect(live).not.toBeNull();
        expect(live.textContent).toContain('text-read');
        expect(live.textContent).toContain('ccbp:L1/00-ROUTE.md');
        expect(live.textContent).toContain('text-grep');
        expect(live.textContent).not.toContain('个');   // 有名字就不再回落到「N 个工具」
        window.vmAltLiveApply('empty', '');
    });

    it('实时尾块：工具决策流（toolcallsse）显示工具名与字符数 + 参数尾巴', () => {
        window.viewModeSwap('core');
        window.vmAltLiveApply('toolcallsse', JSON.stringify({
            calls: [{ name: 'text-write', chars: 5000, tail: '{"path":"a.js","content":"line1' }]
        }));
        const live = altBox().querySelector('.vm-live');
        expect(live).not.toBeNull();
        expect(live.textContent).toContain('工具决策');
        expect(live.textContent).toContain('text-write');
        expect(live.textContent).toContain('5000');
        expect(live.textContent).toContain('line1');
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelector('.vm-live')).toBeNull();
    });

    it('代码档实时——思考只取代码段；回复按「代码 + 叙述」有序（v3.2 · v6 · v8）', () => {
        codeMode(false, false, false);
        // 纯叙述思考：代码档不显示（Think 只放代码——v8 旧两档恢复）
        window.vmAltLiveApply('thinksse', '一段思考，没有代码');
        expect(altBox().querySelector('[data-vmlive]')).toBeNull();
        // 纯叙述回复：出叙述块（v6——reply 进白名单）
        window.vmAltLiveApply('replysse', '一段回复，没有代码');
        const say = altBox().querySelector('[data-vmlive]');
        expect(say).not.toBeNull();
        expect(say.classList.contains('vx-cmd-say')).toBe(true);
        expect(say.textContent).toContain('一段回复');
        window.vmAltLiveApply('empty', '');
        // 工具运行行不进纯代码档
        window.vmAltLiveApply('toolrun', JSON.stringify([{ name: 'text-read', arguments: '{"path":"a"}' }]));
        expect(altBox().querySelector('[data-vmlive]')).toBeNull();
        expect(altBox().querySelector('.vm-live')).toBeNull();
        // 思考里带代码 → 实时出现（只显示代码，叙述不显示）
        window.vmAltLiveApply('thinksse', '想一下：\n\n```js\nconst a = 1;\nconst b = 2;\n```\n\n还没写完');
        const live = altBox().querySelector('[data-vmlive]');
        expect(live).not.toBeNull();
        expect(live.classList.contains('vx-cmd-code')).toBe(true);
        expect(live.textContent).toBe('const a = 1;\nconst b = 2;');
        expect(altBox().textContent).not.toContain('还没写完');
        // 回复里围栏未闭合（流式中）→ 也实时到文末；叙述在代码前作为 say 行
        window.vmAltLiveApply('replysse', '写代码：\n```go\nfunc main() {\n');
        expect(altBox().textContent).toContain('func main()');
        expect(altBox().textContent).toContain('写代码');
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelector('[data-vmlive]')).toBeNull();
    });

    it('首行开：思考无代码露首行（实时；首行 <10 字露两行）', () => {
        codeMode(true, true, false);
        window.vmAltLiveApply('thinksse', '一段思考，没有代码');
        const th = altBox().querySelector('.vx-cmd-think[data-vmlive]');
        expect(th).not.toBeNull();
        expect(th.textContent).toContain('💭 一段思考，没有代码');
        // 首行 <10 字 → 实时也露两行（第二行空则找下一非空行）
        window.vmAltLiveApply('thinksse', '想一想。\n\n补充一行说明。');
        const th2 = altBox().querySelector('.vx-cmd-think[data-vmlive]');
        expect(th2.textContent).toContain('想一想。');
        expect(th2.textContent).toContain('补充一行说明。');
        window.vmAltLiveApply('empty', '');
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);
    });

    it('猫回复开关：终端行 + 回复块（Markdown 气泡，操作条按块挂载）', () => {
        seedMixed();
        codeMode(true, true, true);
        const md = altBox().querySelectorAll('.vx-cmd-md');
        expect(md.length).toBe(2);                       // 两段 text 各一个回复块
        const bubble = md[0].querySelector('.chat-bubble');
        expect(bubble).not.toBeNull();
        expect(bubble.querySelector('.md-block')).not.toBeNull();
        expect(bubble.textContent).toContain('结论：编译通过');
        expect(bubble.querySelector('pre')).not.toBeNull();   // MD 代码块（全部视图同款）
        expect(altBox().querySelector('.node-actions')).toBeNull();   // 操作条默认零 DOM（点击浮出）
        expect(altBox().querySelector('.vx-cmd-user').textContent).toContain('看一下构建');
        expect(altBox().querySelector('.vx-cmd-user').textContent).not.toContain('❯');
        expect(altBox().textContent).toContain('❯ text-read');
        expect(altBox().querySelector('.vx-cmd-think')).not.toBeNull();   // Think 首行仍生效
    });

    it('首行开：Think 落块即收口实时首行——不留「实时 + 持久」两份（v7 修复重合塌陷）', () => {
        codeMode(true, true, false);
        window.vmAltLiveApply('thinksse', '想一想。\n\n补充一行说明。');
        expect(altBox().querySelectorAll('.vx-cmd-think[data-vmlive]').length).toBe(1);
        // append 路（auto=true）——收口后立即重绘，同一任务内完成替换
        window.persistAppend([{
            type: 'reason',
            payload: { text: '想一想。\n\n补充一行说明。', chars: 14, durMs: 10, cps: 1 }
        }], true);
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);   // 实时节点已摘
        const heads = altBox().querySelectorAll('.vx-cmd-think');
        expect(heads.length).toBe(1);                                        // 只剩持久块一份（无需再手动重绘）
        expect(heads[0].getAttribute('data-vmlive')).toBeNull();
        expect(altBox().querySelector('.vx-cmd-live-tail')).toBeNull();
    });

    it('工具开：回复落块即收口实时叙述——同一段只留一份（v7）', () => {
        codeMode(true, false, false);
        window.vmAltLiveApply('replysse', '正在写的回复。');
        expect(altBox().querySelectorAll('.vx-cmd-say[data-vmlive]').length).toBe(1);
        appendItem({ type: 'text', payload: { text: '正在写的回复。' } });
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);
        window.vmRenderAlt();
        expect(altBox().querySelectorAll('.vx-cmd-say').length).toBe(1);
    });

    it('首行开：已落块思考的迟到 live 帧不复活实时段（v7——防「相同段出现又很快消失」）', () => {
        codeMode(true, true, false);
        window.vmAltLiveApply('thinksse', '这一段已经落块了，不要再显示实时块。');
        expect(altBox().querySelectorAll('.vx-cmd-think[data-vmlive]').length).toBe(1);
        window.persistAppend([{
            type: 'reason',
            payload: { text: '这一段已经落块了，不要再显示实时块。', chars: 18, durMs: 10, cps: 1 }
        }], true);
        expect(altBox().querySelectorAll('.vx-cmd-think').length).toBe(1);
        // 迟到 / 同批回放的 live.thinksse——文本被落块文本覆盖 → 主消息流与替代视图都不重建
        window.liveApply({ type: 'thinksse', context: '这一段已经落块了，不要再显示实时块。' });
        expect(altBox().querySelectorAll('[data-vmlive]').length).toBe(0);
        expect(altBox().querySelectorAll('.vx-cmd-think').length).toBe(1);
        // 新一段思考（不被落块文本覆盖）仍然正常实时显示
        window.liveApply({ type: 'thinksse', context: '这是新的一段思考。' });
        expect(altBox().querySelectorAll('.vx-cmd-think[data-vmlive]').length).toBe(1);
        window.liveApply({ type: 'empty' });
    });

    it('只看回复：回复落块即收口实时尾块（v7——不留「实时 + 持久」两份）', () => {
        window.viewModeSwap('core');
        window.vmAltLiveApply('replysse', '正在写的回复。');
        expect(altBox().querySelector('.vm-live')).not.toBeNull();
        appendItem({ type: 'text', payload: { text: '正在写的回复。' } });
        expect(altBox().querySelector('.vm-live')).toBeNull();
        window.vmRenderAlt();
        expect(altBox().textContent).toContain('正在写的回复');
    });

    it('实时尾块带运行用时（0.1 秒分度，v3.3）', () => {
        window.viewModeSwap('core');
        window.vmAltLiveApply('replysse', '正在写');
        const tag = altBox().querySelector('.vm-live .vm-live-tag');
        expect(tag).not.toBeNull();
        expect(/· \d+\.\ds$/.test(tag.textContent)).toBe(true);   // 「 · 0.0s」形态
        // 段切换重置计时——同段续帧不重置
        window.vmAltLiveApply('replysse', '正在写更多');
        expect(altBox().querySelector('.vm-live .vm-live-tag').textContent).toContain('回复中 · 5 字符');
        window.vmAltLiveApply('empty', '');
    });

    it('视图兼容层边界——全部视图零打扰（不启心跳 / 不碰替代容器），切档才接管', () => {
        window.viewModeSwap('all');
        window.vmAltLiveApply('replysse', '正在写');
        expect(window.vmLiveTimer).toBeFalsy();          // 全部视图不起心跳
        expect(altBox().children.length).toBe(0);        // 不碰替代容器（原生消息流照旧）
        window.viewModeSwap('core');
        expect(window.vmLiveTimer).toBeTruthy();         // 替代视图接管
        expect(altBox().querySelector('.vm-live')).not.toBeNull();
        window.vmAltLiveApply('empty', '');
        expect(window.vmLiveTimer).toBeFalsy();          // 段结束即停
    });

    it('替代视图逐字吐字——大批文本不整段上屏，逐帧推进到全文（v5）', () => {
        window.vmAltLiveApply('empty', '');
        window.viewModeSwap('core');
        const rafQueue = [];
        const prevRaf = globalThis.requestAnimationFrame;
        const prevCaf = globalThis.cancelAnimationFrame;
        // 可控时钟——走步按标称步推进，不依赖真实等待（并行跑测不受负载影响）
        let fakeNow = 1000;
        const prevNow = performance.now;
        globalThis.requestAnimationFrame = (cb) => { rafQueue.push(cb); return 1; };
        globalThis.cancelAnimationFrame = () => {};
        performance.now = () => fakeNow;
        const frame = (advance) => {
            fakeNow += advance;
            const cb = rafQueue.shift();
            if (cb) {
                cb();
            }
        };
        try {
            window.vmAltLiveApply('replysse', 'X'.repeat(400));
            const body = () => altBox().querySelector('.vm-live .vm-live-body');
            // 起步帧不整段上屏
            expect(body().textContent.length).toBe(0);
            frame(100);
            const firstLen = body().textContent.length;
            expect(firstLen).toBeGreaterThan(0);
            expect(firstLen).toBeLessThan(400);
            // 连续推帧直到追平（每帧只推进标称步数，不一次到底）
            for (let i = 0; i < 40 && body().textContent.length < 400; i++) {
                frame(100);
            }
            expect(body().textContent.length).toBe(400);
            // 下一批到达（目标增长）——从已吐位置继续，不整段跳
            window.vmAltLiveApply('replysse', 'X'.repeat(400) + '追加的一批');
            expect(body().textContent.length).toBe(400);
            frame(100);
            expect(body().textContent.length).toBeGreaterThan(400);
            expect(body().textContent.length).toBeLessThanOrEqual(405);
            window.vmAltLiveApply('empty', '');
            expect(altBox().querySelector('.vm-live')).toBeNull();
        } finally {
            performance.now = prevNow;
            globalThis.requestAnimationFrame = prevRaf;
            globalThis.cancelAnimationFrame = prevCaf;
            window.vmAltLiveApply('empty', '');
        }
    });

    it('增量追加（filter 档）——新块接末尾，已有节点不重建（v3.1 刷新更快）', () => {
        appendItem({ type: 'user', payload: { text: '第一块' } });
        window.viewModeSwap('core');
        const first = altBox().querySelector('.chat-row');
        expect(first).not.toBeNull();
        appendItem({ type: 'text', payload: { text: '第二块' } });
        expect(altBox().querySelectorAll('.chat-row').length).toBe(2);
        expect(altBox().querySelector('.chat-row')).toBe(first);   // 同一节点 = 未重建整屏
        expect(altBox().textContent).toContain('第二块');
    });

    // ── v10（2026-11-15 用户要求）——四个代码模式合并为一个按钮 + 视图顶部三项开关 [工具][首行][猫回复] ──
    it('四档合并：只剩一个终端风格档，旧 id 全部按原组合落到 code（v10）', () => {
        const cmdSpecs = window.VIEW_SPECS.filter((s) => s.build === 'vmRenderCmd');
        expect(cmdSpecs.length).toBe(1);
        expect(cmdSpecs[0].id).toBe('code');
        expect(cmdSpecs[0].toggles).toBe(true);
        const ids = window.VIEW_SPECS.map((s) => s.id);
        expect(ids).not.toContain('codetool');
        expect(ids).not.toContain('codetoolhead');
        expect(ids).not.toContain('codetoolheadfmt');
        // 旧 id 迁移——全开组合落 code + 三项全开；带工具组合落 code + 工具开 / 首行关 / 回复关
        window.viewModeSwap('codetoolheadfmt');
        expect(window.viewMode).toBe('code');
        expect(window.vmCodeOpts).toEqual({ tools: true, head: true, reply: true });
        window.viewModeSwap('codetool');
        expect(window.viewMode).toBe('code');
        expect(window.vmCodeOpts).toEqual({ tools: true, head: false, reply: false });
        expect(localStorage.getItem(VIEW_KEY)).toBe('code');
    });

    it('开关行在视图顶部：[工具][首行][猫回复] 三枚，缺省全开（on）且三样内容都在', () => {
        seedMixed();
        window.viewModeSwap('code');
        const bar = altBox().querySelector('.vx-cmdbar');
        expect(bar).not.toBeNull();
        const btns = bar.querySelectorAll('.vx-cb-btn');
        expect(btns.length).toBe(3);
        expect(Array.from(btns).map((b) => b.textContent)).toEqual(['工具', '首行', '猫回复']);
        for (const b of btns) {
            expect(b.classList.contains('on')).toBe(true);
        }
        // 全开 = 工具命令行 + Think 首行 + 回复块（Markdown 气泡）三样都在
        expect(altBox().querySelector('.vx-cmd-line')).not.toBeNull();
        expect(altBox().querySelector('.vx-cmd-think')).not.toBeNull();
        expect(altBox().querySelector('.vx-cmd-md')).not.toBeNull();
    });

    it('点一下关掉 / 再点打开——立即重绘（实时刷新），不切档', () => {
        seedMixed();
        window.viewModeSwap('code');
        altBox().querySelector('.vx-cb-btn[data-opt="tools"]').click();
        expect(window.vmCodeOpts.tools).toBe(false);
        expect(altBox().querySelector('.vx-cmd-line')).toBeNull();      // 工具命令行即刻消失
        expect(altBox().querySelector('.vx-cmd-think')).not.toBeNull(); // 其余两项不动
        expect(window.viewMode).toBe('code');                            // 开关不是切档
        const after = altBox().querySelector('.vx-cb-btn[data-opt="tools"]');
        expect(after.classList.contains('on')).toBe(false);              // 按钮态跟随（重建后）
        after.click();
        expect(window.vmCodeOpts.tools).toBe(true);
        expect(altBox().querySelector('.vx-cmd-line')).not.toBeNull();   // 再点打开即回
    });

    it('关掉猫回复 → 回复改走终端叙述行；开关落盘并在下次恢复（v10）', () => {
        seedMixed();
        window.viewModeSwap('code');
        altBox().querySelector('.vx-cb-btn[data-opt="reply"]').click();
        expect(altBox().querySelector('.vx-cmd-md')).toBeNull();
        expect(altBox().querySelectorAll('.vx-cmd-say').length).toBeGreaterThan(0);
        expect(localStorage.getItem('chat.codeOpts')).toBe('110');       // 全开以外的偏离才留键
        // 刷新恢复——内存态弄脏后按盘上值还原（存储是权威）
        window.vmCodeOpts.reply = true;
        window.vmCodeOptsRestore();
        expect(window.vmCodeOpts).toEqual({ tools: true, head: true, reply: false });
        // 回到全开即删键（缺省态不落盘）
        window.vmCodeOptsSet({ tools: true, head: true, reply: true });
        expect(localStorage.getItem('chat.codeOpts')).toBeNull();
    });

    it('样式清理：rebuild 档不套 filter 档的块内隐藏规则（否则猫回复气泡的叙述被吃掉）', () => {
        const css = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'css', 'chat.css'), 'utf8');
        // filter 档专用（`.md-block > *:not(.vm-md-code)` 隐藏非代码内容）——code 自 v10 起是 rebuild 档，命中即「猫回复」只剩代码块
        expect(css).not.toMatch(/#chatViewAlt\[data-view="code"\]\s+\.md-block/);
        expect(css).not.toMatch(/#chatViewAlt\[data-view="codetool"\]/);
        expect(css).toMatch(/#chatViewAlt\[data-view="diffs"\]\s+\.md-block/);   // 真正的 filter 档照旧
    });

    // ── v11b（2026-11-15 用户报「切视图丢输入 / 关页重进也丢输入」）──
    it('切视图不丢输入——非终端档互切不动输入框；只有从终端档切走才搬回（v11b）', () => {
        const big = inputBox();
        const cmd = document.getElementById('chatCmdInput');
        big.value = '用户打的草稿';
        window.draftSync();
        // 全部 → 只看回复（两个非终端档）——旧实现会用空终端条覆盖大框、随后预填写盘
        window.viewModeSwap('core');
        expect(big.value).toBe('用户打的草稿');
        expect(cmd.value).toBe('');
        expect(localStorage.getItem(DRAFT_KEY)).toBe('用户打的草稿');
        // 进终端档——内容搬进一行条，大框同时保留（值唯一源不变）
        window.viewModeSwap('code');
        expect(cmd.value).toBe('用户打的草稿');
        expect(big.value).toBe('用户打的草稿');
        // 终端条里改过再切走——改后的内容搬回大框并写盘
        cmd.value = '改过的草稿';
        cmd.dispatchEvent(new window.Event('input', { bubbles: true }));
        window.viewModeSwap('core');
        expect(big.value).toBe('改过的草稿');
        expect(cmd.value).toBe('');
        expect(localStorage.getItem(DRAFT_KEY)).toBe('改过的草稿');
    });

    it('切视图后刷新恢复——草稿不被预填顶掉（v11b 的「关页重进」路径）', () => {
        const big = inputBox();
        big.value = '关页前的草稿';
        window.draftSync();
        window.viewModeSwap('full');     // rebuild 档（会重绘块，含注入报告口）
        window.viewModeSwap('outline');
        window.viewModeSwap('all');
        expect(localStorage.getItem(DRAFT_KEY)).toBe('关页前的草稿');
        // 模拟重进页面——草稿恢复通道照旧
        big.value = '';
        window.draftRestore();
        expect(big.value).toBe('关页前的草稿');
    });

    it('切回「全部」渐进揭示——底部先显、逐帧向上，不整屏一次上屏（v2026-11-18）', () => {
        for (let i = 0; i < 20; i++) {
            appendItem({ type: 'user', msgIndex: i + 1, payload: { text: '第' + (i + 1) + '块' } });
        }
        window.viewModeSwap('core');
        const rafQueue = [];
        const prevRaf = globalThis.requestAnimationFrame;
        globalThis.requestAnimationFrame = (cb) => { rafQueue.push(cb); return rafQueue.length; };
        try {
            window.viewModeSwap('all');
            const box = msgs();
            const rows = Array.from(box.querySelectorAll('.chat-row'));
            expect(rows.length).toBe(20);
            expect(box.classList.contains('revealing')).toBe(true);
            const shown = () => rows.filter((r) => r.classList.contains('vm-revealed')).length;
            // 首批（同步）只显底部一批，顶部不动
            expect(shown()).toBe(window.ALL_REVEAL_STEP);
            expect(rows[0].classList.contains('vm-revealed')).toBe(false);
            expect(rows[rows.length - 1].classList.contains('vm-revealed')).toBe(true);
            // 逐帧推进——每帧多揭示一批，不一次到底
            let guard = 0;
            while (rafQueue.length && guard++ < 40) {
                const cb = rafQueue.shift();
                cb();
            }
            expect(box.classList.contains('revealing')).toBe(false);
            expect(shown()).toBe(0);   // 完成态清标记，恢复常态
        } finally {
            globalThis.requestAnimationFrame = prevRaf;
        }
    });

    it('揭示中再切走——中断清理，不残留 .revealing / .vm-revealed（防后续新块整屏隐藏）', () => {
        for (let i = 0; i < 20; i++) {
            appendItem({ type: 'user', msgIndex: i + 1, payload: { text: '块' + (i + 1) } });
        }
        window.viewModeSwap('core');
        const rafQueue = [];
        const prevRaf = globalThis.requestAnimationFrame;
        globalThis.requestAnimationFrame = (cb) => { rafQueue.push(cb); return rafQueue.length; };
        try {
            window.viewModeSwap('all');   // 起一轮揭示（首批已同步揭示）
            const box = msgs();
            expect(box.classList.contains('revealing')).toBe(true);
            // 揭示途中切走——allRevealCancel 必须同步清空标记（不等旧 step 下一帧）
            window.viewModeSwap('core');
            expect(box.classList.contains('revealing')).toBe(false);
            expect(box.querySelectorAll('.vm-revealed').length).toBe(0);
            // 旧 step 残留帧被触发——因序号失效立即退出，不改已恢复的常态
            while (rafQueue.length) { rafQueue.shift()(); }
            expect(box.classList.contains('revealing')).toBe(false);
        } finally {
            globalThis.requestAnimationFrame = prevRaf;
        }
    });

    it('前台让位——揭示中用户滚滚轮，立即交还完整内容、不抢滚动条（v2026-11-18）', () => {
        for (let i = 0; i < 20; i++) {
            appendItem({ type: 'user', msgIndex: i + 1, payload: { text: '块' + (i + 1) } });
        }
        const rafQueue = [];
        const prevRaf = globalThis.requestAnimationFrame;
        globalThis.requestAnimationFrame = (cb) => { rafQueue.push(cb); return rafQueue.length; };
        try {
            window.persistFull([{ type: 'user', msgIndex: 99, payload: { text: 'full 重绘' } }]);
            const box = msgs();
            // 造一批够多的行触发揭示（persistFull 只有 1 行 → 降级；这里直接再挂满并起揭示）
            for (let i = 0; i < 20; i++) {
                appendItem({ type: 'user', msgIndex: 200 + i, payload: { text: '补' + i } });
            }
            window.viewModeSwap('core');
            window.viewModeSwap('all');
            expect(box.classList.contains('revealing')).toBe(true);
            // 用户滚轮——document capture 捕获即让位
            document.dispatchEvent(new window.Event('wheel', { bubbles: true }));
            expect(box.classList.contains('revealing')).toBe(false);
            expect(box.querySelectorAll('.vm-revealed').length).toBe(0);   // 完整内容一次交还
            // 残留帧不得复活揭示
            while (rafQueue.length) { rafQueue.shift()(); }
            expect(box.classList.contains('revealing')).toBe(false);
        } finally {
            globalThis.requestAnimationFrame = prevRaf;
        }
    });

    it('回滚 / 重连的 full 帧同样渐进揭示（仅「全部」视图，替代视图不揭示）', () => {
        const rafQueue = [];
        const prevRaf = globalThis.requestAnimationFrame;
        globalThis.requestAnimationFrame = (cb) => { rafQueue.push(cb); return rafQueue.length; };
        try {
            const items = [];
            for (let i = 0; i < 20; i++) {
                items.push({ type: 'user', msgIndex: i + 1, payload: { text: '回滚后' + i } });
            }
            // 全部视图下的 full 帧 → 揭示
            window.viewModeSwap('all');
            window.persistFull(items);
            expect(msgs().classList.contains('revealing')).toBe(true);
            expect(msgs().querySelectorAll('.chat-row').length).toBe(20);
            while (rafQueue.length) { rafQueue.shift()(); }
            expect(msgs().classList.contains('revealing')).toBe(false);
            // 替代视图下的 full 帧 → 不揭示（消息流隐藏，由 vmAltReset 接管）
            window.viewModeSwap('core');
            window.persistFull(items);
            expect(msgs().classList.contains('revealing')).toBe(false);
        } finally {
            globalThis.requestAnimationFrame = prevRaf;
        }
    });
});

describe('Think 折叠——默认展开与全局开关（2026-11-15）', () => {
    it('默认展开——新挂载的 Think 块带 .full，开关关 / 标签展开', () => {
        const row = renderReason('A\nB\nC');
        expect(row.querySelector('.chat-think').classList.contains('full')).toBe(true);
        expect(thinkToggle().classList.contains('on')).toBe(false);
        expect(thinkLabel().textContent).toBe('展开思考');
        expect(localStorage.getItem(THINK_KEY)).toBeNull();
    });

    it('点一下全局折叠——已渲染块全收起 + 落盘 "1" + 开关 / 标签随动', () => {
        const one = renderReason('A\nB\nC', 1);
        const two = renderReason('D\nE\nF', 2);
        window.chatThinkToggle();
        const boxes = msgs().querySelectorAll('.chat-think.done');
        expect(boxes.length).toBe(2);
        for (const box of boxes) {
            expect(box.classList.contains('full')).toBe(false);
        }
        expect(one.querySelector('.chat-think').classList.contains('full')).toBe(false);
        expect(two.querySelector('.chat-think').classList.contains('full')).toBe(false);
        expect(localStorage.getItem(THINK_KEY)).toBe('1');
        expect(thinkToggle().classList.contains('on')).toBe(true);
        expect(thinkLabel().textContent).toBe('折叠思考');
    });

    it('再点一下回展开——块恢复 .full + 删键', () => {
        renderReason('A\nB\nC');
        window.chatThinkToggle();
        window.chatThinkToggle();
        expect(msgs().querySelector('.chat-think').classList.contains('full')).toBe(true);
        expect(localStorage.getItem(THINK_KEY)).toBeNull();
        expect(thinkToggle().classList.contains('on')).toBe(false);
        expect(thinkLabel().textContent).toBe('展开思考');
    });

    it('折叠态下新挂载块沿用折叠——挂载钩子生效', () => {
        window.thinkCollapseSwap(true);
        const row = renderReason('A\nB\nC');
        expect(row.querySelector('.chat-think').classList.contains('full')).toBe(false);
    });

    it('thinkCollapseRestore 恢复折叠态——已渲染块同批收起，开关 / 标签同源', () => {
        renderReason('A\nB\nC');
        localStorage.setItem(THINK_KEY, '1');
        window.thinkCollapseRestore();
        expect(msgs().querySelector('.chat-think').classList.contains('full')).toBe(false);
        expect(thinkToggle().classList.contains('on')).toBe(true);
        expect(thinkLabel().textContent).toBe('折叠思考');
    });

    it('全局折叠态下单块点头行仍可单独展开——不动其它块', () => {
        const one = renderReason('A\nB\nC', 1);
        const two = renderReason('D\nE\nF', 2);
        window.thinkCollapseSwap(true);
        one.querySelector('.ct-head').dispatchEvent(new Event('click', { bubbles: true }));
        expect(one.querySelector('.chat-think').classList.contains('full')).toBe(true);
        expect(two.querySelector('.chat-think').classList.contains('full')).toBe(false);
    });

    it('替代视图跟随全局折叠——diffs 档点折叠，Think 代码块去 .full（重绘同源）', () => {
        appendItem({ type: 'reason', msgIndex: 2, payload: { text: '```js\nconst a = 1;\nconst b = 2;\n```' } });
        appendItem({ type: 'toolcard', msgIndex: 3, payload: { name: 'text-write', arguments: '{"path":"x"}', result: '{"ok":true}' } });
        window.viewModeSwap('diffs');
        expect(altBox().querySelector('.chat-think').classList.contains('full')).toBe(true);
        window.chatThinkToggle();
        expect(altBox().querySelector('.chat-think').classList.contains('full')).toBe(false);
    });
});

// ═══════════════════════════════════════════
// 运行模式内下拉——思考 / 基础挂载 / 项目挂载（2026-12-28）
// 紫区（.ir-zone-mode）：区头 = 运行模式（标签 + 模式名，原行内第一项上移，接在「改的是当前生效运行模式）」右边）·
// 行内 = 思考（low / high / max）/ 基础挂载（前文方案池 · 选项带方案大小 · 未设置底）/ 项目挂载（四档 ·
// 挂载项目时选项带档位大小）/ L3挂载 / 工具包——同一条写面（GET /api/v1/api-role → POST /api/v1/llm-modes/edit 整行）；
// 行内五项按比例分宽（.ir-mi-* 类）。
// ═══════════════════════════════════════════

describe('运行模式内下拉——基础挂载 / 项目挂载（2026-12-28）', () => {
    function mkPayload(extra) {
        const base = {
            files: [
                { file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 },
                { file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 3144, chars: 3144 },
                { file: 'ccbp:L2/Job/Mau/exp.md', status: 'ok', bytes: 3144, chars: 3144 }
            ],
            total: 3, ok: 3, missing: 0, failed: 0, toolGroups: [],
            toolPack: 'mau', modeLabel: 'E：M：high', mount: '',
            baseMountId: 'mau-default', baseMountName: 'Mau默认', projectMount: 'full'
        };
        return Object.assign(base, extra || {});
    }

    function mockFetch(calls) {
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            if (String(url).indexOf('/api/v1/inject-profiles') >= 0) {
                return { json: async () => ({ ok: true, items: [
                    { id: 'mau-default', name: 'Mau默认', sizeBytes: 3144 },
                    { id: 'p-2', name: '小方案', sizeBytes: 6288 }
                ] }) };
            }
            if (String(url).indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({
                    ok: true, active: true, modeId: 'm1',
                    endpointName: 'E', model: 'M', thinking: 'high', mountLevel: 2,
                    baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau',
                    modes: [{ modeId: 'm1', endpointName: 'E', model: 'M', thinking: 'high',
                        mountLevel: 2, baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau' }]
                }) };
            }
            return { json: async () => ({ ok: true }) };
        };
    }

    beforeEach(() => {
        window.irProfilesCache = null;
        window.irProfilesPending = false;
        window.irProfilesWaiters = [];
    });

    it('紫区：基础挂载 / 项目挂载是下拉——方案选项带大小 + 未设置底，当前值选中', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const zone = row.querySelector('.ir-zone-mode');
        const baseSel = zone.querySelector('select[data-ir-basemount]');
        expect(baseSel).not.toBeNull();
        expect(baseSel.value).toBe('mau-default');
        // 方案在前（带大小），「未设——用猫自身前文」在最后
        expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['mau-default', 'p-2', '']);
        expect(baseSel.options[0].textContent).toBe('Mau默认 +1.0k');
        expect(baseSel.options[1].textContent).toBe('小方案 +2.0k');
        expect(baseSel.options[2].textContent).toContain('用猫自身前文');
        const projSel = zone.querySelector('select[data-ir-projmount]');
        expect(projSel).not.toBeNull();
        expect(projSel.value).toBe('full');
        expect(Array.from(projSel.options).map((o) => o.value)).toEqual(['none', 'readme', 'project', 'l2job', 'full']);
        // 区头第一排：运行模式（端点）/ 当前模型 两个下拉（替代原 modeLabel 纯文本）
        const epSel = zone.querySelector('.ir-zone-head .ir-mi-mode select[data-ir-endpoint]');
        const mdSel = zone.querySelector('.ir-zone-head .ir-mi-model select[data-ir-model]');
        expect(epSel).not.toBeNull();
        expect(mdSel).not.toBeNull();
        expect(epSel.value).toBe('E');
        expect(mdSel.value).toBe('M');
        // 行内五项按比例分配（思考 / 基础挂载 / 项目挂载 / L3挂载 / 工具包）
        expect(zone.querySelectorAll('.ir-zone-body .ir-mode-item').length).toBe(5);
        expect(zone.querySelectorAll('.ir-zone-body .ir-mi-mode').length).toBe(0);
        for (const cls of ['ir-mi-think', 'ir-mi-base', 'ir-mi-proj', 'ir-mi-level', 'ir-mi-pack']) {
            expect(zone.querySelector('.ir-zone-body .' + cls)).not.toBeNull();
        }
        // 思考下拉——三档 low / high / max，初始 = 当前生效思考（缺 payload.thinking 时从 modeLabel 解析）
        const thinkSel = zone.querySelector('select[data-ir-thinking]');
        expect(thinkSel).not.toBeNull();
        expect(thinkSel.value).toBe('high');
        expect(Array.from(thinkSel.options).map((o) => o.value)).toEqual(['low', 'high', 'max']);
    });

    it('思考下拉——payload.thinking 优先；缺键从 modeLabel 末段解析；change → llm-modes/edit {thinking}', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload({ thinking: 'low' }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const sel = row.querySelector('select[data-ir-thinking]');
        expect(sel.value).toBe('low');
        sel.value = 'max';
        sel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flushMicro();
        const edit = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit.length).toBe(1);
        const body = JSON.parse(edit[0].opt.body);
        expect(body.modeId).toBe('m1');
        expect(body.thinking).toBe('max');
        expect(body.mountLevel).toBe(2);
        expect(body.baseMountId).toBe('mau-default');
        expect(body.projectMount).toBe('full');
        expect(body.toolPack).toBe('mau');
        expect(sel.parentNode.querySelector('[data-ir-mode-hint]').textContent).toBe('');
    });

    it('思考下拉——缺 payload.thinking 时从 modeLabel（端点：模型：思考）末段解析', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload({ modeLabel: 'E：M：max' }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        expect(row.querySelector('select[data-ir-thinking]').value).toBe('max');
    });

    it('基础挂载 change → POST llm-modes/edit（整行带平字段，baseMountId 覆盖）', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const sel = row.querySelector('select[data-ir-basemount]');
        sel.value = 'p-2';
        sel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flushMicro();
        const edit = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit.length).toBe(1);
        const body = JSON.parse(edit[0].opt.body);
        expect(body.modeId).toBe('m1');
        expect(body.baseMountId).toBe('p-2');
        expect(body.projectMount).toBe('full');
        expect(body.toolPack).toBe('mau');
        expect(body.mountLevel).toBe(2);
        // 改动适用于本猫用此方案——本猫独立选定当前模式（右上角运行模式框转独立）
        const catCall = calls.filter((c) => c.url.indexOf('/api/v1/api-mode/cat') >= 0);
        expect(catCall.length).toBe(1);
        const catBody = JSON.parse(catCall[0].opt.body);
        expect(catBody.modeId).toBe('m1');
        expect(catBody.model).toBe('');
        expect(catBody.thinking).toBe('');
        expect(sel.parentNode.querySelector('[data-ir-mode-hint]').textContent).toBe('');
    });

    it('项目挂载：已挂项目 → 各档选项直接带对应大小；change → llm-modes/edit {projectMount}', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload({ mount: 'Mau', mountLevel: 2, files: [
            { file: 'ccbp:L3/Mau/readme.md', status: 'ok', bytes: 100, chars: 100 },
            { file: 'ccbp:Project/Mau/readme.md', status: 'ok', bytes: 3144, chars: 3144 },
            { file: 'ccbp:Project/Mau/project.md', status: 'ok', bytes: 3144, chars: 3144 },
            { file: 'ccbp:L2/Job/Mau/exp.md', status: 'ok', bytes: 3144, chars: 3144 }
        ] }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const zone = row.querySelector('.ir-zone-mode');
        const sel = zone.querySelector('select[data-ir-projmount]');
        const opts = Array.from(sel.options);
        expect(opts[0].textContent).toBe('无：不带档案与Job');
        expect(opts[1].textContent).toBe('readme：仅项目readme +1.0k');
        expect(opts[2].textContent).toBe('project：仅Project档案 +1.0k');
        expect(opts[3].textContent).toBe('L2Job：仅Job三件 +1.0k');
        expect(opts[4].textContent).toBe('完整：档案+Job +2.0k');
        sel.value = 'none';
        sel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flushMicro();
        const edit = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit.length).toBe(1);
        expect(JSON.parse(edit[0].opt.body).projectMount).toBe('none');
        expect(sel.parentNode.querySelector('[data-ir-mode-hint]').textContent).toBe('');
    });

    it('未挂项目——项目挂载 / L3挂载下拉显示档名文字（选项不带大小）', async () => {
        const calls = [];
        mockFetch(calls);
        const row = window.buildInjectReportBlock(mkPayload({ mount: '', mountLevel: 2 }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const zone = row.querySelector('.ir-zone-mode');
        const sel = zone.querySelector('select[data-ir-projmount]');
        expect(Array.from(sel.options).map((o) => o.textContent)).toEqual([
            '无：不带档案与Job', 'readme：仅项目readme', 'project：仅Project档案', 'L2Job：仅Job三件', '完整：档案+Job'
        ]);
        const lvSel = zone.querySelector('select[data-ir-level]');
        expect(lvSel).not.toBeNull();
        expect(lvSel.value).toBe('2');
        expect(Array.from(lvSel.options).map((o) => o.textContent)).toEqual([
            '无：不携带', '普通：仅readme', '专家：L3主目录', '精通：L3全目录+skill'
        ]);
    });

    it('还原默认按钮——在运行模式内区头（第一行最右）；未修改（跟随）不显示 · 独立态才显示', async () => {
        const calls = [];
        mockFetch(calls);
        window.apiRoleState = { active: true, modeId: 'm1', override: '', independent: false, modes: [] };
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const btn = row.querySelector('.ir-zone-mode .ir-zone-head [data-ir-restore-default]');
        expect(btn).not.toBeNull();
        expect(btn.textContent).toBe('还原默认');
        expect(btn.parentNode.classList.contains('ir-zone-head')).toBe(true);
        // 未修改（跟随）→ 隐
        expect(btn.style.display).toBe('none');
        // 本猫有修改（独立态）→ 显（apiRoleRender 刷新面同步）
        window.apiRoleState.independent = true;
        window.irRestoreDefaultSync();
        expect(btn.style.display).not.toBe('none');
    });

    it('还原默认——点击 → 清本猫独立（api-mode/cat 三字段全空）→ 回跟随 + 按钮隐去 + 紫区重画为还原后生效值', async () => {
        const calls = [];
        let independent = true;
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            const u = String(url);
            if (u.indexOf('/api/v1/inject-profiles') >= 0) {
                return { json: async () => ({ ok: true, items: [
                    { id: 'mau-default', name: 'Mau默认', sizeBytes: 3144 },
                    { id: 'p-2', name: '小方案', sizeBytes: 6288 }
                ] }) };
            }
            if (u.indexOf('/api/v1/api-mode/cat') >= 0) {
                independent = false;
                return { json: async () => ({ ok: true }) };
            }
            if (u.indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({
                    ok: true, active: true, modeId: 'm1', modeLabel: 'E：M：max',
                    endpointName: 'E', model: 'M', thinking: 'max', mountLevel: 2,
                    baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau',
                    independent: independent, override: '', role: '主要',
                    modes: [{ modeId: 'm1', endpointName: 'E', model: 'M', thinking: 'max',
                        mountLevel: 2, baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau',
                        label: 'E：M：max', isDefault: true, isBackup: false }],
                    endpoints: [], toolPacks: []
                }) };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.apiRoleState = { active: true, modeId: 'm1', override: '', independent: true, modes: [] };
        const row = window.buildInjectReportBlock(mkPayload({ thinking: 'low', modeLabel: 'E：M：low', projectMount: 'none' }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const btn = row.querySelector('[data-ir-restore-default]');
        expect(btn.style.display).not.toBe('none');
        btn.dispatchEvent(new window.Event('click', { bubbles: true }));
        await flushMicro();
        // 写面：清本猫独立 + 会话级选定（三字段全空）——override 空时不打 api-mode
        const cat = calls.filter((c) => c.url.indexOf('/api/v1/api-mode/cat') >= 0);
        expect(cat.length).toBe(1);
        expect(JSON.parse(cat[0].opt.body)).toEqual({ modeId: '', model: '', thinking: '' });
        expect(calls.filter((c) => c.url.indexOf('/api/v1/api-mode') >= 0 && c.url.indexOf('/api/v1/api-mode/cat') < 0).length).toBe(0);
        // 还原后：按钮隐去（跟随）+ 紫区重画为还原后的生效值（api-role 读数）
        expect(btn.style.display).toBe('none');
        expect(row.querySelector('.ir-zone-head [data-ir-endpoint]').value).toBe('E');
        expect(row.querySelector('.ir-zone-head [data-ir-model]').value).toBe('M');
        expect(row.querySelector('select[data-ir-thinking]').value).toBe('max');
        expect(row.querySelector('select[data-ir-basemount]').value).toBe('mau-default');
        expect(row.querySelector('select[data-ir-projmount]').value).toBe('full');
        expect(row.querySelector('select[data-ir-level]').value).toBe('2');
        expect(row.querySelector('select[data-ir-pack]').value).toBe('mau');
        expect(row.querySelector('[data-ir-restore-hint]').textContent).toBe('');
    });

    it('还原默认——会话级选定（override 非空）时先清 api-mode 再清本猫独立', async () => {
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            const u = String(url);
            if (u.indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({ ok: true, active: false, modes: [], independent: false }) };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.apiRoleState = { active: false, modeId: '', override: 'm9', independent: true, modes: [] };
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const btn = row.querySelector('[data-ir-restore-default]');
        expect(btn.style.display).not.toBe('none');
        btn.dispatchEvent(new window.Event('click', { bubbles: true }));
        await flushMicro();
        const modeIdx = calls.findIndex((c) => c.url.indexOf('/api/v1/api-mode') >= 0 && c.url.indexOf('/api/v1/api-mode/cat') < 0);
        const catIdx = calls.findIndex((c) => c.url.indexOf('/api/v1/api-mode/cat') >= 0);
        expect(modeIdx).toBeGreaterThanOrEqual(0);
        expect(catIdx).toBeGreaterThan(modeIdx);
        expect(JSON.parse(calls[modeIdx].opt.body)).toEqual({ modeId: '' });
        expect(JSON.parse(calls[catIdx].opt.body)).toEqual({ modeId: '', model: '', thinking: '' });
        expect(btn.style.display).toBe('none');
    });

    it('「已修改，新会话生效」+「立刻生效」——injectDirty 真才显示（区头 · 还原默认左边）；假隐', async () => {
        const calls = [];
        mockFetch(calls);
        window.apiRoleState = { active: true, modeId: 'm1', override: '', independent: false, modes: [], injectDirty: false };
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const head = row.querySelector('.ir-zone-mode .ir-zone-head');
        const note = head.querySelector('[data-ir-dirty-note]');
        const btn = head.querySelector('[data-ir-apply-now]');
        const restore = head.querySelector('[data-ir-restore-default]');
        expect(note).not.toBeNull();
        expect(btn).not.toBeNull();
        expect(note.textContent).toBe('已修改，新会话生效');
        expect(btn.textContent).toBe('立刻生效');
        // 顺序：提示 → 立刻生效 → 还原默认（立刻生效在还原默认左边）
        expect(note.compareDocumentPosition(btn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        expect(btn.compareDocumentPosition(restore) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        // 未修改（injectDirty 假）→ 隐
        expect(note.style.display).toBe('none');
        expect(btn.style.display).toBe('none');
        // 已修改未生效（injectDirty 真）→ 显（apiRoleRender 刷新面同步）
        window.apiRoleState.injectDirty = true;
        window.irDirtySync();
        expect(note.style.display).not.toBe('none');
        expect(btn.style.display).not.toBe('none');
        expect(head.classList.contains('ir-dirty-on')).toBe(true);
    });

    it('立刻生效——点击 → POST /api/v1/session/reapply → apiRoleRefresh → injectDirty 假 → 提示/按钮隐去', async () => {
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            const u = String(url);
            if (u.indexOf('/api/v1/session/reapply') >= 0) {
                return { json: async () => ({ ok: true }) };
            }
            if (u.indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({
                    ok: true, active: true, modeId: 'm1', modeLabel: 'E：M：high',
                    endpointName: 'E', model: 'M', thinking: 'high', mountLevel: 2,
                    baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau',
                    injectDirty: false, modes: [], endpoints: [], toolPacks: []
                }) };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.apiRoleState = { active: true, modeId: 'm1', override: '', independent: true, modes: [], injectDirty: true };
        const row = window.buildInjectReportBlock(mkPayload());
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        const btn = row.querySelector('[data-ir-apply-now]');
        expect(btn.style.display).not.toBe('none');
        btn.dispatchEvent(new window.Event('click', { bubbles: true }));
        await flushMicro();
        const reapply = calls.filter((c) => c.url.indexOf('/api/v1/session/reapply') >= 0);
        expect(reapply.length).toBe(1);
        expect(reapply[0].opt.method).toBe('POST');
        // 成功后 apiRoleRefresh 拉 api-role（injectDirty false）→ 提示/按钮隐去
        expect(calls.filter((c) => c.url.indexOf('/api/v1/api-role') >= 0).length).toBeGreaterThanOrEqual(1);
        expect(window.apiRoleState.injectDirty).toBe(false);
        expect(btn.style.display).toBe('none');
    });

    it('区头第一排：运行模式（端点）/ 当前模型 下拉——选项来自 api-role.endpoints；change → llm-modes/edit', async () => {
        const calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push({ url: String(url), opt: opt });
            const u = String(url);
            if (u.indexOf('/api/v1/api-role') >= 0) {
                return { json: async () => ({
                    ok: true, active: true, modeId: 'm1', modeLabel: 'E：M：high',
                    endpointName: 'E', model: 'M', thinking: 'high', mountLevel: 2,
                    baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau',
                    independent: false, override: '',
                    modes: [{ modeId: 'm1', endpointName: 'E', model: 'M', thinking: 'high',
                        mountLevel: 2, baseMountId: 'mau-default', projectMount: 'full', toolPack: 'mau' }],
                    endpoints: [{ endpointName: 'E', models: ['M', 'M2'] }, { endpointName: 'E2', models: ['X1', 'X2'] }],
                    toolPacks: []
                }) };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.apiRoleState = { active: true, modeId: 'm1', override: '', independent: false, modes: [], endpoints: [], injectDirty: false };
        const row = window.buildInjectReportBlock(mkPayload({ endpointName: 'E', model: 'M' }));
        document.getElementById('chatMsgs').appendChild(row);
        await flushMicro();
        await window.apiRoleRefresh();
        await flushMicro();
        const epSel = row.querySelector('.ir-zone-head [data-ir-endpoint]');
        const mdSel = row.querySelector('.ir-zone-head [data-ir-model]');
        expect(Array.from(epSel.options).map((o) => o.value)).toEqual(['E', 'E2']);
        expect(Array.from(mdSel.options).map((o) => o.value)).toEqual(['M', 'M2']);
        expect(epSel.value).toBe('E');
        expect(mdSel.value).toBe('M');
        // 模型 change → llm-modes/edit {model}
        mdSel.value = 'M2';
        mdSel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flushMicro();
        const edit1 = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit1.length).toBe(1);
        expect(JSON.parse(edit1[0].opt.body).model).toBe('M2');
        // 端点 change → llm-modes/edit {endpointName, model}——模型随新端点清单（当前模型不在 → 取首个）
        epSel.value = 'E2';
        epSel.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flushMicro();
        const edit2 = calls.filter((c) => c.url.indexOf('/api/v1/llm-modes/edit') >= 0);
        expect(edit2.length).toBe(2);
        const body2 = JSON.parse(edit2[1].opt.body);
        expect(body2.endpointName).toBe('E2');
        expect(body2.model).toBe('X1');
        expect(Array.from(mdSel.options).map((o) => o.value)).toEqual(['X1', 'X2']);
        expect(mdSel.value).toBe('X1');
    });
});
