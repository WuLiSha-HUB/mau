// ═══════════════════════════════════════════
// chat/view-alt.js —— 视图层适配器（2026-11-15 莎定）
//
// 定位：非「全部」视图的渲染器族 + 持久条目缓存。只服务当前这一种视图——切走即清空、
//       切回来 / 新块到达时按需重绘一次（不维护多套 DOM，不用 CSS 藏内容）。
//
// 数据源：vmItems（persist.js 挂载口逐条登记；persistFull 先 vmIndexReset 清空）。
//   只存条目引用，不复制正文——正文唯一来源仍是 payload。
//
// 渲染族三形态：
//   stream   —— filter 档：复用块渲染函数（PERSIST_RENDERERS）输出气泡流，与消息流同形；
//               过滤判据 = spec.rows（类型集合）/ spec.need（行标记）/ spec.lastRound（最后一轮）
//   table    —— ledger / changes / stats：表格语言（.vx-table）
//   timeline —— rounds：时间线（.vx-round）；flow：文档流（.vx-flow）
//
// 边界：本件只读 vmItems 与只写 #chatViewAlt；不改消息流、不发指令、不做业务判断。
// ═══════════════════════════════════════════

/// 持久条目缓存——视图层唯一数据源
var vmItems = [];

function vmIndexReset() {
    vmItems = [];
}

function vmIndexPush(item) {
    if (item) {
        vmItems.push(item);
    }
}

// ── 对话位置映射（2026-12-05）────────────────────────────────
// 替代视图与「全部」视图是两套 DOM：同一批条目在替代视图里的可见性与行高都不同，
// 而右侧带体永远是「全部视图」的固定全景地图（wal.bandTop / wal.bandH）。
// 要让指示块在任意视图下都指向**对话位置**（而非本视图的百分比），需要行级映射：
//   ① 渲染时给行打 data-wal（单点——filter / code / 台账逐条档）
//      或 data-wal-from/to（区间——简报 / 轮览等聚合行，对应该轮的对话行范围）；
//   ② vmWalMapRebuild 收集 [视图 top, 视图高, 对话 top, 对话高]；
//   ③ 滚动时 vmWalRangeFor 把视口插值成对话区间，scroll.js 据此画指示块；
//      点/拖带体走 vmWalSeek / vmWalJumpTo，落到本视图里离目标最近的行。
// 无标记视图（统计 / 环境等全局面）保持原「当前视图百分比」降级行为。
var vmWalMap = [];

/// 条目 → 对话行索引（view-window.js 的 WeakMap；窗口模型未建时 -1）
function vmWalIdx(item) {
    if (typeof walIndexOfItem === 'function') {
        return walIndexOfItem(item);
    }
    return -1;
}

/// 单点标记——行对应一条对话行
function vmTagWal(node, item) {
    if (!node || !node.setAttribute) {
        return;
    }
    var i = vmWalIdx(item);
    if (i >= 0) {
        node.setAttribute('data-wal', String(i));
    }
}

/// 区间标记——聚合行对应一组对话行；尾缺失 / 早于头时按单点
function vmTagWalSpan(node, first, last) {
    if (!node || !node.setAttribute) {
        return;
    }
    var a = vmWalIdx(first);
    if (a < 0) {
        return;
    }
    var b = vmWalIdx(last);
    if (b < 0 || b < a) {
        b = a;
    }
    node.setAttribute('data-wal-from', String(a));
    node.setAttribute('data-wal-to', String(b));
}

/// 映射表重建——视图 DOM 建好后调用一次（#chatViewAlt 内容坐标；滚动时只查表不读几何）
function vmWalMapRebuild() {
    vmWalMap = [];
    var box = document.getElementById('chatViewAlt');
    if (!box || !box.querySelectorAll) {
        return;
    }
    var nodes = box.querySelectorAll('[data-wal], [data-wal-from]');
    if (!nodes.length) {
        return;
    }
    var baseTop = box.getBoundingClientRect().top - (box.scrollTop || 0);
    for (var i = 0; i < nodes.length; i++) {
        var el = nodes[i];
        var h = el.getBoundingClientRect().height;
        if (h <= 0) {
            continue;
        }
        var top = el.getBoundingClientRect().top - baseTop;
        var wTop = 0;
        var wH = 0;
        var from = el.getAttribute('data-wal-from');
        if (from !== null) {
            var a = parseInt(from, 10);
            var b = parseInt(el.getAttribute('data-wal-to') || from, 10);
            if (a < 0) {
                continue;
            }
            if (b < a) {
                b = a;
            }
            if (typeof walBandTopAt !== 'function' || typeof walBandHAt !== 'function') {
                continue;
            }
            wTop = walBandTopAt(a);
            wH = walBandTopAt(b) + walBandHAt(b) - wTop;
        } else {
            var k = parseInt(el.getAttribute('data-wal') || '-1', 10);
            if (k < 0) {
                continue;
            }
            if (typeof walBandTopAt !== 'function' || typeof walBandHAt !== 'function') {
                continue;
            }
            wTop = walBandTopAt(k);
            wH = walBandHAt(k);
        }
        if (wH <= 0) {
            continue;
        }
        vmWalMap.push({ top: top, h: h, wTop: wTop, wH: wH });
    }
    vmWalMap.sort(function (a, b) { return a.top - b.top; });
    // 对话坐标必须随视图顺序单调递增——聚合表按次数排序（改动清单 / 文件分布 / 统计）不是对话序，
    // 这种视图的「在对话里的位置」本身无意义：整体降级为「当前视图百分比」（scroll.js 的回落分支）。
    for (var m = 1; m < vmWalMap.length; m++) {
        if (vmWalMap[m].wTop + 1 < vmWalMap[m - 1].wTop) {
            vmWalMap = [];
            return;
        }
    }
}

/// 视口 → 对话快照坐标区间——返回 {top, bottom}；无映射 null
function vmWalRangeFor(box) {
    if (!box || vmWalMap.length === 0) {
        return null;
    }
    var st = box.scrollTop || 0;
    var ch = box.clientHeight || 0;
    var end = st + ch;
    var y0 = null;
    var y1 = null;
    for (var i = 0; i < vmWalMap.length; i++) {
        var r = vmWalMap[i];
        if (y0 === null && r.top + r.h > st) {
            var f0 = (st - r.top) / r.h;
            if (f0 < 0) { f0 = 0; }
            if (f0 > 1) { f0 = 1; }
            y0 = r.wTop + r.wH * f0;
        }
        if (r.top < end) {
            var f1 = (end - r.top) / r.h;
            if (f1 < 0) { f1 = 0; }
            if (f1 > 1) { f1 = 1; }
            y1 = r.wTop + r.wH * f1;
        } else {
            break;
        }
    }
    if (y0 === null && y1 === null) {
        return null;
    }
    if (y0 === null) {
        y0 = vmWalMap[0].wTop;
    }
    if (y1 === null || y1 < y0) {
        y1 = y0;
    }
    return { top: y0, bottom: y1 };
}

/// 带体比例（0..1）→ 滚到本视图里覆盖该对话位置的行；无映射返回 false
function vmWalSeek(ratio) {
    if (vmWalMap.length === 0 || typeof walBandMapH !== 'function') {
        return false;
    }
    var total = walBandMapH();
    if (total <= 0) {
        return false;
    }
    var box = document.getElementById('chatViewAlt');
    if (!box) {
        return false;
    }
    var r = ratio;
    if (r < 0) { r = 0; }
    if (r > 1) { r = 1; }
    var y = r * total;
    var best = -1;
    for (var i = 0; i < vmWalMap.length; i++) {
        var row = vmWalMap[i];
        if (row.wTop <= y) {
            best = i;
        }
        if (y >= row.wTop && y <= row.wTop + row.wH) {
            best = i;
            break;
        }
        if (row.wTop > y) {
            if (best < 0) {
                best = i;
            }
            break;
        }
    }
    if (best < 0) {
        best = vmWalMap.length - 1;
    }
    var hit = vmWalMap[best];
    var f = (y - hit.wTop) / hit.wH;
    if (f < 0) { f = 0; }
    if (f > 1) { f = 1; }
    box.scrollTop = Math.max(0, hit.top + hit.h * f - 8);
    return true;
}

/// 对话行 idx → 滚到本视图里最近的行（该行被过滤掉时取前后最近）；无映射返回 false
function vmWalJumpTo(idx) {
    if (vmWalMap.length === 0 || typeof walBandTopAt !== 'function') {
        return false;
    }
    var box = document.getElementById('chatViewAlt');
    if (!box) {
        return false;
    }
    var target = walBandTopAt(idx);
    var best = -1;
    var bestD = -1;
    for (var i = 0; i < vmWalMap.length; i++) {
        var d = Math.abs(vmWalMap[i].wTop - target);
        if (bestD < 0 || d < bestD) {
            bestD = d;
            best = i;
        }
    }
    if (best < 0) {
        return false;
    }
    box.scrollTop = Math.max(0, vmWalMap[best].top - 8);
    return true;
}

/// 类型归一（复用 persist.js 的 TYPE_ALIAS；未加载时原样）
function vmType(item) {
    var t = item ? (item.type || '') : '';
    return (typeof normalizeType === 'function') ? normalizeType(t) : t;
}

/// 空态——无匹配内容
function vmEmpty(host, text) {
    host.appendChild(elText('div', 'vx-empty', text || '当前视图没有匹配的内容'));
}

/// 标题行——「名称 + 一句规模」
function vmHead(title, sub) {
    var head = el('div', 'vx-head');
    head.appendChild(elText('b', '', title));
    if (sub) {
        head.appendChild(elText('span', 'vx-sub', sub));
    }
    return head;
}

/// 规模文本——字符数 → 「N 字符 / N.N KB」
function vmSizeText(n) {
    var v = (typeof n === 'number' && n > 0) ? n : 0;
    if (v >= 1024) {
        return (v / 1024).toFixed(1) + ' KB';
    }
    return v + ' 字符';
}

/// 单值截断——摘要列用（换行压平）
function vmClip(text, n) {
    var s = (text === undefined || text === null) ? '' : String(text);
    var one = s.replace(/\s+/g, ' ').trim();
    if (one.length <= n) {
        return one;
    }
    return one.substring(0, n) + '…';
}

/// 工具参数摘要——取第一个有值的关键字段（路径 / 命令 / 查询 / 标题）
function vmArgDigest(argsText) {
    var o = null;
    try {
        o = JSON.parse(argsText || '{}');
    } catch (e) {
        o = null;
    }
    if (!o || typeof o !== 'object') {
        return '';
    }
    var keys = ['path', 'file', 'src', 'dir', 'dest', 'script', 'command', 'query', 'url', 'title', 'lib', 'group', 'cat', 'key', 'name'];
    for (var i = 0; i < keys.length; i++) {
        var v = o[keys[i]];
        if (typeof v === 'string' && v.length > 0) {
            return v;
        }
        if (typeof v === 'number') {
            return String(v);
        }
    }
    return '';
}

/// 工具卡是否失败——lib/tool-format 单一判据
function vmIsErr(payload) {
    return (typeof isErrResult === 'function') && isErrResult(payload ? payload.result : undefined);
}

// ── 目标提取（改动统计 / 文件统计 / 改动清单共用）——2026-11-15 v6 用户要求「精确到具体文件」──
/// 参数解析——payload.arguments 可能是对象或 JSON 字符串（两种形态都收）
function vmArgsParse(argsText) {
    if (!argsText) {
        return null;
    }
    if (typeof argsText === 'object') {
        return argsText;
    }
    try {
        var o = JSON.parse(String(argsText));
        return (o && typeof o === 'object') ? o : null;
    } catch (e) {
        return null;
    }
}

/// 参数取串——数组按分隔符 join（多目标工具用）；缺值给空串
function vmArgStr(o, key, sep) {
    var v = o ? o[key] : undefined;
    if (v === undefined || v === null) {
        return '';
    }
    if (Object.prototype.toString.call(v) === '[object Array]') {
        var parts = [];
        for (var i = 0; i < v.length; i++) {
            if (v[i] !== undefined && v[i] !== null && String(v[i]).length > 0) {
                parts.push(String(v[i]));
            }
        }
        return parts.join(sep || ', ');
    }
    return String(v);
}

/// 路径归一——反斜杠转正斜杠 / 盘符统一大写 / 去尾部斜杠（同一文件的不同写法聚合为一行）
function vmPathNorm(s) {
    var t = String(s === undefined || s === null ? '' : s).trim().replace(/\\/g, '/');
    if (/^[a-zA-Z]:\//.test(t)) {
        t = t.charAt(0).toUpperCase() + t.substring(1);
    }
    return t.replace(/\/+$/, '');
}

/// 工具目标——按**工具语义**取真实作用对象（不是「第一个有值的关键字段」）：
///   写 / 读 / 查类取 path；移动复制取 src → dest；diff 取 left ↔ right；搜索 / 树取 dir（标目录）；
///   提交取 paths（无则「全部改动」）；配置 / 库类取键名（不是文件）
/// 返回 { text, kind }：kind = file | dir | multi | other
function vmToolTarget(name, argsText) {
    var o = vmArgsParse(argsText);
    if (!o || typeof o !== 'object') {
        return { text: '', kind: 'other' };
    }
    var n = String(name || '');
    if (n === 'file-move' || n === 'file-copy') {
        var src = vmPathNorm(vmArgStr(o, 'src'));
        var dest = vmPathNorm(vmArgStr(o, 'dest'));
        if (src && dest) {
            return { text: src + ' → ' + dest, kind: 'multi' };
        }
        return { text: src || dest, kind: (src || dest) ? 'file' : 'other' };
    }
    if (n === 'file-diff') {
        var left = vmPathNorm(vmArgStr(o, 'left'));
        var right = vmPathNorm(vmArgStr(o, 'right'));
        if (left && right) {
            return { text: left + ' ↔ ' + right, kind: 'multi' };
        }
        return { text: left || right, kind: (left || right) ? 'file' : 'other' };
    }
    if (n === 'git-commit') {
        var ps = vmArgStr(o, 'paths', ', ');
        if (ps) {
            return { text: ps, kind: 'multi' };
        }
        var repo = vmPathNorm(vmArgStr(o, 'path'));
        return { text: repo ? (repo + '（全部改动）') : '（全部改动）', kind: 'other' };
    }
    if (n === 'text-grep' || n === 'file-tree' || n === 'file-find') {
        var dir = vmPathNorm(vmArgStr(o, 'dir')) || vmPathNorm(vmArgStr(o, 'path'));
        return { text: dir ? (dir + '/') : '（仓库根）', kind: 'dir' };
    }
    if (n === 'db-put') {
        var libPut = vmArgStr(o, 'lib');
        var titlePut = vmArgStr(o, 'title');
        return { text: (libPut ? libPut + '/' : '') + (titlePut || '（无标题）'), kind: 'other' };
    }
    if (n === 'db-search') {
        var libSearch = vmArgStr(o, 'lib');
        var kwSearch = vmArgStr(o, 'keyword');
        return { text: (libSearch ? libSearch + '/' : '') + (kwSearch || '（全库）'), kind: 'other' };
    }
    if (n === 'db-get' || n === 'dbAdmin-update' || n === 'dbAdmin-delete') {
        var libEntry = vmArgStr(o, 'lib');
        var entryId = vmArgStr(o, 'id');
        return { text: (libEntry ? libEntry + '/' : '') + (entryId ? '#' + entryId : '（未标ID）'), kind: 'other' };
    }
    if (n === 'dbAdmin-stats' || n === 'dbAdmin-reindex') {
        return { text: vmArgStr(o, 'lib') || '（未标库）', kind: 'other' };
    }
    if (n === 'config-set' || n === 'config-reset') {
        return { text: vmArgStr(o, 'key') || '（全部配置项）', kind: 'other' };
    }
    if (n === 'config-cat-set') {
        return { text: vmArgStr(o, 'cat') + '.' + vmArgStr(o, 'field'), kind: 'other' };
    }
    var path = vmPathNorm(vmArgStr(o, 'path'));
    if (path) {
        return { text: path, kind: 'file' };
    }
    var digest = vmArgDigest(argsText);
    return { text: digest || '', kind: 'other' };
}

