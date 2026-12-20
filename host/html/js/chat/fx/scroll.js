// ═══════════════════════════════════════════
// chat/fx/scroll.js —— 对话区滚动自持层（独立功能件 A168）
//
// 规格：design-ch4-frontend-scroll.md —— §一 滚轮兜底转发 · §二 自绘滚动带
// 启动：由 fx/registry.js 的 fxBoot 统一调用 chatScrollInit（脚本加载不自启，DOM 已就绪）
//     本件自持 DOM 引用，不依赖其它件的全局变量
//
// 最简口径（2026-10-03 莎定；A179 收口）：
//   · 对话区行只有两种形态——**气泡**（.chat-bubble）与**朴素件**（.chat-plain）
//     → 刻度分类走单一判据 scrollTickRole()：按行 `data-type` 查块声明表（registry.js 的 tickRole），
//       不探测行类名、不复刻旧实现的展开 / 折叠分档与排除表
//   · 刻度合并（A222 · 2026-10-11 莎定）——连续同 `data-type` 的可见行折叠成**一段刻度**
//     （合并键 = data-type，非 tick 角色——retry / error / inject_report 角色同为 reply 但刻度色各异）；
//     段内任一行带 `.err` → 整段标红；空档 / 异类行天然断段
//   · 精简态（#chatMsgs.core-only）——内容过滤不动带体外观：刻度按**全集**行绘制（隐藏行也收），
//     坐标与全量高由重建时的**临时解过滤实测**取得（测完即复原，见 bandMeasureCoreOnly）——
//     隐藏行 display:none 无从实测、保留行又已是压缩高，纯推算补不上续期间新增的行；
//     内容被过滤到不足一屏时带体照常显示、视口框满高——带体是会话全景地图，先于内容过滤（2026-11-08 莎定）
//   · 基本算法与渲染规则继承旧实现——几何比例映射（带体高 ↔ 内容高）+ 既有 CSS .sb-tick 规则
//     （`user-sys` 一道 = 系统注入块 systemautomessage 的刻度曲线镜像——A219）
//   · #chatMsgs.scrollTop 是唯一滚动执行器——本件只读写它，不产生消息、不改业务状态
// ═══════════════════════════════════════════

// ── DOM 引用 ─────────────────────────────────
var bandMsgs = document.getElementById('chatMsgs');
var bandBox = document.getElementById('chatScrollBand');
var bandThumb = document.getElementById('sbThumb');
var bandTicks = document.getElementById('sbTicks');
var bandScopes = document.getElementById('sbScopes');

// ── 常量 ─────────────────────────────────────
var BAND_MIN_THUMB = 24;    // 指示块最小高——内容极长时仍可抓取
var BAND_MIN_TICK = 2;      // 刻度最小高——比例算出的值过小时保底可见
var BAND_TICK_HIT = 6;      // 刻度命中半径——刻度线仅 2px，点击走带体坐标就近判定
var BAND_REBUILD_MS = 50;   // 刻度重建节流——展开 / 折叠属高频属性变化，合并到一帧后处理
var BAND_GEOM_MS = 120;     // 几何刷新节流——流式增量（行内文本增长）不重建刻度表，只重算坐标

// ── 状态 ─────────────────────────────────────
var bandItems = [];              // 行表 [{ row, role, type, hidden }]——全集（含精简态隐藏行）；重建时机 = 子节点 / 展开态变化（A222 起供区段底色）
var bandSegs = [];               // 刻度段表 [{ row, last, type, err, scope }]——连续同 data-type 行折叠成段（A222）
var bandGeo = { fullH: 0 };      // 全显态内容总高缓存——精简态隐藏行无布局，带体照此分母映射以保住全量外观
var bandDragging = false;
var bandRebuildTimer = null;
var bandGeomTimer = null;        // 轻量几何刷新节流（只重算坐标，不重建刻度表）

// ═══ §一 滚轮兜底转发 ═══
// 滚轮默认视为「滚动对话区」——鼠标落在任何非滚动面上都生效（两侧空白 / 标题栏 / 状态条 / 按钮区）。
// 🔴 豁免登记制：新增可滚动面必须在此登记一行，否则该面的滚轮会被本层吞掉（转去滚对话区）。
// 2026-11-15 增补 `.ch-viewpanel`（视图模式面板——29 条目超出 72vh 内滚）与 `.ctx-popover`（前文弹层）：
//   用户报「鼠标放在展开的面板里滚轮，滚的是外面的会话窗口」——这两个面自身可滚，滚轮必须留给自己。
var WHEEL_EXEMPT = '.note-popover, .delay-popover, .ch-viewpanel, .ctx-popover, .chat-think .ct-body, .chat-think .ct-full, textarea';

/// 滚轮增量归一——像素 / 行 / 页三态（页高缺省 400）
function wheelDelta(deltaY, deltaMode, pageH) {
    var d = deltaY || 0;
    if (deltaMode === 1) {
        return d * 16;
    }
    if (deltaMode === 2) {
        return d * (pageH > 0 ? pageH : 400);
    }
    return d;
}

