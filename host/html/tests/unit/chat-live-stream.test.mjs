// ═══════════════════════════════════════════
// tests/unit/chat-live-stream.test.mjs —— 流式呈现机制（2026-10-06 · 2026-11-15 思考流上移）
//
// 覆盖（契约 §12.5 呈现口径）：
//   ① 前缀增量——新全集以「已显 + 待吐」为前缀时只入队尾巴，**行不重建**（增量而非全量）
//   ② 打字机——入队不即显；走步按窗口吐字，单步增量夹逼在 [1, STREAM_FRAME_MAX]，窗口内追平
//   ③ 前缀三态——续接（尾巴增长）· 重排（已显前缀命中、尾巴改写，不回收已吐字）· 重置（全不命中 → 清区从头吐）
//   ④ 进行中光标——流式段期间恒挂 `streaming`，离段（empty / 换他件）即摘
//   ⑤ 挂载面——`STREAM_TYPES` 白名单（thinksse + replysse）同挂同一套效果；toolrun / empty 仍整体替换
//   ⑥ 落点（2026-11-15 莎定「流式区直接映射到上面、不要双份」）——`thinksse` 渲染到**消息流末尾**
//      （#chatThinkLiveHost，与完成态 reason 块同构），底部面板不出现思考内容；持久 reason 块到达即摘除
//      临时块；`replysse` 仍走底部面板
//
// 环境口径：jsdom 无帧回调 → 生产降级为「当场铺完」；本网**装 rAF 桩**（回调收进队列、不自动跑），
//          使打字机中间态可控——走步由用例直喂时刻（`streamPump(ms)`），收口走 `streamDrain()`。
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

/// 帧回调桩队列——stream.js 见 rAF 存在即「排帧」（不落铺完路径），回调由用例掌控
let rafQueue = [];
let rafSeq = 0;

beforeAll(async () => {
    await bootChatPage();
    globalThis.requestAnimationFrame = function (fn) {
        rafSeq = rafSeq + 1;
        rafQueue.push(fn);
        return rafSeq;
    };
    globalThis.cancelAnimationFrame = function () { };
});

beforeEach(() => {
    rafQueue = [];
    // 状态复位——empty 走整体替换路径（停泵 + 状态归零 + 摘思考临时块），再清区（用例间隔离）
    window.liveApply({ type: 'empty', context: '' });
    clearAreas();
});

/// 底部临时面板当前正文（replysse / toolrun 落点）
function panelText() {
    return document.getElementById('chatLivePanel').textContent;
}

/// 思考临时块宿主（2026-11-15 起在消息流内）
function thinkHost() {
    return document.getElementById('chatThinkLiveHost');
}

/// 思考临时块当前正文（打字机写入点内容——不含头行「Think · 思考中…」）
function thinkText() {
    const host = thinkHost();
    if (!host) {
        return '';
    }
    const write = host.querySelector('[data-stream-write]');
    return write ? write.textContent : host.textContent;
}

/// 思考临时块的行元素
function thinkRow() {
    const host = thinkHost();
    return host ? host.querySelector('.chat-row') : null;
}

const TOOLRUN_ONE = '[{"name":"time","arguments":"{}","toolIndex":1,"toolTotal":1}]';