/// 用时文本——durMs → fmtMs（缺记给空）
function vmDurText(ms) {
    if (typeof ms === 'number' && ms > 0 && typeof fmtMs === 'function') {
        return fmtMs(ms);
    }
    return '';
}

// ── Think 代码段提取（2026-11-15 v2）────────────────────────────
// Think 正文只做行内渲染（不产 <pre>）——「代码」档要读到 Think 里的代码，只能从原文提取：
//   ① ``` 围栏块（内容原样，注释保留）② 松散代码段（缩进 + 代码特征行 / 注释行，连续聚合，段内最多留一空行）
// 判据求稳：宁可少认（不把散文当代码）；注释行（// · /* · * · <!-- · # …）一律算代码行。
var VM_CODE_COMMENT = /^(\/\/|\/\*|\*\/|\*\s|<!--|#\s|#!|#[A-Za-z])/;
var VM_CODE_STRONG = /(=>|->|::|<\/|\/>|;\s*$|^\s*[{}]\s*$|\bfunction\s+\w+\s*\(|\bfunc\s+\w+\s*\(|\bdef\s+\w+\s*\(|\bclass\s+\w+|#include\b|\bimport\s+.+\bfrom\b|\b(?:const|let|var)\s+\w+\s*=|\breturn\s+\w)/;
var VM_CODE_HINT = /(\bfunction\b|\bfunc\b|\bclass\b|\bdef\b|\bimport\b|\bpackage\b|\breturn\b|\bconst\b|\blet\b|\bvar\b|\bif\s*\(|\bfor\s*\(|\bwhile\s*\(|\bswitch\s*\(|\bcase\s|\btry\b|\bcatch\b|\belse\b|\belif\b|[A-Za-z_]\w*\s*\(.*\)\s*;?\s*$|\+?=|\|\||&&)/;

/// 单行判据——是否像代码行（先排 markdown 列表 / 引用 / 标题；行内代码片段先剥离）
/// 🔴 行内代码剥离是误判主因防护（2026-11-15 真链路样本）：散文里 `` `var x = 1` `` / `` `<pre>` `` 不得让整行成代码行
function vmLooksLikeCode(line, mdMode) {
    if (typeof line !== 'string' || line.length === 0) {
        return false;
    }
    var t = line.replace(/\s+$/, '');
    if (t.length === 0) {
        return false;
    }
    var body = t.replace(/^[ \t]+/, '');
    var indent = t.length - body.length;
    if (body.charAt(0) === '`') {
        return false;   // 围栏行归围栏分支
    }
    var stripped = body.replace(/`[^`]*`/g, '');
    if (stripped.replace(/\s+/g, '').length === 0) {
        return false;   // 整行都在行内代码里——散文
    }
    if (VM_CODE_COMMENT.test(body)) {
        if (mdMode === true && /^#{1,6}\s/.test(body)) {
            return false;   // 正文模式：`# ` 行是 markdown 标题，不是 shell 注释（2026-11-15 v4 放宽）
        }
        return true;
    }
    if (/^([-*+] |\d+[.)] |> |#{1,6} )/.test(body)) {
        return false;   // markdown 结构行
    }
    if (VM_CODE_STRONG.test(stripped)) {
        return true;
    }
    return indent >= 2 && VM_CODE_HINT.test(stripped);
}

/// 提取——返回 [{lang, code}]（代码段按原文顺序；未闭合围栏视作到文末）
function vmExtractThinkCode(text, mdMode) {
    var segs = [];
    if (typeof text !== 'string' || text.length === 0) {
        return segs;
    }
    var lines = text.replace(/\r\n/g, '\n').split('\n');
    var buf = [];   // [{line, idx}]——idx = 原文行号（叙述版据此剔除同一区间）
    var fence = null;   // { lang, lines:[], open }
    function flushLoose() {
        while (buf.length > 0 && buf[0].line.replace(/\s+/g, '') === '') {
            buf.shift();
        }
        while (buf.length > 0 && buf[buf.length - 1].line.replace(/\s+/g, '') === '') {
            buf.pop();
        }
        // 单行散段（非注释）不成立——散文单行最易误判（2026-11-15 真链路：8 抽样 3 条单行散文被当代码）
        // 注释行单行保留（「注释格式也要显示」）
        var compact = [];
        for (var b = 0; b < buf.length; b++) {
            if (buf[b].line.replace(/\s+/g, '').length > 0) {
                compact.push(buf[b].line.replace(/^[ \t]+/, ''));
            }
        }
        if (compact.length === 1 && !VM_CODE_COMMENT.test(compact[0])) {
            buf = [];
            return;
        }
        if (buf.length > 0) {
            var codeLines = [];
            for (var c = 0; c < buf.length; c++) {
                codeLines.push(buf[c].line);
            }
            segs.push({ lang: '', code: codeLines.join('\n'), start: buf[0].idx, end: buf[buf.length - 1].idx });
        }
        buf = [];
    }
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i];
        var t = line.replace(/^\s+|\s+$/g, '');
        if (fence === null && t.indexOf('```') === 0) {
            flushLoose();
            fence = { lang: t.substring(3).trim(), lines: [], open: i };
            continue;
        }
        if (fence !== null) {
            if (t.indexOf('```') === 0) {
                segs.push({ lang: fence.lang, code: fence.lines.join('\n'), start: fence.open, end: i });
                fence = null;
            } else {
                fence.lines.push(line);
            }
            continue;
        }
        if (vmLooksLikeCode(line, mdMode)) {
            buf.push({ line: line, idx: i });
        } else if (t === '') {
            if (buf.length === 0) {
                continue;
            }
            if (buf[buf.length - 1].idx !== i - 1) {
                flushLoose();   // 已有空行隔开 = 段结束
            } else {
                buf.push({ line: '', idx: i });
            }
        } else {
            flushLoose();
        }
    }
    if (fence !== null) {
        segs.push({ lang: fence.lang, code: fence.lines.join('\n'), start: fence.open, end: lines.length - 1 });
    }
    flushLoose();
    return segs;
}

/// Think 叙述版——剔除代码段（与提取同一判据、同一行号区间），只留散文
function vmStripThinkCode(text) {
    if (typeof text !== 'string' || text.length === 0) {
        return '';
    }
    var segs = vmExtractThinkCode(text);
    if (segs.length === 0) {
        return text;
    }
    var lines = text.replace(/\r\n/g, '\n').split('\n');
    var drop = {};
    for (var s = 0; s < segs.length; s++) {
        for (var i = segs[s].start; i <= segs[s].end; i++) {
            drop[i] = 1;
        }
    }
    var out = [];
    var prevBlank = true;
    for (var k = 0; k < lines.length; k++) {
        if (drop[k]) {
            prevBlank = true;
            continue;
        }
        var isBlank = lines[k].replace(/\s+/g, '').length === 0;
        if (isBlank) {
            if (prevBlank) {
                continue;   // 连续空行压缩（代码段剔除后的空档一并收掉）
            }
            prevBlank = true;
            out.push('');
            continue;
        }
        prevBlank = false;
        out.push(lines[k]);
    }
    while (out.length > 0 && out[out.length - 1] === '') {
        out.pop();
    }
    return out.join('\n');
}

/// Think 叙述块——报告 / 纯文本档用：只留散文（代码段剔除）；全代码 → 返回 null（该块不进报告）
function vmRenderThinkProse(item) {
    var p = (item && item.payload) || {};
    var raw = String(p.text || '');
    var prose = vmStripThinkCode(raw);
    if (prose.replace(/\s+/g, '').length === 0) {
        return null;
    }
    var row = blockRow('reason');
    var bubble = el('div', bodyClass('reason'));
    var box = el('div', 'chat-think done');
    var head = el('div', 'ct-head');
    head.appendChild(elText('span', 'ct-label', 'Think'));
    head.appendChild(elText('span', 'ct-stat', ' · 已隐藏代码段'));
    box.appendChild(head);
    var body = el('div', 'ct-body');
    var peek = el('div', 'ct-peek');
    peek.innerHTML = (typeof thinkToHtml === 'function') ? thinkToHtml(prose) : '';
    body.appendChild(peek);
    var full = el('div', 'ct-full');
    full.innerHTML = (typeof thinkToHtml === 'function') ? thinkToHtml(prose) : '';
    body.appendChild(full);
    box.appendChild(body);
    if (typeof bindPressToggle === 'function' && typeof thinkToggle === 'function') {
        bindPressToggle(head, function () { thinkToggle(box); });
    }
    bubble.appendChild(box);
    row.appendChild(bubble);
    return row;
}

/// spec 是否带「代码」语义——need.text / need.reason 含 vm-code
function vmSpecWantsCode(spec) {
    if (!spec || !spec.need) {
        return false;
    }
    return (spec.need.text && spec.need.text.indexOf('vm-code') >= 0) ||
        (spec.need.reason && spec.need.reason.indexOf('vm-code') >= 0);
}

/// Think 代码块——只显示提取出的代码段（原文其余部分不显示）；头行点击仍可开合
function vmRenderThinkCode(item, segs) {
    var row = blockRow('reason');
    var bubble = el('div', bodyClass('reason'));
    var box = el('div', 'chat-think done full vm-think-code');
    var head = el('div', 'ct-head');
    head.appendChild(elText('span', 'ct-label', 'Think'));
    var lines = 0;
    for (var n = 0; n < segs.length; n++) {
        lines += segs[n].code.split('\n').length;
    }
    head.appendChild(elText('span', 'ct-stat', ' · 代码 ' + segs.length + ' 段 · ' + lines + ' 行'));
    box.appendChild(head);
    var body = el('div', 'ct-body');
    var full = el('div', 'ct-full');
    for (var i = 0; i < segs.length; i++) {
        if (segs[i].lang) {
            full.appendChild(elText('div', 'vm-code-lang', segs[i].lang));
        }
        var md = el('div', 'md-block');
        var copy = el('div', 'md-copy vm-md-code');
        var pre = el('pre');
        var code = el('code');
        code.textContent = segs[i].code;
        pre.appendChild(code);
        copy.appendChild(pre);
        md.appendChild(copy);
        full.appendChild(md);
    }
    body.appendChild(full);
    box.appendChild(body);
    if (typeof bindPressToggle === 'function' && typeof thinkToggle === 'function') {
        bindPressToggle(head, function () { thinkToggle(box); });
    }
    bubble.appendChild(box);
    row.appendChild(bubble);
    return row;
}

/// 行级装饰——改动面 / 文件面补「回复摘要行」与「工具回执首行」
/// （2026-11-15 用户报：这两档完全看不出回复——列表只有代码与卡名）
function vmDecorateAltRow(node, item, spec) {
    if (!node || !spec) {
        return;
    }
    var id = spec.id || '';
    if (id !== 'diffs' && id !== 'files') {
        return;
    }
    var type = vmType(item);
    var p = (item && item.payload) || {};
    var bubble = node.querySelector('.chat-bubble');
    if (!bubble) {
        return;
    }
    if (type === 'text' || type === 'reason') {
        var say = String(p.text || '').replace(/\s+/g, ' ').trim();
        if (say.length === 0) {
            return;
        }
        var line = elText('div', 'vm-say', (type === 'reason' ? '💭 ' : '💬 ') + vmClip(say, 160));
        line.setAttribute('title', say.substring(0, 600));
        bubble.insertBefore(line, bubble.firstChild);
        return;
    }
    if (type === 'toolcard' || type === 'toolrun') {
        var res = (typeof p.result === 'string') ? p.result : '';
        if (res.length === 0) {
            return;
        }
        var err = vmIsErr(p);
        var first = '';
        var rl = res.replace(/\r\n/g, '\n').split('\n');
        for (var i = 0; i < rl.length; i++) {
            if (rl[i].replace(/\s+/g, '').length > 0) {
                first = rl[i];
                break;
            }
        }
        var rec = elText('div', 'vm-receipt' + (err ? ' err' : ''), (err ? '✖ ' : '↩ ') + vmClip(first, 200));
        rec.setAttribute('title', res.substring(0, 800));
        bubble.appendChild(rec);
    }
}

// ── filter 档：气泡流 ─────────────────────────
/// 单块渲染（filter 档）——按 spec 过滤 + 代码/叙述语义分派；不可见返回 null
function vmStreamRow(item, spec) {
    if (!item || !item.type) {
        return null;
    }
    var type = vmType(item);
    if (spec.rows && spec.rows.indexOf(type) < 0) {
        return null;
    }
    // 代码语义档——Think 只显示提取出的代码段；没提取到代码段即不匹配（need.vm-code 语义）
    var thinkSegs = null;
    var thinkProse = false;
    if (type === 'reason' && vmSpecWantsCode(spec)) {
        thinkSegs = vmExtractThinkCode((item.payload && item.payload.text) || '');
        if (thinkSegs.length === 0) {
            return null;
        }
    } else if (type === 'reason' && spec.thinkProse) {
        thinkProse = true;   // 报告 / 纯文本档——Think 剔代码段，只留叙述
    }
    var node = null;
    try {
        if (thinkSegs) {
            node = vmRenderThinkCode(item, thinkSegs);
        } else if (thinkProse) {
            node = vmRenderThinkProse(item);
            if (!node) {
                return null;   // 全代码无叙述——报告档不显示该思考块
            }
        } else {
            node = persistRender(item);
        }
    } catch (e) {
        node = (typeof buildRenderErrorBlock === 'function') ? buildRenderErrorBlock(item, e) : null;
    }
    if (!node) {
        return null;
    }
    if (typeof vmDecorateRow === 'function') {
        vmDecorateRow(node);
    }
    if (thinkSegs) {
        // 代码语义以 payload 提取为准——vmDecorateRow 内部会先清行标记，故在其后补加
        node.classList.add('vm-code');
    }
    if (typeof vmRowVisible === 'function' && !vmRowVisible(node, spec)) {
        return null;
    }
    vmDecorateAltRow(node, item, spec);
    if (typeof thinkCollapseApplyNode === 'function') {
        thinkCollapseApplyNode(node);
    }
    vmTagWal(node, item);
    return node;
}

/// 过滤型视图——复用块渲染函数输出，过滤判据与消息流一致（气泡形态零差异）
/// 节点操作条照挂（2026-11-15 v9 用户要求：其他视图也要回滚 / 编辑）——块渲染函数自带；
/// 回滚 / 编辑只在源消息流里生效，替代视图由全量帧驱动重绘
function vmRenderStream(box, spec) {
    var items = vmItems || [];
    var start = 0;
    if (spec.lastRound) {
        for (var k = items.length - 1; k >= 0; k--) {
            if (vmType(items[k]) === 'user') {
                start = k;
                break;
            }
        }
    }
    var shown = 0;
    for (var i = start; i < items.length; i++) {
        var node = vmStreamRow(items[i], spec);
        if (!node) {
            continue;
        }
        box.appendChild(node);
        shown += 1;
    }
    if (shown === 0) {
        vmEmpty(box, '当前视图没有匹配的内容——切回「全部」再看');
    }
}

/// 增量追加（2026-11-15 v3.1）——流式期间只把新块接在末尾，不重建整屏（前台视图优先）
/// 判据：当前是 filter 档、非 lastRound、且整屏已渲染过（data-ready）；其余档返回 false 走全量重绘
function vmAltAppendItems(items) {
    var spec = viewSpecOf(viewMode);
    if (!spec || spec.id === 'all' || spec.kind !== 'filter' || spec.lastRound) {
        return false;
    }
    var box = document.getElementById('chatViewAlt');
    if (!box || box.getAttribute('data-ready') !== '1') {
        return false;
    }
    if (!items || items.length === 0) {
        return true;
    }
    var follow = (typeof vmAltFollowWanted === 'function') ? vmAltFollowWanted(box) : true;
    var added = 0;
    for (var i = 0; i < items.length; i++) {
        var node = vmStreamRow(items[i], spec);
        if (!node) {
            continue;
        }
        var empty = box.querySelector('.vx-empty');
        if (empty && empty.parentNode === box) {
            box.removeChild(empty);
        }
        box.appendChild(node);
        added += 1;
    }
    if (added > 0) {
        if (typeof vmAltLivePaint === 'function') {
            vmAltLivePaint();
        }
        // 位置映射随新块增长（尾部追加不改变已有行的视图坐标，整表重建一次最稳）
        if (typeof vmWalMapRebuild === 'function') {
            vmWalMapRebuild();
        }
        if (follow) {
            box.scrollTop = box.scrollHeight;
        }
        if (typeof bandThumbSync === 'function') {
            bandThumbSync();
        }
    }
    return true;
}

// ── 终端风格档：代码 / 代码+工具（2026-11-15 v3）─────
// 用户口径：「像传统 cmd 窗口」——不要气泡、不要 Think 头、不要代码段类型标签，代码段直接拼接。
// v6（2026-11-15）：正文按「代码段 / 叙述段」有序输出（vmCodeRuns——reply 也进白名单），
//   原「只取正文代码段」的 vmExtractMdCode 由 vmCodeRunsCached 取代，已删（零引用自检）。
/// 流式正文提取缓存（Think 专用）——rAF 每帧提取长文本只做增量变化那几次
var vmExtractLiveSrc = null;
var vmExtractLiveMode = null;
var vmExtractLiveOut = null;

function vmExtractLiveCode(text, mdMode) {
    if (text === vmExtractLiveSrc && mdMode === vmExtractLiveMode && vmExtractLiveOut) {
        return vmExtractLiveOut;
    }
    vmExtractLiveOut = vmExtractThinkCode(text, mdMode);
    vmExtractLiveSrc = text;
    vmExtractLiveMode = mdMode;
    return vmExtractLiveOut;
}

// ── 有序片段（代码 / 叙述）——2026-11-15 v6 用户要求「猫的 reply 也要在代码两档显示」──
/// 把正文按「代码段 / 叙述段」切开，保持原文顺序：
///   代码段 = vmExtractThinkCode 的同一结果（围栏 + 松散代码段），叙述段 = 其余行
/// 判据与提取同源（同一份提取结果与行号区间），不另立第二套代码识别
function vmCodeRuns(text, mdMode) {
    var src = String(text === undefined || text === null ? '' : text).replace(/\r\n/g, '\n');
    if (src.length === 0) {
        return [];
    }
    var segs = vmExtractThinkCode(src, mdMode);
    if (segs.length === 0) {
        return [{ code: false, text: vmTrimBlank(src) }];
    }
    var lines = src.split('\n');
    var out = [];
    var cur = 0;
    for (var s = 0; s < segs.length; s++) {
        var seg = segs[s];
        if (seg.start > cur) {
            var prose = vmTrimBlank(lines.slice(cur, seg.start).join('\n'));
            if (prose.replace(/\s+/g, '').length > 0) {
                out.push({ code: false, text: prose });
            }
        }
        if (seg.code.replace(/\s+/g, '').length > 0) {
            out.push({ code: true, text: seg.code, lang: seg.lang || '' });
        }
        cur = seg.end + 1;
    }
    if (cur < lines.length) {
        var tail = vmTrimBlank(lines.slice(cur).join('\n'));
        if (tail.replace(/\s+/g, '').length > 0) {
            out.push({ code: false, text: tail });
        }
    }
    return out;
}

/// 去首尾空行（片段边界留白不收进正文）
function vmTrimBlank(s) {
    return String(s === undefined || s === null ? '' : s).replace(/^\n+/, '').replace(/\s+$/, '');
}

/// 有序片段缓存——rAF 心跳每帧对长文本重提取会白烧 CPU（与 vmExtractMdCode 同口径）
var vmRunsSrc = null;
var vmRunsMode = null;
var vmRunsOut = null;

function vmCodeRunsCached(text, mdMode) {
    if (text === vmRunsSrc && mdMode === vmRunsMode && vmRunsOut) {
        return vmRunsOut;
    }
    vmRunsOut = vmCodeRuns(text, mdMode);
    vmRunsSrc = text;
    vmRunsMode = mdMode;
    return vmRunsOut;
}

/// Think 首行摘要——整块没有代码段时的可读线索（2026-11-15 v7 用户要求）：
///   取首个非空行；首行字数 < 10 时再取下一非空行（第二行为空就继续找有内容的行），最多两行
function vmThinkHead(text) {
    var src = String(text === undefined || text === null ? '' : text).replace(/\r\n/g, '\n');
    if (src.length === 0) {
        return '';
    }
    var lines = src.split('\n');
    var out = [];
    for (var i = 0; i < lines.length && out.length < 2; i++) {
        var t = lines[i].replace(/^\s+|\s+$/g, '');
        if (t.length === 0) {
            continue;
        }
        out.push(t);
        if (out.length === 1 && t.length >= 10) {
            break;   // 首行够长——一行就够辨识
        }
    }
    return out.join('\n');
}

// ── 代码档三项开关（2026-11-15 v10 用户要求「四个代码模式合并为一个按钮」）──
// 用户口径：「把视图模式的四个代码模式合并为一个按钮，然后可以有个小按钮在这一行里面
//   [工具][首行][猫回复] 这样，默认全部打开，然后可以自己点一下不显示，实时刷新操作记录」
// 映射：工具 = 工具命令行与回执首行（withTools）· 首行 = Think 无代码时露首行（thinkHead）·
//       猫回复 = 文本块改回复块 Markdown 气泡（fmtReply）——四档的全部组合都能用这三项表示
// 状态落 localStorage（`chat.codeOpts`，三位串如 "110"），全开 = 删键（缺省态不落盘）；
// 点一下即落盘 + 立即重绘（实时刷新，不等 80ms 防抖）
var VM_CODE_OPTS_KEY = 'chat.codeOpts';
var vmCodeOpts = { tools: true, head: true, reply: true };

/// 开关表——工具条按本表渲染（顺序即用户写法：[工具][首行][猫回复]）
var VM_CODE_OPT_DEFS = [
    { key: 'tools', label: '工具', title: '工具命令行与回执首行' },
    { key: 'head', label: '首行', title: 'Think 无代码时露首行（首行 <10 字露两行）' },
    { key: 'reply', label: '猫回复', title: '猫回复改用回复块（Markdown 气泡）' }
];

/// 全开态——缺省即全开
function vmCodeOptsDefault() {
    return { tools: true, head: true, reply: true };
}

/// 读存储——"110" = 工具开 / 首行开 / 回复关；空串或非法 = 全开
function vmCodeOptsRestore() {
    var raw = (typeof viewstateGet === 'function') ? viewstateGet(VM_CODE_OPTS_KEY) : null;
    var out = vmCodeOptsDefault();
    if (raw && raw.length === 3) {
        out.tools = raw.charAt(0) === '1';
        out.head = raw.charAt(1) === '1';
        out.reply = raw.charAt(2) === '1';
    }
    vmCodeOpts = out;
    return vmCodeOpts;
}

/// 写存储——全开即删键（与视图模式 / Think 折叠同口径：存储里只留偏离缺省）
function vmCodeOptsSave() {
    if (typeof viewstateSet !== 'function') {
        return;
    }
    var s = (vmCodeOpts.tools ? '1' : '0') + (vmCodeOpts.head ? '1' : '0') + (vmCodeOpts.reply ? '1' : '0');
    viewstateSet(VM_CODE_OPTS_KEY, s === '111' ? '' : s);
}

/// 整体设定（旧档迁移用）——只改给定项，其余沿用现值
function vmCodeOptsSet(partial) {
    if (!partial) {
        return vmCodeOpts;
    }
    if (partial.tools !== undefined) { vmCodeOpts.tools = !!partial.tools; }
    if (partial.head !== undefined) { vmCodeOpts.head = !!partial.head; }
    if (partial.reply !== undefined) { vmCodeOpts.reply = !!partial.reply; }
    vmCodeOptsSave();
    return vmCodeOpts;
}

/// 单项翻转——点击即生效：落盘 + 立即重绘（三项开关实时生效）
function vmCodeOptToggle(key) {
    if (!Object.prototype.hasOwnProperty.call(vmCodeOpts, key)) {
        return;
    }
    vmCodeOpts[key] = !vmCodeOpts[key];
    vmCodeOptsSave();
    if (typeof vmAltReset === 'function') {
        vmAltReset();   // 立即重绘——不等防抖
    }
}

/// 开关行——终端风格档顶部一行：[工具][首行][猫回复]，开 = 高亮 / 关 = 暗淡
/// 挂在 .vx-wrap 之外（vmCmdLivePaint 的空态分支会清 wrap 内部，开关行不能跟着被清）
function vmCmdBar() {
    var bar = el('div', 'vx-cmdbar');
    for (var i = 0; i < VM_CODE_OPT_DEFS.length; i++) {
        var def = VM_CODE_OPT_DEFS[i];
        var on = vmCodeOpts[def.key] !== false;
        var btn = elText('span', 'vx-cb-btn' + (on ? ' on' : ''), def.label);
        btn.setAttribute('data-opt', def.key);
        btn.setAttribute('title', def.title + (on ? '（点一下关掉）' : '（点一下打开）'));
        btn.addEventListener('click', (function (k) {
            return function (e) {
                if (e && typeof e.stopPropagation === 'function') {
                    e.stopPropagation();
                }
                vmCodeOptToggle(k);
            };
        })(def.key));
        bar.appendChild(btn);
    }
    return bar;
}

/// 终端风格——代码段（正文 ``` 围栏 + Think 代码段）直接拼接；代码+工具档再穿插工具命令行
/// 无气泡 / 无头行 / 无语言标签；v10 起全部四档合并为 code + 三项开关（spec.toggles）
/// 2026-11-15 v6：回复正文按「代码段 / 叙述段」有序原样输出（用户要求 reply 进白名单）——
///   叙述行以 ⏺ 起头、保留换行（终端输出观感）；代码段仍走 <pre> 直接拼接
/// v9（2026-11-15）：每条 item 一个操作条锚点（.vx-cmd-item）——替代视图也要回滚 / 编辑；
///   装饰前缀（❯ / ⏺）由 CSS 伪元素出，编辑面标 data-vm-edit（编辑文本不含前缀）；
///   Think / 工具行是裁剪渲染面（只显示代码段 / 首行 / 回执首行），只挂回滚不挂编辑
function vmRenderCmd(box, spec) {
    var wrap = el('div', 'vx-wrap');
    var cmd = el('div', 'vx-cmd');
    // 合并档（spec.toggles）读用户三项开关；旧式单档仍读 spec 自带位（存量测试面 / 迁移路径兼容）
    var toggled = !!(spec && spec.toggles);
    var withTools = toggled ? (vmCodeOpts.tools !== false) : !!(spec && spec.withTools);
    var thinkHead = toggled ? (vmCodeOpts.head !== false) : !!(spec && spec.thinkHead);
    var fmtReply = toggled ? (vmCodeOpts.reply !== false) : !!(spec && spec.fmtReply);
    if (toggled) {
        box.appendChild(vmCmdBar());   // 开关行在最上面（sticky）
    }
    var n = 0;
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        if (!it || !it.type) {
            continue;
        }
        var t = vmType(it);
        var p = it.payload || {};
        if (t === 'text') {
            if (fmtReply) {
                // 格式化猫回复档（2026-11-15 v8）——文本块改用全部视图的回复块（气泡 + Markdown）
                if (String(p.text || '').replace(/\s+/g, '').length === 0) {
                    continue;   // 空正文不产空气泡
                }
                var mdrow = null;
                try {
                    mdrow = (typeof persistRender === 'function') ? persistRender(it) : null;
                } catch (e) {
                    mdrow = (typeof buildRenderErrorBlock === 'function') ? buildRenderErrorBlock(it, e) : null;
                }
                if (mdrow) {
                    mdrow.classList.add('vx-cmd-md');
                    vmTagWal(mdrow, it);
                    cmd.appendChild(mdrow);   // 回复块自带节点操作条（块渲染函数挂载）
                    n += 1;
                }
            } else {
                var runs = vmCodeRunsCached(p.text || '', true);
                if (runs.length > 0) {
                    var trow = el('div', 'vx-cmd-item');
                    var tbox = el('div', 'vx-cmd-text');
                    tbox.setAttribute('data-vm-edit', '1');
                    for (var s = 0; s < runs.length; s++) {
                        if (runs[s].code) {
                            tbox.appendChild(elText('pre', 'vx-cmd-code', runs[s].text));
                        } else {
                            tbox.appendChild(elText('div', 'vx-cmd-say vx-cmd-reply', runs[s].text));
                        }
                        n += 1;
                    }
                    trow.appendChild(tbox);
                    vmTagWal(trow, it);
                    cmd.appendChild(trow);
                    appendNodeActions(trow, it);
                }
            }
        } else if (t === 'user') {
            // 用户输入——代码两档留例外（2026-11-15 用户要求：用户的输入可以进来）
            // 2026-11-15 v7：去掉「你」标签——终端里只留 `❯` 提示符；v9 起前缀改 CSS 伪元素
            var utext = String(p.text || '').replace(/\r\n/g, '\n');
            if (utext.replace(/\s+/g, '').length > 0) {
                var ul = utext.split('\n');
                var ub = ul[0];
                for (var u = 1; u < ul.length; u++) {
                    ub += '\n  ' + ul[u];
                }
                var urow = el('div', 'vx-cmd-item');
                var uline = el('div', 'vx-cmd-user');
                var ubody = elText('span', 'vx-cmd-user-text', ub);
                ubody.setAttribute('data-vm-edit', '1');
                uline.appendChild(ubody);
                urow.appendChild(uline);
                vmTagWal(urow, it);
                cmd.appendChild(urow);
                appendNodeActions(urow, it);
                n += 1;
            }
        } else if (t === 'reason') {
            // Think 有代码段 → 仍只放代码；整块无代码且本档开启首行（thinkHead）→ 露首行（首行 <10 字露 2 行）
            var tsegs = vmExtractThinkCode(p.text || '');
            var tcode = 0;
            var rrow = el('div', 'vx-cmd-item');
            var rbox = el('div', 'vx-cmd-think-body');
            for (var r = 0; r < tsegs.length; r++) {
                if (tsegs[r].code.replace(/\s+/g, '').length === 0) {
                    continue;
                }
                rbox.appendChild(elText('pre', 'vx-cmd-code', tsegs[r].code));
                tcode += 1;
                n += 1;
            }
            if (tcode === 0 && thinkHead) {
                var thead = vmThinkHead(p.text || '');
                if (thead.length > 0) {
                    rbox.appendChild(elText('div', 'vx-cmd-say dim vx-cmd-think', '💭 ' + thead));
                    n += 1;
                }
            }
            if (rbox.firstChild) {
                rrow.appendChild(rbox);
                vmTagWal(rrow, it);
                cmd.appendChild(rrow);
                appendNodeActions(rrow, it, { edit: false });   // 裁剪渲染面——编辑会把裁剪文本回写成全文
            }
        } else if (withTools && (t === 'toolcard' || t === 'toolrun')) {
            var err = vmIsErr(p);
            var crow = el('div', 'vx-cmd-item');
            crow.appendChild(elText('div', 'vx-cmd-line' + (err ? ' err' : ''),
                '❯ ' + (p.name || '?') + ' ' + vmClip(vmArgDigest(p.arguments), 140)));
            if (p.result !== undefined && p.result !== null) {
                var res = String(p.result);
                var first = '';
                var rl = res.replace(/\r\n/g, '\n').split('\n');
                for (var x = 0; x < rl.length; x++) {
                    if (rl[x].replace(/\s+/g, '').length > 0) {
                        first = rl[x];
                        break;
                    }
                }
                crow.appendChild(elText('div', 'vx-cmd-out' + (err ? ' err' : ''), '  ' + vmClip(first, 220)));
            }
            vmTagWal(crow, it);
            cmd.appendChild(crow);
            appendNodeActions(crow, it, { edit: false });   // 只显示回执首行——编辑会覆盖完整结果
            n += 1;
        } else if (withTools && t === 'toolcalls') {
            // 工具决策持久块（2026-12-24）——终端一行：`⚒ 工具决策 <名> · N 字符`（裁剪渲染面：只挂回滚）
            var tcd = (typeof toolCallsLiveDigest === 'function')
                ? toolCallsLiveDigest(JSON.stringify(p))
                : { names: [], chars: 0 };
            var tcRow = el('div', 'vx-cmd-item');
            var tcNames = (tcd.names.length > 0) ? (' ' + tcd.names.join(' / ')) : '';
            tcRow.appendChild(elText('div', 'vx-cmd-line', '⚒ 工具决策' + tcNames + ' · ' + tcd.chars + ' 字符'));
            vmTagWal(tcRow, it);
            cmd.appendChild(tcRow);
            appendNodeActions(tcRow, it, { edit: false });
            n += 1;
        }
    }
    if (n === 0) {
        vmEmpty(wrap, '没有可显示的内容（代码段与回复都没有）——切回「全部」看原文');
        box.appendChild(wrap);
        return;
    }
    wrap.appendChild(cmd);
    box.appendChild(wrap);
}

// ── 简报档：一轮一行 + 汇总 + 会话用量 ───────────
/// 简报——每轮：输入首行 / 用时 / tokens / 工具 / 失败 / 回复字；尾附汇总卡与会话用量表（appState）
function vmRenderBrief(box) {
    var rounds = [];
    var cur = null;
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        var t = vmType(it);
        var p = it.payload || {};
        if (t === 'user') {
            cur = { q: p.text || '', tools: 0, errs: 0, reply: 0, sum: null, item: it, last: it };
            rounds.push(cur);
            continue;
        }
        if (!cur) {
            continue;
        }
        if (t !== 'roundsum' && t !== 'roundsummary') {
            cur.last = it;   // 轮末结算块不在 wal 行里——区间尾取该轮最后一个可见条目
        }
        if (t === 'toolcard' || t === 'toolrun') {
            cur.tools += 1;
            if (vmIsErr(p)) {
                cur.errs += 1;
            }
        } else if (t === 'text') {
            cur.reply += (p.text || '').length;
        } else if (t === 'roundsum') {
            cur.sum = p.data || null;
        }
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('简报', rounds.length + ' 轮'));
    if (rounds.length === 0) {
        vmEmpty(wrap, '本次会话还没有轮次');
        box.appendChild(wrap);
        return;
    }
    var totMs = 0;
    var totTok = 0;
    var totTools = 0;
    var totErrs = 0;
    for (var r = 0; r < rounds.length; r++) {
        var sum = rounds[r].sum || {};
        totMs += Number(sum.elapsedMs) || 0;
        totTok += (Number(sum.prompt) || 0) + (Number(sum.completion) || 0);
        totTools += rounds[r].tools;
        totErrs += rounds[r].errs;
    }
    var cards = el('div', 'vx-cards');
    var defs = [
        ['轮数', String(rounds.length)],
        ['总用时', fmtMs(totMs)],
        ['总 tokens', fmtCount(totTok)],
        ['工具', String(totTools)],
        ['失败', String(totErrs)],
        ['平均每轮', fmtMs(rounds.length > 0 ? Math.round(totMs / rounds.length) : 0)]
    ];
    for (var c = 0; c < defs.length; c++) {
        var card = el('div', 'vx-card');
        card.appendChild(elText('div', 'vx-card-k', defs[c][0]));
        card.appendChild(elText('div', 'vx-card-v', defs[c][1]));
        cards.appendChild(card);
    }
    wrap.appendChild(cards);

    var table = el('table', 'vx-table');
    var thead = el('thead');
    var hr = el('tr');
    var cols = ['轮', '输入', '用时', 'tokens', '工具', '失败', '回复'];
    for (var h = 0; h < cols.length; h++) {
        hr.appendChild(elText('th', '', cols[h]));
    }
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el('tbody');
    for (var k = 0; k < rounds.length; k++) {
        var rr = rounds[k];
        var s2 = rr.sum || {};
        var tok = (Number(s2.prompt) || 0) + (Number(s2.completion) || 0);
        var tr = el('tr');
        tr.appendChild(elText('td', 'vx-num', String(k + 1)));
        tr.appendChild(elText('td', 'vx-dim', vmClip(rr.q || '（无输入）', 80)));
        tr.appendChild(elText('td', 'vx-num', s2.elapsedMs ? fmtMs(s2.elapsedMs) : '—'));
        tr.appendChild(elText('td', 'vx-num', tok > 0 ? fmtCount(tok) : '—'));
        tr.appendChild(elText('td', 'vx-num', String(rr.tools)));
        tr.appendChild(elText('td', rr.errs > 0 ? 'vx-err vx-num' : 'vx-num', String(rr.errs)));
        tr.appendChild(elText('td', 'vx-num', String(rr.reply)));
        appendNodeActions(tr, rr.item, { edit: false });   // 简报行 → 该轮首条 user 节点（回滚 = 撤回该轮输入）
        vmTagWalSpan(tr, rr.item, rr.last);
        body.appendChild(tr);
    }
    table.appendChild(body);
    wrap.appendChild(table);

    // 会话用量（state 段 tokens 八项——与信息位 / 环境档同源）
    var tok = (typeof appState === 'object' && appState && appState.tokens) ? appState.tokens : {};
    wrap.appendChild(elText('div', 'ch-vp-group', '会话用量'));
    var t2 = el('table', 'vx-table');
    var b2 = el('tbody');
    var rows2 = [
        ['本次 prompt', fmtCount(tok.prompt || 0)],
        ['本次 completion', fmtCount(tok.completion || 0)],
        ['本次 cacheHit', fmtCount(tok.cacheHit || 0)],
        ['本次 miss', fmtCount(tok.miss || 0)],
        ['本次命中率', ((Number(tok.rate) || 0) * 100).toFixed(2) + '%'],
        ['会话 prompt', fmtCount(tok.sessionPrompt || 0)],
        ['会话 completion', fmtCount(tok.sessionCompletion || 0)],
        ['会话 miss', fmtCount(tok.sessionMiss || 0)],
        ['会话命中率', ((Number(tok.sessionRate) || 0) * 100).toFixed(2) + '%']
    ];
    for (var q = 0; q < rows2.length; q++) {
        var tr2 = el('tr');
        tr2.appendChild(elText('td', 'vx-name', rows2[q][0]));
        tr2.appendChild(elText('td', 'vx-num', rows2[q][1]));
        b2.appendChild(tr2);
    }
    t2.appendChild(b2);
    wrap.appendChild(t2);
    box.appendChild(wrap);
}

// ── rebuild 档：表格 / 时间线 / 文档流 ─────────
/// 工具台账——所有工具调用一张表（名 / 摘要 / 规模 / 成败 / 用时）
function vmRenderLedger(box) {
    // 台账顶部先给统计（2026-11-15 v3 用户要求：工具台账上面加统计）
    if (typeof vmRenderStats === 'function') {
        vmRenderStats(box);
        box.appendChild(el('div', 'vx-sep'));
    }
    var wrap = el('div', 'vx-wrap');
    var tools = [];
    for (var i = 0; i < vmItems.length; i++) {
        var t = vmType(vmItems[i]);
        if (t === 'toolcard' || t === 'toolrun') {
            tools.push(vmItems[i]);
        }
    }
    var errN = 0;
    var receiptChars = 0;
    for (var e = 0; e < tools.length; e++) {
        var tp = tools[e].payload || {};
        if (vmIsErr(tp)) {
            errN += 1;
        }
        receiptChars += (tp.result || '').length;
    }
    wrap.appendChild(vmHead('工具台账', tools.length + ' 次调用 · 失败 ' + errN
        + '（' + (tools.length > 0 ? (errN / tools.length * 100).toFixed(0) : '0') + '%）'
        + ' · 回执 ' + vmSizeText(receiptChars)));
    if (tools.length === 0) {
        vmEmpty(wrap, '本次会话还没有工具调用');
        box.appendChild(wrap);
        return;
    }
    var table = el('table', 'vx-table');
    var thead = el('thead');
    var hr = el('tr');
    var cols = ['#', '工具', '摘要', '规模', '结果', '用时'];
    for (var c = 0; c < cols.length; c++) {
        hr.appendChild(elText('th', '', cols[c]));
    }
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el('tbody');
    for (var j = 0; j < tools.length; j++) {
        var p = tools[j].payload || {};
        var err = vmIsErr(p);
        var tr = el('tr');
        tr.appendChild(elText('td', 'vx-num', String(j + 1)));
        tr.appendChild(elText('td', 'vx-tool', p.name || '?'));
        tr.appendChild(elText('td', 'vx-dim', vmClip(vmArgDigest(p.arguments), 90)));
        tr.appendChild(elText('td', 'vx-num', vmSizeText((p.result || '').length)));
        tr.appendChild(elText('td', err ? 'vx-err' : 'vx-ok', err ? '失败' : '成功'));
        tr.appendChild(elText('td', 'vx-num', vmDurText(p.durMs)));
        appendNodeActions(tr, tools[j], { edit: false });   // 替代视图也挂回滚（按节点切点）；编辑面为聚合行，不挂
        vmTagWal(tr, tools[j]);
        body.appendChild(tr);
    }
    table.appendChild(body);
    wrap.appendChild(table);
    box.appendChild(wrap);
}

/// 轮览——一轮一条：输入首行 / 工具数（失败数）/ 回复字数 / 思考字数
function vmRenderRounds(box) {
    var rounds = [];
    var cur = null;
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        var t = vmType(it);
        var p = it.payload || {};
        if (t === 'user') {
            cur = { q: p.text || '', tools: 0, errs: 0, reply: 0, think: 0, sum: null, item: it, last: it };
            rounds.push(cur);
            continue;
        }
        if (!cur) {
            continue;   // 首个 user 之前的块（前文注入 / 开场工具）不计轮
        }
        if (t !== 'roundsum' && t !== 'roundsummary') {
            cur.last = it;   // 轮末结算块不在 wal 行里——区间尾取该轮最后一个可见条目
        }
        if (t === 'toolcard' || t === 'toolrun') {
            cur.tools += 1;
            if (vmIsErr(p)) {
                cur.errs += 1;
            }
        } else if (t === 'text') {
            cur.reply += (p.text || '').length;
        } else if (t === 'reason') {
            cur.think += (p.text || '').length;
        } else if (t === 'roundsum') {
            cur.sum = p.data || null;   // 轮结算——真实用时 / token（后端载荷，前端不推算）
        }
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('轮览', rounds.length + ' 轮'));
    if (rounds.length === 0) {
        vmEmpty(wrap, '本次会话还没有轮次');
        box.appendChild(wrap);
        return;
    }
    for (var j = 0; j < rounds.length; j++) {
        var r = rounds[j];
        var row = el('div', 'vx-round');
        row.appendChild(elText('div', 'vx-round-no', String(j + 1)));
        var main = el('div', 'vx-round-main');
        main.appendChild(elText('div', 'vx-round-q', vmClip(r.q || '（无输入）', 100)));
        var metaText = '工具 ' + r.tools + (r.errs > 0 ? '（失败 ' + r.errs + '）' : '') +
            ' · 回复 ' + r.reply + ' 字 · 思考 ' + r.think + ' 字';
        if (r.sum) {
            metaText += ' · ⏱ ' + fmtMs(r.sum.elapsedMs || 0);
            var tokN = (Number(r.sum.prompt) || 0) + (Number(r.sum.completion) || 0);
            if (tokN > 0) {
                metaText += ' · tok ' + fmtCount(tokN);
            }
        }
        main.appendChild(elText('div', 'vx-round-meta', metaText));
        row.appendChild(main);
        appendNodeActions(row, r.item, { edit: false });   // 轮行 → 该轮首条 user 节点（回滚 = 撤回该轮输入）
        vmTagWalSpan(row, r.item, r.last);
        wrap.appendChild(row);
    }
    box.appendChild(wrap);
}

/// 改动清单——写操作按目标路径聚合：次数 / 工具分布 / 失败数 / 最后动作
function vmRenderChanges(box) {
    var order = [];
    var map = {};
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        if (vmType(it) !== 'toolcard') {
            continue;
        }
        var p = it.payload || {};
        var name = p.name || '';
        if (typeof VM_WRITE_TOOLS === 'undefined' || VM_WRITE_TOOLS[name] !== 1) {
            continue;
        }
        var tgt = vmToolTarget(name, p.arguments);
        var key = tgt.text || '(未标路径)';
        if (!map[key]) {
            map[key] = { path: key, kind: tgt.kind, n: 0, tools: {}, last: '', err: 0, lastItem: null };
            order.push(key);
        }
        var rec = map[key];
        rec.n += 1;
        rec.lastItem = it;
        rec.tools[name] = (rec.tools[name] || 0) + 1;
        if (vmIsErr(p)) {
            rec.err += 1;
        } else {
            rec.last = name;
        }
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('改动清单', order.length + ' 个目标'));
    if (order.length === 0) {
        vmEmpty(wrap, '本次会话还没有写操作');
        box.appendChild(wrap);
        return;
    }
    var table = el('table', 'vx-table');
    var thead = el('thead');
    var hr = el('tr');
    var cols = ['目标', '次数', '工具构成', '失败', '最后动作'];
    for (var c = 0; c < cols.length; c++) {
        hr.appendChild(elText('th', '', cols[c]));
    }
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el('tbody');
    for (var j = 0; j < order.length; j++) {
        var rec2 = map[order[j]];
        var parts = [];
        for (var k in rec2.tools) {
            if (Object.prototype.hasOwnProperty.call(rec2.tools, k)) {
                parts.push(k + '×' + rec2.tools[k]);
            }
        }
        var tr = el('tr');
        tr.appendChild(elText('td', 'vx-name vx-path', rec2.path));
        tr.appendChild(elText('td', 'vx-num', String(rec2.n)));
        tr.appendChild(elText('td', 'vx-dim', parts.join(' · ')));
        tr.appendChild(elText('td', rec2.err > 0 ? 'vx-err vx-num' : 'vx-num', String(rec2.err)));
        tr.appendChild(elText('td', 'vx-dim', rec2.last || '（全失败）'));
        vmTagWal(tr, rec2.lastItem);
        body.appendChild(tr);
    }
    table.appendChild(body);
    wrap.appendChild(table);
    box.appendChild(wrap);
}

/// 改动统计——改动面的独立统计视图（卡片 + 按目标聚合表；判据与改动清单一处同源）
/// 2026-11-15 v6：目标按工具语义提取（vmToolTarget——path / src→dest / paths / 配置键），
///   路径归一后全路径展示（精确到具体文件）；卡片把「文件 / 目录 / 其它」分开计
function vmRenderDiffStats(box) {
    var order = [];
    var map = {};
    var errN = 0;
    var totalN = 0;
    var receiptChars = 0;
    var kindN = { file: 0, dir: 0, multi: 0, other: 0 };
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        if (vmType(it) !== 'toolcard') {
            continue;
        }
        var p = it.payload || {};
        var name = p.name || '';
        if (typeof VM_WRITE_TOOLS === 'undefined' || VM_WRITE_TOOLS[name] !== 1) {
            continue;
        }
        var tgt = vmToolTarget(name, p.arguments);
        var key = tgt.text || '(未标路径)';
        if (!map[key]) {
            map[key] = { path: key, kind: tgt.kind, n: 0, tools: {}, last: '', err: 0, lastItem: null };
            order.push(key);
            kindN[tgt.kind] = (kindN[tgt.kind] || 0) + 1;
        }
        var rec = map[key];
        rec.n += 1;
        rec.lastItem = it;
        totalN += 1;
        rec.tools[name] = (rec.tools[name] || 0) + 1;
        receiptChars += (p.result || '').length;
        if (vmIsErr(p)) {
            rec.err += 1;
            errN += 1;
        } else {
            rec.last = name;
        }
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('改动统计', order.length + ' 个目标 · ' + totalN + ' 次写操作'
        + (errN > 0 ? (' · 失败 ' + errN) : ' · 无失败')));
    var cards = el('div', 'vx-cards');
    var defs = [
        ['目标文件', String(kindN.file + kindN.multi)],
        ['目录', String(kindN.dir)],
        ['其它目标', String(kindN.other)],
        ['写操作', String(totalN)],
        ['失败', String(errN)],
        ['回执总量', vmSizeText(receiptChars)]
    ];
    for (var c = 0; c < defs.length; c++) {
        var card = el('div', 'vx-card');
        card.appendChild(elText('div', 'vx-card-k', defs[c][0]));
        card.appendChild(elText('div', 'vx-card-v', defs[c][1]));
        cards.appendChild(card);
    }
    wrap.appendChild(cards);
    if (order.length === 0) {
        vmEmpty(wrap, '本次会话还没有写操作');
        box.appendChild(wrap);
        return;
    }
    wrap.appendChild(elText('div', 'ch-vp-group', '按目标'));
    var table = el('table', 'vx-table');
    var thead = el('thead');
    var hr = el('tr');
    var cols = ['目标', '次数', '工具构成', '失败', '最后动作'];
    for (var k = 0; k < cols.length; k++) {
        hr.appendChild(elText('th', '', cols[k]));
    }
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el('tbody');
    for (var j = 0; j < order.length; j++) {
        var rec2 = map[order[j]];
        var parts = [];
        for (var tk in rec2.tools) {
            if (Object.prototype.hasOwnProperty.call(rec2.tools, tk)) {
                parts.push(tk + '×' + rec2.tools[tk]);
            }
        }
        var tr = el('tr');
        var cell = elText('td', 'vx-name vx-path', rec2.path);
        cell.appendChild(elText('span', 'vx-kind', vmKindLabel(rec2.kind)));
        tr.appendChild(cell);
        tr.appendChild(elText('td', 'vx-num', String(rec2.n)));
        tr.appendChild(elText('td', 'vx-dim', parts.join(' · ')));
        tr.appendChild(elText('td', rec2.err > 0 ? 'vx-err vx-num' : 'vx-num', String(rec2.err)));
        tr.appendChild(elText('td', 'vx-dim', rec2.last || '（全失败）'));
        vmTagWal(tr, rec2.lastItem);
        body.appendChild(tr);
    }
    table.appendChild(body);
    wrap.appendChild(table);
    box.appendChild(wrap);
}

