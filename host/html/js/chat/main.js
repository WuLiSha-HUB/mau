// ═══════════════════════════════════════════
// chat/main.js —— 对话页主干入口（契约 §12.1 / §12.3 · §6.1 L）
//
// 定位：**单一应用入口**。一个 SSE 流收包 → 三段各归各位——
//       state（状态投影）· persist（持久对话区）· live（临时区）。
//       **无事件分派、无键算术、无配对、无排序**（顺序 = 推送顺序）。
//
// 加载顺序（chat.html 引导层）：
//   lib/*.js → blocks/*.js → registry.js → persist.js → live.js → state.js → main.js → 侧翼件
//
// 边界：本件承担「收包 + 滚动跟随 + 公共小件」；块渲染归素材，状态投影归 state.js。
// ═══════════════════════════════════════════

/// SSE 连接句柄——页面生命周期内单连接（断线由浏览器自动重连，重连即服务端再推全量帧）
var chatSse = null;

/// 顶部信息位（#chatInfo）唯一写入口——**state 段专属**（后端必要信息：前文条数 / 前文长度 / 会话消耗）
/// 归位（A179 收尾）：前端告警 / 提示不走此处（→ 通知面 `chatPetSay` 桌宠气泡）——本处不再有竞写
/// 富文本载荷（2026-10-06）：内容由投影件组装为分片（数值 `.ci-num` 高亮 / 命中率 `.ci-rate` 淡紫）——
///   片段全部为固定字面量 + 数值，**无用户文本**，故直投 innerHTML（转义面为空）
function chatInfoSet(html) {
    var info = document.getElementById('chatInfo');
    if (info) {
        info.innerHTML = html;
    }
}

/// 失败可见——控制台出声 + 前端通知面（桌宠气泡；AGENTS 底线四——不静默吞）
/// 归位（A179 收尾）：告警不写顶栏信息位——那是 state 段的后端信息输出口
function warn(msg, err) {
    if (typeof console !== 'undefined' && console.warn) {
        console.warn('[chat] ' + msg, err || '');
    }
    if (typeof chatPetSay === 'function') {
        chatPetSay('⚠ ' + msg);
    }
}

// ── 滚动跟随（对话区）──────────────────────────
/// 贴近底部判定——距底 < 80px 视为「用户在看最新内容」（用户上翻读历史时不打扰）
/// 🔴 采样时机 = **内容追加之前**（2026-10-06 判例：追加后采样会被新块自身高度顶出阈值 → 永不跟随）
function scrollWanted() {
    var box = persistContainer();
    if (!box) {
        return false;
    }
    return box.scrollHeight - box.scrollTop - box.clientHeight < 80;
}

// ── 跳底按钮跟随态（2026-11-15 用户要求）──────────────
// 语义：按钮亮 = 持续跟进最下层；滚轮离开底部即熄灭（解除跟随）；点按钮 / 滚回最底再点亮。
// 判据单点 followWanted：亮着就跟随（无论距底多远）；熄灭则只在贴底（≤8px）时跟——用户滚轮解除后不被「接近底部」重新俘获。
var jumpSticky = false;

/// 当前滚动容器——替代视图取 #chatViewAlt，否则消息流
function followContainer() {
    if (document.body && document.body.classList && document.body.classList.contains('vm-alt')) {
        return document.getElementById('chatViewAlt') || persistContainer();
    }
    return persistContainer();
}

/// 距底判据——gap ≤ pad 视为在底部（pad 缺省 80 = 跟随阈值；按钮点亮用 8）
function followAtBottom(box, pad) {
    if (!box) {
        return true;
    }
    return (box.scrollHeight - box.scrollTop - box.clientHeight) <= (pad === undefined ? 80 : pad);
}

