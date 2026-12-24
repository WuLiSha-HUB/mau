// ═══════════════════════════════════════════
// chat/view-window.js —— 对话区窗口化渲染（左右解耦 · 2026-11-20）
//
// 定位：把「右侧滚动带（全量地图）」与「左侧内容（按窗口渲染）」解耦——
//   带体先全量出来（骨架行撑起真实总高），左边只渲染视口 ± 一屏。
//
// 病根（2026-11-20 交接实测，样本 8106 FileClean上工-4：787 条消息 / 1082 行 / 34254 DOM 节点）：
//   ① persistFull 在恢复可见那一瞬整棵树参与布局 —— 1580ms style/layout；
//   ② 逐帧揭示每步 setBottom 读 scrollHeight → 强制布局「**全部已揭示行**」，已揭示越多越慢（O(n²)）。
//
// 做法：
//   · 行模型 —— 持久条目过滤 roundsum/roundsummary 后逐行估算高 estH[] + 累积 top[] + totalH（纯内存，零 DOM）
//   · 骨架行 —— 窗口外行是 `.chat-row.skeleton`（data-type + 内联 height + flex:none）：
//     保留 `.chat-row` 与 `data-type`，滚动带 / timeback 区段照全量行工作 → **带体第一次绘制即全量刻度**
//   · 窗口渲染 —— scrollTop 二分 top[] → [first,last) 内 persistRender 真行，窗口外降级回骨架；
//     上下各留 1 屏缓冲，滚动 rAF 合帧
//   · 揭示 —— 只用于打开 / 全量重绘：窗口从尾部逐帧向上长（每 2 帧 2 行），覆盖视口即收工
//   · 校正 —— 真行渲染后实测高回写 realH，重算 top[]，按「视口顶部行」锚定补偿 scrollTop（防跳）
//
// 边界：只管「全部」视图的 #chatMsgs 持久行；替代视图归 view-alt.js；流式临时区归 live.js。
//       窗口外行的节点操作 / 编辑 / Think 折叠不可用——滚到即渲染即恢复（2026-11-20 拍板项 3）。
// ═══════════════════════════════════════════

// ── 状态 ─────────────────────────────────────
var wal = {
    active: false,      // 窗口化生效中（模型与 DOM 1:1）
    rows: [],           // 行模型 [{ item, type, estH, realH, real, tool, scope, idx }]
    nodes: [],          // 与 rows 同长——该行当前的 DOM 节点（骨架或真行）
    top: [],            // 行顶（内容坐标：含容器上内边距与行间 gap）
    totalH: 0,          // 模型总高（pad + Σ行高 + gap×(n-1)）
    reasonIdx: [],      // reason 行的行索引（懒展开尾部判定）
    reasonTail: 0,      // 尾部懒展开区起始行索引（>= 此值展开，小于则压缩）
    first: 0,           // 当前真实窗口 [first, last)
    last: 0,
    raf: 0,             // 滚动合帧句柄
    revealSeq: 0,
    revealRaf: 0,
    revealing: false,
    lastSet: 0,         // 揭示期钉底值（用户改它 = 让位）
    bandTop: [],        // 🔒 带体固定快照：行顶（内容坐标）——建模型时一次算好，之后任何真行替换都不改
    bandH: [],          // 🔒 带体固定快照：行高（同上，纯估算口径）
    bandTotalH: 0       // 🔒 带体固定快照：总高（同上）
};

// ── 常量（前三个与 #chatMsgs 的 CSS 几何同源——改样式必须同步这里）──
var WAL_GAP = 10;             // 与 #chatMsgs 的 gap 一致
var WAL_PAD = 12;             // 与 #chatMsgs 的 padding 上下各 12px 一致
var WAL_BUFFER = 1;           // 窗口上下各留的缓冲（屏）
var WAL_SHRINK = 0.8;         // 余量超过 N 屏才收缩（防抖——避免每次微滚都换窗口）
var WAL_REVEAL_SEED = 2;      // 揭示首帧真实行数（底部种子）
var WAL_REVEAL_STEP = 2;      // 揭示每批向上升级行数
var WAL_REVEAL_SKIP = 2;      // 揭示每 N 帧走一批
var WAL_REVEAL_MAX = 900;     // 揭示帧数上限（保险——防死循环）
var WAL_THINK_TAIL_FALLBACK = 30;