/// 目标类型标签——文件 / 目录 / 多目标 / 其它
function vmKindLabel(kind) {
    if (kind === 'file') {
        return '文件';
    }
    if (kind === 'dir') {
        return '目录';
    }
    if (kind === 'multi') {
        return '多目标';
    }
    return '其它';
}

/// 文件类工具分型——文件统计的读 / 写 / 搜 / 查 四类（新增文件类工具 = 本表加一行）
var VM_FILE_KINDS = [
    { key: 'read', label: '读', tools: { 'text-read': 1, 'text-read_lines': 1, 'text-read_between': 1 } },
    { key: 'write', label: '写', tools: { 'text-write': 1, 'text-append': 1, 'text-replace': 1, 'file-move': 1, 'file-copy': 1, 'file-delete': 1 } },
    { key: 'search', label: '搜', tools: { 'text-grep': 1, 'file-find': 1, 'file-tree': 1 } },
    { key: 'inspect', label: '查', tools: { 'file-stat': 1, 'file-hash': 1, 'file-diff': 1, 'file-version': 1 } }
];

/// 文件统计——文件面的独立统计视图（卡片 + 工具分布 + 文件分布）
/// 2026-11-15 v6：目标按工具语义提取 + 路径归一（精确到具体文件）；目录与其它目标分开计；
///   文件分布全量列出（不截 top 12），每行带失败数与回执量
function vmRenderFileStats(box) {
    var toolsMap = {};
    var fileMap = {};
    var fileOrder = [];
    var totalN = 0;
    var errN = 0;
    var receiptChars = 0;
    var kinds = { read: 0, write: 0, search: 0, inspect: 0 };
    var kindN = { file: 0, dir: 0, multi: 0, other: 0 };
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        if (vmType(it) !== 'toolcard') {
            continue;
        }
        var p = it.payload || {};
        var name = p.name || '';
        if (typeof VM_FILE_TOOLS === 'undefined' || VM_FILE_TOOLS[name] !== 1) {
            continue;
        }
        totalN += 1;
        receiptChars += (p.result || '').length;
        var err = vmIsErr(p);
        if (err) {
            errN += 1;
        }
        if (!toolsMap[name]) {
            toolsMap[name] = { n: 0, err: 0, chars: 0 };
        }
        toolsMap[name].n += 1;
        if (err) {
            toolsMap[name].err += 1;
        }
        toolsMap[name].chars += (p.result || '').length;
        for (var kd = 0; kd < VM_FILE_KINDS.length; kd++) {
            if (VM_FILE_KINDS[kd].tools[name] === 1) {
                kinds[VM_FILE_KINDS[kd].key] += 1;
                break;
            }
        }
        var tgt = vmToolTarget(name, p.arguments);
        var path = tgt.text || '(未标路径)';
        if (!fileMap[path]) {
            fileMap[path] = { path: path, kind: tgt.kind, n: 0, err: 0, chars: 0, tools: {}, lastItem: null };
            fileOrder.push(path);
            kindN[tgt.kind] = (kindN[tgt.kind] || 0) + 1;
        }
        fileMap[path].n += 1;
        fileMap[path].lastItem = it;
        if (err) {
            fileMap[path].err += 1;
        }
        fileMap[path].chars += (p.result || '').length;
        fileMap[path].tools[name] = (fileMap[path].tools[name] || 0) + 1;
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('文件统计', totalN + ' 次文件类调用 · ' + fileOrder.length + ' 个目标'
        + (errN > 0 ? (' · 失败 ' + errN) : ' · 无失败')));
    var cards = el('div', 'vx-cards');
    var defs = [
        ['调用', String(totalN)],
        ['文件', String(kindN.file + kindN.multi)],
        ['目录', String(kindN.dir)],
        ['其它', String(kindN.other)],
        ['读', String(kinds.read)],
        ['写', String(kinds.write)],
        ['搜', String(kinds.search)],
        ['查', String(kinds.inspect)],
        ['失败', String(errN)],
        ['回执总量', vmSizeText(receiptChars)]
    ];
    for (var c = 0; c < defs.length; c++) {
        var card = el('div', 'vx-card');
        card.appendChild(elText('div', 'vx-card-k', defs[c][0]));
        card.appendChild(elText('div', 'vx-card-v', defs[c][1]));
        cards.appendChild(card);
    }
    wrap.appendChild(cards);
    if (totalN === 0) {
        vmEmpty(wrap, '本次会话还没有文件类调用');
        box.appendChild(wrap);
        return;
    }
    // 工具分布
    var tops = [];
    for (var tn in toolsMap) {
        if (Object.prototype.hasOwnProperty.call(toolsMap, tn)) {
            tops.push([tn, toolsMap[tn]]);
        }
    }
    tops.sort(function (a, b) { return b[1].n - a[1].n; });
    wrap.appendChild(elText('div', 'ch-vp-group', '工具分布'));
    var t1 = el('table', 'vx-table');
    var th1 = el('thead');
    var hr1 = el('tr');
    var cols1 = ['工具', '次数', '失败', '回执量'];
    for (var c1 = 0; c1 < cols1.length; c1++) {
        hr1.appendChild(elText('th', '', cols1[c1]));
    }
    th1.appendChild(hr1);
    t1.appendChild(th1);
    var b1 = el('tbody');
    for (var m = 0; m < tops.length; m++) {
        var tr1 = el('tr');
        tr1.appendChild(elText('td', 'vx-tool', tops[m][0]));
        tr1.appendChild(elText('td', 'vx-num', String(tops[m][1].n)));
        tr1.appendChild(elText('td', tops[m][1].err > 0 ? 'vx-err vx-num' : 'vx-num', String(tops[m][1].err)));
        tr1.appendChild(elText('td', 'vx-num', vmSizeText(tops[m][1].chars)));
        b1.appendChild(tr1);
    }
    t1.appendChild(b1);
    wrap.appendChild(t1);
    // 文件分布——全量（精确到具体文件；次数降序）
    var files = [];
    for (var fn = 0; fn < fileOrder.length; fn++) {
        files.push(fileMap[fileOrder[fn]]);
    }
    files.sort(function (a, b) { return b.n - a.n; });
    wrap.appendChild(elText('div', 'ch-vp-group', '文件分布（' + files.length + ' 个目标）'));
    var t2 = el('table', 'vx-table');
    var th2 = el('thead');
    var hr2 = el('tr');
    var cols2 = ['目标', '次数', '失败', '回执量', '工具分布'];
    for (var c2 = 0; c2 < cols2.length; c2++) {
        hr2.appendChild(elText('th', '', cols2[c2]));
    }
    th2.appendChild(hr2);
    t2.appendChild(th2);
    var b2 = el('tbody');
    for (var q = 0; q < files.length; q++) {
        var parts = [];
        for (var fk in files[q].tools) {
            if (Object.prototype.hasOwnProperty.call(files[q].tools, fk)) {
                parts.push(fk + '×' + files[q].tools[fk]);
            }
        }
        var tr2 = el('tr');
        var cell2 = elText('td', 'vx-name vx-path', files[q].path);
        cell2.appendChild(elText('span', 'vx-kind', vmKindLabel(files[q].kind)));
        tr2.appendChild(cell2);
        tr2.appendChild(elText('td', 'vx-num', String(files[q].n)));
        tr2.appendChild(elText('td', files[q].err > 0 ? 'vx-err vx-num' : 'vx-num', String(files[q].err)));
        tr2.appendChild(elText('td', 'vx-num', vmSizeText(files[q].chars)));
        tr2.appendChild(elText('td', 'vx-dim', parts.join(' · ')));
        vmTagWal(tr2, files[q].lastItem);
        b2.appendChild(tr2);
    }
    t2.appendChild(b2);
    wrap.appendChild(t2);
    box.appendChild(wrap);
}