/// 跟随判据单点——sticky 亮着持续跟随；否则仅贴底时跟
/// 🔴 渐进揭示期（切回全部 / 回滚 full）不跟随——否则新块 append 会把用户正要看的视口抢回底部
function followWanted(box) {
    if (window.chatRevealing === true) { return false; }
    return jumpSticky === true || followAtBottom(box, 8);
}

/// 按钮状态同步——亮 = 跟随态；title 随态（滚轮上滑解除 / 点击恢复）
function jumpFollowSync() {
    var btn = document.getElementById('chatJumpBottom');
    if (!btn) {
        return;
    }
    btn.classList.toggle('on', jumpSticky === true);
    btn.title = jumpSticky === true ? '跟随中——持续跟进最下层（滚轮上滑解除）' : '跳到最下层（点击后持续跟随）';
}

/// 滚动事件——到底即点亮（恢复跟随）；离开底部即熄灭（解除跟随）
function jumpFollowScroll() {
    var box = followContainer();
    if (!box) {
        return;
    }
    jumpSticky = followAtBottom(box, 8);
    jumpFollowSync();
}

/// 点击——点亮 + 立即贴底（此后持续跟随）
function jumpFollowClick() {
    jumpSticky = true;
    var box = followContainer();
    if (box) {
        box.scrollTop = box.scrollHeight;
    }
    jumpFollowSync();
}

/// 跟随循环序号——**单例守卫**：新请求递增序号并接管，旧循环下一帧自行退出
/// （多循环并存会互相把对方的设值判成「用户滚动」→ 集体退出 = 滚不到底；2026-10-06 判例）
var scrollFollowSeq = 0;