// 条目 → 对话行索引（2026-12-05 替代视图位置映射）——wal.rows 保存同一批 item 引用；
// 用 WeakMap 避免线性扫（vmItems 与 wal.rows 长期同长，渲染时逐条查）
var walItemIdx = (typeof WeakMap === 'function') ? new WeakMap() : null;

// 滚轮 / 触摸让位监听只挂一次（揭示期用）
var walTakeBound = false;

/// 滚动监听只挂一次——#chatMsgs 常驻，脚本加载即挂（回调内自查 active）
var walScrollBound = false;

/// 行高（模型口径）——实测过用实测，否则估算
function walRowH(i) {
    var r = wal.rows[i];
    if (!r) {
        return 0;
    }
    return (r.realH > 0) ? r.realH : r.estH;
}

/// 字符数——payload.chars 优先，退回 text / result 长度（封顶 20000，防异常值把总高撑爆）
function walChars(item) {
    var p = (item && item.payload) || {};
    var n = (typeof p.chars === 'number' && p.chars > 0) ? p.chars : 0;
    if (!n) {
        var t = (typeof p.text === 'string') ? p.text : ((typeof p.result === 'string') ? p.result : '');
        n = t.length;
    }
    return (n > 20000) ? 20000 : n;
}

/// 估算行高——PoC 经验公式（2026-11-19 二十次增记 / G39 交接）：
/// toolcard 38 · reason 压缩态 70 / 展开态 40+0.55×chars · text 30+0.5×chars ·
/// user 40+0.5×chars · inject_report 700 · 其它 50
/// 🔴 reason 必须分两档：不分档时总量偏 4.3×（530K vs 真实 118K）——滚动映射会全程漂
function walEstH(type, chars, isTail, collapsed) {
    if (type === 'toolcard') {
        return 38;
    }
    if (type === 'reason') {
        if (collapsed) {
            return 70;
        }
        return isTail ? (40 + 0.55 * chars) : 70;
    }
    if (type === 'text') {
        return 30 + 0.5 * chars;
    }
    if (type === 'user') {
        return 40 + 0.5 * chars;
    }
    if (type === 'inject_report') {
        return 700;
    }
    if (type === 'toolcalls') {
        return 90;   // 工具决策块：头行 + 尾巴正文（限高 240 内）——粗估中位
    }
    return 50;
}

/// 行工具名——工具卡的 data-tool（timeback 域区间判定用；其余行为空）
function walToolOf(item) {
    var p = (item && item.payload) || {};
    return (typeof p.name === 'string') ? p.name : '';
}

/// timeback 域区间标记——与 persist.js 的 tbScopeMark 同口径（骨架行也要带对，否则区间在骨架上乱扩散）
function walMarkScopes(rows) {
    var open = false;
    for (var i = 0; i < rows.length; i = i + 1) {
        var tool = rows[i].tool || '';
        if (tool === 'timeback-start') {
            open = true;
            rows[i].scope = false;
            continue;
        }
        if (tool === 'timeback-back') {
            open = false;
            rows[i].scope = false;
            continue;
        }
        rows[i].scope = open;
    }
}

/// 懒展开尾部起点——最后 WAL_THINK_TAIL 个 reason 行的起始行索引
function walThinkTailFrom(rows) {
    var tail = (typeof THINK_LAZY_TAIL === 'number') ? THINK_LAZY_TAIL : WAL_THINK_TAIL_FALLBACK;
    var idx = [];
    for (var i = 0; i < rows.length; i = i + 1) {
        if (rows[i].type === 'reason') {
            idx.push(i);
        }
    }
    if (idx.length <= tail) {
        return 0;
    }
    return idx[idx.length - tail];
}

/// 重算 top / totalH——O(n)，1082 行 ≈ 0.05ms（每次窗口变化一次，可忽略）
function walLayout() {
    var y = WAL_PAD;
    var n = wal.rows.length;
    for (var i = 0; i < n; i = i + 1) {
        wal.top[i] = y;
        y += walRowH(i) + WAL_GAP;
    }
    wal.totalH = (n > 0) ? (y - WAL_GAP + WAL_PAD) : 0;
}

/// 🔒 带体固定快照（2026-11-20 第二轮）——建模型时一次算好，纯 estH 口径：
/// 之后骨架 ↔ 真行替换、实测高回写 realH、Think 懒展开都**不改**这份快照。
/// 目的：右侧刻度 = 会话的「稳定全景地图」，拖到哪都定位一致，不出现「滑到哪算到哪」。
/// 口径与 walLayout 一致，但只读 estH（不受 realH 污染）——所以刻度从第一帧到最后一帧恒定。
function walBandSnapshot() {
    var y = WAL_PAD;
    var n = wal.rows.length;
    wal.bandTop = [];
    wal.bandH = [];
    for (var i = 0; i < n; i = i + 1) {
        wal.bandTop[i] = y;
        wal.bandH[i] = wal.rows[i].estH;
        y += wal.rows[i].estH + WAL_GAP;
    }
    wal.bandTotalH = (n > 0) ? (y - WAL_GAP + WAL_PAD) : 0;
}