/// 统计——一屏看本次会话的体量与分布（卡片 + 两张分布表）
function vmRenderStats(box) {
    var counts = {};
    var tools = {};
    var errs = 0;
    var chars = 0;
    var toolChars = 0;
    var big = 0;
    var toolN = 0;
    var rounds = 0;
    var thinkChars = 0;
    var textChars = 0;
    var textN = 0;
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        var t = vmType(it);
        var p = it.payload || {};
        counts[t] = (counts[t] || 0) + 1;
        if (t === 'user') {
            rounds += 1;
        }
        if (t === 'text' || t === 'user' || t === 'reason') {
            chars += (p.text || '').length;
        }
        if (t === 'reason') {
            thinkChars += (p.text || '').length;
        }
        if (t === 'text') {
            textChars += (p.text || '').length;
            textN += 1;
        }
        if (t === 'toolcard' || t === 'toolrun') {
            toolN += 1;
            var name = p.name || '?';
            tools[name] = (tools[name] || 0) + 1;
            var len = (p.result || '').length;
            toolChars += len;
            if (len > 10000) {
                big += 1;
            }
            if (vmIsErr(p)) {
                errs += 1;
            }
        }
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('统计', vmItems.length + ' 个块'));
    var cards = el('div', 'vx-cards');
    var cardDefs = [
        ['块总数', String(vmItems.length)],
        ['轮数', String(rounds)],
        ['工具调用', String(toolN)],
        ['失败', String(errs)],
        ['正文总量', vmSizeText(chars)],
        ['思考总量', vmSizeText(thinkChars)],
        ['工具回执', vmSizeText(toolChars)],
        ['大回执', String(big)],
        ['平均回复', textN > 0 ? vmSizeText(Math.round(textChars / textN)) : '—']
    ];
    for (var c = 0; c < cardDefs.length; c++) {
        var card = el('div', 'vx-card');
        card.appendChild(elText('div', 'vx-card-k', cardDefs[c][0]));
        card.appendChild(elText('div', 'vx-card-v', cardDefs[c][1]));
        cards.appendChild(card);
    }
    wrap.appendChild(cards);

    // 块型分布
    var kinds = [];
    for (var k in counts) {
        if (Object.prototype.hasOwnProperty.call(counts, k)) {
            kinds.push([k, counts[k]]);
        }
    }
    kinds.sort(function (a, b) { return b[1] - a[1]; });
    wrap.appendChild(elText('div', 'ch-vp-group', '块型分布'));
    var t1 = el('table', 'vx-table');
    var b1 = el('tbody');
    for (var m = 0; m < kinds.length; m++) {
        var tr1 = el('tr');
        tr1.appendChild(elText('td', 'vx-name', kinds[m][0]));
        tr1.appendChild(elText('td', 'vx-num', String(kinds[m][1])));
        b1.appendChild(tr1);
    }
    t1.appendChild(b1);
    wrap.appendChild(t1);

    // 工具分布 top 15
    var tops = [];
    for (var kn in tools) {
        if (Object.prototype.hasOwnProperty.call(tools, kn)) {
            tops.push([kn, tools[kn]]);
        }
    }
    tops.sort(function (a, b) { return b[1] - a[1]; });
    wrap.appendChild(elText('div', 'ch-vp-group', '工具分布'));
    var t2 = el('table', 'vx-table');
    var b2 = el('tbody');
    for (var n = 0; n < tops.length && n < 15; n++) {
        var tr2 = el('tr');
        tr2.appendChild(elText('td', 'vx-name', tops[n][0]));
        tr2.appendChild(elText('td', 'vx-num', String(tops[n][1])));
        b2.appendChild(tr2);
    }
    t2.appendChild(b2);
    wrap.appendChild(t2);

    // 前文面（顶栏口径——state 段 tokens / meta；2026-11-15 v3 用户要求加进统计）
    var st = (typeof appState === 'object' && appState) ? appState : {};
    var stTok = st.tokens || {};
    var stMeta = st.meta || {};
    wrap.appendChild(elText('div', 'ch-vp-group', '前文面（顶栏口径）'));
    var t3 = el('table', 'vx-table');
    var b3 = el('tbody');
    var rows3 = [
        ['前文 tokens', fmtCount(stTok.context || 0)],
        ['前文条数', String(stTok.count || 0)],
        ['前文字符', fmtCount(stMeta.contextChars || 0)],
        ['运行态', st.runState || '—'],
        ['请求数', fmtCount(st.requests || 0)]
    ];
    for (var p3 = 0; p3 < rows3.length; p3++) {
        var tr3 = el('tr');
        tr3.appendChild(elText('td', 'vx-name', rows3[p3][0]));
        tr3.appendChild(elText('td', 'vx-num', rows3[p3][1]));
        b3.appendChild(tr3);
    }
    t3.appendChild(b3);
    wrap.appendChild(t3);

    // 用量面（state 段 tokens 八项——与环境档 / 简报同源）
    wrap.appendChild(elText('div', 'ch-vp-group', '用量'));
    var t4 = el('table', 'vx-table');
    var b4 = el('tbody');
    var rows4 = [
        ['本次 prompt', fmtCount(stTok.prompt || 0)],
        ['本次 completion', fmtCount(stTok.completion || 0)],
        ['本次 cacheHit', fmtCount(stTok.cacheHit || 0)],
        ['本次 miss', fmtCount(stTok.miss || 0)],
        ['本次命中率', ((Number(stTok.rate) || 0) * 100).toFixed(2) + '%'],
        ['会话 prompt', fmtCount(stTok.sessionPrompt || 0)],
        ['会话 completion', fmtCount(stTok.sessionCompletion || 0)],
        ['会话 miss', fmtCount(stTok.sessionMiss || 0)],
        ['会话命中率', ((Number(stTok.sessionRate) || 0) * 100).toFixed(2) + '%']
    ];
    for (var q4 = 0; q4 < rows4.length; q4++) {
        var tr4 = el('tr');
        tr4.appendChild(elText('td', 'vx-name', rows4[q4][0]));
        tr4.appendChild(elText('td', 'vx-num', rows4[q4][1]));
        b4.appendChild(tr4);
    }
    t4.appendChild(b4);
    wrap.appendChild(t4);
    box.appendChild(wrap);
}