/// 当前滚动面——替代视图（body.vm-alt）滚 #chatViewAlt，否则滚 #chatMsgs。
/// 带体本身常显且恒走「全部视图」的固定刻度快照；只有「滚谁 / 指示块比例」按当前面走。
function bandInAlt() {
    return !!(typeof document !== 'undefined' && document.body && document.body.classList && document.body.classList.contains('vm-alt'));
}
function bandActiveBox() {
    if (bandInAlt()) {
        var alt = document.getElementById('chatViewAlt');
        if (alt) { return alt; }
    }
    return bandMsgs;
}

/// 滚轮驱动目标——替代视图（body.vm-alt）里消息流隐藏，滚轮改驱动 #chatViewAlt
/// （2026-11-15 用户报：替代视图里滚动条拖动能用、滚轮没用——原实现恒把滚轮转给隐藏的 #chatMsgs）
function bandWheelTarget() {
    return bandActiveBox();
}

/// 兜底转发——目标不在豁免面、也不在当前滚动面内时接管滚轮，驱动当前滚动面
function wheelForward(e) {
    var box = bandWheelTarget();
    if (!box || !e) {
        return;
    }
    if (e.ctrlKey === true) {
        // Ctrl+滚轮 = 浏览器缩放——不接管
        return;
    }
    var t = e.target;
    if (t && typeof t.closest === 'function') {
        if (t.closest(WHEEL_EXEMPT)) {
            // 豁免面自己滚
            return;
        }
        if (t.closest('#chatMsgs') || t.closest('#chatViewAlt')) {
            // 对话区 / 替代视图内——走原生滚动
            return;
        }
    }
    if (typeof e.preventDefault === 'function') {
        e.preventDefault();
    }
    box.scrollTop = box.scrollTop + wheelDelta(e.deltaY, e.deltaMode, box.clientHeight);
}

// ═══ §二 自绘滚动带 ═══

/// 刻度角色——单一判据：按行声明的 `data-type` 查块声明表（registry.js 的 tickRole 取用口）；
/// 旧实现按行语义类探测（user / roundsum / tool / reason）——新增块型必漏，A179 收口
function scrollTickRole(row) {
    var type = '';
    if (row && typeof row.getAttribute === 'function') {
        type = row.getAttribute('data-type') || '';
    }
    return tickRole(type);
}

/// 块型——行元素 data-type（刻度按块型取色与渐变参数；缺属性 → 空串）
function bandRowType(row) {
    if (row && typeof row.getAttribute === 'function') {
        return row.getAttribute('data-type') || '';
    }
    return '';
}

/// 刻度收集——对话区每个 .chat-row 收一条（**全集**：精简态隐藏行也收，带体是全景地图，外观不随内容过滤缩水）；
/// 隐藏标记 hidden=true（真实浏览器 display:none → offsetParent 为 null；vm 测试无布局属性 undefined → 视为可见）；
/// 推送序即渲染序，本件不排序；刻度折叠（连续同 data-type 并段）在其后由 bandFoldSegs 完成（A222）
function bandCollect() {
    var out = [];
    if (!bandMsgs) {
        return out;
    }
    var rows = bandMsgs.querySelectorAll('.chat-row');
    for (var i = 0; i < rows.length; i = i + 1) {
        out.push({ row: rows[i], role: scrollTickRole(rows[i]), type: bandRowType(rows[i]), hidden: rows[i].offsetParent === null });
    }
    return out;
}

/// 过滤态判定——#chatMsgs 带 .core-only（旧测试面兼容）或整页处于替代视图（body.vm-alt，2026-11-15）
/// 替代视图里消息流被隐藏（滚动带同时隐藏）——几何全部作废，切回「全部」时整体重建
function bandCoreOnly() {
    if (typeof document !== 'undefined' && document.body && document.body.classList && document.body.classList.contains('vm-alt')) {
        return true;
    }
    return !!(bandMsgs && bandMsgs.classList && bandMsgs.classList.contains('core-only'));
}

/// 行几何缓存——可见行记下**全量布局**的内容坐标与真实高；
/// 🔴 精简态不可直接实测（保留行已是压缩布局、隐藏行无布局），改走**测量期临时解除过滤** → bandMeasureCoreOnly
function bandCacheGeom() {
    if (!bandMsgs) {
        return;
    }
    // 🔒 窗口化模式（2026-11-20 第二轮）——刻度几何走 view-window.js 的固定快照：
    // 建模型时一次算好（纯 estH），滚到哪都不变；**不逐行 getBoundingClientRect**（那正是
    // 「滑到哪算到哪」的根因，还会随骨架↔真行替换触发布局）。总分母同样取快照总高。
    if (typeof walBandActive === 'function' && walBandActive()) {
        bandGeo.fullH = walBandMapH();
        return;
    }
    // 替代视图（2026-11-15）——消息流隐藏、滚动带隐藏，不缓存几何（切回「全部」时整体重建）
    if (typeof document !== 'undefined' && document.body && document.body.classList && document.body.classList.contains('vm-alt')) {
        return;
    }
    if (bandCoreOnly()) {
        bandMeasureCoreOnly();
        return;
    }
    var rows = bandMsgs.querySelectorAll('.chat-row');
    for (var i = 0; i < rows.length; i = i + 1) {
        if (rows[i].offsetParent === null) {
            continue;
        }
        rows[i].__bandTop = bandContentY(rows[i]);
        rows[i].__bandH = rows[i].getBoundingClientRect().height;
    }
    if (bandMsgs.scrollHeight > 0) {
        bandGeo.fullH = bandMsgs.scrollHeight;
    }
}

