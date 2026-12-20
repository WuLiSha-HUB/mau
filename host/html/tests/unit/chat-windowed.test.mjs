// ═══════════════════════════════════════════
// tests/unit/chat-windowed.test.mjs —— 对话区窗口化渲染（左右解耦 · 2026-11-20）
//
// 覆盖（jsdom 无布局——凡依赖像素实测的行为不在本网，运行态验收承担）：
//   ① 行模型——wmBegin 后每行一条骨架（.chat-row.skeleton + data-type + 内联 height + flex:none）
//   ② 估算高分档——reason 压缩态 70 / 展开态按 chars、toolcard 38、roundsum 滤掉
//   ③ 窗口二分——walIndexAt 边界正确
//   ④ 升级 / 降级——窗口内骨架换真行、窗口外真行退回骨架；种子窗口只在尾部
//   ⑤ 就绪判据——模型与 DOM 不符时不接管揭示（旧揭示路径兼容）
//
// 边界：真实像素高 / 锚定补偿 / 带体刻度精度属运行态验收（G39 真链路）——本网守数据结构与形态。
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, afterEach, describe, expect, it } from 'vitest';
import { bootChatPage, clearAreas } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

function box() {
    return document.getElementById('chatMsgs');
}

function items(n, opts) {
    const o = opts || {};
    const out = [];
    for (let i = 0; i < n; i = i + 1) {
        const type = o.type || 'user';
        out.push({
            type: type,
            msgIndex: i + 1,
            payload: { text: (o.text || '行') + i, chars: (o.chars === undefined ? 10 : o.chars), name: o.name }
        });
    }
    return out;
}

afterEach(() => {
    window.bandRevealSuspended = false;
});

beforeEach(() => {
    clearAreas();
    localStorage.clear();
    window.viewModeSwap('all');
    window.vmIndexReset();
    window.chatRevealing = false;
    if (typeof window.walResetState === 'function') {
        window.walResetState();
    }
});

describe('窗口渲染——行模型与骨架（2026-11-20 · 左右解耦）', () => {
    it('骨架行——每行一条 .chat-row.skeleton，带 data-type / 内联 height / flex:none', () => {
        window.walBegin(items(12));
        const rows = Array.from(box().querySelectorAll('.chat-row'));
        // 尾部 2 行是种子真行，其余 10 行骨架
        const sk = rows.filter((r) => r.classList.contains('skeleton'));
        expect(sk.length).toBe(10);
        for (const r of sk) {
            expect(r.getAttribute('data-type')).toBe('user');
            expect(r.style.height).toMatch(/^\d+px$/);
            // jsdom 把 flex:none 规范化为等价展开 0 0 auto——两者都算「不收缩」
            expect(['none', '0 0 auto']).toContain(r.style.flex);
            expect(r.getAttribute('data-wal')).not.toBeNull();
        }
    });

    it('行模型——roundsum / roundsummary 不进模型，其余逐条登记；vmItems 仍收全量', () => {
        const list = [
            { type: 'user', msgIndex: 1, payload: { text: 'a' } },
            { type: 'roundsum', msgIndex: 2, payload: {} },
            { type: 'text', msgIndex: 3, payload: { text: 'b' } },
            { type: 'roundsummary', msgIndex: 4, payload: {} }
        ];
        window.walBegin(list);
        expect(window.wal.rows.length).toBe(2);
        expect(window.wal.rows.map((r) => r.type)).toEqual(['user', 'text']);
        expect(window.vmItems.length).toBe(4);   // 数据面不丢（重组面照常消费）
    });

    it('估算高分档——toolcard 38 / reason 压缩态 70 / 展开态按 chars / inject 700', () => {
        expect(window.walEstH('toolcard', 500, true, false)).toBe(38);
        expect(window.walEstH('reason', 500, true, false)).toBe(315);   // 40 + 0.55×500
        expect(window.walEstH('reason', 500, false, false)).toBe(70);   // 非尾部 → 压缩
        expect(window.walEstH('reason', 500, true, true)).toBe(70);     // 全局折叠 → 压缩
        expect(window.walEstH('inject_report', 0, true, false)).toBe(700);
        expect(window.walEstH('text', 100, true, false)).toBe(80);      // 30 + 0.5×100
    });

    it('reason 尾部判定——只有最后 N 个 reason 行在尾部区（估算高按展开档）', () => {
        const list = [];
        for (let i = 0; i < 40; i = i + 1) {
            list.push({ type: i % 2 ? 'reason' : 'text', msgIndex: i + 1, payload: { text: 'x', chars: 100 } });
        }
        window.walBegin(list);
        const reasonRows = window.wal.rows.filter((r) => r.type === 'reason');
        expect(reasonRows.length).toBe(20);
        const expanded = reasonRows.filter((r) => r.estH > 70);
        expect(expanded.length).toBe(reasonRows.length);   // reason 仅 20 条（< TAIL 30）→ 全部展开
    });

    it('窗口二分——walIndexAt 命中行顶 / 行间 / 尾部边界', () => {
        window.walBegin(items(10));
        const t = window.wal.top;
        expect(window.walIndexAt(t[0])).toBe(0);
        expect(window.walIndexAt(t[5] + 1)).toBe(5);
        expect(window.walIndexAt(t[9] + 1)).toBe(9);
        expect(window.walIndexAt(t[9] + 1000)).toBe(9);   // 越界夹到最后一行（t 只有 0..9，t[10] 不存在）
    });
});

