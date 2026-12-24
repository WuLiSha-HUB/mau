// ═══════════════════════════════════════════
// chat/persist.js —— 持久对话区（契约 §12.2 ② · §12.3）
//
// 定位：持久区的唯一应用入口。**无键、无配对、无排序**——按到达顺序挂载（推送序即渲染序）。
//
// 两种模式（帧内 persist.mode）：
//   full   —— 清区整体重绘（连接首帧 / 重连 / 新会话重置后重发）
//   append —— 逐条追加（新持久条目）
//
// 边界：块函数只产出元素（素材零全局状态）；挂载、滚动跟随归本层。
//       自动切换（user 块 → 流式区 / roundsum → 输入区）由本层在**追加路**触发——判据取持久区新块，不按指令。
//       本层不判流式结束、不判换手、不配对——契约 D「前端 = 纯渲染」。
//       兜底件（未识别 type / 渲染异常）→ `lib/fallback.js`（两区共用，A178 归位）
// ═══════════════════════════════════════════

// ── type 归一（前端视觉口径 · 2026-10-05）─────────────────────
// `gap_text`（工具轮间隙文本）与 `text`（正式回复）在前端**视觉同形**——同气泡形态 / 同行语义 /
// 同 MD 填充件；语义区分（QQ `/last` 只取正式回复 · 会话存档不进间隙文本）由**后端消费方**承担。
// 前端零业务效果 → 收包即归一，不设第二件、不设第二张分型表。
// 新增同形 type：本表登记一行即可。
var TYPE_ALIAS = {
    'gap_text': 'text'
};

/// 类型归一——收包后第一个动作（`persistAppend` 内逐条调用；full / append 两路同经此）
function normalizeType(t) {
    return TYPE_ALIAS[t] || t;
}

/// 持久区容器——对话区
function persistContainer() {
    return document.getElementById('chatMsgs');
}

/// 持久段入口——按帧内 mode 分派（full 先清后绘 / append 逐条追加）
function persistApply(seg) {
    if (!seg) {
        return;
    }
    var items = seg.items || [];
    if (seg.mode === 'full') {
        // 全量重绘 = 历史重放（连接首帧 / 重连 / 新会话）——不触发自动切换
        persistFull(items);
        // 端点标签对账（会话级模型作用域）——新会话在重绘同时重置了后端覆盖，
        // 标签与本地镜像随之回端点默认；编辑 / 回滚也走 full，后端未变则对账为零动作。
        if (typeof apiRoleRefresh === 'function') {
            apiRoleRefresh();
        }
        return;
    }
    // 追加路 = 新块到达——按块型做自动切换（**人工** user 才切流式；系统注入零动作——见 persistAutoSwap）
    persistAppend(items, true);
}