/// 精简态缓存补全——新到 / 重绘的行在过滤布局里实测不出全量坐标，按 **DOM 序**接在「已知下沿」之后推算：
/// 行高可实测（列宽未变，像素高与全量态一致）；坐标 = 前序已知下沿（有缓存行取缓存底，缺省沿用推进值）。
/// 隐藏且无缓存的行高度不可知——不写缓存，留给 bandTicksSync 的段推进兜底
function bandFillCacheCoreOnly() {
    if (!bandMsgs) {
        return;
    }
    var rows = bandMsgs.querySelectorAll('.chat-row');
    var bottom = 0;
    for (var i = 0; i < rows.length; i = i + 1) {
        var r = rows[i];
        if (typeof r.__bandTop === 'number') {
            var known = r.__bandTop + ((typeof r.__bandH === 'number') ? r.__bandH : 0);
            if (known > bottom) {
                bottom = known;
            }
            continue;
        }
        if (r.offsetParent === null) {
            continue;
        }
        var h = r.getBoundingClientRect().height;
        if (h <= 0) {
            continue;
        }
        r.__bandTop = bottom;
        r.__bandH = h;
        bottom = bottom + h;
    }
    // 全量高随新内容增长（分母不缩水，新刻度才落得进底部）
    if (bottom > bandGeo.fullH) {
        bandGeo.fullH = bottom;
    }
}

/// 精简态几何测量——**临时解除内容过滤**，按真实全量布局测一遍全部行：
/// 被隐藏的行（reason / toolcard / roundsum / systemautomessage…）在过滤态 display:none 无从实测；
/// 精简态改高的行（inject_report 收起明细两栏与工具组）实测出来的也不是全量高——两者只有解过滤才拿得到。
/// 测完立刻复原类与滚动位置：同一 JS 任务内完成，不产生可见闪烁。
/// 这正是「切一次全部再切回精简才显示实际情况」的根因所在——此前靠切类瞬间的快照 + 增量推算，
/// 精简态续期间新增的隐藏行永远补不上坐标（2026-11-08）
function bandMeasureCoreOnly() {
    if (!bandMsgs) {
        return;
    }
    var st = bandMsgs.scrollTop;
    var cls = bandMsgs.className;
    bandMsgs.classList.remove('core-only');
    var rows = bandMsgs.querySelectorAll('.chat-row');
    for (var i = 0; i < rows.length; i = i + 1) {
        var h = rows[i].getBoundingClientRect().height;
        if (h <= 0) {
            continue;
        }
        rows[i].__bandTop = bandContentY(rows[i]);
        rows[i].__bandH = h;
    }
    if (bandMsgs.scrollHeight > 0) {
        bandGeo.fullH = bandMsgs.scrollHeight;
    }
    bandMsgs.className = cls;
    bandMsgs.scrollTop = st;
    // 解过滤后仍测不出的行（零高 / 无布局环境）——按 DOM 序接已知下沿推算兜底
    bandFillCacheCoreOnly();
}

/// 行内容坐标（**全量布局坐标系**）——精简态一律取缓存（含可见行：其实测已是压缩坐标）；
/// 全显态可见行实测；精简态无缓存行给 0（由 bandTicksSync 段推进兜底）
function bandRowTop(row) {
    if (!row) {
        return 0;
    }
    // 🔒 窗口化模式——直接取固定快照（按 data-wal 索引），不读 DOM 几何
    if (typeof walBandActive === 'function' && walBandActive()) {
        return walBandRowTop(row);
    }
    var hasCache = (typeof row.__bandTop === 'number');
    if (bandCoreOnly()) {
        return hasCache ? row.__bandTop : 0;
    }
    if (row.offsetParent !== null) {
        return bandContentY(row);
    }
    return hasCache ? row.__bandTop : 0;
}

/// 行高（像素高跨态一致）——有缓存取缓存；否则可见则实测、隐藏给 0
function bandRowHeight(row) {
    if (!row) {
        return 0;
    }
    // 🔒 窗口化模式——固定快照高
    if (typeof walBandActive === 'function' && walBandActive()) {
        return walBandRowH(row);
    }
    var hasCache = (typeof row.__bandH === 'number');
    if (hasCache) {
        return row.__bandH;
    }
    if (row.offsetParent !== null) {
        return row.getBoundingClientRect().height;
    }
    return 0;
}