/// 带体查询面——scroll.js 在 wal.active 时改走这里（行元素 data-wal → 行索引）
function walBandActive() { return wal.active === true && wal.bandTop.length > 0; }
function walBandRowTop(row) {
    if (!row || typeof row.getAttribute !== 'function') { return 0; }
    var i = parseInt(row.getAttribute('data-wal') || '-1', 10);
    return (i >= 0 && i < wal.bandTop.length) ? wal.bandTop[i] : 0;
}
function walBandRowH(row) {
    if (!row || typeof row.getAttribute !== 'function') { return 0; }
    var i = parseInt(row.getAttribute('data-wal') || '-1', 10);
    return (i >= 0 && i < wal.bandH.length) ? wal.bandH[i] : 0;
}
function walBandMapH() { return wal.bandTotalH; }

/// 对话快照坐标按索引直读——替代视图的位置映射面（view-alt.js / scroll.js 消费）
function walBandTopAt(i) {
    return (i >= 0 && i < wal.bandTop.length) ? wal.bandTop[i] : 0;
}
function walBandHAt(i) {
    return (i >= 0 && i < wal.bandH.length) ? wal.bandH[i] : 0;
}

/// 条目索引重建——walBegin 建模型后一次；walAppendNode 增量补单条
function walItemIndexBuild() {
    walItemIdx = (typeof WeakMap === 'function') ? new WeakMap() : null;
    if (!walItemIdx) {
        return;
    }
    for (var i = 0; i < wal.rows.length; i++) {
        if (wal.rows[i] && wal.rows[i].item) {
            walItemIdx.set(wal.rows[i].item, i);
        }
    }
}

/// 条目 → 对话行索引（无映射返回 -1：roundsum / 未入模型 / 窗口模型未建）
function walIndexOfItem(item) {
    if (!item || !walItemIdx) {
        return -1;
    }
    return walItemIdx.has(item) ? walItemIdx.get(item) : -1;
}

/// 窗口化下的坐标桥：带体刻度用**固定快照坐标系**（bandTotalH），DOM #chatMsgs 用实际
/// scrollHeight（真行 realH 会让它与快照略有差异）。bandJumpTo 落行时把快照坐标换回 DOM 坐标。
/// 替代视图走纯百分比映射（不经过本桥），指示块也按各自滚动面比例算——见 scroll.js。
function walBandScale() {
    if (!walBandActive() || wal.bandTotalH <= 0) { return 1; }
    // 用 DOM 真实 scrollHeight 作分母——滚动时稳定；真行替换引起的跳变由锚定补偿吸收。
    var box = persistContainer();
    var domH = (box && box.scrollHeight > 0) ? box.scrollHeight : wal.totalH;
    return (domH > 0) ? (wal.bandTotalH / domH) : 1;
}
function walBandDomY(logicalY) {
    var s = walBandScale();
    return (walBandActive() && s > 0) ? (logicalY || 0) / s : (logicalY || 0);
}

/// 二分——内容坐标 y 落在哪一行（返回最后一个 top ≤ y 的行索引；空表返回 0）
function walIndexAt(y) {
    var hi = wal.rows.length - 1;
    if (hi < 0) {
        return 0;
    }
    var lo = 0;
    var ans = 0;
    while (lo <= hi) {
        var mid = (lo + hi) >> 1;
        if (wal.top[mid] <= y) {
            ans = mid;
            lo = mid + 1;
        } else {
            hi = mid - 1;
        }
    }
    return ans;
}

/// 就绪判据——窗口模型与 DOM 行数一致才接管揭示。
/// 测试里 appendItem 造的行不经过 walBegin（模型与 DOM 不符）→ 返回 false → 走旧揭示路径，保持既有语义。
function walIsReady(box) {
    if (typeof wal === 'undefined' || !wal.active || wal.rows.length === 0) {
        return false;
    }
    if (!box || typeof box.querySelectorAll !== 'function') {
        return false;
    }
    return box.querySelectorAll('.chat-row').length === wal.nodes.length;
}