describe('流式呈现机制——前缀增量（思考流落点 = 消息流内）', () => {
    it('首段入队不即显；走步推进后逐字上身（行一次建成、后续复用）', () => {
        window.liveApply({ type: 'thinksse', context: '甲' });
        const row = thinkRow();
        expect(row, '行已建成').toBeTruthy();
        expect(thinkText(), '入队未吐').toBe('');
        expect(panelText(), '底部面板不出现思考内容（不双份）').toBe('');
        expect(rafQueue.length, '已排帧').toBe(1);

        const t0 = window.streamNow();
        window.streamPump(t0 + 20);
        expect(thinkText()).toBe('甲');
        window.streamPump(t0 + 40);
        expect(thinkText(), '吐完不重复写').toBe('甲');
    });

    it('续接——新全集只把尾巴入队（已显保持、行复用）', () => {
        window.liveApply({ type: 'thinksse', context: '甲' });
        window.streamDrain();
        const row = thinkRow();

        window.liveApply({ type: 'thinksse', context: '甲乙丙' });
        expect(thinkText(), '已显不被回收').toBe('甲');
        window.streamDrain();
        expect(thinkText()).toBe('甲乙丙');
        expect(thinkRow(), '行未重建（增量而非全量）').toBe(row);
    });

    it('重排——已显前缀命中、尾巴改写：按已显重排队列', () => {
        window.liveApply({ type: 'thinksse', context: '甲乙丙' });
        window.streamPump(window.streamNow() + 20);
        expect(thinkText(), '已吐 1 字').toBe('甲');

        window.liveApply({ type: 'thinksse', context: '甲丁' });
        expect(thinkText(), '已吐字不回收').toBe('甲');
        window.streamDrain();
        expect(thinkText()).toBe('甲丁');
    });

    it('重置——前缀全不命中（新一轮）：清区后从头吐', () => {
        window.liveApply({ type: 'thinksse', context: '旧内容' });
        window.streamDrain();
        expect(thinkText()).toBe('旧内容');

        window.liveApply({ type: 'thinksse', context: '新一轮' });
        expect(thinkText(), '清区').toBe('');
        window.streamDrain();
        expect(thinkText()).toBe('新一轮');
    });
});

describe('流式呈现机制——打字机节拍', () => {
    it('大积压线性铺开：单步 1..STREAM_FRAME_MAX 字、窗口内追平（不是一两步灌满）', () => {
        const t0 = window.streamNow();
        window.liveApply({ type: 'thinksse', context: '字'.repeat(100) });

        let prev = 0;
        let drainedAt = -1;
        for (let i = 1; i <= 30; i = i + 1) {
            window.streamPump(t0 + i * 16);
            const now = thinkText().length;
            expect(now - prev, '单步增量上限').toBeLessThanOrEqual(window.STREAM_FRAME_MAX);
            expect(now, '单调不减').toBeGreaterThanOrEqual(prev);
            prev = now;
            if (now === 100 && drainedAt < 0) {
                drainedAt = i;
            }
        }
        expect(prev, '全部上身').toBe(100);
        expect(drainedAt, '有打字过程（非瞬间灌满）').toBeGreaterThan(6);
        expect(drainedAt, '在刷新窗口内追平').toBeLessThanOrEqual(20);
    });

    it('进行中光标——流式段期间恒挂 streaming；离段（empty / 换他件）即摘', () => {
        window.liveApply({ type: 'thinksse', context: '甲' });
        const body = thinkHost().querySelector('.chat-think .ct-body');
        expect(body.classList.contains('streaming'), '进段即挂').toBe(true);
        window.streamDrain();
        expect(body.classList.contains('streaming'), '吐完仍挂（段未结束——段间空档仍是思考中）').toBe(true);

        window.liveApply({ type: 'empty', context: '' });
        expect(thinkHost(), 'empty 同批摘除临时块').toBeNull();
        window.liveApply({ type: 'thinksse', context: '乙' });
        expect(thinkHost().querySelector('.ct-body').classList.contains('streaming'), '新段挂上').toBe(true);
        window.liveApply({ type: 'toolrun', context: TOOLRUN_ONE });
        expect(thinkHost().querySelector('.streaming'), '离段（换他件）无光标').toBeNull();
    });
});

describe('挂载面——白名单两件同挂', () => {
    it('STREAM_TYPES 声明面 = thinksse + replysse', () => {
        expect(Object.keys(window.STREAM_TYPES).sort()).toEqual(['replysse', 'thinksse']);
    });

    it('replysse 同挂——前缀增量 + 行复用 + 段期光标（与 thinksse 同一份机制；落点仍在底部面板）', () => {
        const panel = document.getElementById('chatLivePanel');
        window.liveApply({ type: 'replysse', context: '回复' });
        const row = panel.querySelector('.chat-row');
        expect(panelText(), '入队未吐').toBe('');
        expect(panel.querySelector('.chat-plain').classList.contains('streaming'), '进段即挂').toBe(true);
        window.streamDrain();
        expect(panelText()).toBe('回复');

        window.liveApply({ type: 'replysse', context: '回复流继续。' });
        expect(panelText(), '已显不被回收').toBe('回复');
        expect(panel.querySelector('.chat-row'), '行未重建').toBe(row);
        window.streamDrain();
        expect(panelText()).toBe('回复流继续。');
    });

    it('两件互不串状态——思考在消息流内、回复在底部面板，各管各的行', () => {
        window.liveApply({ type: 'thinksse', context: '想' });
        window.streamDrain();
        const row1 = thinkRow();
        expect(thinkText()).toBe('想');

        window.liveApply({ type: 'replysse', context: '答' });
        expect(panelText(), '回复区从空起吐').toBe('');
        expect(thinkText(), '思考临时块保留到持久块到达').toBe('想');
        expect(thinkRow(), '思考行未被回复流重建').toBe(row1);
        window.streamDrain();
        expect(panelText()).toBe('答');
    });
});