/// 段几何（内容坐标系）——段顶 = 首行顶，段高 = 末行底 − 首行顶（跨多行段按整段占位，A222）；
/// hidden 标记为 true 且无缓存时 top 返回 null，由 bandTicksSync 用前段推进兜底
function bandSegGeom(seg) {
    if (!seg) {
        return { top: null, h: 0 };
    }
    // 🔒 窗口化固定快照（2026-12-05）——行几何与可见性 / display 无关：
    // 替代视图下 #chatMsgs display:none，每行 offsetParent 都是 null、__bandTop 也不存在
    // （窗口化不写该缓存）；走 hidden 判据会把所有段压成 null → 刻度全部堆在带体顶部
    // （用户报「只看回复时滚动条内容压在一起」的根因）。快照坐标直接按 data-wal 读。
    if (typeof walBandActive === 'function' && walBandActive()) {
        var st = bandRowTop(seg.row);
        var sb = bandRowTop(seg.last) + bandRowHeight(seg.last);
        var sh = sb - st;
        if (sh < 0) {
            sh = 0;
        }
        return { top: st, h: sh };
    }
    var hasCache = (typeof seg.row.__bandTop === 'number');
    if (seg.row.offsetParent === null && seg.last.offsetParent === null && !hasCache) {
        return { top: null, h: 0 };
    }
    var top = bandRowTop(seg.row);
    var bottom = bandRowTop(seg.last) + bandRowHeight(seg.last);
    var h = bottom - top;
    if (h < 0) {
        // 段尾行无缓存（精简态新行未补全）——不给负高，退化到最小刻度
        h = 0;
    }
    return { top: top, h: h };
}

/// 刻度段折叠（A222）——连续同 `data-type` 的可见行并成一段；
/// 合并键 = `data-type`（非 tick 角色——retry / error / inject_report 角色同为 reply 但刻度颜色各异）；
/// 段内任一行带 `.err` → 整段标失败（红优先）；`.tb-scope` 同理（区间感由底块承担，本类仅沿用）
function bandFoldSegs(items) {
    var segs = [];
    for (var i = 0; i < items.length; i = i + 1) {
        var it = items[i];
        var cur = (segs.length > 0) ? segs[segs.length - 1] : null;
        var isErr = !!(it.row.classList && it.row.classList.contains('err'));
        var isScope = !!(it.row.classList && it.row.classList.contains('tb-scope'));
        if (cur !== null && cur.type === it.type) {
            cur.last = it.row;
            if (isErr) {
                cur.err = true;
            }
            if (isScope) {
                cur.scope = true;
            }
        } else {
            segs.push({ row: it.row, last: it.row, type: it.type, err: isErr, scope: isScope });
        }
    }
    return segs;
}

/// 指示块几何——视口框高 = 视口占比，位置按滚动比例（纯函数）
function bandThumbGeom(scrollTop, scrollHeight, clientHeight, bandH) {
    if (scrollHeight <= 0 || clientHeight <= 0 || bandH <= 0) {
        return { top: 0, height: 0 };
    }
    var h = bandH * (clientHeight / scrollHeight);
    if (h < BAND_MIN_THUMB) {
        h = BAND_MIN_THUMB;
    }
    if (h > bandH) {
        h = bandH;
    }
    var max = scrollHeight - clientHeight;
    var top = 0;
    if (max > 0) {
        var r = scrollTop / max;
        if (r < 0) {
            r = 0;
        }
        if (r > 1) {
            r = 1;
        }
        top = (bandH - h) * r;
    }
    return { top: top, height: h };
}

/// 刻度纵坐标——内容坐标 → 带体坐标（同一比例）
function bandTickY(contentY, scrollHeight, bandH) {
    if (scrollHeight <= 0 || bandH <= 0) {
        return 0;
    }
    var y = bandH * (contentY / scrollHeight);
    if (y < 0) {
        y = 0;
    }
    if (y > bandH - 2) {
        y = bandH - 2;
    }
    return y;
}

/// 带体比例 → scrollTop（点击 / 拖拽定位）
function bandRatioToScroll(ratio, scrollHeight, clientHeight) {
    var max = scrollHeight - clientHeight;
    if (max <= 0) {
        return 0;
    }
    var r = ratio;
    if (r < 0) {
        r = 0;
    }
    if (r > 1) {
        r = 1;
    }
    return r * max;
}

/// 块在内容坐标系中的顶部位置——与布局方式无关的通用算法
function bandContentY(node) {
    if (!bandMsgs || !node) {
        return 0;
    }
    var base = bandMsgs.getBoundingClientRect().top - bandMsgs.scrollTop;
    return node.getBoundingClientRect().top - base;
}