/// 平滑跟随——追加后调用：视口向内容底部**渐变推移**（每帧走剩余距离约 1/4，非跳转），
/// 内容稳定且已在底部即收工；用户主动滚动即让位（交还控制权）
function scrollFollow() {
    var box = persistContainer();
    if (!box) {
        return;
    }
    if (typeof requestAnimationFrame !== 'function') {
        box.scrollTop = box.scrollHeight;
        return;
    }
    scrollFollowSeq = scrollFollowSeq + 1;
    var seq = scrollFollowSeq;
    var lastSet = box.scrollTop;
    var idle = 0;
    var step = function () {
        if (seq !== scrollFollowSeq) {
            return;
        }
        // 让位判定（同步值比对）——我方是唯一设值方，现值与上帧设定值不符 = 用户滚动/拖动 → 交还控制权
        // （不用 scroll 事件：它异步派发，到达时我方已更新期望值，判据恒看不出用户动作——2026-10-06 判例）
        if (Math.abs(box.scrollTop - lastSet) > 2) {
            return;
        }
        var target = box.scrollHeight - box.clientHeight;
        if (box.scrollTop >= target - 0.5) {
            // 已到底——连续约 0.2s 无新增即收工（内容继续增长会复位 idle，自动接着跟随）
            idle = idle + 1;
            if (idle > 12) {
                return;
            }
        }
        else {
            idle = 0;
            // 渐变逼近——每帧走剩余距离的一部分（至少 1px）：观感为平滑推移，非跳转
            var next = box.scrollTop + Math.max(1, (target - box.scrollTop) / 4);
            box.scrollTop = next > target ? target : next;
        }
        lastSet = box.scrollTop;
        requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
}

/// 滚底——无条件瞬时贴底（全量重绘 / 新会话 / 快捷跳底按钮）
/// 2026-11-15：滚底即恢复跟随（跳底按钮点亮）——全量重绘 / 新会话 / 发送后都属于「跟随复位」语义
function scrollBottomNow() {
    var box = persistContainer();
    if (box) {
        box.scrollTop = box.scrollHeight;
    }
    jumpSticky = true;
    jumpFollowSync();
}

// ── 单一应用入口 ──────────────────────────────
/// 收包——三段各归各位（段可单独出现：追加帧 / 变化增量帧 / 全量帧）
function chatOnFrame(json) {
    if (!json) {
        return;
    }
    if (json.state) {
        stateApply(json.state);
    }
    if (json.persist) {
        persistApply(json.persist);
    }
    if (json.live) {
        liveApply(json.live);
    }
}

/// 帧解析——解析失败出声并丢弃本帧（不中断连接）
function chatParseFrame(data) {
    try {
        return JSON.parse(data);
    } catch (e) {
        warn('帧 JSON 解析失败', e);
        return null;
    }
}

// ── 连接 ──────────────────────────────────────
/// 建立 SSE——chat 面唯一推送通道；首帧全量由服务端在连接建立时送达（前端零请求）
function chatConnect() {
    if (typeof EventSource !== 'function') {
        warn('本浏览器不支持 EventSource');
        return;
    }
    // A181——只订 chat 面事件（管理面事件 snapshot/patch/log/cmd 与本面无监听器、契约 §12.1 两面分开）
    // A191——去 `note` 兼容订面（Note 状态单源 = state 段，契约 §12.2 ①；note 事件已退役）
    chatSse = new EventSource('/api/v1/stream?topics=view');
    chatSse.addEventListener('view', function (ev) {
        chatOnFrame(chatParseFrame(ev.data));
    });
    chatSse.onopen = function () {
        // 连接建立（首连 / 自动重连同一路径）：服务端随首帧推全量——前端零请求、零补课
        if (typeof chatPetSetOffline === 'function') { chatPetSetOffline(false); }
    };
    chatSse.onerror = function () {
        warn('SSE 断线——自动重连中');
        if (typeof chatPetSetOffline === 'function') { chatPetSetOffline(true); }
        // A206——断线即收临时区：不让半句残影 + 进行中光标留到重连（持久区由重连全量首帧重建）
        if (typeof chatLiveAbort === 'function') { chatLiveAbort(); }
    };
}

// ── 前端版本自愈（2026-11-08）─────────────────
// 动因（判例 2026-11-08）：前端代码只在页面加载时执行一次——页面不刷新就永远是旧代码，
//   新功能「改了没生效」（挂载空闲自动取消上线后，两只已开着的对话页纹丝不动）。
// 做法：**离开页面时自检**——hidden 时读 `js/frontend-version.json`（`sync-html` 每次递增的构建号，
//   同一个文件还被 ui-common.js 用来显示前端版本），与页面加载时的基线不一致即 reload。
// 判据：构建号不等即新前端——精确、单请求（不拉全文、不维护第二份清单）。
// 边界：只在 hidden 时检查并重载——不打断正在看页面的人；首次离开只建基线（不重载）。
var FRONT_ID_URL = 'js/frontend-version.json';
var frontIdBase = '';
var frontIdBusy = false;
var frontIdWarned = false;

/// 重载出口——单点（测试替换用）
function frontRevReload() {
    if (typeof location !== 'undefined' && location.reload) {
        location.reload();
    }
}

/// 版本比对——探测失败只出声一次（不影响页面功能）
function frontRevCheck() {
    if (frontIdBusy || typeof fetch !== 'function') {
        return;
    }
    frontIdBusy = true;
    fetch(FRONT_ID_URL + '?r=' + Date.now(), { cache: 'no-store' })
        .then(function (r) { return r.json(); })
        .then(function (j) {
            frontIdBusy = false;
            var id = (j && j.version !== undefined && j.version !== null) ? String(j.version) : '';
            if (id === '') {
                return;
            }
            if (frontIdBase === '') {
                frontIdBase = id;
                return;
            }
            if (id !== frontIdBase) {
                frontIdBase = id;
                frontRevReload();
            }
        })
        .catch(function () {
            frontIdBusy = false;
            if (!frontIdWarned) {
                frontIdWarned = true;
                warn('前端版本探测失败（本页不再重试出声）');
            }
        });
}

/// 启动——只挂「页面转入后台」这一个触发点：离开才自检，回来即是新代码
function frontRevStart() {
    if (typeof document === 'undefined' || !document.addEventListener) {
        return;
    }
    document.addEventListener('visibilitychange', function () {
        if (document.hidden === true) {
            frontRevCheck();
        }
    });
}

/// 收起本页浮层——ESC 的第一归属：先收最上层的那一个，收到返回 true 表示这一下已被本页用掉
/// 判据取内联 display：三处在 chat.html 都写死 style="display:none"，未开时不会误报
function chatEmbedCloseLayer() {
    var ctx = document.getElementById('ctxPopover');
    if (ctx && ctx.style.display !== 'none' && typeof ctxClose === 'function') {
        ctxClose();
        return true;
    }
    var note = document.getElementById('notePopover');
    if (note && note.style.display !== 'none' && typeof noteClose === 'function') {
        noteClose();
        return true;
    }
    var delay = document.getElementById('delayPopover');
    if (delay && delay.style.display !== 'none' && typeof delayClose === 'function') {
        delayClose();
        return true;
    }
    return false;
}

/// ESC 判据——key 为主、keyCode 兜底（中文输入法组合态下 key 可能是 'Process'，keyCode 仍是 27）
function chatEmbedIsEsc(ev) {
    return ev.key === 'Escape' || ev.keyCode === 27;
}

/// ESC 出手——先收本页浮层（收到就到此为止），没有浮层才把这一下交给父窗口
function chatEmbedExit() {
    if (chatEmbedCloseLayer()) {
        return;   // 本页浮层优先：这一下只收浮层，不往父窗口传
    }
    try {
        window.parent.postMessage({ ch4: 'esc-close' }, '*');
    } catch (e) {
        warn('ESC 出口失败（父窗口不可达）', e);
    }
}

/// keydown 到过页面的标记——同一按键的 keyup 不再重复出手（否则一次 ESC 会连关浮层与父弹层）
var chatEmbedEscDown = false;

function chatEmbedOnEscDown(ev) {
    if (!chatEmbedIsEsc(ev)) {
        return;
    }
    chatEmbedEscDown = true;
    chatEmbedExit();
}

/// keyup 兜底——输入法把 keydown 吃掉时（组合输入中按 ESC），keyup 仍可能到页面
function chatEmbedOnEscUp(ev) {
    if (!chatEmbedIsEsc(ev)) {
        return;
    }
    if (chatEmbedEscDown) {
        chatEmbedEscDown = false;
        return;
    }
    chatEmbedExit();
}

/// 启动——嵌入态 ESC 出口：本页被别的页面用 iframe 嵌进来时（并发协议面板的实体条弹层），
/// ESC 交回父窗口关掉承载层。跨源 iframe 里按 ESC，父页 document 收不到键——唯一通路是本页主动 postMessage。
/// 监听走捕获阶段：早于 ctx.js 的文档级监听，浮层判据读到的还是「开」的那一态（本页自收，不双关）。
/// 独立标签页（window.parent === window）不参与——那儿的 ESC 没有父层可关。
function chatEmbedEscStart() {
    if (typeof window === 'undefined' || typeof document === 'undefined') {
        return;
    }
    if (window.parent === window) {
        return;
    }
    document.addEventListener('keydown', chatEmbedOnEscDown, true);
    document.addEventListener('keyup', chatEmbedOnEscUp, true);
    // 就绪回执——父页面据此确认这条 ESC 通路真的绑上了（没收到 = 本页脚本没跑到这里，父页不宣称能退）
    try {
        window.parent.postMessage({ ch4: 'esc-ready' }, '*');
    } catch (e) {
        warn('ESC 就绪回执失败', e);
    }
}

/// 启动——引导层在 DOM 就绪后调用（脚本置于页面尾部，DOM 已可用）
/// ESC 出口先绑：它是纯交互兜底，不依赖 SSE 是否连上（chatConnect 抛错也仍能退）
function chatBoot() {
    chatEmbedEscStart();
    chatConnect();
    frontRevStart();
}