/// 全量重绘——清空后按序重建，并强制滚底（内容整体换过，跟随复位）
function persistFull(items) {
    var box = persistContainer();
    if (!box) {
        return;
    }
    // 思考临时块（消息流内）先摘——全量重绘整清容器会把它变成脱管节点；live 帧随后按 id 自愈重建
    if (typeof thinkSealedMark === 'function') {
        thinkSealedMark('');
    }
    if (typeof thinkLiveClear === 'function') {
        thinkLiveClear();
    }
    // 浮出的节点操作条先收起（2026-11-15 v9）——全量重绘会换掉锚点气泡，条留在 body 上会变孤件
    if (typeof hideNodeActions === 'function') {
        hideNodeActions();
    }
    // 渐进揭示单例守卫（2026-11-18）——全量重绘换掉整棵树，在途揭示引用的旧节点已脱管，先作废
    if (typeof allRevealCancel === 'function') {
        allRevealCancel();
    }
    box.textContent = '';
    if (typeof vmIndexReset === 'function') {
        vmIndexReset();   // 替代视图数据源同步清空（全量重绘 = 历史换过一遍）
    }
    // 批量 append 期间把容器摘出布局（2026-11-19）——新会话页 / 回滚 / 重连首帧走这里，
    // 逐条 appendChild 若容器可见，每条都触发布局：R喵喵喵 1995 行实测 persistAppend=1865ms，
    // display:none 包裹后 460ms。这是「显示后浏览器半天操作不了」两条巨型 longtask 的主因。
    // full 路 follow 采样读到 0 → 不跟随，正合 full「强制滚底」语义；后续读几何都在恢复可见后。
    var _fullPrevDisplay = box.style.display;
    box.style.display = 'none';
    thinkLazyReset();   // 新一轮重绘——丢弃上一轮观察器（旧节点已脱管）
    // 窗口化渲染（2026-11-20 · 左右解耦）——display:none 期间只建「骨架 + 尾部种子窗口」：
    // 全部行先以固定高骨架撑起真实总高（带体第一次绘制即全量刻度），再逐帧把底部窗口换成真实行。
    // 旧路径（persistAppend 建全部真行）在 1082 行 / 34254 节点时恢复可见那一瞬要付 1580ms 布局。
    try {
        if (typeof walBegin === 'function') {
            walBegin(items);
        } else {
            persistAppend(items);
            thinkLazySetup(box);   // 兜底（窗口化件未加载）：尾部 30 条展开、更早压缩
        }
    } finally {
        box.style.display = _fullPrevDisplay;
    }
    if (typeof walBegin !== 'function') {
        thinkLazyObserve(box);   // 恢复可见后挂观察器：滚到才展开（窗口化路径由 wal 在窗口变化时挂）
    }
    tbScopeMark();
    // 🔒 固定刻度（2026-11-20 第二轮）——窗口化模式在恢复可见后、揭示前画**一次**带体：
    // 几何走 view-window.js 的固定快照（纯 estH，建模型时算好），此后窗口滑动不再重算——
    // 右侧全程是一张稳定的全景地图，不会「滑到哪算到哪」。
    if (typeof walBandRebuildOnce === 'function' && typeof wal !== 'undefined' && wal.active) {
        walBandRebuildOnce();
    }
    // all 视图跳过 scrollBottomNow（2026-11-19）——revealAllView 的 step 每帧 setBottom 已滚底、
    // finish 自然完成分支也滚底，语义完整；这里再读一次全高 scrollHeight = 1995 行强制全表布局
    // 实测 1666ms 巨型 longtask，正是「显示后浏览器半天操作不了」的元凶。替代视图消息流
    // display:none，读 0 便宜，照常滚底。
    var _inAllView = (typeof viewMode === 'undefined') || (viewMode === 'all');
    if (!_inAllView) {
        scrollBottomNow();
    }
    if (typeof vmAltReset === 'function') {
        vmAltReset();    // 当前若在替代视图 → 立即重绘（不等防抖，元凶已否）
    }
    // 渐进揭示（2026-11-19）——回滚 / 重连 / new 会话的 full 帧同样整屏一次上屏；
    // 仅在「全部」视图（消息流可见）时启用，替代视图由 vmAltReset 接管、消息流本就隐藏不揭示。
    if (typeof viewMode !== 'undefined' && viewMode === 'all' && typeof revealAllView === 'function') {
        revealAllView();
    }
}

/// 追加——逐条渲染挂载；**功能隔离**：单块渲染异常不中断整批（异常块落可见错误气泡）
/// auto=true 时按新块类型做输入区 / 流式区自动切换（仅追加路传入；full 重放不触发）
function persistAppend(items, auto) {
    var box = persistContainer();
    if (!box || !items || items.length === 0) {
        return;
    }
    // 跟随判定前置——**追加前**采样视口位置（追加后采样会被新块自身高度顶出阈值；2026-10-06 判例）
    // 2026-11-15：判据统一走 followWanted（跳底按钮点亮 = 持续跟随；熄灭 = 仅贴底时跟）
    var follow = (typeof followWanted === 'function') ? followWanted(box) : scrollWanted();
    var sealed = false;   // 本批是否有持久块收口了同段实时块（v7——决定是否立即重绘）
    for (var i = 0; i < items.length; i++) {
        // type 归一——收包后第一个动作：此后所有 type 消费（判据 / 分派 / 兜底）都在归一口径上
        if (items[i]) {
            items[i].type = normalizeType(items[i].type);
        }
        // 视图层缓存——替代视图的数据源（只存条目引用；渲染函数按需重建 DOM）
        if (items[i] && typeof vmIndexPush === 'function') {
            vmIndexPush(items[i]);
        }
        // 同段实时退场（2026-11-15 v7）——持久块落地即收口，防「实时 + 持久」两份同屏
        // （用户报：一段输入完后相同段出现又很快消失；reason→thinksse · text→replysse）
        if (items[i] && typeof vmAltLiveSeal === 'function' && vmAltLiveSeal(items[i].type)) {
            sealed = true;
        }
        // 自动切换——两个节点各一次（判据取持久区新块，不按指令）：
        //   人工 user 块 = 我的输入已落前文 → 切流式看流；roundsum = 本轮结算 → 切回输入
        if (auto) {
            persistAutoSwap(items[i]);
        }
        // 轮末块不显示（2026-11-15 v6 用户要求）——roundsum / roundsummary 在「全部」里也先不挂 DOM：
        // 数据仍在 vmItems（轮览 / 简报 / 统计等重组面照常消费），autoSwap 照旧（本轮结算 → 切回输入态）
        if (items[i] && (items[i].type === 'roundsum' || items[i].type === 'roundsummary')) {
            continue;
        }
        var node = null;
        try {
            node = persistRender(items[i]);
        } catch (e) {
            node = buildRenderErrorBlock(items[i], e);
        }
        if (node) {
            box.appendChild(node);
            // Think 默认档（2026-11-15）——块渲染件不持全局态；挂载层按开关统一切 .full（默认展开）
            if (typeof thinkCollapseApplyNode === 'function') {
                thinkCollapseApplyNode(node);
            }
            // 窗口化行模型登记（2026-11-20）——新行纳入模型（真行已挂好），窗口吃到尾部
            if (typeof walAppendNode === 'function') {
                walAppendNode(node, items[i]);
            }
            // 持久思考块到达 = 消息流内临时块退场（同一段思考只留一份）；
            // 同时记下该段全文——迟到 / 同批回放的 live.thinksse 不再重建临时块（双份防御）
            if (items[i].type === 'reason') {
                if (typeof thinkSealedMark === 'function') {
                    thinkSealedMark((items[i].payload && items[i].payload.text) || '');
                }
                if (typeof thinkLiveClear === 'function') {
                    thinkLiveClear();
                }
            }
            // 新一轮用户输入 = 上一段思考的落块标记退场（新段与它无关）
            if (items[i].type === 'user' && typeof thinkSealedMark === 'function') {
                thinkSealedMark('');
            }
            // 工具决策块到达 = 消息流内 toolcallsse 临时块退场（同一段不留两份；live empty 帧随后同效）
            if (items[i].type === 'toolcalls' && typeof toolcallsLiveClear === 'function') {
                toolcallsLiveClear();
            }
        }
    }
    // 思考临时块保持在末尾——它承载「本轮最新内容」，永远排在已落块之后
    if (typeof thinkLiveRaise === 'function') {
        thinkLiveRaise();
    }
    // 工具决策流临时块同保持末尾（语义同 thinkLiveRaise——本轮最新内容排在已落块之后）
    if (typeof toolcallsLiveRaise === 'function') {
        toolcallsLiveRaise();
    }
    tbScopeMark();
    if (follow) {
        scrollFollow();
    }
    // 替代视图刷新——当前不是「全部」时：filter 档增量追加 / 其余档防抖重绘（v3.1）
    // v7：append 路若有持久块收口了同段实时块 → 立即重绘（同任务替换，不留「实时消失 → 持久出现」空窗）
    if (auto && sealed && typeof vmAltReset === 'function') {
        vmAltReset();
    } else if (typeof vmAltNotify === 'function') {
        vmAltNotify(items);
    }
}