describe('非挂载件——整体替换不受影响', () => {
    it('toolrun 即时落卡；思考临时块保留（等持久块）且摘光标；新段重建', () => {
        window.liveApply({ type: 'thinksse', context: '思' });
        window.streamDrain();
        expect(thinkText()).toBe('思');

        window.liveApply({ type: 'toolrun', context: TOOLRUN_ONE });
        const panel = document.getElementById('chatLivePanel');
        expect(panel.querySelectorAll('.chat-row').length).toBe(1);
        expect(panelText().length, '卡已落文本（逐工具渲染件）').toBeGreaterThan(0);
        expect(thinkText(), '思考临时块未提前清').toBe('思');
        expect(thinkHost().querySelector('.streaming'), '光标已摘').toBeNull();

        window.liveApply({ type: 'thinksse', context: '再想' });
        expect(thinkText(), '重建后从空起吐').toBe('');
        window.streamDrain();
        expect(thinkText()).toBe('再想');
    });

    it('empty——清区且停泵（无残余积压；思考临时块同批摘除）', () => {
        const panel = document.getElementById('chatLivePanel');
        window.liveApply({ type: 'thinksse', context: '甲' });
        window.liveApply({ type: 'empty', context: '' });
        expect(panel.querySelectorAll('.chat-row').length).toBe(0);
        expect(thinkHost()).toBeNull();
        expect(window.streamState.queue).toBe('');
        window.streamPump(1000);
        expect(panelText(), '停泵后不再吐字').toBe('');
    });
});

describe('断线收尾——chatLiveAbort（A206）', () => {
    it('清临时区并停打字机——半句残影与进行中光标不留到重连', () => {
        const panel = document.getElementById('chatLivePanel');
        window.liveApply({ type: 'replysse', context: '半句话' });
        window.streamDrain();
        expect(panelText()).toBe('半句话');
        window.chatLiveAbort();
        expect(panelText(), '面板已清').toBe('');
        expect(document.getElementById('chatinput').getAttribute('data-live'), '流式态标记已摘').toBe('empty');
        expect(window.streamStats(), '无活跃流式段').toBe(null);
    });

    it('思考临时块（消息流内）同批摘除', () => {
        window.liveApply({ type: 'thinksse', context: '想一半' });
        window.streamDrain();
        expect(thinkText()).toBe('想一半');
        window.chatLiveAbort();
        expect(thinkHost(), '临时块已摘').toBeNull();
        expect(window.streamStats(), '无活跃流式段').toBe(null);
    });
});