describe('窗口渲染——升级 / 降级 / 就绪（2026-11-20）', () => {
    it('种子窗口只在尾部——首帧就有内容看，其余骨架撑高', () => {
        window.walBegin(items(12));
        const rows = Array.from(box().querySelectorAll('.chat-row'));
        expect(rows[rows.length - 1].classList.contains('skeleton')).toBe(false);
        expect(rows[rows.length - 2].classList.contains('skeleton')).toBe(false);
        expect(rows[0].classList.contains('skeleton')).toBe(true);
    });

    it('窗口滑动——目标窗口骨架换真行，滑出的真行退回骨架', () => {
        window.walBegin(items(20));
        expect(window.wal.rows[0].real).toBe(false);
        // 升到头部窗口 [0,3)
        window.walApplyWindow(0, 3, true);
        expect(window.wal.rows[0].real).toBe(true);
        expect(window.wal.rows[2].real).toBe(true);
        expect(window.wal.rows[19].real).toBe(false);   // 尾部种子滑出 → 降级
        // 再滑回尾部——头部真行退回骨架
        window.walApplyWindow(18, 20, true);
        expect(window.wal.rows[0].real).toBe(false);
        expect(window.wal.rows[19].real).toBe(true);
        const sk = box().querySelectorAll('.chat-row.skeleton');
        expect(sk.length).toBe(18);
    });

    it('就绪判据——模型未建（appendItem 直挂）时不接管揭示', () => {
        // 模拟测试里直接 appendItem 的路径：DOM 有行、模型空
        for (let i = 0; i < 12; i = i + 1) {
            window.persistAppend([{ type: 'user', msgIndex: i + 1, payload: { text: '直挂' + i } }]);
        }
        expect(window.walIsReady(box())).toBe(false);
        // 模型建好后（行数一致）接管
        window.walResetState();
        window.vmIndexReset();
        box().textContent = '';
        window.walBegin(items(12));
        expect(window.walIsReady(box())).toBe(true);
    });

    it('timeback 区段——骨架行带 .tb-scope / data-tool（带体区间照全量工作）', () => {
        const list = [
            { type: 'toolcard', msgIndex: 1, payload: { name: 'timeback-start', text: '' } },
            { type: 'user', msgIndex: 2, payload: { text: '区间内' } },
            { type: 'toolcard', msgIndex: 3, payload: { name: 'timeback-back', text: '' } }
        ];
        window.walBegin(list);
        const rows = Array.from(box().querySelectorAll('.chat-row'));
        expect(rows[0].getAttribute('data-tool')).toBe('timeback-start');
        expect(rows[1].classList.contains('tb-scope')).toBe(true);
        expect(rows[2].getAttribute('data-tool')).toBe('timeback-back');
        expect(rows[2].classList.contains('tb-scope')).toBe(false);
    });
});