/// 骨架行——保留 .chat-row / data-type（带体与区段照全量工作）+ 内联固定高（flex:none 见 CSS）
function walSkeletonFor(i) {
    var r = wal.rows[i];
    var node = (typeof blockRow === 'function') ? blockRow(r.type) : el('div', 'chat-row');
    node.classList.add('skeleton');
    node.setAttribute('data-wal', String(i));
    if (r.tool) {
        node.setAttribute('data-tool', r.tool);
    }
    if (r.scope) {
        node.classList.add('tb-scope');
    }
    node.style.flex = 'none';
    node.style.height = Math.round(walRowH(i)) + 'px';
    return node;
}

/// 实测行高——真实浏览器读 offsetHeight；测试环境（无布局）给 0 → 保留估算
function walMeasure(node) {
    if (!node) {
        return 0;
    }
    var h = node.offsetHeight || 0;
    if (h <= 0 && typeof node.getBoundingClientRect === 'function') {
        h = node.getBoundingClientRect().height || 0;
    }
    return (h > 0) ? h : 0;
}

/// 懒展开判定——该行落在尾部 N 个 reason 之内才展开；更早的压缩（滚到由 IO 展开）
function walThinkApply(i, node) {
    if (!node || typeof node.querySelectorAll !== 'function') {
        return;
    }
    var boxes = node.querySelectorAll('.chat-think.done');
    if (!boxes.length) {
        return;
    }
    if (typeof thinkCollapsed !== 'undefined' && thinkCollapsed) {
        return;   // 全局手动折叠——尊重用户意图，全部压缩
    }
    var tail = (i >= wal.reasonTail);
    for (var k = 0; k < boxes.length; k = k + 1) {
        if (tail) {
            boxes[k].classList.add('full');
            boxes[k].removeAttribute('data-think-lazy');
        } else {
            boxes[k].classList.remove('full');
            boxes[k].setAttribute('data-think-lazy', '1');
        }
    }
}

/// 升级——骨架行换成真实行（渲染异常走可见错误气泡，不中断整窗）
function walUpgrade(i) {
    var r = wal.rows[i];
    if (!r || r.real) {
        return false;
    }
    var node = null;
    try {
        node = persistRender(r.item);
    } catch (e) {
        node = buildRenderErrorBlock(r.item, e);
    }
    if (!node) {
        return false;
    }
    node.setAttribute('data-wal', String(i));
    if (r.scope && node.classList) {
        node.classList.add('tb-scope');
    }
    if (typeof thinkCollapseApplyNode === 'function') {
        thinkCollapseApplyNode(node);
    }
    walThinkApply(i, node);
    // 滚动补窗口（非揭示）不播入场动画——大量 replaceChild 同时点赞层会加重滚动负担
    if (!wal.revealing && node.classList) {
        node.classList.add('wal-instant');
    }
    var old = wal.nodes[i];
    if (old && old.parentNode) {
        old.parentNode.replaceChild(node, old);
    } else {
        persistContainer().appendChild(node);
    }
    wal.nodes[i] = node;
    r.real = true;
    var h = walMeasure(node);
    if (h > 0) {
        r.realH = h;
    }
    return true;
}

/// 降级——真实行换回骨架（清内容 + 写回已知高）；正在编辑的行跳过（不毁用户输入）
function walDowngrade(i) {
    var r = wal.rows[i];
    if (!r || !r.real) {
        return false;
    }
    var old = wal.nodes[i];
    if (!old || !old.parentNode) {
        r.real = false;
        return false;
    }
    if (typeof old.querySelector === 'function' && old.querySelector('[contenteditable="true"]')) {
        return false;
    }
    var meas = walMeasure(old);
    if (meas > 0) {
        r.realH = meas;
    }
    var sk = walSkeletonFor(i);
    old.parentNode.replaceChild(sk, old);
    wal.nodes[i] = sk;
    r.real = false;
    return true;
}

/// 窗口变更后的统一收口——只重挂 Think 懒展开观察器。
/// 🔒 右侧带体**不在窗口滑动时重算**（2026-11-20 第二轮）：刻度在 walBegin 时一次算好固定，
///    滑动只由原生 scroll 事件驱动 bandThumbSync（O(1) 读 scrollTop，不碰几何）——
///    「滑到哪算到哪」与随之而来的布局抖动就此消除。
function walAfterWindowChange() {
    if (wal.revealing) {
        return;
    }
    var box = persistContainer();
    if (box && typeof thinkLazyObserve === 'function') {
        thinkLazyObserve(box);
    }
}