describe('思考流落点——与持久块互不双份（2026-11-15 莎定）', () => {
    it('thinksse 渲染到消息流末尾，底部面板保持空；与完成态同构（气泡 + Think 头行 + 写入点）', () => {
        window.liveApply({ type: 'thinksse', context: '想' });
        window.streamDrain();
        const msgs = document.getElementById('chatMsgs');
        expect(thinkHost().parentNode, '宿主在消息流内').toBe(msgs);
        expect(msgs.textContent).toContain('想');
        expect(panelText(), '底部面板不出现思考内容').toBe('');
        const box = thinkHost().querySelector('.chat-think.stream');
        expect(box, '与完成态同构的 Think 结构').toBeTruthy();
        expect(box.querySelector('.ct-label').textContent).toBe('Think');
        expect(box.querySelector('[data-stream-write]'), '打字机写入点已标注').toBeTruthy();
    });

    it('持久 reason 块到达——临时块摘除，屏上只留一份思考', () => {
        window.liveApply({ type: 'thinksse', context: '想一段' });
        window.streamDrain();
        window.persistApply({
            mode: 'append',
            items: [{ type: 'reason', payload: { text: '想一段', durMs: 1200, chars: 3, cps: 2 } }]
        });
        expect(thinkHost(), '临时块已摘').toBeNull();
        const boxes = document.getElementById('chatMsgs').querySelectorAll('.chat-think');
        expect(boxes.length, '屏上只剩完成态一块').toBe(1);
        expect(boxes[0].classList.contains('done'), '完成态').toBe(true);
    });

    it('持久区全量重绘——临时块一并清掉（live 帧随后按 id 自愈重建）', () => {
        window.liveApply({ type: 'thinksse', context: '甲' });
        window.persistApply({ mode: 'full', items: [] });
        expect(thinkHost()).toBeNull();

        window.liveApply({ type: 'thinksse', context: '乙' });
        window.streamDrain();
        expect(thinkText()).toBe('乙');
    });

    it('其它持久块追加后临时块仍在末尾（本轮最新内容排在已落块之后）', () => {
        window.liveApply({ type: 'thinksse', context: '想' });
        window.streamDrain();
        window.persistApply({ mode: 'append', items: [{ type: 'text', payload: { text: '正文' } }] });
        const msgs = document.getElementById('chatMsgs');
        expect(msgs.lastElementChild.id, '临时宿主在末尾').toBe('chatThinkLiveHost');
    });

    it('落块后迟到 / 同批回放的 live.thinksse——不重建临时块（双份防御）', () => {
        window.liveApply({ type: 'thinksse', context: '想一段' });
        window.streamDrain();
        window.persistApply({
            mode: 'append',
            items: [{ type: 'reason', payload: { text: '想一段', durMs: 900, chars: 4, cps: 4 } }]
        });
        expect(thinkHost()).toBeNull();
        // 同批 / 迟到帧：live 仍带该段全文 → 不应重建
        window.liveApply({ type: 'thinksse', context: '想一段' });
        expect(thinkHost(), '同段回放不重建').toBeNull();
        // 新一轮思考（内容不同）——落块标记退场，正常建块
        window.liveApply({ type: 'thinksse', context: '另一段' });
        expect(thinkHost(), '新段正常建块').toBeTruthy();
        window.streamDrain();
        expect(thinkText()).toBe('另一段');
    });
});

describe('统计出口口径（2026-10-06 微调 · 莎定）', () => {
    it('字符 / 行数取已吐文本——积压不计入（读数随打字机增长）', () => {
        window.liveApply({ type: 'replysse', context: '甲\n乙丙丁' });
        window.streamPump(window.streamState.stepBase);
        let st = window.streamStats();
        expect(st.chars, '积压未吐 → 0').toBe(0);
        expect(st.lines, '空段不报行数').toBe(0);

        window.streamPump(window.streamState.stepBase + 20);
        st = window.streamStats();
        expect(st.chars, '已吐部分上身').toBeGreaterThan(0);
        expect(st.chars, '未吐部分不计入').toBeLessThan(5);

        window.streamDrain();
        st = window.streamStats();
        expect(st.chars, '吐完 = 全文').toBe(5);
        expect(st.lines, '换行 1 + 1').toBe(2);
    });

    it('段用时——自本段第一次成形起算（0.1s 分度由显示件落）', () => {
        window.liveApply({ type: 'replysse', context: '甲' });
        const st = window.streamStats();
        expect(st.type).toBe('replysse');
        expect(st.elapsedMs).toBeGreaterThanOrEqual(0);
        expect(window.liveStatsText(st)).toBe('line: 0\nchar: 0\ntime: 0.0s');
    });

    it('思考段同样进统计出口（type = thinksse）', () => {
        window.liveApply({ type: 'thinksse', context: '甲' });
        const st = window.streamStats();
        expect(st.type).toBe('thinksse');
        expect(st.chars).toBe(0);
    });
});