/// 带体高——优先实际布局高，回落内联样式（无布局环境取样式值）
function bandHeight() {
    if (!bandBox) {
        return 0;
    }
    if (bandBox.clientHeight > 0) {
        return bandBox.clientHeight;
    }
    return parseFloat(bandBox.style.height) || 0;
}

/// 指示块同步——滚动时唯一更新项（O(1)，不遍历刻度）。
/// 带体恒为「全部视图」的固定地图；指示块语义：
///   全部视图 = #chatMsgs 的视口百分比（滚动条本职）；
///   替代视图（2026-12-05 起）= 当前视口覆盖的**对话区间**——把视图行映射回带体快照坐标
///   （view-alt.js::vmWalRangeFor）。视图是对话的过滤投影，按本视图百分比画会把位置读错
///   （例：代码档滚到中间 ≠ 对话中间）。无行映射的聚合视图（统计 / 环境等）回落到百分比。
function bandThumbSync() {
    if (!bandThumb) {
        return;
    }
    var h = bandHeight();
    if (h <= 0) {
        return;
    }
    var box = bandActiveBox();
    if (!box) {
        return;
    }
    if (bandInAlt() && typeof vmWalRangeFor === 'function'
        && typeof walBandActive === 'function' && walBandActive()) {
        var r = vmWalRangeFor(box);
        var total = (typeof walBandMapH === 'function') ? walBandMapH() : 0;
        if (r && total > 0) {
            var top = h * (r.top / total);
            var th = h * ((r.bottom - r.top) / total);
            if (th < BAND_MIN_THUMB) {
                th = BAND_MIN_THUMB;
            }
            if (th > h) {
                th = h;
            }
            if (top > h - th) {
                top = h - th;
            }
            if (top < 0) {
                top = 0;
            }
            bandThumb.style.top = Math.round(top) + 'px';
            bandThumb.style.height = Math.round(th) + 'px';
            return;
        }
    }
    var g = bandThumbGeom(box.scrollTop, box.scrollHeight, box.clientHeight, h);
    bandThumb.style.top = Math.round(g.top) + 'px';
    bandThumb.style.height = Math.round(g.height) + 'px';
}

/// 刻度几何——块真实像素高按比例映射 + 最小高保底 + 不越过下一条（纯函数）
function bandTickGeom(contentY, realH, nextY, scrollHeight, bandH) {
    if (scrollHeight <= 0 || bandH <= 0) {
        return { top: 0, height: 0 };
    }
    var top = bandTickY(contentY, scrollHeight, bandH);
    var h = bandH * (realH / scrollHeight);
    if (h < BAND_MIN_TICK) {
        h = BAND_MIN_TICK;
    }
    var limit = bandH - top;
    if (nextY >= 0) {
        // 不越过下一条——相邻刻度至少留 1px 间隔
        limit = bandTickY(nextY, scrollHeight, bandH) - top - 1;
    }
    if (limit < BAND_MIN_TICK) {
        // 极端密集（间距不足最小高）——保最小高优先，允许轻微相接
        limit = BAND_MIN_TICK;
    }
    if (h > limit) {
        h = limit;
    }
    return { top: top, height: h };
}

/// 映射分母——全显态 = 实时内容高；精简态 = 全量高缓存（带体保持全量外观，不随内容过滤缩水）
function bandMapHeight() {
    if (!bandMsgs) {
        return 0;
    }
    // 🔒 窗口化模式——分母恒取固定快照总高（walBandMapH 随新行增长；
    // 不依赖 bandGeo.fullH 缓存——替代视图 / 追加行后那份缓存可能滞后）
    if (typeof walBandActive === 'function' && walBandActive()) {
        return walBandMapH();
    }
    if (bandCoreOnly() && bandGeo.fullH > 0) {
        return bandGeo.fullH;
    }
    return bandMsgs.scrollHeight;
}

/// 刻度几何同步——内容或尺寸变化时重建（滚动时不走此路径）
function bandTicksSync() {
    if (!bandTicks || !bandMsgs) {
        return;
    }
    var bandH = bandHeight();
    if (bandH <= 0) {
        return;
    }
    var sh = bandMapHeight();
    var kids = bandTicks.children;
    var n = bandSegs.length;
    var tops = [];
    var his = [];
    var fallback = 0;
    for (var i = 0; i < n; i = i + 1) {
        var s = bandSegGeom(bandSegs[i]);
        var top = s.top;
        if (top === null) {
            // 精简态且无缓存（重建过的行 / 精简态新增行）——压到上一段之后，保底 2px 推进
            top = fallback;
            s.h = 0;
        }
        tops.push(top);
        his.push(s.h);
        fallback = top + Math.max(s.h, 2);
    }
    for (var j = 0; j < kids.length && j < n; j = j + 1) {
        var nextY = (j + 1 < n) ? tops[j + 1] : -1;
        var g = bandTickGeom(tops[j], his[j], nextY, sh, bandH);
        kids[j].style.top = Math.round(g.top) + 'px';
        kids[j].style.height = Math.round(g.height) + 'px';
    }
    bandScopesSync();
}