/// 文本流——正文连成文档：用户消息走引用块，助手正文走 MD 渲染（去气泡，读长文）
function vmRenderFlow(box) {
    var wrap = el('div', 'vx-wrap');
    var flow = el('div', 'vx-flow');
    var n = 0;
    for (var i = 0; i < vmItems.length; i++) {
        var it = vmItems[i];
        var t = vmType(it);
        var p = it.payload || {};
        if (t === 'user') {
            var q = el('blockquote');
            q.textContent = p.text || '';
            vmTagWal(q, it);
            flow.appendChild(q);
            n += 1;
        } else if (t === 'text') {
            var d = el('div');
            d.innerHTML = (typeof mdToHtml === 'function') ? mdToHtml(p.text || '') : '';
            vmTagWal(d, it);
            flow.appendChild(d);
            n += 1;
        }
    }
    if (n === 0) {
        vmEmpty(wrap, '还没有正文可读');
        box.appendChild(wrap);
        return;
    }
    wrap.appendChild(flow);
    box.appendChild(wrap);
}

// ── 替代视图实时尾块（2026-11-15 v3 用户要求：视图正用时也实时渲染）──
// live 段（replysse / thinksse / toolrun）逐帧到达——只更新末尾一个实时块的文本，不重建整屏（重建成本随会话增长）。
// 「从最下面开始、跟全部一样」：切档 / 重绘后的滚动归位见 input.js::vmRenderAlt（贴底跟随 / 保位）。
// 2026-11-15 v5（用户报「其他视图出字一块一块」）：吐字引擎与 stream.js 同口径——收到整批全文先记目标，
//   由 rAF 按「标称 60 步/秒 · 220ms 窗口内追平」逐字推进已吐指针，不再收到即整段上屏。
var vmLiveType = 'empty';
/// 已吐前缀（= 目标文本的已显示部分）——下游（提取 / 字符数 / 落 DOM）一律读它
var vmLiveText = '';
/// 吐字目标——SSE 最新全文（apply 只记目标，上屏由 vmLivePump 逐字推进）
var vmLiveTarget = '';
/// 已吐字符数（前缀指针）
var vmLiveShown = 0;
/// 本批走步起点 / 已走步数 / 追平时刻（每批重起——与 stream.js::streamApply 同口径）
var vmLiveStepBase = 0;
var vmLiveStepsDone = 0;
var vmLiveDueAt = 0;
/// 段起点（ms）——段切换（含 empty → 非空）重置；空段归零
var vmLiveSince = 0;
/// 心跳句柄——只在有活跃段时跑（rAF 逐帧，2026-11-15 v3.3 用户要求）
var vmLiveTimer = 0;