/// 带体一次性重建——由 walBegin 后的首次 reveal / 新追加行调用（非窗口滑动）。
/// 之后刻度固定，滑动不再触发。
function walBandRebuildOnce() {
    if (typeof bandRebuild === 'function') {
        bandRebuild();
    }
}

/// 应用窗口——先降级窗口外、再升级窗口内，最后按「视口顶部行」锚定补偿 scrollTop
/// noAnchor=true 用于揭示期（钉底由揭示循环负责，补偿会跟它打架）
function walApplyWindow(first, last, noAnchor) {
    var box = persistContainer();
    if (!box || !wal.active) {
        return;
    }
    var n = wal.rows.length;
    first = Math.max(0, Math.min(first, n));
    last = Math.max(first, Math.min(last, n));
    if (first === wal.first && last === wal.last) {
        return;
    }
    // 锚定行——视口顶部那一行（buffer 各一屏，它必然还在新窗口内）
    var anchorIdx = walIndexAt(box.scrollTop || 0);
    var anchorBefore = 0;
    var canAnchor = (noAnchor !== true) && wal.nodes[anchorIdx] && box.getBoundingClientRect;
    if (canAnchor) {
        var a0 = wal.nodes[anchorIdx];
        anchorBefore = a0.getBoundingClientRect().top - box.getBoundingClientRect().top;
    }
    var changed = false;
    var i;
    for (i = wal.first; i < wal.last; i = i + 1) {
        if (i < first || i >= last) {
            if (walDowngrade(i)) {
                changed = true;
            }
        }
    }
    for (i = first; i < last; i = i + 1) {
        if (!wal.rows[i].real) {
            if (walUpgrade(i)) {
                changed = true;
            }
        }
    }
    wal.first = first;
    wal.last = last;
    if (!changed) {
        return;
    }
    walLayout();
    if (canAnchor) {
        var a1 = wal.nodes[anchorIdx];
        if (a1 && a1.getBoundingClientRect) {
            var after = a1.getBoundingClientRect().top - box.getBoundingClientRect().top;
            var delta = after - anchorBefore;
            if (Math.abs(delta) > 0.5) {
                box.scrollTop = (box.scrollTop || 0) + delta;
            }
        }
    }
    walAfterWindowChange();
}

/// 按当前 scrollTop 重算窗口——扩展立即生效；收缩要等余量超阈值（防抖）
function walUpdateWindow() {
    if (!wal.active || wal.revealing) {
        return;
    }
    var box = persistContainer();
    if (!box) {
        return;
    }
    var vh = box.clientHeight || 0;
    if (vh <= 0) {
        return;   // 无布局（隐藏 tab）——等可见后由 scroll / 揭示接管
    }
    var st = box.scrollTop || 0;
    var buffer = vh * WAL_BUFFER;
    var first = walIndexAt(st - buffer);
    var last = walIndexAt(st + vh + buffer) + 1;
    var expand = (first < wal.first) || (last > wal.last);
    var shrink = (wal.first - first > vh * WAL_SHRINK) || (last - wal.last > vh * WAL_SHRINK);
    if (!expand && !shrink) {
        return;
    }
    walApplyWindow(first, last, false);
}

/// 滚动监听——rAF 合帧（同一次滚动里多次事件只算一次窗口）
function walEnsureScrollBind() {
    if (walScrollBound) {
        return;
    }
    var box = persistContainer();
    if (!box || typeof box.addEventListener !== 'function') {
        return;
    }
    walScrollBound = true;
    box.addEventListener('scroll', function () {
        if (!wal.active || wal.revealing) {
            return;
        }
        if (wal.raf || typeof requestAnimationFrame !== 'function') {
            return;
        }
        wal.raf = requestAnimationFrame(function () {
            wal.raf = 0;
            walUpdateWindow();
        });
    }, { passive: true });
}

/// 重置状态——新一次全量重绘 / 视图切换前清场（不碰 DOM，DOM 由调用方清）
function walResetState() {
    walCancelReveal();
    walItemIdx = (typeof WeakMap === 'function') ? new WeakMap() : null;
    wal.active = false;
    wal.rows = [];
    wal.nodes = [];
    wal.top = [];
    wal.totalH = 0;
    wal.bandTop = [];
    wal.bandH = [];
    wal.bandTotalH = 0;
    wal.reasonIdx = [];
    wal.reasonTail = 0;
    wal.first = 0;
    wal.last = 0;
    wal.lastSet = 0;
    if (wal.raf) {
        cancelAnimationFrame(wal.raf);
        wal.raf = 0;
    }
    var box = persistContainer();
    if (box && box.classList) {
        box.classList.remove('wal-on');
    }
}