/// 区段底色同步（2026-10-11 · B 方案）——timeback 域（连续 .tb-scope 行）→ 带上底块；
/// 圆角与 2px 羽化归 CSS（.sb-scope）；几何与刻度同源（比例映射）——区间数少，全量重建代价低
function bandScopesSync() {
    if (!bandScopes || !bandMsgs) {
        return;
    }
    bandScopes.textContent = '';
    var bandH = bandHeight();
    var sh = bandMapHeight();
    if (bandH <= 0 || sh <= 0) {
        return;
    }
    var i = 0;
    while (i < bandItems.length) {
        var r = bandItems[i].row;
        if (!r || !r.classList || !r.classList.contains('tb-scope')) {
            i = i + 1;
            continue;
        }
        var j = i;
        while (j + 1 < bandItems.length) {
            var nx = bandItems[j + 1].row;
            if (!nx || !nx.classList || !nx.classList.contains('tb-scope')) {
                break;
            }
            j = j + 1;
        }
        var topY = bandRowTop(bandItems[i].row);
        var lastRow = bandItems[j].row;
        var botY = bandRowTop(lastRow) + bandRowHeight(lastRow);
        var top = bandH * (topY / sh);
        var bottom = bandH * (botY / sh);
        if (top < 0) { top = 0; }
        if (bottom > bandH) { bottom = bandH; }
        if (bottom - top < 2) { bottom = top + 2; }
        var d = document.createElement('div');
        d.className = 'sb-scope';
        d.style.top = Math.round(top) + 'px';
        d.style.height = Math.round(bottom - top) + 'px';
        bandScopes.appendChild(d);
        i = j + 1;
    }
}

/// 带体几何同步——位置与高度对齐对话区矩形（fixed 浮层，随标题栏 / 输入区高度变化自动跟随）
function bandLayout() {
    if (!bandBox) {
        return;
    }
    // 🔒 带体在所有视图常显（2026-11-20 第三轮）——几何对齐**当前滚动面**：
    // 全部视图 = #chatMsgs，替代视图 = #chatViewAlt（消息流此时 display:none、rect 全 0）。
    var box = bandActiveBox();
    if (!box) {
        return;
    }
    var rect = box.getBoundingClientRect();
    bandBox.style.top = Math.round(rect.top) + 'px';
    bandBox.style.height = Math.round(rect.height) + 'px';
    var overflow = box.scrollHeight - box.clientHeight;
    // 内容未溢出——整带隐藏（机制必需，非审美阈值）；精简态 / 替代视图例外（带体是全景地图，不随内容过滤消失）
    if (rect.height <= 0 || (overflow <= 1 && !bandCoreOnly() && !bandInAlt())) {
        bandBox.classList.remove('on');
        return;
    }
    bandBox.classList.add('on');
    bandThumbSync();
    bandTicksSync();
}

/// 自身类抖动判定——整批记录都只涉及 #chatMsgs 自身的 class 属性（精简态测量期临时解 / 复过滤）；
/// 这类记录不是几何变化，剔除后由视图模式切换（viewModeSwap）显式触发重建，否则测量自激成环
function bandOnlySelfClass(records) {
    if (!records || records.length === 0 || !bandMsgs) {
        return false;
    }
    for (var i = 0; i < records.length; i = i + 1) {
        if (records[i].target !== bandMsgs || records[i].attributeName !== 'class') {
            return false;
        }
    }
    return true;
}

/// 渐进揭示挂起闸（2026-11-18）——切回「全部」/ 回滚 full 的逐行揭示期，
/// 每行 class 变化都会触发本文件三个观察器回调；揭示期整座带体不重建（挂起），
/// 揭示完成由 input.js 落 window.bandRevealSuspended=false 后统一 bandScheduleRebuild 一次。
/// 否则 190 行 × 每行全量遍历 + getBoundingClientRect = 揭示本身之外的大头卡顿。
/// 用 window. 前缀跨文件共享（本脚本与 input.js 同挂 globalThis）。
/// 节流重建——高频属性变化合并到一帧后处理
function bandScheduleRebuild() {
    if (window.bandRevealSuspended) { return; }
    // 🔒 窗口化模式（2026-11-20 第二轮）——刻度固定快照，MutationObserver 触发的重建一律短路：
    // 骨架↔真行替换 / Think 展开都不改刻度；只有显式 bandRebuild（建模型 / 新消息）才重画。
    if (typeof walBandActive === 'function' && walBandActive()) { return; }
    if (bandRebuildTimer !== null) {
        return;
    }
    bandRebuildTimer = setTimeout(function () {
        bandRebuildTimer = null;
        bandRebuild();
    }, BAND_REBUILD_MS);
}