describe('工具决策流——toolcallsse（消息流内临时块 · 2026-12-24）', () => {
    /// toolcallsse 上下文（与后端 toolCallsLive.contextJSON 同形）
    function tcCtx(name, chars, tail) {
        return JSON.stringify({ calls: [{ name: name, chars: chars, tail: tail }] });
    }

    it('liveApply toolcallsse → #chatToolcallsLiveHost：头行含工具名 / 字符数，正文是参数尾巴', () => {
        window.liveApply({ type: 'toolcallsse', context: tcCtx('text-write', 1234, '{"path":"a.txt","content":"hello') });
        const host = document.getElementById('chatToolcallsLiveHost');
        expect(host, '临时宿主在').toBeTruthy();
        expect(host.parentNode).toBe(document.getElementById('chatMsgs'));
        expect(host.textContent).toContain('工具决策');
        expect(host.textContent).toContain('text-write');
        expect(host.textContent).toContain('1234');
        expect(host.textContent).toContain('hello');
        expect(document.getElementById('chatLivePanel').textContent, '底部面板不出现内容').toBe('');
    });

    it('换型 / empty → 临时块摘除（toolrun / empty 都收）', () => {
        window.liveApply({ type: 'toolcallsse', context: tcCtx('time', 2, '{}') });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeTruthy();
        window.liveApply({ type: 'empty', context: '' });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeNull();
        window.liveApply({ type: 'toolcallsse', context: tcCtx('time', 2, '{}') });
        window.liveApply({ type: 'toolrun', context: TOOLRUN_ONE });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeNull();
    });

    it('尾巴截断提示 + 非法 JSON 不抛', () => {
        window.liveApply({ type: 'toolcallsse', context: tcCtx('text-write', 5000, 'abcdef') });
        const host = document.getElementById('chatToolcallsLiveHost');
        expect(host.textContent).toContain('省略');
        expect(host.textContent).toContain('abcdef');
        window.liveApply({ type: 'toolcallsse', context: 'not-json' });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeTruthy();
    });

    it('chatLiveAbort 连带摘除（断线不留残影）', () => {
        window.liveApply({ type: 'toolcallsse', context: tcCtx('time', 2, '{}') });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeTruthy();
        window.chatLiveAbort();
        expect(document.getElementById('chatToolcallsLiveHost')).toBeNull();
    });
});

describe('工具决策持久块——toolcalls（消息流内持久块 · 2026-12-24）', () => {
    /// toolcalls 载荷（与后端 toolCallsLive.contextJSON 同形；persist 块 payload 是对象）
    function tcPayload(name, chars, tail) {
        return { calls: [{ name: name, chars: chars, tail: tail }] };
    }

    it('persistRender toolcalls → 气泡「工具决策 · 名 · N 字符」+ 参数尾巴正文', () => {
        const node = window.persistRender({
            type: 'toolcalls',
            ts: 123,
            msgIndex: -1,
            payload: tcPayload('text-write', 5000, 'abcdef')
        });
        expect(node.classList.contains('assistant')).toBe(true);
        expect(node.classList.contains('tool')).toBe(true);
        expect(node.getAttribute('data-type')).toBe('toolcalls');
        expect(node.querySelector('.chat-toolcalls')).not.toBeNull();
        expect(node.textContent).toContain('工具决策');
        expect(node.textContent).toContain('text-write');
        expect(node.textContent).toContain('5000 字符');
        expect(node.textContent).toContain('省略');
        expect(node.textContent).toContain('abcdef');
    });

    it('持久块到达 → toolcallsse 临时块退场（同一段不留两份）', () => {
        window.liveApply({ type: 'toolcallsse', context: JSON.stringify(tcPayload('time', 2, '{}')) });
        expect(document.getElementById('chatToolcallsLiveHost')).toBeTruthy();
        window.persistAppend([{ type: 'toolcalls', ts: 1, msgIndex: -1, payload: tcPayload('time', 2, '{}') }], true);
        expect(document.getElementById('chatToolcallsLiveHost')).toBeNull();
        expect(document.getElementById('chatMsgs').textContent).toContain('工具决策');
    });

    it('多工具调用聚合——头行逐名 + 正文字符数 / 尾巴按调用分段', () => {
        const node = window.buildToolCallsBlock({ calls: [
            { name: 'text-read', chars: 20, tail: '{"path":"a"}' },
            { name: 'text-grep', chars: 30, tail: '{"keyword":"x"}' }
        ] }, { type: 'toolcalls', ts: 5, msgIndex: -1 });
        expect(node.textContent).toContain('text-read / text-grep');
        expect(node.textContent).toContain('[text-read]');
        expect(node.textContent).toContain('[text-grep]');
        expect(node.textContent).toContain('50 字符');
    });
});