/// 吐字节拍常量——与 stream.js 的 STREAM_* 同值（60 步/秒 · 220ms 窗口 · 单步 [1, 20] · 补步上限 8）
var VM_LIVE_FPS = 60;
var VM_LIVE_DRAIN_MS = 220;
var VM_LIVE_STEP_TOL = 0.35;
var VM_LIVE_MIN_CHARS = 1;
var VM_LIVE_FRAME_MAX = 20;
var VM_LIVE_CATCHUP_STEPS = 8;

/// 单调时钟——吐字走步基准（performance.now 缺失时回落 Date）
function vmLiveNow() {
    if (typeof performance !== 'undefined' && performance && typeof performance.now === 'function') {
        return performance.now();
    }
    return Date.now();
}

/// live 段到达（live.js 每帧调用）——记吐字目标并立即起步（上屏由 vmLivePump 逐字推进）
/// 🔴 视图兼容层边界：viewMode==='all' 时零打扰——不启心跳、不碰 DOM，只留状态（切档时立即显示）
function vmAltLiveApply(type, context) {
    var t = type || 'empty';
    var next = (context === undefined || context === null) ? '' : String(context);
    if (t !== vmLiveType) {
        vmLiveSince = (t === 'empty') ? 0 : Date.now();   // 段切换重置计时
        vmLiveShown = 0;                                   // 新段从头吐
        vmLiveText = '';
    }
    vmLiveType = t;
    vmLiveTarget = next;
    // 回退 / 非前缀改写（重发、后端修正）——已吐指针复位，从头吐（不留幻影文本）
    if (vmLiveShown > next.length || next.substring(0, vmLiveShown) !== vmLiveText) {
        vmLiveShown = 0;
        vmLiveText = '';
    }
    var now = vmLiveNow();
    // 本批走步窗口重起——批间剩余步数不互相污染（与 stream.js::streamApply 同口径）
    vmLiveStepBase = now;
    vmLiveStepsDone = 0;
    vmLiveDueAt = now + VM_LIVE_DRAIN_MS;
    if (viewMode === 'all' || t === 'toolrun' || t === 'toolcallsse') {
        // 全档零打扰（只记账、切档即全量）；工具行 / 工具决策流是 JSON 投影不是文本流——不吐字，整批上屏
        vmLiveShown = next.length;
        vmLiveText = next;
        if (viewMode === 'all') {
            vmLiveTickStop();
            return;
        }
        vmLiveTickEnsure();
        vmAltLivePaint();
        return;
    }
    if (typeof requestAnimationFrame !== 'function') {
        // 无帧回调宿主（单测 / 老浏览器）——当场铺满（诚实降级，不留半屏；与 stream.js::streamDrain 同口径）
        vmLiveShown = next.length;
        vmLiveText = next;
    } else {
        vmLivePump(now);   // 立即走一步（不空等首帧）
    }
    vmLiveTickEnsure();
    vmAltLivePaint();
}

/// 持久块落地 → 对应实时段收口（2026-11-15 v7 用户报「一段输入完后相同段出现又很快消失」的修复）：
/// 持久块已承载同一段内容，实时块必须同时退场——否则替代视图重建时 `vmAltLivePaint` 会把
/// 仍活跃的实时段重挂第二份，等 live empty 到达才消失（观感 = 两份重合后塌成一份）。
/// 映射：reason → thinksse · toolcalls → toolcallsse · text / gap_text → replysse（工具卡不收口——live toolrun 是未完成集合投影，不是同段内容）。
/// 返回 true = 本次确有实时段被收口（调用方据此立即重绘，同任务替换，不留空窗）。
function vmAltLiveSeal(type) {
    var t = (typeof normalizeType === 'function') ? normalizeType(type) : type;
    var live = '';
    if (t === 'reason') {
        live = 'thinksse';
    } else if (t === 'toolcalls') {
        live = 'toolcallsse';
    } else if (t === 'text' || t === 'gap_text') {
        live = 'replysse';
    } else {
        return false;
    }
    if (vmLiveType !== live) {
        return false;   // 不是同段——不误伤其它实时内容
    }
    vmLiveType = 'empty';
    vmLiveTarget = '';
    vmLiveText = '';
    vmLiveShown = 0;
    vmLiveSince = 0;
    vmLiveStepBase = 0;
    vmLiveStepsDone = 0;
    vmLiveDueAt = 0;
    vmLiveTickStop();
    var box = document.getElementById('chatViewAlt');
    if (box) {
        vmCmdLiveClear(box);   // [data-vmlive] + 流式尾标（命令档）
        var node = box.querySelector('.vm-live');
        if (node && node.parentNode) {
            node.parentNode.removeChild(node);   // 非命令档的实时监视块
        }
    }
    return true;
}