/// 全量重绘入口——建模型 + 建骨架 + 尾部种子窗口（在 display:none 包裹内调用：零逐条布局）
/// 副作用与 persistAppend 一致（vmItems 登记 / 同段实时收口 / 思考落块标记），渲染换成窗口化
function walBegin(items) {
    var box = persistContainer();
    if (!box) {
        return;
    }
    walResetState();
    wal.active = true;
    box.classList.add('wal-on');
    walEnsureScrollBind();
    var list = items || [];
    var rows = [];
    var reasonIdx = [];
    var i;
    for (i = 0; i < list.length; i = i + 1) {
        var item = list[i];
        if (!item) {
            continue;
        }
        item.type = normalizeType(item.type);
        if (typeof vmIndexPush === 'function') {
            vmIndexPush(item);
        }
        // 同段实时退场（与 persistAppend 同口径）——持久块落地即收口，防「实时 + 持久」两份同屏
        if (typeof vmAltLiveSeal === 'function') {
            vmAltLiveSeal(item.type);
        }
        if (item.type === 'reason') {
            if (typeof thinkSealedMark === 'function') {
                thinkSealedMark((item.payload && item.payload.text) || '');
            }
            if (typeof thinkLiveClear === 'function') {
                thinkLiveClear();
            }
        }
        if (item.type === 'user' && typeof thinkSealedMark === 'function') {
            thinkSealedMark('');
        }
        // 轮末块不显示（与 persistAppend 同口径；数据仍在 vmItems，重组面照常消费）
        if (item.type === 'roundsum' || item.type === 'roundsummary') {
            continue;
        }
        if (item.type === 'reason') {
            reasonIdx.push(rows.length);
        }
        rows.push({
            item: item,
            type: item.type,
            estH: 0,
            realH: 0,
            real: false,
            tool: walToolOf(item),
            scope: false,
            idx: rows.length
        });
    }
    wal.rows = rows;
    walItemIndexBuild();
    wal.nodes = [];
    wal.reasonIdx = reasonIdx;
    wal.reasonTail = walThinkTailFrom(rows);
    walMarkScopes(rows);
    var collapsed = (typeof thinkCollapsed !== 'undefined' && thinkCollapsed);
    for (i = 0; i < rows.length; i = i + 1) {
        rows[i].estH = walEstH(rows[i].type, walChars(rows[i].item), (i >= wal.reasonTail), collapsed);
    }
    walLayout();
    // 🔒 带体固定快照——此刻一次算好（纯 estH），之后 scrollHeight 因真行替换/懒展开怎么变都不动它
    walBandSnapshot();
    var frag = document.createDocumentFragment();
    for (i = 0; i < rows.length; i = i + 1) {
        var sk = walSkeletonFor(i);
        wal.nodes.push(sk);
        frag.appendChild(sk);
    }
    box.appendChild(frag);
    wal.first = rows.length;
    wal.last = rows.length;
    // 尾部种子窗口——首帧就有内容可看，其余骨架撑高（带体即全量）
    if (rows.length > 0) {
        var seedFirst = Math.max(0, rows.length - WAL_REVEAL_SEED);
        walApplyWindow(seedFirst, rows.length, true);
    }
    if (typeof thinkLiveRaise === 'function') {
        thinkLiveRaise();
    }
}