/// 节流几何刷新——**行集不变、行高在变**（流式增量吐字）时用：不重建刻度表，
/// 只重测行几何并重排现有刻度（bandSegs 仍是那几段）
function bandScheduleGeom() {
    if (window.bandRevealSuspended) { return; }
    // 🔒 窗口化模式——几何走固定快照，流式几何刷新短路（不改刻度）
    if (typeof walBandActive === 'function' && walBandActive()) { return; }
    if (bandGeomTimer !== null) {
        return;
    }
    bandGeomTimer = setTimeout(function () {
        bandGeomTimer = null;
        bandRefreshGeom();
    }, BAND_GEOM_MS);
}

/// 几何刷新——全显态行高实时可测，直接重排；精简态必须重测缓存（可见行在被收起明细后是压缩高）
function bandRefreshGeom() {
    if (!bandMsgs) {
        return;
    }
    if (bandCoreOnly()) {
        bandCacheGeom();
    }
    bandLayout();
}

/// 刻度重建——刻度表刷新 + 刻度元素重建 + 全量几何同步
function bandRebuild() {
    bandCacheGeom();
    bandItems = bandCollect();
    bandSegs = bandFoldSegs(bandItems);
    if (bandTicks) {
        bandTicks.textContent = '';
        for (var i = 0; i < bandSegs.length; i = i + 1) {
            var d = document.createElement('div');
            var seg = bandSegs[i];
            var cls = 'sb-tick';
            // 失败（红）/ timeback 域内（粉）——段级标记（段内任一条即标）；红由 CSS 事后覆盖（不盖红）
            if (seg.err) { cls = cls + ' err'; }
            if (seg.scope) { cls = cls + ' tb-scope'; }
            // 行级主题色（A320）——段首行带 --gc-color 时整段刻度取该色并挂 gc-tint（无该变量的页面照旧走块型色）
            var tint = '';
            if (seg.row && seg.row.style) {
                tint = seg.row.style.getPropertyValue('--gc-color');
            }
            if (tint && tint.length > 0) {
                cls = cls + ' gc-tint';
                d.style.setProperty('--gc-color', tint);
            }
            d.className = cls;
            d.setAttribute('data-type', seg.type || '');
            bandTicks.appendChild(d);
        }
    }
    bandScopesSync();
    bandLayout();
}

/// 按带体纵坐标定位——替代视图走「对话位置 → 本视图最近行」（2026-12-05）：
/// 带体是全部视图的固定地图，点/拖它得到 0..1 的对话位置；替代视图据此滚到本视图里
/// 覆盖该位置的行（行被过滤掉时取前后最近）。无行映射的聚合视图保持纯百分比映射。
function bandSeek(clientY) {
    if (!bandBox) {
        return;
    }
    var box = bandActiveBox();
    if (!box) {
        return;
    }
    var rect = bandBox.getBoundingClientRect();
    var bandH = bandHeight();
    if (bandH <= 0) {
        return;
    }
    var th = 0;
    if (bandThumb && typeof bandThumb.getBoundingClientRect === 'function') {
        th = bandThumb.getBoundingClientRect().height;
    }
    var span = bandH - th;
    var r = 0;
    if (span > 0) {
        r = (clientY - rect.top - th / 2) / span;
    }
    if (bandInAlt() && typeof vmWalSeek === 'function' && vmWalSeek(r)) {
        return;
    }
    box.scrollTop = bandRatioToScroll(r, box.scrollHeight, box.clientHeight);
}

/// 刻度就近命中——光标 ±6px 内最近刻度（刻度线太细，不挂指针事件）
function bandTickIndexAt(clientY) {
    if (!bandBox || !bandMsgs) {
        return -1;
    }
    var bandH = bandHeight();
    if (bandH <= 0) {
        return -1;
    }
    var rect = bandBox.getBoundingClientRect();
    var sh = bandMapHeight();
    var best = -1;
    var bestD = BAND_TICK_HIT;
    for (var i = 0; i < bandSegs.length; i = i + 1) {
        var y = bandTickY(bandRowTop(bandSegs[i].row), sh, bandH) + rect.top;
        var d = Math.abs(y - clientY);
        if (d <= bestD) {
            bestD = d;
            best = i;
        }
    }
    return best;
}