describe('固定带体快照（2026-11-20 第二轮 · 右边一开始就算好）', () => {
    it('walBegin 后固定快照就绪，且 totalH 覆盖所有行', () => {
        window.walBegin(items(20));
        expect(window.walBandActive()).toBe(true);
        expect(window.wal.bandTop.length).toBe(20);
        expect(window.wal.bandH.length).toBe(20);
        expect(window.wal.bandTotalH).toBeGreaterThan(0);
        expect(window.wal.bandTop[0]).toBe(12);   // WAL_PAD
    });

    it('刻度固定——真行替换 / 实测高回写后 bandTop/bandH 不变', () => {
        window.walBegin(items(20));
        const topBefore = window.wal.bandTop.slice();
        const hBefore = window.wal.bandH.slice();
        const totalBefore = window.wal.bandTotalH;
        // 真实行替换（模拟升级 + 实测高不同于估算）
        window.wal.rows[0].realH = 9999;   // 造一个极端实测高
        window.walLayout();
        expect(window.wal.top[0]).toBe(12);
        expect(window.wal.top[1]).toBe(12 + 9999 + 10);   // 动态 top 变了
        // 固定快照丝毫不动
        expect(window.wal.bandTop).toEqual(topBefore);
        expect(window.wal.bandH).toEqual(hBefore);
        expect(window.wal.bandTotalH).toBe(totalBefore);
    });

    it('窗口滑动后固定快照不变（右边不会滑到哪算到哪）', () => {
        window.walBegin(items(40));
        const snapshot = JSON.stringify([window.wal.bandTop, window.wal.bandH, window.wal.bandTotalH]);
        for (const [a, b] of [[0, 5], [20, 25], [35, 40], [10, 15]]) {
            window.walApplyWindow(a, b, true);
            expect(JSON.stringify([window.wal.bandTop, window.wal.bandH, window.wal.bandTotalH])).toBe(snapshot);
        }
        expect(window.walBandRowCount).toBeUndefined();   // 查询面精简过——只暴露实际用到的三个
    });

    it('坐标桥——domY 按 scale 把固定快照坐标换回 DOM（固定尺）', () => {
        window.walBegin(items(20));
        const scale = window.walBandScale();
        expect(scale).toBeGreaterThan(0);
        const logical = 1234;
        const dom = window.walBandDomY(logical);
        expect(dom).toBeCloseTo(logical / scale, 3);
    });
});

describe('带体在所有视图常显（2026-11-20 第三轮 · 位置百分比映射）', () => {
    function setGeom(el, sh, ch, st) {
        Object.defineProperty(el, 'scrollHeight', { value: sh, configurable: true });
        Object.defineProperty(el, 'clientHeight', { value: ch, configurable: true });
        el.scrollTop = st;
    }

    it('bandActiveBox——全部视图取 #chatMsgs，替代视图取 #chatViewAlt', () => {
        window.viewModeSwap('all');
        expect(window.bandActiveBox()).toBe(box());
        window.viewModeSwap('core');
        expect(window.bandActiveBox()).toBe(document.getElementById('chatViewAlt'));
        window.viewModeSwap('all');
    });

    it('点带体 bandSeek——替代视图按百分比滚 #chatViewAlt，不动 #chatMsgs', () => {
        window.viewModeSwap('core');
        const alt = document.getElementById('chatViewAlt');
        setGeom(alt, 1000, 400, 0);
        const msgsBefore = box().scrollTop;
        // 带体贴顶时 bandH 无布局 → 回退内联样式；给一个高度便于算比例
        const band = document.getElementById('chatScrollBand');
        band.style.height = '400px';
        Object.defineProperty(band, 'clientHeight', { value: 400, configurable: true });
        const rect = band.getBoundingClientRect;
        band.getBoundingClientRect = () => ({ top: 0, left: 0, bottom: 400, right: 40, width: 40, height: 400 });
        try {
            // 带体中点 → 比例约 0.5 → #chatViewAlt scrollTop ≈ (1000-400)*0.5 = 300
            window.bandSeek(200);
            expect(alt.scrollTop).toBeGreaterThan(200);
            expect(alt.scrollTop).toBeLessThan(400);
            expect(box().scrollTop).toBe(msgsBefore);
        } finally {
            band.getBoundingClientRect = rect;
        }
        window.viewModeSwap('all');
    });
});