/// 追加路登记——SSE 新块到达时把行纳入模型（真行已在 persistAppend 里挂好）
function walAppendNode(node, item) {
    if (!wal.active || !node) {
        return;
    }
    var type = item ? normalizeType(item.type) : '';
    var r = {
        item: item,
        type: type,
        estH: 0,
        realH: 0,
        real: true,
        tool: walToolOf(item),
        scope: false,
        idx: wal.rows.length
    };
    var collapsed = (typeof thinkCollapsed !== 'undefined' && thinkCollapsed);
    var isTail = true;   // 追加行永远在尾部区
    r.estH = walEstH(type, walChars(item), isTail, collapsed);
    node.setAttribute('data-wal', String(r.idx));
    r.realH = walMeasure(node);
    wal.rows.push(r);
    if (walItemIdx && item) {
        walItemIdx.set(item, r.idx);
    }
    wal.nodes.push(node);
    if (type === 'reason') {
        wal.reasonIdx.push(r.idx);
        var tail = (typeof THINK_LAZY_TAIL === 'number') ? THINK_LAZY_TAIL : WAL_THINK_TAIL_FALLBACK;
        if (wal.reasonIdx.length > tail) {
            wal.reasonTail = wal.reasonIdx[wal.reasonIdx.length - tail];
        }
    }
    // 新行落在窗口下沿——窗口跟着吃到尾部（否则下一帧就被降级成骨架，白白渲染一次）
    if (wal.last >= wal.rows.length - 1) {
        wal.last = wal.rows.length;
    }
    walLayout();
    // 🔒 带体快照追加这一行（固定地图随新消息增长，但已有行的 top/height 不因真行替换而变）
    if (wal.bandTop.length === r.idx) {
        var prevTop = (r.idx > 0) ? (wal.bandTop[r.idx - 1] + wal.bandH[r.idx - 1] + WAL_GAP) : WAL_PAD;
        wal.bandTop[r.idx] = prevTop;
        wal.bandH[r.idx] = r.estH;
        wal.bandTotalH = prevTop + r.estH + WAL_PAD;
    } else {
        walBandSnapshot();   // 索引不连续——整表重拍（罕见，如跳变追加）
    }
    // 带体刻度需重建一次以纳入新行（只此一次，非窗口滑动触发）
    if (typeof bandScheduleRebuild === 'function') {
        bandScheduleRebuild();
    }
}

/// 取消揭示——切换 / 重绘 / 新一轮揭示接管时调用（不等旧循环下一帧）
function walCancelReveal() {
    wal.revealing = false;
    wal.revealSeq = wal.revealSeq + 1;
    if (wal.revealRaf) {
        if (typeof cancelAnimationFrame === 'function') { cancelAnimationFrame(wal.revealRaf); }
        wal.revealRaf = 0;
    }
    if (walTakeBound && typeof document !== 'undefined' && document.removeEventListener) {
        document.removeEventListener('wheel', walOnUserTake, true);
        document.removeEventListener('touchstart', walOnUserTake, true);
        walTakeBound = false;
    }
    window.chatRevealing = false;
    var box = persistContainer();
    if (box && box.classList) {
        box.classList.remove('revealing');
    }
}

/// 用户让位——滚轮 / 触摸：立即停止揭示、交还完整视口（不跟他抢滚动条）
function walOnUserTake() {
    if (!wal.revealing) {
        return;
    }
    walFinishReveal(true);
}

/// 揭示结束——收尾清理 + 熄灭跟随 + 统一重建带体
/// keepScroll=true（用户介入）保留其视口；false（自然完成）钉底
function walFinishReveal(keepScroll) {
    var box = persistContainer();
    var wasRevealing = wal.revealing;
    wal.revealing = false;
    wal.revealSeq = wal.revealSeq + 1;
    if (wal.revealRaf) {
        if (typeof cancelAnimationFrame === 'function') { cancelAnimationFrame(wal.revealRaf); }
        wal.revealRaf = 0;
    }
    if (walTakeBound && typeof document !== 'undefined' && document.removeEventListener) {
        document.removeEventListener('wheel', walOnUserTake, true);
        document.removeEventListener('touchstart', walOnUserTake, true);
        walTakeBound = false;
    }
    if (!box) {
        return;
    }
    box.classList.remove('revealing');
    window.chatRevealing = false;
    window.bandRevealSuspended = false;
    if (!keepScroll) {
        box.scrollTop = box.scrollHeight;
        wal.lastSet = box.scrollTop;
    }
    // 揭示完成即熄灭跟随——揭示是一次主动看内容的动作，完成后处于自由浏览态
    // （保持跟随会让后续每个 append 把视口拉回底部 = 用户「滚了半天没反应」）
    if (typeof jumpSticky !== 'undefined') {
        jumpSticky = false;
        if (typeof jumpFollowSync === 'function') {
            jumpFollowSync();
        }
    }
    if (wasRevealing && typeof bandScheduleRebuild === 'function') {
        bandScheduleRebuild();
    }
    if (typeof thinkLazyObserve === 'function') {
        thinkLazyObserve(box);
    }
    // 让位后按当前视口把窗口补齐（buffer 一屏）
    walUpdateWindow();
}