/// 吐字走步——按标称步推进已吐指针（与 stream.js::streamPump 同算法）：
///   自本批起点起「应走的步数 − 已走步数」= 本次要吐的步数；每步吐字 = ceil(积压 ÷ 剩余步数)，夹逼 [1, 20]；
///   未满一步本帧不吐字（高刷屏多余帧被吸收）。
function vmLivePump(nowMs) {
    var len = vmLiveTarget.length;
    if (vmLiveShown > len) {
        vmLiveShown = len;
    }
    if (vmLiveShown >= len) {
        vmLiveText = vmLiveTarget;
        return;
    }
    var stepMs = 1000 / VM_LIVE_FPS;
    var due = Math.floor((nowMs - vmLiveStepBase + stepMs * VM_LIVE_STEP_TOL) / stepMs);
    if (due < 0) {
        due = 0;
    }
    var steps = due - vmLiveStepsDone;
    vmLiveStepsDone = due;
    if (steps < 1) {
        return;
    }
    if (steps > VM_LIVE_CATCHUP_STEPS) {
        steps = VM_LIVE_CATCHUP_STEPS;
    }
    var stepLeft = Math.ceil((vmLiveDueAt - nowMs) / stepMs);
    if (stepLeft < 1) {
        stepLeft = 1;
    }
    var take = Math.ceil((len - vmLiveShown) / stepLeft);
    if (take < VM_LIVE_MIN_CHARS) {
        take = VM_LIVE_MIN_CHARS;
    }
    if (take > VM_LIVE_FRAME_MAX) {
        take = VM_LIVE_FRAME_MAX;
    }
    take = take * steps;
    if (take > len - vmLiveShown) {
        take = len - vmLiveShown;
    }
    var from = vmLiveShown;
    vmLiveShown = from + take;
    vmLiveText = vmLiveText + vmLiveTarget.substring(from, vmLiveShown);   // 前缀增量（不重切整段）
}

/// 文本落 DOM——前缀增量 append（新帧只追加差值；段切换 / 回退才全量写）
/// 2026-11-15 用户要求「渲染速度与全部视图一致」：避免每帧重排整段长文本（与 stream.js 打字机同思路）
function vmLiveTextInto(node, text) {
    if (!node) {
        return;
    }
    var cur = node.textContent || '';
    if (text === cur) {
        return;
    }
    if (cur.length > 0 && text.length > cur.length && text.substring(0, cur.length) === cur) {
        node.appendChild(document.createTextNode(text.substring(cur.length)));
        return;
    }
    node.textContent = text;
}

/// 用时后缀——` · 12.3s`（0.1 秒分度；无段起点即空）
function vmLiveDurSuffix() {
    if (!vmLiveSince) {
        return '';
    }
    return ' · ' + ((Date.now() - vmLiveSince) / 1000).toFixed(1) + 's';
}

/// 心跳管理——有活跃段逐帧跑（rAF，2026-11-15 用户要求「渲染速度与全部视图一致」），空段即停
/// 无 rAF 环境回落 100ms interval（老浏览器 / 特殊环境）
function vmLiveTickStop() {
    if (!vmLiveTimer) {
        return;
    }
    if (typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(vmLiveTimer);
    }
    if (typeof clearInterval === 'function') {
        clearInterval(vmLiveTimer);
    }
    vmLiveTimer = 0;
}

function vmLiveTickEnsure() {
    if (vmLiveType === 'empty' || vmLiveTarget.length === 0) {
        vmLiveTickStop();
        return;
    }
    if (vmLiveTimer) {
        return;
    }
    if (typeof requestAnimationFrame !== 'function') {
        vmLiveTimer = setInterval(function () {
            vmLivePump(vmLiveNow());
            vmAltLivePaint();
        }, 100);
        return;
    }
    var loop = function () {
        if (!vmLiveTimer) {
            return;
        }
        if (vmLiveType === 'empty' || vmLiveTarget.length === 0) {
            vmLiveTickStop();
            return;
        }
        vmLivePump(vmLiveNow());
        vmAltLivePaint();
        vmLiveTimer = requestAnimationFrame(loop);
    };
    vmLiveTimer = requestAnimationFrame(loop);
}

// ── 代码档流式（2026-11-15 v4 用户要求「看起来像流式」）──
/// 流式代码段清空——移除所有流式节点与尾标（段结束 / 切档 / 离开代码档）
function vmCmdLiveClear(box) {
    var host = box || document.getElementById('chatViewAlt');
    if (!host) {
        return;
    }
    var nodes = host.querySelectorAll('[data-vmlive]');
    for (var i = 0; i < nodes.length; i++) {
        if (nodes[i].parentNode) {
            nodes[i].parentNode.removeChild(nodes[i]);
        }
    }
    var tail = host.querySelector('.vx-cmd-live-tail');
    if (tail && tail.parentNode) {
        tail.parentNode.removeChild(tail);
    }
}

/// 流式片段渲染——直接长进正式区（与完成态同形）：
///   代码段 = <pre class="vx-cmd-code">；叙述段 = <div class="vx-cmd-say">（v6：reply 叙述也随流吐字）
/// 同 kind 复用节点做前缀增量（不闪不重建）；kind 变化才替换节点
/// 尾标闪烁光标 + 段数 + 用时
function vmCmdLivePaint(box, runs) {
    if (!box || !runs || runs.length === 0) {
        return;
    }
    var stale = box.querySelector('.vm-live');
    if (stale && stale.parentNode) {
        stale.parentNode.removeChild(stale);
    }
    var cmd = box.querySelector('.vx-cmd');
    if (!cmd) {
        var wrap = box.querySelector('.vx-wrap');
        if (!wrap) {
            wrap = el('div', 'vx-wrap');
            box.appendChild(wrap);
        }
        wrap.innerHTML = '';   // 空态（没有代码段）就地让位
        cmd = el('div', 'vx-cmd');
        wrap.appendChild(cmd);
    }
    var nodes = cmd.querySelectorAll('[data-vmlive]');
    for (var i = 0; i < runs.length; i++) {
        var kind = runs[i].code ? 'code' : (runs[i].think ? 'think' : 'say');
        // v9：reply 叙述的 ⏺ 前缀由 CSS 伪元素出（与持久行同口径），实时文本只留正文
        var text = runs[i].code ? runs[i].text : ((runs[i].think ? '💭 ' : '') + runs[i].text);
        var old = nodes[i];
        if (old && old.getAttribute('data-vmlive-kind') === kind) {
            vmLiveTextInto(old, text);   // 前缀增量——末段逐字增长不重排整段
            continue;
        }
        var nd = elText(kind === 'code' ? 'pre' : 'div',
            kind === 'code' ? 'vx-cmd-code vx-live-code'
                : (kind === 'think' ? 'vx-cmd-say dim vx-cmd-think vx-live-say' : 'vx-cmd-say vx-cmd-reply vx-live-say'), text);
        nd.setAttribute('data-vmlive', '1');
        nd.setAttribute('data-vmlive-kind', kind);
        if (old && old.parentNode) {
            old.parentNode.replaceChild(nd, old);
        } else {
            var anchor = cmd.querySelector('.vx-cmd-live-tail');
            if (anchor) {
                cmd.insertBefore(nd, anchor);
            } else {
                cmd.appendChild(nd);
            }
        }
    }
    for (var k = runs.length; k < nodes.length; k++) {
        if (nodes[k].parentNode) {
            nodes[k].parentNode.removeChild(nodes[k]);
        }
    }
    var tail = cmd.querySelector('.vx-cmd-live-tail');
    if (!tail) {
        tail = el('div', 'vx-cmd-live-tail');
        cmd.appendChild(tail);
    } else if (cmd.lastChild !== tail) {
        cmd.appendChild(tail);   // 新段追加后尾标回末尾
    }
    tail.textContent = '流式 · ' + runs.length + ' 段' + vmLiveDurSuffix();
    if ((typeof followWanted === 'function') ? followWanted(box) : (box.scrollHeight - box.scrollTop - box.clientHeight < 80)) {
        box.scrollTop = box.scrollHeight;
    }
}

/// 实时块刷新——懒建 .vm-live（tag + pre），只写 textContent；空段移除
/// 2026-11-15 v3.1：① 工具运行中直接显示工具名 + 参数摘要（用户要求「显示当前运行的什么工具」）
///                  ② 代码档不显示思考实时块  ③ 块恒在末尾（新块追加后重挂）
/// 2026-11-15 v3.2：代码档实时——流式正文（回复 / 思考）每帧提取代码段接进视图，叙述一律不进；
///                  流里没代码时整块不出现（不显示「思考中 / 回复中」状态行）
function vmAltLivePaint() {
    var box = document.getElementById('chatViewAlt');
    if (!box) {
        return;
    }
    var spec = (typeof viewSpecOf === 'function') ? viewSpecOf(viewMode) : null;
    var node = box.querySelector('.vm-live');
    var active = (vmLiveType !== 'empty') && vmLiveTarget.length > 0;
    var isCmd = !!(spec && spec.build === 'vmRenderCmd');
    // 合并档（v10）三项开关——实时面与持久面同源（工具 / 首行 / 回复）
    var cmdToggled = !!(spec && spec.toggles);
    var cmdThinkHead = cmdToggled ? (vmCodeOpts.head !== false) : !!(spec && spec.thinkHead);
    var cmdWithTools = cmdToggled ? (vmCodeOpts.tools !== false) : !!(spec && spec.withTools);
    var cmdBuf = null;
    if (active && isCmd && (vmLiveType === 'thinksse' || vmLiveType === 'replysse')) {
        // 代码档实时——思考只接代码段；回复按「代码 + 叙述」有序接进来（v6：reply 叙述也显示）
        cmdBuf = [];
        if (vmLiveType === 'thinksse') {
            var tsegs = vmExtractLiveCode(vmLiveText, false);
            for (var s = 0; s < tsegs.length; s++) {
                if (tsegs[s].code.replace(/\s+/g, '').length === 0) {
                    continue;
                }
                cmdBuf.push({ code: true, text: tsegs[s].code });
            }
            if (cmdBuf.length === 0 && cmdThinkHead) {
                var thead = vmThinkHead(vmLiveText);
                if (thead.length > 0) {
                    cmdBuf.push({ code: false, think: true, text: thead });   // 首行档：无代码思考露首行
                }
            }
        } else {
            var runs = vmCodeRunsCached(vmLiveText, true);
            for (var r = 0; r < runs.length; r++) {
                cmdBuf.push(runs[r]);
            }
        }
        active = cmdBuf.length > 0;   // 流里没有内容 → 整块不出现
    }
    if (active && !isCmd && spec && spec.hideThinkLive && vmLiveType === 'thinksse') {
        active = false;   // 非 cmd 档的思考屏蔽（保留位）
    }
    if (active && isCmd && !cmdWithTools && (vmLiveType === 'toolrun' || vmLiveType === 'toolcallsse')) {
        active = false;   // 纯代码档只放代码——工具运行行 / 工具决策流归带工具的档
    }
    if (!active) {
        if (node && node.parentNode) {
            node.parentNode.removeChild(node);
        }
        if (isCmd) {
            vmCmdLiveClear(box);   // 流式代码随段结束移除（完成块由正式渲染接管）
        }
        return;
    }
    if (isCmd && cmdBuf && cmdBuf.length > 0) {
        vmCmdLivePaint(box, cmdBuf);   // 直接长进正式区（终端观感：代码逐段打印，不再建监视块）
        return;
    }
    if (!node) {
        node = el('div', 'vm-live');
        node.appendChild(elText('div', 'vm-live-tag', ''));
        node.appendChild(el('pre', 'vm-live-body'));
        box.appendChild(node);
    } else if (box.lastChild !== node) {
        box.appendChild(node);   // 新块追加后 live 块回末尾
    }
    var tag = node.firstChild;
    var body = node.lastChild;
    // 代码档流式已在上面的 vmCmdLivePaint 收口（不再写 .vm-live 监视块）

    if (vmLiveType === 'toolcallsse') {
        var tcd = (typeof toolCallsLiveDigest === 'function')
            ? toolCallsLiveDigest(vmLiveText)
            : { names: [], chars: 0, body: '' };
        var tcHead = '⚒ 工具决策';
        if (tcd.names.length > 0) {
            tcHead = tcHead + ' · ' + tcd.names.join(' / ');
        }
        tag.textContent = tcHead + ' · ' + tcd.chars + ' 字符' + vmLiveDurSuffix();
        vmLiveTextInto(body, tcd.body);
        body.style.display = (tcd.body.length > 0) ? '' : 'none';
        if ((typeof followWanted === 'function') ? followWanted(box) : (box.scrollHeight - box.scrollTop - box.clientHeight < 80)) {
            box.scrollTop = box.scrollHeight;
        }
        return;
    }
    if (vmLiveType === 'toolrun') {
        var cards = [];
        try {
            cards = JSON.parse(vmLiveText) || [];
        } catch (e) {
            cards = [];
        }
        var parts = [];
        for (var i = 0; i < cards.length && i < 3; i++) {
            var c = cards[i] || {};
            var nm = c.name || '?';
            var dg = (typeof vmArgDigest === 'function') ? vmArgDigest(c.arguments) : '';
            parts.push(dg ? (nm + ' ' + vmClip(dg, 48)) : nm);
        }
        if (parts.length === 0) {
            parts.push((cards.length || 0) + ' 个工具');
        } else if (cards.length > 3) {
            parts.push('…（共 ' + cards.length + ' 个）');
        }
        tag.textContent = '⚙ 运行中 · ' + parts.join(' · ') + vmLiveDurSuffix();
        body.textContent = '';
        body.style.display = 'none';
        return;
    }
    tag.textContent = (vmLiveType === 'thinksse' ? '💭 思考中' : '✍ 回复中') + ' · ' + vmLiveText.length + ' 字符' + vmLiveDurSuffix();
    vmLiveTextInto(body, vmLiveText);   // 前缀增量（与全部视图打字机同思路）
    body.style.display = '';
    if ((typeof followWanted === 'function') ? followWanted(box) : (box.scrollHeight - box.scrollTop - box.clientHeight < 80)) {
        box.scrollTop = box.scrollHeight;   // 跟随（用户在往上翻时不打断）
    }
}