// ═══════════════════════════════════════════
// 替代视图对话位置映射（2026-12-05）——指示块 / 点拖按「对话位置」而非本视图百分比
//   jsdom 无布局：节点 rect 由用例注入（mockRect），测的是插值与映射语义，像素精度归真链路。
//   口径：带体恒为「全部视图」固定地图（相同滚动条）；指示块 = 视口覆盖的对话区间。
// ═══════════════════════════════════════════
describe('替代视图对话位置映射（2026-12-05 · 相同带体 / 对话位置）', () => {
    function mockRect(el, top, height) {
        el.getBoundingClientRect = () => ({ top: top, left: 0, right: 0, bottom: top + height, width: 0, height: height });
    }

    function altBox() {
        return document.getElementById('chatViewAlt');
    }

    /// 造替代视图：rows = [{idx, top, h}]（对话行索引 / 视图坐标）
    function buildAlt(rows) {
        window.viewModeSwap('core');
        const alt = altBox();
        alt.innerHTML = '';
        for (const r of rows) {
            const d = document.createElement('div');
            d.setAttribute('data-wal', String(r.idx));
            mockRect(d, r.top, r.h);
            alt.appendChild(d);
        }
        mockRect(alt, 0, 400);
        Object.defineProperty(alt, 'clientHeight', { value: 400, configurable: true });
        alt.scrollTop = 0;
    }

    it('条目索引——walIndexOfItem 命中模型行；roundsum / 未入模型返回 -1', () => {
        const list = [
            { type: 'user', msgIndex: 1, payload: { text: 'a', chars: 10 } },
            { type: 'roundsum', msgIndex: 2, payload: {} },
            { type: 'text', msgIndex: 3, payload: { text: 'b', chars: 10 } }
        ];
        window.walBegin(list);
        expect(window.walIndexOfItem(list[0])).toBe(0);
        expect(window.walIndexOfItem(list[1])).toBe(-1);
        expect(window.walIndexOfItem(list[2])).toBe(1);
        expect(window.walIndexOfItem({})).toBe(-1);
    });

    it('映射表——只收带位置标记的行，视图坐标 → 对话快照坐标插值', () => {
        const list = [];
        for (let i = 0; i < 10; i = i + 1) {
            list.push({ type: 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(list);
        buildAlt([{ idx: 0, top: 0, h: 100 }, { idx: 4, top: 100, h: 100 }, { idx: 9, top: 200, h: 100 }]);
        window.vmWalMapRebuild();
        expect(window.vmWalMap.length).toBe(3);
        const alt = altBox();
        Object.defineProperty(alt, 'clientHeight', { value: 50, configurable: true });
        const range = window.vmWalRangeFor(alt);
        // 视口 [0,50)：顶部=行0顶；底部=行0的 50% → 12 + 45×0.5
        expect(range.top).toBeCloseTo(12, 3);
        expect(range.bottom).toBeCloseTo(34.5, 3);
    });

    it('映射表——视图顺序与对话顺序不一致（按次数排序的聚合表）整体降级', () => {
        const list = [];
        for (let i = 0; i < 10; i = i + 1) {
            list.push({ type: 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(list);
        buildAlt([{ idx: 9, top: 0, h: 100 }, { idx: 0, top: 100, h: 100 }]);
        window.vmWalMapRebuild();
        expect(window.vmWalMap.length).toBe(0);
    });

    it('指示块——替代视图按对话区间画（不是本视图百分比）', () => {
        const list = [];
        for (let i = 0; i < 10; i = i + 1) {
            list.push({ type: 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(list);
        buildAlt([{ idx: 0, top: 0, h: 100 }, { idx: 4, top: 100, h: 100 }, { idx: 9, top: 200, h: 100 }]);
        window.vmWalMapRebuild();
        const alt = altBox();
        Object.defineProperty(alt, 'clientHeight', { value: 100, configurable: true });
        alt.scrollTop = 150;   // 行 4 中间
        const band = document.getElementById('chatScrollBand');
        band.style.height = '400px';
        Object.defineProperty(band, 'clientHeight', { value: 400, configurable: true });
        const thumb = document.getElementById('sbThumb');
        window.bandThumbSync();
        const total = window.wal.bandTotalH;
        const top = window.wal.bandTop[4];
        const hh = window.wal.bandH[4];
        const expectTop = 400 * ((top + hh * 0.5) / total);
        expect(parseFloat(thumb.style.top)).toBeGreaterThan(expectTop - 2);
        expect(parseFloat(thumb.style.top)).toBeLessThan(expectTop + 2);
    });

    it('点/拖——按带体比例滚到对话位置最近的行；刻度跳转落到对应行', () => {
        const list = [];
        for (let i = 0; i < 10; i = i + 1) {
            list.push({ type: 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(list);
        buildAlt([{ idx: 0, top: 0, h: 100 }, { idx: 4, top: 100, h: 100 }, { idx: 9, top: 200, h: 100 }]);
        window.vmWalMapRebuild();
        const alt = altBox();
        // 50% 对话位置 → 落在行 4 区间内
        expect(window.vmWalSeek(0.5)).toBe(true);
        expect(alt.scrollTop).toBeGreaterThan(100);
        expect(alt.scrollTop).toBeLessThan(200);
        // 刻度跳转——对话行 9 → 行 9 顶部（200-8）
        expect(window.vmWalJumpTo(9)).toBe(true);
        expect(alt.scrollTop).toBe(192);
    });

    it('段几何——窗口化下 offsetParent=null（替代视图 display:none）仍按快照分布', () => {
        const list = [];
        for (let i = 0; i < 10; i = i + 1) {
            list.push({ type: 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(list);
        const rows = Array.from(box().querySelectorAll('.chat-row'));
        Object.defineProperty(rows[0], 'offsetParent', { value: null, configurable: true });
        Object.defineProperty(rows[4], 'offsetParent', { value: null, configurable: true });
        const g = window.bandSegGeom({ row: rows[0], last: rows[4], type: 'user' });
        expect(g.top).toBe(window.wal.bandTop[0]);
        expect(g.h).toBeCloseTo(window.wal.bandTop[4] + window.wal.bandH[4] - window.wal.bandTop[0], 3);
    });

    it('刻度分布——替代视图下重建后与全部视图同分布（不再压叠在顶部）', () => {
        const seq = [];
        for (let i = 0; i < 12; i = i + 1) {
            seq.push({ type: i % 2 ? 'text' : 'user', msgIndex: i + 1, payload: { text: 'x', chars: 10 } });
        }
        window.walBegin(seq);
        window.viewModeSwap('core');   // 消息流 display:none（替代视图）
        const band = document.getElementById('chatScrollBand');
        band.style.height = '400px';
        Object.defineProperty(band, 'clientHeight', { value: 400, configurable: true });
        window.bandRebuild();
        expect(window.bandMapHeight()).toBeCloseTo(window.wal.bandTotalH, 3);
        const ticks = Array.from(document.getElementById('sbTicks').children);
        expect(ticks.length).toBe(12);
        const tops = ticks.map((t) => parseFloat(t.style.top) || 0);
        expect(tops[0]).toBeGreaterThan(0);   // 行顶含容器 padding（12 / 快照总高 × 带体高）
        expect(tops[0]).toBeLessThan(20);
        expect(tops[tops.length - 1] - tops[0]).toBeGreaterThan(200);   // 分散而非全部 0–10
    });
});