/// 无 rAF 环境降级——一次性全量真实行（等同窗口化之前的行为；测试环境走此路）
function walRealizeAll() {
    var box = persistContainer();
    var n = wal.rows.length;
    for (var i = 0; i < n; i = i + 1) {
        if (!wal.rows[i].real) {
            walUpgrade(i);
        }
    }
    wal.first = 0;
    wal.last = n;
    walLayout();
    wal.active = false;
    if (box && box.classList) {
        box.classList.remove('revealing', 'wal-on');
    }
    window.chatRevealing = false;
    window.bandRevealSuspended = false;
    if (box && typeof thinkLazyObserve === 'function') {
        thinkLazyObserve(box);
    }
    if (typeof bandScheduleRebuild === 'function') {
        bandScheduleRebuild();
    }
}

/// 揭示——窗口从尾部逐帧向上长，首行顶到视口顶即收工
/// 🔴 每帧只升 1-2 行：单帧布局量 = 一屏内容，与总行数无关（旧实现 O(n²) 的根因是每步读 scrollHeight 全表布局）
function walRevealStart() {
    var box = persistContainer();
    if (!box || !wal.active) {
        return;
    }
    var n = wal.rows.length;
    if (n === 0) {
        return;
    }
    if (typeof requestAnimationFrame !== 'function') {
        walRealizeAll();
        return;
    }
    walCancelReveal();
    var seq = ++wal.revealSeq;
    wal.revealing = true;
    window.chatRevealing = true;          // followWanted 借此返回 false（新块 append 不抢视口）
    window.bandRevealSuspended = true;    // 揭示期每行 class 变化都会触发带体观察器——完成后统一重建
    box.classList.add('revealing');
    if (!walTakeBound && typeof document !== 'undefined' && document.addEventListener) {
        document.addEventListener('wheel', walOnUserTake, { passive: true, capture: true });
        document.addEventListener('touchstart', walOnUserTake, { passive: true, capture: true });
        walTakeBound = true;
    }
    // 从种子窗口起重来（起点 = 底部 2 行）
    var seedFirst = Math.max(0, n - WAL_REVEAL_SEED);
    walApplyWindow(seedFirst, n, true);
    box.scrollTop = box.scrollHeight;
    wal.lastSet = box.scrollTop;
    var frames = 0;
    var tick = WAL_REVEAL_SKIP - 1;   // 首帧整除 → 立即走一批（避免空一帧等）
    var step = function () {
        if (!wal.revealing || seq !== wal.revealSeq) {
            return;
        }
        frames = frames + 1;
        // 用户介入（滚轮 / 触摸已在事件里让位；这里兜底拖动滚动条 / 键盘）
        if (walUserTook(box)) {
            walFinishReveal(true);
            return;
        }
        if (wal.first <= 0 || frames > WAL_REVEAL_MAX) {
            walFinishReveal(false);
            return;
        }
        tick = tick + 1;
        if (tick % WAL_REVEAL_SKIP !== 0) {
            wal.revealRaf = requestAnimationFrame(step);
            return;
        }
        var target = Math.max(0, wal.first - WAL_REVEAL_STEP);
        walApplyWindow(target, wal.last, true);
        box.scrollTop = box.scrollHeight;
        wal.lastSet = box.scrollTop;
        // 覆盖判据——窗口首行顶到视口顶（模型坐标；估算偏差留 32px 余量）
        if (wal.top[wal.first] <= (box.scrollTop || 0) + 32) {
            walFinishReveal(false);
            return;
        }
        wal.revealRaf = requestAnimationFrame(step);
    };
    wal.revealRaf = requestAnimationFrame(step);
}

/// 用户是否动了视口——同步值比对（我方是唯一设值方）；底部附近视为我方钉底被 clamp
function walUserTook(box) {
    if (!box) {
        return false;
    }
    if (Math.abs((box.scrollTop || 0) - wal.lastSet) <= 2) {
        return false;
    }
    if ((box.scrollTop + box.clientHeight) >= (box.scrollHeight - 4)) {
        return false;
    }
    return true;
}

/// 高度复核——懒展开（IO）/ 图片加载完成后行高变了，把实测高回写模型并重排
/// 节点 → 行索引用 data-wal（骨架与真行都带）
function walReevaluate(node) {
    if (!wal.active || !node || typeof node.getAttribute !== 'function') {
        return;
    }
    var i = parseInt(node.getAttribute('data-wal') || '-1', 10);
    if (i < 0 || i >= wal.rows.length || wal.nodes[i] !== node) {
        return;
    }
    var h = walMeasure(node);
    if (h > 0) {
        wal.rows[i].realH = h;
        walLayout();
        if (typeof bandScheduleGeom === 'function') {
            bandScheduleGeom();
        }
    }
}