/// 自动切换——按新块切输入区 / 流式区（追加路专用；同态零动作 = 幂等）
/// 2026-11-15 用户要求：**取消 user → 流式的自动跳转**——流式区只由用户点开关进入，不主动点就不切；
/// 保留 roundsum → 输入（本轮结算，放行输入）。
/// 🔴 系统注入块（type=systemautomessage · A219）**零动作**——不抢视线、不打断输入：输入区与流式区同区互斥，
///    切走输入区等于把用户正在打的字挤下屏。系统注入照常落持久区与滚动带，只是不动临时区。
function persistAutoSwap(item) {
    if (typeof chatLiveShow !== 'function') {
        return;
    }
    var type = item ? item.type : '';
    if (type === 'roundsum') {
        chatLiveShow(false);
    }
}

/// 单条渲染——type 直指渲染函数；未登记 type → 兜底报错气泡（lib/fallback.js，两区共用）
function persistRender(item) {
    if (!item) {
        return null;
    }
    var fn = PERSIST_RENDERERS[item.type];
    if (typeof fn !== 'function') {
        return buildUnknownBlock(item);
    }
    // 第二参 = 整条条目——块级字段取用口（如 text 块操作条读 msgIndex 定回滚 / 分支切点）
    return fn(item.payload || {}, item);
}

/// timeback 域区间标记——从 `timeback-start` 行到 `timeback-back` 行之间（**不含两端**）的块加 `.tb-scope`（气泡描边转粉）；
/// 两端工具卡保持原色；失败块（`.err`）由 CSS 事后覆盖为红（红优先，粉不盖红）。
/// 每次渲染后全量重标（重放 / 追加同路）——行数有限，O(n) 可接受。
function tbScopeMark() {
    var box = persistContainer();
    if (!box) {
        return;
    }
    var rows = box.children;
    if (!rows) {
        return;
    }
    var open = false;
    for (var i = 0; i < rows.length; i = i + 1) {
        var row = rows[i];
        if (!row || typeof row.getAttribute !== 'function') {
            continue;
        }
        var tool = row.getAttribute('data-tool') || '';
        if (tool === 'timeback-start') {
            open = true;
            row.classList.remove('tb-scope');
            continue;
        }
        if (tool === 'timeback-back') {
            open = false;
            row.classList.remove('tb-scope');
            continue;
        }
        if (open) {
            row.classList.add('tb-scope');
        } else {
            row.classList.remove('tb-scope');
        }
    }
}