// ── 完整前文（排查面「完整」）────────────────────────────────
/// 完整前文缓存——{at, sig, data, error}；
/// v11（2026-11-15 用户报「完整不是实时追加，只在切到该视图时显示一次」）：
///   旧判据是 30 秒 TTL——期内新块到达也用旧快照重画，看起来「不动」；
///   改为**内容指纹**判据（vmItemsSig = 本地条目数 + 末条类型/长度）：指纹变即视为过期，
///   先画旧快照当底图，再走「延时确认」（≥1.2s 合并一次请求）拉新，回来重画
var vmFullCtxCache = { at: 0, sig: '', data: null, error: '' };
var vmFullCtxTimer = 0;        // 排队中的延时确认（0 = 无）
var vmFullCtxLastAt = 0;       // 上次发请求时刻
var VM_FULLCTX_MIN_GAP = 1200; // 两次拉取最小间隔（ms）——延时确认窗口

/// 内容指纹——本地条目是否变化（不用时间：时间每帧都变）
function vmItemsSig() {
    var n = (vmItems && vmItems.length) || 0;
    if (n === 0) {
        return '0';
    }
    var last = vmItems[n - 1] || {};
    var p = last.payload || {};
    var body = p.text !== undefined ? String(p.text)
        : (p.result !== undefined ? String(p.result) : '');
    return n + ':' + vmType(last) + ':' + body.length;
}

/// 角色中文名——完整前文条目（LLM 四 role）
var VM_CTX_ROLE = { system: '系统', user: '用户', assistant: '助手', tool: '工具' };

/// 时刻文本——Unix 毫秒 → HH:mm:ss（本地时区）
function vmCtxTime(ms) {
    var d = new Date(Number(ms) || 0);
    var hh = d.getHours();
    var mm = d.getMinutes();
    var ss = d.getSeconds();
    return (hh < 10 ? '0' : '') + hh + ':' + (mm < 10 ? '0' : '') + mm + ':' + (ss < 10 ? '0' : '') + ss;
}

/// 完整——实际送入 LLM 的全量前文（GET /api/v1/fullctx：宿主留档剥离后的消息序列）
/// 「先搬进来」——条目正文原样展示（不折叠、不改写）；后端单条 8000 字符上限，超出条目标「已截断」。
/// v11：指纹未变 → 直接用缓存（切档不闪、不重复请求）；指纹变了 → 先画旧快照当底图 + 延时确认拉新
function vmRenderFullCtx(box) {
    var sig = vmItemsSig();
    var haveCache = !!(vmFullCtxCache.data || vmFullCtxCache.error);
    if (haveCache && vmFullCtxCache.sig === sig) {
        box.innerHTML = '';
        vmPaintFullCtx(box, vmFullCtxCache.data);
        return;
    }
    if (haveCache) {
        // 旧快照先顶上（尾部「未入档」条已按本地条目算，新内容立刻可见）——新数据回来再整体重画
        box.innerHTML = '';
        vmPaintFullCtx(box, vmFullCtxCache.data);
        vmFullCtxSchedule();
        return;
    }
    var wrap = el('div', 'vx-wrap');
    wrap.appendChild(vmHead('完整前文', '实际送入 LLM 的全量消息（原样）'));
    wrap.appendChild(elText('div', 'vx-note', '读取完整前文…'));
    box.appendChild(wrap);
    vmFullCtxSchedule();
}

/// 延时确认——距上次拉取不足最小间隔就排到点再拉（新块密集到达时只拉一次）
function vmFullCtxSchedule() {
    if (vmFullCtxTimer) {
        return;   // 已有排队
    }
    var wait = VM_FULLCTX_MIN_GAP - (Date.now() - vmFullCtxLastAt);
    if (wait < 0) {
        wait = 0;
    }
    vmFullCtxTimer = setTimeout(function () {
        vmFullCtxTimer = 0;
        vmFullCtxFetch();
    }, wait);
}

/// 真拉——回来写缓存（带指纹）并重画（切走了就不写别人的容器）
function vmFullCtxFetch() {
    vmFullCtxLastAt = Date.now();
    var sigAt = vmItemsSig();
    fetch('/api/v1/fullctx')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            vmFullCtxCache = { at: Date.now(), sig: sigAt, data: d || null, error: '' };
            vmFullCtxRepaint();
        })
        .catch(function (e) {
            vmFullCtxCache = { at: Date.now(), sig: sigAt, data: null, error: String(e) };
            vmFullCtxRepaint();
        });
}

/// 重画——只在「完整」档且容器在时动手；跟随与否按用户滚动位置（不打断往上翻）
function vmFullCtxRepaint() {
    if (viewMode !== 'full') {
        return;
    }
    var box = document.getElementById('chatViewAlt');
    if (!box) {
        return;
    }
    var follow = (typeof vmAltFollowWanted === 'function') ? vmAltFollowWanted(box) : true;
    var prevTop = box.scrollTop;
    box.innerHTML = '';
    vmPaintFullCtx(box, vmFullCtxCache.data);
    if (typeof vmAltLivePaint === 'function') {
        vmAltLivePaint();   // 实时尾块（流式中的回复）重挂
    }
    if (follow) {
        box.scrollTop = box.scrollHeight;
    } else {
        box.scrollTop = prevTop;
    }
}

/// 本轮回复（未入档）——留档末条之后的本地 text 块；留档已含（前 40 字命中）则跳过
/// 2026-11-15 v6 用户要求：完整档 = 下一轮请求实际会发出的内容——本轮 assistant 回复尚未落档，也要在
function vmFullCtxPending(items) {
    var out = [];
    if (!items || items.length === 0 || !vmItems || vmItems.length === 0) {
        return out;
    }
    var lastUser = -1;
    for (var i = vmItems.length - 1; i >= 0; i--) {
        if (vmType(vmItems[i]) === 'user') {
            lastUser = i;
            break;
        }
    }
    if (lastUser < 0) {
        return out;
    }
    for (var k = lastUser + 1; k < vmItems.length; k++) {
        if (vmType(vmItems[k]) !== 'text') {
            continue;
        }
        var text = String((vmItems[k].payload || {}).text || '');
        if (text.replace(/\s+/g, '').length === 0) {
            continue;
        }
        if (!vmFullCtxHasReply(items, text)) {
            out.push(text);
        }
    }
    return out;
}

/// 留档是否已含该回复——尾部 6 条 assistant 内容的前 40 字（空白压平）比对
function vmFullCtxHasReply(items, text) {
    var head = String(text || '').replace(/\s+/g, ' ').substring(0, 40);
    if (head.length === 0) {
        return true;
    }
    var from = Math.max(0, items.length - 6);
    for (var i = items.length - 1; i >= from; i--) {
        var it = items[i] || {};
        if (it.role !== 'assistant') {
            continue;
        }
        if (String(it.content || '').replace(/\s+/g, ' ').indexOf(head) >= 0) {
            return true;
        }
    }
    return false;
}

/// 完整前文渲染——头行（条数 / 字符 / tokens / 落点）+ 逐条（角色 / 序号 / 字符 / 工具 / 时刻 + 全文 pre）
function vmPaintFullCtx(box, d) {
    var wrap = el('div', 'vx-wrap');
    if (!d || d.ok !== true) {
        wrap.appendChild(vmHead('完整前文', '读取失败'));
        vmEmpty(wrap, '完整前文不可读：' + ((d && d.error) || vmFullCtxCache.error || '宿主未响应 / 端点未注册'));
        box.appendChild(wrap);
        return;
    }
    var items = d.items || [];
    var tok = Number(d.tokens) || 0;
    var tokText = tok > 0 ? ('约 ' + fmtCount(tok) + ' tokens' + (d.estimated ? '（估算）' : '')) : 'token 未知';
    wrap.appendChild(vmHead('完整前文', '共 ' + String(d.count) + ' 条 · ' + fmtCount(d.chars) + ' 字符 · ' + tokText
        + (d.path ? (' · ' + d.path) : '')));
    if (items.length === 0) {
        vmEmpty(wrap, '本次会话暂无完整前文');
        box.appendChild(wrap);
        return;
    }
    if (items.length < d.count) {
        wrap.appendChild(elText('div', 'vx-note', '窗口：显示首条 + 尾部 ' + (items.length - 1) + ' 条（共 ' + d.count + ' 条）'));
    }
    // 平铺（2026-11-15 v3 用户要求：不要结块，直接把实际内容放在这里）——
    // 全部条目直接拼成一段原文：角色标注行 + 内容 + 空行；无卡片、无边框、无逐条折叠
    var raw = [];
    for (var i = 0; i < items.length; i++) {
        var it = items[i] || {};
        var tag = '[#' + (it.i || (i + 1)) + ' ' + (VM_CTX_ROLE[it.role] || it.role || '?');
        if (it.tool) {
            tag += ' ' + it.tool;
        }
        tag += ' ' + fmtCount(it.chars || 0) + ' 字符' + (it.truncated ? ' · 已截断' : '');
        if (it.time > 0) {
            tag += ' ' + vmCtxTime(it.time);
        }
        tag += ']';
        raw.push(tag);
        raw.push(it.content || '（空）');
        raw.push('');
    }
    // 本轮回复（v6）——留档是请求时刻的快照，本轮 assistant 回复尚未入档；
    // 但它就是下一轮请求实际会带上的内容，补在尾部并标注「未入档」
    var pend = vmFullCtxPending(items);
    for (var q = 0; q < pend.length; q++) {
        raw.push('[#' + (items.length + q + 1) + ' ' + VM_CTX_ROLE.assistant + ' · 未入档（下一轮将发出）'
            + ' ' + fmtCount(pend[q].length) + ' 字符]');
        raw.push(pend[q]);
        raw.push('');
    }
    wrap.appendChild(elText('pre', 'vx-raw', raw.join('\n')));
    box.appendChild(wrap);
}

/// 环境——会话运行态一屏（数据源 = state 段整段投影 appState；零新增后端面）
function vmRenderEnv(box) {
    var wrap = el('div', 'vx-wrap');
    var st = (typeof appState === 'object' && appState) ? appState : {};
    var t = st.tokens || {};
    var m = st.meta || {};
    wrap.appendChild(vmHead('环境', '会话运行态 · ' + (st.sessionId ? ('session ' + st.sessionId) : '（尚未收到 state 段）')));
    var cards = el('div', 'vx-cards');
    var clients = (st.conn && st.conn.clients !== undefined && st.conn.clients !== null) ? String(st.conn.clients) : '—';
    var defs = [
        ['运行态', st.runState || '—'],
        ['请求数', fmtCount(st.requests || 0)],
        ['前文 tokens', fmtCount(t.context || 0)],
        ['前文条数', String(t.count || 0)],
        ['前文字符', fmtCount(m.contextChars || 0)],
        ['连接端', clients]
    ];
    for (var c = 0; c < defs.length; c++) {
        var card = el('div', 'vx-card');
        card.appendChild(elText('div', 'vx-card-k', defs[c][0]));
        card.appendChild(elText('div', 'vx-card-v', defs[c][1]));
        cards.appendChild(card);
    }
    wrap.appendChild(cards);

    // 六态用时分布（runMs）——RUN_PHASES 共用 registry.js 的单点声明
    wrap.appendChild(elText('div', 'ch-vp-group', '六态用时'));
    var t1 = el('table', 'vx-table');
    var b1 = el('tbody');
    var phases = st.runMs || {};
    var rows1 = [['idle', 'Idle']];
    for (var p = 0; p < RUN_PHASES.length; p++) {
        rows1.push([RUN_PHASES[p].key, RUN_PHASES[p].label]);
    }
    for (var r = 0; r < rows1.length; r++) {
        var tr1 = el('tr');
        tr1.appendChild(elText('td', 'vx-name', rows1[r][1]));
        tr1.appendChild(elText('td', 'vx-num', fmtMs(phases[rows1[r][0]] || 0)));
        b1.appendChild(tr1);
    }
    t1.appendChild(b1);
    wrap.appendChild(t1);

    // token 面——请求级四项 + 会话级四项
    wrap.appendChild(elText('div', 'ch-vp-group', 'token 面'));
    var t2 = el('table', 'vx-table');
    var b2 = el('tbody');
    var torows = [
        ['本次 prompt', fmtCount(t.prompt || 0)],
        ['本次 completion', fmtCount(t.completion || 0)],
        ['本次 cacheHit', fmtCount(t.cacheHit || 0)],
        ['本次 miss', fmtCount(t.miss || 0)],
        ['命中率', ((Number(t.rate) || 0) * 100).toFixed(2) + '%'],
        ['会话 prompt', fmtCount(t.sessionPrompt || 0)],
        ['会话 completion', fmtCount(t.sessionCompletion || 0)],
        ['会话 miss', fmtCount(t.sessionMiss || 0)],
        ['会话命中率', ((Number(t.sessionRate) || 0) * 100).toFixed(2) + '%']
    ];
    for (var q = 0; q < torows.length; q++) {
        var tr2 = el('tr');
        tr2.appendChild(elText('td', 'vx-name', torows[q][0]));
        tr2.appendChild(elText('td', 'vx-num', torows[q][1]));
        b2.appendChild(tr2);
    }
    t2.appendChild(b2);
    wrap.appendChild(t2);

    // 队列面——Note / 插话 / 定时（entries 计数）
    wrap.appendChild(elText('div', 'ch-vp-group', '队列'));
    var t3 = el('table', 'vx-table');
    var b3 = el('tbody');
    var qrows = [
        ['Note', st.note && st.note.entries ? st.note.entries.length : 0],
        ['插话', st.pending && st.pending.entries ? st.pending.entries.length : 0],
        ['定时', st.delay && st.delay.entries ? st.delay.entries.length : 0]
    ];
    for (var z = 0; z < qrows.length; z++) {
        var tr3 = el('tr');
        tr3.appendChild(elText('td', 'vx-name', qrows[z][0]));
        tr3.appendChild(elText('td', 'vx-num', String(qrows[z][1])));
        b3.appendChild(tr3);
    }
    t3.appendChild(b3);
    wrap.appendChild(t3);
    box.appendChild(wrap);
}