/// 跳转到第 idx 条刻度（顶部留 8px 余量）
/// 带体恒为「全部视图」固定地图：先算该刻度在带体里的比例 r（bandRowTop / 固定总高），
/// 再滚**当前滚动面**的同一比例——全部视图滚 #chatMsgs（窗口化下用坐标桥精确落行），
/// 替代视图滚 #chatViewAlt（纯百分比，不切视图、不重算刻度）。
function bandJumpTo(idx) {
    if (idx < 0 || idx >= bandSegs.length) {
        return;
    }
    var row = bandSegs[idx].row;
    if (!row) {
        return;
    }
    var sh = bandMapHeight();
    var top = bandRowTop(row);
    var r = (sh > 0) ? (top / sh) : 0;
    if (r < 0) { r = 0; }
    if (r > 1) { r = 1; }
    var box = bandActiveBox();
    if (!box) {
        return;
    }
    if (bandInAlt()) {
        // 替代视图（2026-12-05）——刻度对应的对话行 → 本视图里最近的行：
        // 该行在视图里通常存在（filter / code 档），被过滤掉时取前后最近，语义 = 「跳到这段内容附近」。
        // 无行映射的聚合视图回落到纯百分比映射。
        var wi = parseInt(row.getAttribute('data-wal') || '-1', 10);
        if (wi >= 0 && typeof vmWalJumpTo === 'function' && vmWalJumpTo(wi)) {
            return;
        }
        box.scrollTop = bandRatioToScroll(r, box.scrollHeight, box.clientHeight);
        return;
    }
    // 全部视图 + 窗口化——坐标桥把固定快照坐标换回 DOM 坐标，精确落行
    if (typeof walBandActive === 'function' && walBandActive() && typeof walBandDomY === 'function') {
        box.scrollTop = walBandDomY(top) - 8;
        return;
    }
    if (bandCoreOnly() && row.offsetParent === null) {
        var max = box.scrollHeight - box.clientHeight;
        if (sh > 0 && max > 0) {
            box.scrollTop = r * max - 8;
        } else {
            box.scrollTop = box.scrollHeight;
        }
        return;
    }
    box.scrollTop = top - 8;
}

/// 带体按下——命中刻度则跳该条，否则按比例定位并进入拖拽
function bandPointerDown(e) {
    if (!bandBox || !bandMsgs) {
        return;
    }
    var idx = bandTickIndexAt(e.clientY);
    if (idx >= 0) {
        bandJumpTo(idx);
    } else {
        bandSeek(e.clientY);
    }
    bandDragging = true;
    bandBox.classList.add('dragging');
    if (typeof bandBox.setPointerCapture === 'function' && e.pointerId !== undefined) {
        bandBox.setPointerCapture(e.pointerId);
    }
    if (typeof e.preventDefault === 'function') {
        e.preventDefault();
    }
}

/// 带体拖动——拖拽中持续按纵坐标定位
function bandPointerMove(e) {
    if (!bandDragging) {
        return;
    }
    bandSeek(e.clientY);
}

/// 带体释放——结束拖拽（高亮走 .dragging 类，与 hover 同源）
function bandPointerUp() {
    bandDragging = false;
    if (bandBox) {
        bandBox.classList.remove('dragging');
    }
}

/// 初始化——滚轮兜底注册 + 带体事件绑定 + 观察器（子节点 / 展开态变化重建，尺寸变化重排）
function chatScrollInit() {
    document.addEventListener('wheel', wheelForward, { passive: false });
    if (bandMsgs) {
        bandMsgs.addEventListener('scroll', bandThumbSync);
    }
    // 带体在所有视图常显——替代视图 #chatViewAlt 的滚动也驱动指示块（与 MutationObserver 无关，独立挂载）
    var altBox = document.getElementById('chatViewAlt');
    if (altBox) {
        altBox.addEventListener('scroll', bandThumbSync, { passive: true });
    }
    if (bandMsgs && typeof MutationObserver === 'function') {
        // 子节点变化（新块 / 清区重绘）——节流重建
        var mo = new MutationObserver(function () {
            bandScheduleRebuild();
        });
        mo.observe(bandMsgs, { childList: true });
        // 展开 / 折叠（details[open]）与高度档（思考块 .full）——节流重建；
        // 自身 class 记录（精简态测量期临时摘 / 挂 .core-only）剔除——真切换由视图模式切换（viewModeSwap）显式触发
        var ma = new MutationObserver(function (records) {
            if (bandOnlySelfClass(records)) {
                return;
            }
            bandScheduleRebuild();
        });
        ma.observe(bandMsgs, { attributes: true, subtree: true, attributeFilter: ['open', 'class'] });
        // 🔴 行内内容变化（流式增量吐字 / markdown 逐帧重绘）——行集不变、行高在涨，前两个观察面都看不见
        // （childList 只看直接子节点、attributes 只看 open / class），表现为「流式输出时带体刻度纹丝不动」。
        // 走轻量几何刷新（只重算坐标，不重建刻度表）
        var mc = new MutationObserver(function () {
            bandScheduleGeom();
        });
        mc.observe(bandMsgs, { childList: true, subtree: true, characterData: true });
    }
    if (typeof ResizeObserver === 'function' && bandMsgs) {
        var ro = new ResizeObserver(function () {
            bandLayout();
        });
        ro.observe(bandMsgs);
    }
    if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
        window.addEventListener('resize', bandLayout);
    }
    if (bandBox) {
        bandBox.addEventListener('pointerdown', bandPointerDown);
    }
    // 拖拽三事件挂 document——指针捕获失败 / 拖出带体时仍能收口
    document.addEventListener('pointermove', bandPointerMove);
    document.addEventListener('pointerup', bandPointerUp);
    document.addEventListener('pointercancel', bandPointerUp);
    bandRebuild();
}
