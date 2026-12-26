// ═══════════════════════════════════════════
// chat/input.js —— 输入区与动作按钮
//
// 定位：用户侧唯一出口。发送 / 停止 / 继续 / 新会话 / 刷新 / 临时区切换 / 视图模式 / 浏览态留存（模式 + Think 折叠 + 输入草稿）。
// 指令一律走指令总线（POST /api/v1/command）——前端不拼业务指令串以外的逻辑。
//
// 输入区与临时区**同区域互斥**：同一列同位，输入框与 live 面板二选一（代码切内联 display）；
//   切换入口 = 输入框左侧竖向滑块开关（**单按钮**——整体点击即在输入 / 流式之间翻转，标签随态改字）。
//   回车发送时自动切回输入态，想看临时内容自己点回来（纯前端可视化，判据取全局态）。
//   本件只切本区两块——不碰对话区（#chatMsgs）与滚动带（#chatScrollBand，显隐归 fx/scroll）。
// ═══════════════════════════════════════════

/// 临时区显示态——false = 输入态（输入框可见），true = 临时内容（面板可见）
var liveShown = false;

/// 视图模式（2026-11-15 多档）——见 VIEW_SPECS；缺省 'all'（所有块原样）
var viewMode = 'all';

/// 核心对话兼容态——true 仅当视图模式为 core（滚动带旧判定 / 旧测试面的语义锚）
var coreOnly = false;

/// Think 折叠态——false = 展开（默认：2026-11-15 取消默认折叠），true = 折叠（压缩档）
var thinkCollapsed = false;

// ── 浏览态留存（2026-11-08 / 视图模式 2026-11-15）────────────────
// 刷新（F5）重建后不丢用户的浏览态：① 视图模式（#chatViewModes，`chat.viewMode`）② Think 折叠开关（#chatThinkToggle，2026-11-15）③ 未发送的输入草稿。
// 存储面 = localStorage 三键（`chat.viewMode` / `chat.thinkCollapse` / `chat.draft`）——同源隔离：每猫一口一源，天然按猫分，零后端改动。
// 旧键 `chat.coreOnly`（'1' = 精简）只读迁移：恢复时无新键而旧键存在 → 落 core。
// 判据：**草稿优先于挂载预填**——恢复出来的草稿即「用户手打内容」，注入报告重放的预填据此跳过（mountPrefillApply 既有判据）。
// 边界：只留这三项——滚动位置随历史加载贴底、输入/流式切换是本轮进行中的窥视窗，都不进存储。
var VIEWSTATE_VIEW_KEY = 'chat.viewMode';
var VIEWSTATE_CORE_KEY = 'chat.coreOnly';
var VIEWSTATE_THINK_KEY = 'chat.thinkCollapse';
var VIEWSTATE_DRAFT_KEY = 'chat.draft';
var VIEWSTATE_PREFILL_OFF_KEY = 'chat.prefillOff';
var viewstateWarned = false;

/// 读——存储不可用（隐私模式 / 无环境）按缺省处理，不抛
function viewstateGet(key) {
    try {
        return localStorage.getItem(key);
    } catch (e) {
        viewstateWarn();
        return null;
    }
}

/// 写——空值即删键（不留空串：「有草稿但内容为空」与「没草稿」不分家）
function viewstateSet(key, value) {
    try {
        if (value === null || value === undefined || value === '') {
            localStorage.removeItem(key);
            return;
        }
        localStorage.setItem(key, value);
    } catch (e) {
        viewstateWarn();
    }
}

/// 存储不可用告警——只出声一次（开发面可见；走桌宠气泡会打断输入，不占通知面）
function viewstateWarn() {
    if (viewstateWarned) {
        return;
    }
    viewstateWarned = true;
    if (typeof console !== 'undefined' && console.warn) {
        console.warn('输入区：localStorage 不可用——浏览态（视图模式 / 输入草稿）本次不做持久化');
    }
}

/// 草稿同步——从输入框现值写盘（input 事件 / 发送清空 / 预填写入后调用）
/// 顺带记「预填被删空」：机制写的那串被用户清掉 → 落删除标记（对话已真正开始时刷新才尊重）
function draftSync() {
    var box = document.getElementById('chatSendInput');
    var v = box ? (box.value || '') : '';
    viewstateSet(VIEWSTATE_DRAFT_KEY, v);
    if (mountPrefillDone && v === '') {
        viewstateSet(VIEWSTATE_PREFILL_OFF_KEY, '1');
    }
}

/// 草稿恢复——页面加载一次；输入框已有内容（如程序预填）时不覆盖
function draftRestore() {
    var box = document.getElementById('chatSendInput');
    if (!box || (box.value || '').length > 0) {
        return;
    }
    var v = viewstateGet(VIEWSTATE_DRAFT_KEY);
    if (v) {
        box.value = v;
    }
}

/// URL 预填——面板「交接收工（主干）」打开本页时带 ?draft=<text>：填进输入框、不发送。
/// 只在页面加载跑一次；填完即删地址栏参数（防刷新重复填）。优先级高于草稿恢复与挂载预填。
function urlDraftApply() {
    var box = document.getElementById('chatSendInput');
    if (!box) {
        return;
    }
    var text = '';
    try {
        text = new URLSearchParams(location.search || '').get('draft') || '';
    } catch (e) {
        return;
    }
    if (text.length === 0) {
        return;
    }
    box.value = text;
    mountPrefillText = '';
    mountPrefillDone = false;   // 不是挂载预填：别让「删空」被记成删预填
    draftSync();
    try {
        var u = new URL(location.href);
        u.searchParams.delete('draft');
        history.replaceState(null, '', u.pathname + (u.search || '') + (u.hash || ''));
    } catch (e2) {
        if (typeof console !== 'undefined' && console.warn) {
            console.warn('输入区：URL 预填已填入，但清理地址栏失败——刷新会再填一次');
        }
    }
}

/// 视图模式恢复——页面加载一次；无新键而旧键 `chat.coreOnly`='1' → 迁移落「精简」；都无 = 全部（缺省）
function viewModeRestore() {
    var v = viewstateGet(VIEWSTATE_VIEW_KEY);
    if (!v && viewstateGet(VIEWSTATE_CORE_KEY) === '1') {
        v = 'core';
    }
    if (!v) {
        return;
    }
    if (viewSpecOf(v) || Object.prototype.hasOwnProperty.call(VM_LEGACY_CODE_VIEWS, v)) {
        viewModeSwap(v);
        return;
    }
    viewModeSwap('all');   // 存量键指向已删档（plain / tables / mine 等）——回落缺省并清掉脏键
}

/// 兼容旧调用面——核心对话态恢复（等价 viewModeRestore）

/// Think 折叠态恢复——页面加载一次；无记录 = 展开（缺省；2026-11-15 取消默认折叠）
function thinkCollapseRestore() {
    if (viewstateGet(VIEWSTATE_THINK_KEY) === '1') {
        thinkCollapseSwap(true);
    }
}

/// 指令投递——统一出口（失败可见；投递即回执，结果异步经 SSE 回来）
/// images / files 可选——附件绝对路径列表（待发区）；编号与包裹由后端组装，前端只投路径
function postCommand(text, images, files) {
    var payload = { text: text };
    if (images && images.length > 0) {
        payload.images = images;
    }
    if (files && files.length > 0) {
        payload.files = files;
    }
    return fetch('/api/v1/command', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    }).then(function (r) {
        return r.json();
    }).then(function (j) {
        if (!j || j.ok !== true) {
            warn('指令未受理：' + text + (j && j.error ? '（' + j.error + '）' : ''));
        }
        return j;
    }).catch(function (e) {
        warn('指令投递失败', e);
        return null;
    });
}

// ── 项目挂载预填（2026-11-08）──────────────────────────────────
// 会话已挂载项目 → 输入框默认带「上工<项目名>」。用户可 backspace 掉（本会话不再回填）；
// 新会话确认后复位（重建重放时按首开再填一次）；取消挂载连预填一起清掉。
// 判据：只在输入框为空 / 仍是本机制写入的那串时才写——绝不覆盖用户手打内容。
var mountPrefillText = '';
var mountPrefillDone = false;

/// 未开始阈值（2026-11-08 Rushiera 定）——前文条数 ≤ 本值视作「对话还没真正开始」：
///   此时即使预填被删过也照填回来（未开始的会话里随时要有可点的入口）。
///   前文条数只由 state 段 `meta.contextCount` 给——`main.js::chatOnFrame` 先 state 后 persist，
///   本块渲染时该值已是当前值；读不到按未开始处理（温和：照填）。
var PREFILL_CONTEXT_STARTED = 10;

/// 删除标记——用户把预填删空过（落盘 `chat.prefillOff`）
function prefillDismissed() {
    return viewstateGet(VIEWSTATE_PREFILL_OFF_KEY) === '1';
}

/// 删除标记复位——新会话 / 取消挂载 / 重新填上时清（不留后账）
function prefillDismissClear() {
    viewstateSet(VIEWSTATE_PREFILL_OFF_KEY, '');
}

/// 对话是否已真正开始——前文条数 > 阈值
function prefillContextStarted() {
    var meta = (typeof appState !== 'undefined' && appState) ? appState.meta : null;
    var n = (meta && typeof meta.contextCount === 'number') ? meta.contextCount : 0;
    return n > PREFILL_CONTEXT_STARTED;
}

/// 别猫预填串判据（2026-11-16）——整串恰好是「上工<项目名>」形态：以「上工」开头、其后非空、
/// 无空白无换行、总长 < 40，且不等于本猫的预填串。用来把「端口复用继承来的旧预填」与
/// 「用户手打草稿」分开：只有前者允许被覆盖，后者一律走草稿优先分支。
/// 动因：草稿存 localStorage['chat.draft']，按 origin（= 127.0.0.1:<端口>）隔离；端口由宿主
/// AllocatePort 从 8081 顺序取最小空闲，删猫即释放 → 新猫接手上一只住客的「上工X」，而
/// mountPrefillApply 的草稿优先判据会让它一直留着（挂载对、输入框错）。
function isForeignPrefill(text, mountNow) {
    var t = String(text || '');
    if (t.length < 3 || t.length > 40) { return false; }
    if (t.indexOf('上工') !== 0) { return false; }
    if (t === '上工' + String(mountNow || '')) { return false; }
    if (/\s/.test(t)) { return false; }
    return true;
}

/// 挂载预填——注入报告块渲染时调用（首开 / 新会话重建 / 重连重放同路）
/// force=true（用户主动挂载）时允许换掉旧的预填文本（仍不覆盖用户手打内容）
function mountPrefillApply(mount, force) {
    var box = document.getElementById('chatSendInput');
    if (!box) {
        return;
    }
    var name = String(mount || '');
    if (name.length === 0) {
        // 取消挂载——预填清掉，删除标记一并复位（形式自由：取消 / 换挂都不留后账）
        var wasPrefill = mountPrefillText !== '' && (box.value || '') === mountPrefillText;
        mountPrefillText = '';
        mountPrefillDone = false;
        if (wasPrefill) {
            box.value = '';
            draftSync();
        }
        prefillDismissClear();
        return;
    }
    if (mountPrefillDone && force !== true) {
        return;
    }
    // 删过预填：对话已真正开始才尊重；还没开始（前文条数 ≤ 阈值）照填回来
    if (force !== true && prefillDismissed() && prefillContextStarted()) {
        return;
    }
    var cur = box.value || '';
    // 端口复用残稿（2026-11-16 窄修）——框里整串是「上工<别的项目>」（别猫预填形态）且对话还没开始时，
    // 直接换成本猫的预填：挂载本来就是本猫的项目，留着旧串只会让人误以为挂错（判据见 isForeignPrefill）。
    // 用户手打草稿不在此列——形态不符就落到下面的草稿优先分支，原样保留。
    if (cur.length > 0 && cur !== mountPrefillText && !prefillContextStarted()
        && isForeignPrefill(cur, name)) {
        mountPrefillText = '上工' + name;
        box.value = mountPrefillText;
        mountPrefillDone = true;
        prefillDismissClear();
        draftSync();
        return;
    }
    if (cur.length > 0 && cur !== mountPrefillText) {
        // 草稿恢复进来的正是本挂载的预填串 → 认领（不重写值，只让后续删除能被识别成「删预填」）。
        // 判例（2026-11-08）：刷新后预填由 draftRestore 从 chat.draft 灌回，机制态仍是 false →
        // 用户删空时 draftSync 判不到「删的是预填」，删除标记永不置位，刷新照样填回来。
        if (cur === '上工' + name) {
            mountPrefillText = cur;
            mountPrefillDone = true;
        }
        return;
    }
    mountPrefillText = '上工' + name;
    box.value = mountPrefillText;
    mountPrefillDone = true;
    prefillDismissClear();
    draftSync();
}

/// 新会话复位——确认后调用：下一次注入报告重放允许重新预填（删除标记一并复位）
function mountPrefillReset() {
    mountPrefillDone = false;
    mountPrefillText = '';
    prefillDismissClear();
}

// ── 挂载随页面销毁（2026-11-09 Rushiera 定）──────────────────
// 动因：原「离场 180 秒自动取消」会误杀——切窗口、最小化都算离场，回来时挂载已经被悄悄摘掉
//   （摘 = 宿主移除项目 + 重建会话，前文一起重置）。Rushiera 重定：**只有退出浏览器才销毁**。
// 🔴 现行语义：**挂载跟页面会话同寿**
//   · 会话重建（收工后新会话 / session.new）不丢挂载——cat.cfg 持久，新会话默认带；
//   · 页签关闭 / 浏览器退出 → 遗留挂载作废，下次打开页面时清空（下次自己挂）。
// 判据单条：本次加载前，同一标签页的会话键是否还在——在 = 同标签页刷新（不动）；
//   不在 = 新标签页 / 浏览器重启过（检出遗留挂载即清空）。
// 为什么由下一次加载来清：真正退出的页面发不出请求，只能在新页面开场时补这笔账。
var MOUNT_PAGE_KEY = 'chat.mountPageLive';
var MOUNT_ARMED_KEY = 'chat.mountPageArmed';
var mountPageFresh = false;
var mountPageArmed = false;

// 页面开场判据——脚本加载即判（早于任何渲染）：
//   ① sessionStorage 会话键在 → 同标签页刷新 / 页内重建（不动挂载）；
//   ② sessionStorage 键不在，但 localStorage 的已启用标记也在 → 新标签页 / 浏览器重启（清遗留挂载）；
//   ③ 两个都不在 → 本机制第一次在这个浏览器上跑（功能上线首跳 / 清过站点数据）——按同页面处理，
//      只建标记不清挂载：否则上线那一刻所有正在用的页面都会被判「上次已关闭」，把挂载全误清一遍。
// 存储不可用按「同一页面」处理——误清会重建会话，代价高于漏清。
try {
    var pageLive = sessionStorage.getItem(MOUNT_PAGE_KEY) === '1';
    var pageArmed = localStorage.getItem(MOUNT_ARMED_KEY) === '1';
    sessionStorage.setItem(MOUNT_PAGE_KEY, '1');
    localStorage.setItem(MOUNT_ARMED_KEY, '1');
    mountPageFresh = pageArmed && !pageLive;
} catch (e) {
    mountPageFresh = false;
}

/// 页面会话交接——注入报告块首次渲染时调（唯一入口，mount 为当时的挂载名）。
/// 承接同一标签页（刷新 / 页内重建）→ 不动挂载；新标签页 / 重启 → 清空遗留挂载（走取消挂载同一条通道）。
function mountPageHandoff(mount) {
    if (mountPageArmed) {
        return;
    }
    mountPageArmed = true;
    var n = String(mount || '');
    if (!mountPageFresh || n === '') {
        return;
    }
    if (typeof irMountCancel === 'function' && irMountCancel()) {
        if (typeof warn === 'function') {
            warn('上次页面已关闭——已清空遗留挂载：' + n);
        }
        return;
    }
    // 出口缺失（注入报告块不在页面上）——失败可见，不静默吞掉
    if (typeof warn === 'function') {
        warn('清空遗留挂载失败：页面上找不到挂载操作条');
    }
}

// ── 终端输入条（2026-11-15 v6）——代码 / 代码+工具档：屏幕内一行输入（cmd 风格），大输入框让位 ──
/// 是否处于终端输入档（body.vm-cmd——由 viewModeSwap 写类）
function cmdbarActive() {
    return !!(document.body && document.body.classList && document.body.classList.contains('vm-cmd'));
}

/// 输入面迁移——切档时把草稿搬到当前可见的那个输入框（值唯一源仍是 #chatSendInput / draftSync）
/// on = true：切到终端档（大框 → 一行条并聚焦）；false：切走（一行条 → 大框）
/// 🔴 v11b（2026-11-15 用户报「切视图丢输入 / 关页重进也丢」）：`wasCmd` = **切档前**的终端态。
///   旧实现无条件 `big.value = cmd.value`——非终端档之间互切时，空终端条会把大框内容覆盖成空，
///   紧接着注入报告块重绘触发 mountPrefillApply（空框回填「上工XX」）并 draftSync 写盘——草稿被永久污染。
///   判据：只有真从终端档切走（wasCmd === true）才把终端条内容搬回大框
function cmdbarSync(on, wasCmd) {
    var big = document.getElementById('chatSendInput');
    var cmd = document.getElementById('chatCmdInput');
    if (!big || !cmd) {
        return;
    }
    if (on) {
        cmd.value = big.value || '';
        cmdbarGrow(cmd);
        if (typeof cmd.focus === 'function') {
            cmd.focus();
        }
        return;
    }
    if (wasCmd !== true) {
        return;   // 没进过终端档——别用空条覆盖大框
    }
    big.value = cmd.value || '';
    cmd.value = '';
}

/// 自动增高——一行起步随内容长高（上限由 CSS max-height 截住，超出内滚）
function cmdbarGrow(el) {
    if (!el || !el.style) {
        return;
    }
    el.style.height = 'auto';
    var h = el.scrollHeight || 0;
    if (h > 0) {
        el.style.height = h + 'px';
    }
}

/// 发送——空文本且无待发图零动作；发送时只滚底，不本地切态（切态由持久区新块驱动：
///   user 块到达 → 切流式；roundsum 到达 → 切回输入）
function chatSend() {
    chatSendFrom(document.getElementById('chatSendInput'));
}

/// 发送实现——输入面两处（大输入框 / 终端一行条）共用；清空两处（草稿唯一源 #chatSendInput）
function chatSendFrom(box) {
    if (!box) {
        return;
    }
    var text = (box.value || '').replace(/^\s+|\s+$/g, '');
    if (typeof pendBusy === 'function' && pendBusy()) {
        // 上传未完成不发——防漏图（提示走待发区尾部，不抢顶部状态位）
        pendNotice('图片上传中——稍候再发');
        return;
    }
    if (typeof fileBusy === 'function' && fileBusy()) {
        // 文件上传未完成不发——防漏文件（同一提示位）
        fileNotice('文件上传中——稍候再发');
        return;
    }
    var paths = (typeof pendPaths === 'function') ? pendPaths() : [];
    var files = (typeof filePaths === 'function') ? filePaths() : [];
    if (text.length === 0 && paths.length === 0 && files.length === 0) {
        return;
    }
    // 🔴 用户消息必须带 `Chat ` 前缀——宿主 `DispatchCommandForCat` 只认前缀行，裸文本 `return false` 不投递
    // 临时模型同步（页面级）：新会话清过后端覆盖 → 发送前补投，保证「页不关即沿用」。
    // 同步先于投递完成（串行 .then）——否则后端覆盖可能后到，本轮请求仍用旧模型。
    var sendText = 'Chat ' + text;
    var dispatch = function () { postCommand(sendText, paths, files); };
    if (typeof apiModelSync === 'function') {
        apiModelSync().then(dispatch);
    } else {
        dispatch();
    }
    var big = document.getElementById('chatSendInput');
    var cmd = document.getElementById('chatCmdInput');
    if (big) {
        big.value = '';
    }
    if (cmd) {
        cmd.value = '';
        cmdbarGrow(cmd);
    }
    draftSync();
    if (typeof pendClear === 'function') {
        pendClear();
    }
    if (typeof fileClear === 'function') {
        fileClear();
    }
    // 切态归持久区新块（user 块 → 流式 / roundsum → 输入；persist.js persistAutoSwap）——本处只滚底
    scrollBottomNow();
}

/// 停止本轮——已生成内容保留（后端负责前文格式修复）
function chatPause() {
    postCommand('cat.pause');
}

/// 继续——用当前前文直接再发一次请求（不追加消息）
function chatContinue() {
    postCommand('cat.continue');
}

/// 新会话——清前文并重新注入；**二次确认**（前文不可恢复：文档要求与节点操作条同款确认框）；服务端随后在流内重发全量帧
function chatNewSession() {
    if (!window.confirm('新建会话？前文将被清空并重新注入知识文件（不可恢复）。')) {
        return;
    }
    mountPrefillReset();
    postCommand('session.new');
}

/// 刷新——纯前端重建：断开重连即由服务端重推全量帧（零本地状态修补）
function chatRefresh() {
    if (chatSse) {
        chatSse.close();
        chatSse = null;
    }
    chatConnect();
}

/// 临时区 / 输入区切换——同区域互斥（开关整体点击入口：翻转当前态）
function chatLiveToggle() {
    liveShown = (liveShown !== true);
    inputSwap(liveShown);
}

/// 直达指定态——**自动切换入口**（persist 新块驱动：**人工** user 块 → 流式 / roundsum → 输入；
/// 系统注入块不触发本入口——A204）；同态零动作（幂等）
function chatLiveShow(shown) {
    var want = (shown === true);
    if (liveShown === want) {
        return;
    }
    liveShown = want;
    inputSwap(want);
}

/// 区域显隐单点——输入框与 live 面板二选一（元素缺失即跳过）；按钮激活态随动
/// 🔴 面板高度**固定** = 输入框实测高度（同一把尺：切换前后区域高度一致；空态亦保持同高，不被压缩成一行）
function inputSwap(shown) {
    var input = document.getElementById('chatSendInput');
    var panel = liveContainer();
    if (panel) {
        if (shown === true && input) {
            var h = input.offsetHeight;
            panel.style.height = (h > 0 ? h : 0) + 'px';
        }
        panel.style.display = shown ? '' : 'none';
        if (shown) {
            // 切到流式区即贴底——面板是「看最新」的窥视窗（流式跟随步见 stream.js）
            scrollBoxBottom(panel);
        }
    }
    if (input) {
        input.style.display = shown ? 'none' : '';
    }
    var sw = document.getElementById('chatLiveToggle');
    if (sw) {
        if (shown) {
            sw.classList.add('on');
        } else {
            sw.classList.remove('on');
        }
    }
    // 单按钮标签随态改字（2026-10-06 合并）——输入态「输入」/ 流式态「流式」（上下位置随滑块，归 CSS）
    var label = document.getElementById('chatLiveLabel');
    if (label) {
        label.textContent = shown ? '流式' : '输入';
    }
}

// ═══════════════════════════════════════════
// 视图模式（2026-11-15 多档）——单点真相源 VIEW_SPECS
//
// 两种视图语言：
//   filter  ——过滤原消息流：行级可见性（.vm-show）+ 块内形态（data-view 选 CSS 档）
//   rebuild ——隐藏消息流，用专用容器 #chatViewAlt 重排（表格 / 时间线 / 文档流——视觉语言见 chat.css .vx-*）
//
// 每档四件：id · name（按钮文字）· group（面板分组）· hint（一句话侧重点）· kind · keys（1–9 快切位，可空）
// filter 档另给：rows（允许的 data-type；null = 全部）· need（按类型的行标记要求）· lastRound（只留最后一轮）
// rebuild 档另给：build（渲染函数名——定义在 view-alt.js，运行时按名取）
// 判据：新增模式 = 本表加一行（filter 档零代码 / rebuild 档加一个 vmRender*）；面板 / 按钮 / 恢复自动跟上
// ═══════════════════════════════════════════
var VIEW_SPECS = [
    { id: 'all', name: '全部', group: '对话面', hint: '所有块原样显示', kind: 'filter', keys: '1' },
    { id: 'core', name: '只看回复', group: '对话面', hint: '只留你 / 回复 / 注入报告', kind: 'filter', keys: '2', rows: ['user', 'text', 'inject_report'] },
    { id: 'code', name: '代码', group: '代码面', hint: '终端风格：代码段 + 工具行 + Think 首行 + 猫回复——三项开关在视图顶部一行（默认全开，点一下关掉 / 实时重绘）', kind: 'rebuild', build: 'vmRenderCmd', keys: '3', cmd: true, toggles: true, hideThinkLive: true },
    { id: 'diffs', name: '改动面', group: '代码面', hint: '代码 + Think 代码段 + 写操作卡；带回回复摘要与回执首行', kind: 'filter', keys: '5', rows: ['text', 'reason', 'toolcard'], need: { text: ['vm-code'], reason: ['vm-code'], toolcard: ['vm-write'] } },
    { id: 'files', name: '文件面', group: '代码面', hint: '文件类工具卡 + 回复摘要 + 回执首行', kind: 'filter', keys: '6', rows: ['toolcard', 'text', 'reason'], need: { toolcard: ['vm-file'] } },
    { id: 'diffsStats', name: '改动统计', group: '代码面', hint: '改动面统计：写操作 / 目标文件 / 失败 / 工具构成 / 回执量', kind: 'rebuild', build: 'vmRenderDiffStats' },
    { id: 'filesStats', name: '文件统计', group: '代码面', hint: '文件面统计：读 / 写 / 搜 / 查 分布 + 涉及文件 / 失败 / 回执量', kind: 'rebuild', build: 'vmRenderFileStats' },
    { id: 'report', name: '报告', group: '报告面', hint: '叙述 + 表格 + 思考（代码一律不展示，Think 里也剔）', kind: 'filter', keys: '7', rows: ['user', 'text', 'reason', 'roundsum', 'roundsummary'], thinkProse: true },
    { id: 'brief', name: '简报', group: '报告面', hint: '一轮一行（用时 / tokens / 工具）+ 汇总 + 会话用量', kind: 'rebuild', build: 'vmRenderBrief' },
    { id: 'outline', name: '目录', group: '报告面', hint: '每块压成首行（长会话速览）', kind: 'filter', rows: null },
    { id: 'full', name: '完整', group: '排查面', hint: '实际送入 LLM 的全量前文（原文逐条，含角色 / 序号 / 字符）', kind: 'rebuild', build: 'vmRenderFullCtx' },
    { id: 'error', name: '错误', group: '排查面', hint: '只留失败工具卡 / 错误 / 重试', kind: 'filter', keys: '8', rows: ['error', 'retry', 'toolcard'], need: { toolcard: ['vm-err'] } },
    { id: 'writes', name: '写操作', group: '排查面', hint: '只留写类工具卡（写 / 删 / 移 / 提交）', kind: 'filter', keys: '9', rows: ['toolcard'], need: { toolcard: ['vm-write'] } },
    { id: 'big', name: '大块', group: '排查面', hint: '只看大回执与长文（谁撑爆了前文）', kind: 'filter', rows: ['text', 'toolcard'], need: { text: ['vm-long'], toolcard: ['vm-big'] } },
    { id: 'round', name: '本轮', group: '排查面', hint: '只留最后一轮（最近一次输入起）', kind: 'filter', rows: null, lastRound: true },
    { id: 'long', name: '深读', group: '排查面', hint: '只留 >2000 字正文与 >10KB 回执', kind: 'filter', rows: ['text', 'toolcard'], need: { text: ['vm-long'], toolcard: ['vm-big'] } },
    { id: 'img', name: '图片', group: '排查面', hint: '只留含图片的段', kind: 'filter', rows: ['user', 'text'], need: { user: ['vm-img'], text: ['vm-img'] } },
    { id: 'todo', name: '待办', group: '排查面', hint: '只留含任务清单的段', kind: 'filter', rows: ['user', 'text'], need: { user: ['vm-task'], text: ['vm-task'] } },
    { id: 'inject', name: '注入', group: '系统面', hint: '只留前文加载报告', kind: 'filter', rows: ['inject_report'] },
    { id: 'sys', name: '系统', group: '系统面', hint: '系统自动消息 / 错误 / 重试', kind: 'filter', rows: ['systemautomessage', 'error', 'retry'] },
    { id: 'env', name: '环境', group: '系统面', hint: '会话运行态一屏（runState / tokens / 连接 / 队列）', kind: 'rebuild', build: 'vmRenderEnv' },
    { id: 'ledger', name: '工具台账', group: '重组面', hint: '所有工具调用一张表：名 / 摘要 / 规模 / 成败 / 用时', kind: 'rebuild', build: 'vmRenderLedger' },
    { id: 'rounds', name: '轮览', group: '重组面', hint: '一轮一条：输入首行 / 工具数 / 回复字数 / 用时 tokens', kind: 'rebuild', build: 'vmRenderRounds' },
    { id: 'changes', name: '改动清单', group: '重组面', hint: '按文件聚合写操作：改了几次 / 最后动作', kind: 'rebuild', build: 'vmRenderChanges' },
    { id: 'stats', name: '统计', group: '重组面', hint: '块型 / 工具 / 错误率 / 体量 / 思考占比一屏', kind: 'rebuild', build: 'vmRenderStats' },
    { id: 'flow', name: '文本流', group: '重组面', hint: '正文连成文档，去气泡读长文', kind: 'rebuild', build: 'vmRenderFlow' }
];

/// 旧四档 → 合并档（2026-11-15 v10 用户要求「四个代码模式合并为一个按钮」）
/// 存量 localStorage（`chat.viewMode`）里的旧 id 按原组合迁移到 code + 三项开关，不丢原先的选择：
///   codetool = 工具开 / 首行关 / 回复关；codetoolhead = 工具 + 首行；codetoolheadfmt = 三项全开
var VM_LEGACY_CODE_VIEWS = {
    codetool: { tools: true, head: false, reply: false },
    codetoolhead: { tools: true, head: true, reply: false },
    codetoolheadfmt: { tools: true, head: true, reply: true }
};

/// 写类工具（行标记 vm-write）——改动面 / 写操作 / 改动清单共用同一份名单
var VM_WRITE_TOOLS = {
    'text-write': 1, 'text-replace': 1, 'text-append': 1,
    'file-move': 1, 'file-copy': 1, 'file-delete': 1,
    'cs-patch': 1, 'cs-member': 1, 'cs-comment': 1,
    'git-commit': 1, 'git-push': 1,
    'db-put': 1, 'db-update': 1, 'db-delete': 1, 'dbAdmin-create': 1, 'dbAdmin-drop': 1,
    'config-set': 1, 'config-cat-set': 1, 'config-reset': 1
};

/// 文件类工具（行标记 vm-file）——文件面用（读 / 写 / 搜 / 查）
var VM_FILE_TOOLS = {
    'text-read': 1, 'text-read_lines': 1, 'text-read_between': 1, 'text-grep': 1,
    'text-write': 1, 'text-append': 1, 'text-replace': 1,
    'file-tree': 1, 'file-find': 1, 'file-stat': 1, 'file-hash': 1, 'file-diff': 1, 'file-version': 1,
    'file-move': 1, 'file-copy': 1, 'file-delete': 1
};

function viewSpecOf(id) {
    for (var i = 0; i < VIEW_SPECS.length; i++) {
        if (VIEW_SPECS[i].id === id) { return VIEW_SPECS[i]; }
    }
    return null;
}

/// 切回「全部」/ 回滚 full 重绘的渐进揭示（2026-11-18）——底部逐帧向上显示，避一次性 layout + 满屏入场动画卡顿
/// 背景：替代视图（filter / rebuild）期间 #chatMsgs 被 body.vm-alt 隐藏；切回时 / 回滚 full 帧整棵树一次上屏，
/// 数百行同时触发布局与 .chat-in / .chat-bubble 入场动画 → 整屏卡死。改为每帧揭示底部 1 行，
/// 视口钉底，视觉上「从最下面往上长」。单例守卫：新一轮切换 / 全量重放接管旧揭示。
/// 节奏（2026-11-19 自适应）：短会话每 2 帧 1 行（~190 行 6s，用户偏好的慢节奏不变）；
/// 超长会话按 ALL_REVEAL_MAX_FRAMES 自动加大每步行数——1995 行从 ~66s 降到 ~7s，总时长封顶。
/// 首批同步揭示（不等第一帧），其后隔帧推进——单帧 display 变更集中在帧末一次 layout，空档留给主线程。
/// 🔴 前台让位（2026-11-18 用户「刷新时我可能滚滚轮」）：揭示期间监听 wheel / touchstart + scrollTop 非我方变更；
/// 用户一介入立即 finish(keepScroll=true)——一次性交还完整内容、保留其当前视口，绝不跟他抢滚动条。
/// 降级：行数 ≤ ALL_REVEAL_MIN 或无 requestAnimationFrame（测试环境）→ 一次性全显，行为等同改前。
var allRevealSeq = 0;
var ALL_REVEAL_STEP = 1;   // 每批揭示行数——短会话固定 1 行，超长会话按 ALL_REVEAL_MAX_FRAMES 自适应放大
var ALL_REVEAL_SKIP = 2;   // 隔帧数——2 = 每 2 帧走一步（~6s 铺完 190 行）；调大更慢，调 1 = 每帧 1 行
var ALL_REVEAL_MAX_FRAMES = 420;   // 总揭示帧数封顶——1995 行 ≈ 7s；短会话不受影响（1 行/2 帧）
var ALL_REVEAL_MIN = 8;
var allRevealCleanup = null;   // 当前揭示的收尾函数（解绑监听 + 恢复常态），供中断调用

/// 中断清理——被切换 / 全量重绘接管时同步恢复常态（旧 step 下一帧自行退出）
function allRevealCancel() {
    // 窗口化揭示（2026-11-20）——同步取消在途循环 + 解除揭示期挂起闸
    if (typeof walCancelReveal === 'function') {
        walCancelReveal();
    }
    window.bandRevealSuspended = false;
    allRevealSeq = allRevealSeq + 1;
    window.chatRevealing = false;   // 取消也要解除揭示期跟随抑制（否则永久不跟随）
    if (allRevealCleanup) {
        allRevealCleanup(false);
        allRevealCleanup = null;
    }
    var box = (typeof persistContainer === 'function') ? persistContainer() : document.getElementById('chatMsgs');
    if (box) {
        box.classList.remove('revealing');
        var marked = box.querySelectorAll('.vm-revealed');
        for (var i = 0; i < marked.length; i = i + 1) {
            marked[i].classList.remove('vm-revealed');
        }
    }
}

function revealAllView() {
    // 窗口化路径（2026-11-20 · 左右解耦）——骨架行撑起全量高、尾部窗口逐帧向上长，
    // 每帧只布局一屏；旧实现（下方）只在「窗口模型未就绪」（如测试直接 appendItem）时兜底。
    var _wb = (typeof persistContainer === 'function') ? persistContainer() : document.getElementById('chatMsgs');
    if (typeof walIsReady === 'function' && walIsReady(_wb) && typeof walRevealStart === 'function') {
        walRevealStart();
        return;
    }
    var box = _wb;
    if (!box || !box.children || box.children.length === 0) {
        return;
    }
    var seq = ++allRevealSeq;
    if (allRevealCleanup) { allRevealCleanup(false); allRevealCleanup = null; }   // 接管上一轮
    var rows = [];
    for (var i = 0; i < box.children.length; i = i + 1) {
        var r = box.children[i];
        if (r && r.classList && r.classList.contains('chat-row')) {
            rows.push(r);
        }
    }
    if (rows.length <= ALL_REVEAL_MIN || typeof requestAnimationFrame !== 'function') {
        box.classList.remove('revealing');
        return;   // 少量 / 无 rAF——一次到位，等同原行为（测试环境走此路）
    }
    box.classList.add('revealing');
    // 渐进揭示挂起滚动带观察器（2026-11-18）——揭示期每行 class 变化会触发 scroll.js 三个 MutationObserver
    // （childList / class / characterData），每个都全量遍历 + getBoundingClientRect；挂起后揭示完成统一重建一次。
    window.bandRevealSuspended = true;
    window.chatRevealing = true;   // 揭示期标志——main.js followWanted 借此返回 false（防新块 append 把视口抢回底部）
    for (var c = 0; c < rows.length; c = c + 1) {
        rows[c].classList.remove('vm-revealed');
    }
    var idx = rows.length;   // 从最后一行往上
    var finished = false;
    var lastSet = 0;
    function setBottom() {
        box.scrollTop = box.scrollHeight;
        lastSet = box.scrollTop;   // 同步值比对基准——用户改 scrollTop 即让位（含拖动滚动条 / 键盘翻页，wheel 抓不到的路径）
    }
    function unbind() {
        if (typeof document !== 'undefined' && document.removeEventListener) {
            document.removeEventListener('wheel', onUserTake, true);
            document.removeEventListener('touchstart', onUserTake, true);
        }
    }
    function finish(keepScroll) {
        if (finished) { return; }
        finished = true;
        unbind();
        if (allRevealCleanup === finish) { allRevealCleanup = null; }
        box.classList.remove('revealing');   // 解除 display:none——所有行一次到位
        for (var k = 0; k < rows.length; k = k + 1) {
            rows[k].classList.remove('vm-revealed');
        }
        window.chatRevealing = false;   // 解除跟随抑制——此后新块 append 可正常跟随
        // 🔴 揭示完成即熄灭跟随（无论是否用户介入）——这是「滚轮没反应」的根因：
        // full 帧 scrollBottomNow 把 jumpSticky 点亮，揭示完成后若保持，后续每个 append 都走 scrollFollow
        // 把视口一路拉回底部，用户滚轮上滑立刻被覆盖 = 「滑了半天没反应」。
        // 揭示是一次「主动切视图看内容」——完成后应处于自由浏览态，用户上滑即停、不被 append 抢。
        if (typeof window.jumpSticky !== 'undefined') {
            jumpSticky = false;
            jumpFollowSync();
        }
        // keepScroll=true（用户介入）——不钉底，完全保留用户视口；false（自然完成）——钉底显示最新（但不保持跟随）
        if (!keepScroll) {
            box.scrollTop = box.scrollHeight;
            lastSet = box.scrollTop;
        }
        // 解除滚动带观察器挂起闸——恢复常态后统一重建一次（揭示期每行 class 变化都被 scroll.js 观察器跳过）
        window.bandRevealSuspended = false;
        // 揭示期间隐藏行几何为 0——恢复常态后重算滚动带刻度
        if (typeof bandScheduleRebuild === 'function') {
            bandScheduleRebuild();
        }
    }
    function onUserTake() { finish(true); }   // 用户滚轮 / 触摸——渐进让位，完整内容交还
    if (typeof document !== 'undefined' && document.addEventListener) {
        document.addEventListener('wheel', onUserTake, { passive: true, capture: true });
        document.addEventListener('touchstart', onUserTake, { passive: true, capture: true });
    }
    allRevealCleanup = finish;
    setBottom();   // 首批钉底
    // 平滑优先（2026-11-19 用户「要平滑不要极速」）——步长上限 clamp=2：
    // 实测 stepNow=10 揭示撞展开大块产生 4349ms 巨帧；stepNow=1 剔除起步帧后 p99=35/max=67ms 极平滑。
    // 超长会话宁可铺得慢（用户滚轮一介入即 finish 全显，不等铺完），也不让单帧塞多行撞大块。
    var stepNow = Math.max(1, Math.min(2,
        Math.ceil(rows.length / (ALL_REVEAL_MAX_FRAMES / ALL_REVEAL_SKIP))));
    var tick = ALL_REVEAL_SKIP - 1;   // 从 SKIP-1 起——首次 step() 即 tick=SKIP 整除，首批同步揭示一行
    var step = function () {
        if (finished || seq !== allRevealSeq) { return; }
        if (Math.abs(box.scrollTop - lastSet) > 2) { finish(true); return; }   // 用户滚动了（非我方设值）→ 让位
        tick = tick + 1;
        // 隔帧推进——空帧只做让位检测、不碰 DOM（一次 display 变更触发的 layout / 入场动画最贵），
        // 每 SKIP 帧揭示 stepNow 行，把主线程空档留给渲染与用户交互
        if (tick % ALL_REVEAL_SKIP !== 0) {
            requestAnimationFrame(step);
            return;
        }
        var until = idx - stepNow;
        if (until < 0) { until = 0; }
        for (var j = until; j < idx; j = j + 1) {
            rows[j].classList.add('vm-revealed');
        }
        idx = until;
        setBottom();
        if (idx > 0) {
            requestAnimationFrame(step);
        } else {
            finish(false);
        }
    };
    step();   // 首批同步揭示一行——避免「先全空一帧再出底部」的闪白；其后隔帧向上
}

/// 视图模式切换——视图层适配器核心（2026-11-15 莎定）：
/// 「全部」= 原生消息流 #chatMsgs（流式追加 / 节点操作 / 滚动带全部照旧，唯一「活」视图）；
/// 其它档 = 隐藏消息流，用 #chatViewAlt 按当前档**渲染一次**（数据源 = vmItems 持久条目全量缓存）。
/// 非当前视图不维护 DOM——切走即清空，切回 / 新块到达再建一次（只渲染当前这一种）。
function viewModeSwap(id) {
    allRevealCancel();   // 新一轮切换接管在途揭示（单例守卫）
    // 旧四档迁移（2026-11-15 v10）——存量键 / 旧调用面按原组合落到 code + 三项开关，找不到才回落缺省
    var legacy = (id && Object.prototype.hasOwnProperty.call(VM_LEGACY_CODE_VIEWS, id)) ? VM_LEGACY_CODE_VIEWS[id] : null;
    if (legacy) {
        if (typeof vmCodeOptsSet === 'function') {
            vmCodeOptsSet(legacy);
        }
        id = 'code';
    }
    var spec = viewSpecOf(id) || VIEW_SPECS[0];
    viewMode = spec.id;
    coreOnly = (spec.id === 'core');
    // 浏览态留存——全显示即删键（缺省态不落盘，存储里只留偏离档）
    viewstateSet(VIEWSTATE_VIEW_KEY, spec.id === 'all' ? '' : spec.id);
    var isAlt = (spec.id !== 'all');
    // 终端态旧值——必须在改 body 类之前取（cmdbarSync 的搬移判据靠它，见 §cmdbarSync 注释）
    var wasCmd = cmdbarActive();
    if (document.body && document.body.classList) {
        document.body.classList.toggle('vm-alt', isAlt);
        // 终端输入条（2026-11-15 v6）——终端风格档（spec.cmd）：大输入框整块让位，改成屏幕内一行输入
        document.body.classList.toggle('vm-cmd', !!spec.cmd);
    }
    cmdbarSync(!!spec.cmd, wasCmd);
    var alt = document.getElementById('chatViewAlt');
    if (isAlt) {
        if (alt) {
            alt.setAttribute('data-view', spec.id);
            vmAltJustSwitched = true;   // 切档 = 从最下面开始（2026-11-15 v3，跟「全部」一样）
            vmRenderAlt();
        }
    } else if (alt) {
        alt.innerHTML = '';
        alt.removeAttribute('data-view');
        alt.removeAttribute('data-ready');
        // 视图兼容层边界——回「全部」即停实时心跳（不打扰原生消息流 / 流式区）
        if (vmLiveTimer) {
            clearInterval(vmLiveTimer);
            vmLiveTimer = 0;
        }
        // 渐进揭示（2026-11-18）——从替代视图切回时，底部先显、逐帧向上，避整屏一次上屏卡顿
        revealAllView();
    }
    viewModeChrome(spec);
    // 切换后重排两枚 fixed 按钮（基准 = 顶栏底边，与容器显隐无关——此处保证面板开合 / 首次渲染后位置即准）
    if (typeof coreToggleLayout === 'function') {
        coreToggleLayout();
    }
    if (typeof bandScheduleRebuild === 'function') {
        bandScheduleRebuild();
    }
    // 带体在所有视图常显（2026-11-20 第三轮）——切视图后重定位到**当前滚动面**：
    // 刻度款式恒为「全部视图」固定地图不重算，只把带体矩形 / 指示块对齐到 #chatMsgs 或 #chatViewAlt。
    // 窗口化下 bandScheduleRebuild 会被 walBandActive 短路，故这里显式调 bandLayout（幂等、便宜）。
    if (typeof bandLayout === 'function') {
        bandLayout();
    }
}

/// 按钮 / 面板态同步——当前模式名 + 高亮（面板条目已建则只切 on 类）
function viewModeChrome(spec) {
    var cur = document.getElementById('chatViewCur');
    if (cur) {
        cur.textContent = spec.short || spec.name;
        cur.title = spec.name;   // 按钮位窄——short 截断时悬停看全名
    }
    var head = document.getElementById('chatViewModes');
    if (head) {
        head.classList.toggle('on', spec.id !== 'all');
        head.title = spec.name;   // 长名 short 落到按钮时，悬停任意处看全名
    }
    var list = document.getElementById('chatViewList');
    if (!list) { return; }
    var items = list.querySelectorAll('.ch-vp-item');
    for (var i = 0; i < items.length; i++) {
        items[i].classList.toggle('on', items[i].getAttribute('data-view-id') === spec.id);
    }
}

// ── 行标记（视图过滤判据）──────────────────────
/// 行标记——按块型 / 内容形态打类（幂等；切模式与单块挂载共用）
/// text：vm-code（含代码块）/ vm-table（含表格）/ vm-img / vm-long（>2000 字）/ vm-task（任务清单）
/// user：vm-img / vm-long / vm-task；工具卡：vm-err / vm-big（>10KB）/ vm-write / vm-file
/// 另给块内 .md-copy 打 .vm-md-code（含 <pre>）——块内形态 CSS 的判据
function vmDecorateRow(row) {
    if (!row || !row.getAttribute) { return; }
    var type = row.getAttribute('data-type') || '';
    row.classList.remove('vm-code', 'vm-table', 'vm-img', 'vm-long', 'vm-big', 'vm-write', 'vm-file', 'vm-task', 'vm-err');
    if (type === 'text') {
        var blocks = row.querySelectorAll('.md-block');
        var hasCode = false;
        for (var b = 0; b < blocks.length; b++) {
            var kids = blocks[b].children;
            for (var k = 0; k < kids.length; k++) {
                var child = kids[k];
                if (!child.classList || !child.classList.contains('md-copy')) { continue; }
                var isCode = !!child.querySelector('pre');
                child.classList.toggle('vm-md-code', isCode);
                if (isCode) { hasCode = true; } else { row.classList.add('vm-table'); }
            }
        }
        if (hasCode) { row.classList.add('vm-code'); }
        if (row.querySelector('.chat-imgs')) { row.classList.add('vm-img'); }
        if ((row.textContent || '').length > 2000) { row.classList.add('vm-long'); }
        if (row.querySelector('.md-task')) { row.classList.add('vm-task'); }
        return;
    }
    if (type === 'user') {
        if (row.querySelector('.chat-imgs')) { row.classList.add('vm-img'); }
        var t = row.textContent || '';
        if (t.length > 2000) { row.classList.add('vm-long'); }
        if (t.indexOf('- [ ]') >= 0 || t.indexOf('- [x]') >= 0 || t.indexOf('待办') >= 0) { row.classList.add('vm-task'); }
        return;
    }
    if (type === 'toolcard' || type === 'toolrun') {
        var tool = row.getAttribute('data-tool') || '';
        if (row.classList.contains('err')) { row.classList.add('vm-err'); }
        if ((row.textContent || '').length > 10000) { row.classList.add('vm-big'); }
        if (VM_WRITE_TOOLS[tool] === 1) { row.classList.add('vm-write'); }
        if (VM_FILE_TOOLS[tool] === 1) { row.classList.add('vm-file'); }
        return;
    }
    if (type === 'reason') {
        // Think 段——正文里含「明显代码块」即打 vm-code（代码 / 代码+工具 / 改动面按它筛行）
        // 判据 = view-alt.js::vmExtractThinkCode 非空（围栏块 + 松散代码段，注释行保留）；
        // DOM 取全文（.ct-full = 原文行内渲染结果；行内渲染不吞 ``` 行与缩进）
        if (typeof vmExtractThinkCode === 'function') {
            var fullEl = row.querySelector('.chat-think .ct-full');
            var thinkText = fullEl ? (fullEl.textContent || '') : (row.textContent || '');
            if (vmExtractThinkCode(thinkText).length > 0) {
                row.classList.add('vm-code');
            }
        }
    }
}

/// 单行可见性（不含 lastRound 语义）——rows 类型集合 + need 标记要求
function vmRowVisible(row, spec) {
    var type = row.getAttribute('data-type') || '';
    if (spec.rows && spec.rows.indexOf(type) < 0) { return false; }
    var need = spec.need ? spec.need[type] : null;
    if (need) {
        var ok = false;
        for (var i = 0; i < need.length; i++) {
            if (row.classList.contains(need[i])) { ok = true; break; }
        }
        if (!ok) { return false; }
    }
    return true;
}

/// 视图层重绘——按当前 spec 分派：
///   filter 档 → 气泡流（vmRenderStream，复用块渲染函数，与消息流同形）
///   rebuild 档 → 专用视觉语言（函数定义在 view-alt.js）
/// 统一收口：重建 → 重挂实时尾块 → 滚动归位（2026-11-15 v3：切档贴底、正用时跟随，跟「全部」一样）
var vmAltJustSwitched = false;

/// 跟随判据——内容不满一屏 / 距底 <80px 视为想看最新
/// 2026-11-15：统一走 followWanted（跳底按钮点亮 = 持续跟随；熄灭 = 仅贴底时跟）
function vmAltFollowWanted(box) {
    if (!box) {
        return true;
    }
    if (typeof followWanted === 'function') {
        return followWanted(box);
    }
    if (box.scrollHeight <= box.clientHeight + 8) {
        return true;
    }
    return (box.scrollHeight - box.scrollTop - box.clientHeight) < 80;
}

function vmRenderAlt() {
    var box = document.getElementById('chatViewAlt');
    if (!box) { return; }
    var spec = viewSpecOf(viewMode);
    if (!spec || spec.id === 'all') {
        box.innerHTML = '';
        box.removeAttribute('data-ready');
        vmAltJustSwitched = false;
        return;
    }
    var follow = vmAltJustSwitched || vmAltFollowWanted(box);
    vmAltJustSwitched = false;
    var prevTop = box.scrollTop;
    box.innerHTML = '';
    box.removeAttribute('data-ready');
    if (spec.kind === 'filter') {
        if (typeof vmRenderStream === 'function') {
            vmRenderStream(box, spec);
        }
    } else {
        var fn = (spec.build && typeof window !== 'undefined') ? window[spec.build] : null;
        if (typeof fn === 'function') {
            fn(box, spec);
        }
    }
    // 实时尾块（重建后被清掉 → 按最近一次 live 段重挂）
    if (typeof vmAltLivePaint === 'function') {
        vmAltLivePaint();
    }
    if (follow) {
        box.scrollTop = box.scrollHeight;   // 从最下面开始 / 跟随最新
    } else {
        box.scrollTop = prevTop;            // 用户往上翻——重绘不打断阅读
    }
    box.setAttribute('data-ready', '1');    // 增量追加准入标记（v3.1）
    // 对话位置映射（2026-12-05）——视图 DOM 建好后收一次：行 → 带体快照坐标，
    // 供指示块 / 点拖定位按「对话位置」工作（不再是本视图百分比）
    if (typeof vmWalMapRebuild === 'function') {
        vmWalMapRebuild();
    }
    if (typeof vmLiveTickEnsure === 'function') {
        vmLiveTickEnsure();                 // 切档后恢复实时心跳（v3.3；全部视图不触发本函数）
    }
    if (typeof bandThumbSync === 'function') {
        bandThumbSync();                    // 重绘后指示块立即归位（不等下一次滚动）
    }
}

// ── 适配器刷新调度 ─────────────────────────────
/// 新块到达（persist.js 挂载口调用）——「全部」视图零动作（原生消息流自己就是最新的）
/// 2026-11-15 v3.1（用户报「刷新率不够 / 只看某个视图时其它视图不用刷」）：
///   filter 档 → 增量追加（新块直接接末尾，不重建整屏；前台视图优先，流式期间 O(新增) 而非 O(全量)）
///   其余档 → 合并同批全量重绘（80ms，原 250ms）
var vmAltTimer = 0;
function vmAltNotify(items) {
    if (viewMode === 'all') {
        return;
    }
    if (items && items.length > 0 && typeof vmAltAppendItems === 'function' && vmAltAppendItems(items)) {
        if (vmAltTimer) {
            clearTimeout(vmAltTimer);   // 已增量到位——撤销排队的全量重绘
            vmAltTimer = 0;
        }
        return;
    }
    if (vmAltTimer) {
        return;
    }
    vmAltTimer = setTimeout(function () {
        vmAltTimer = 0;
        if (viewMode !== 'all') {
            vmRenderAlt();
        }
    }, 80);
}

/// 全量重绘后立即重绘（不等防抖，避免整屏旧内容停留）
function vmAltReset() {
    if (vmAltTimer) {
        clearTimeout(vmAltTimer);
        vmAltTimer = 0;
    }
    if (viewMode !== 'all') {
        vmRenderAlt();
    }
}

// ── 模式面板 ─────────────────────────────────
/// 面板构建——分组清单（建一次；当前项高亮由 viewModeChrome 维护）
function viewPanelBuild() {
    var list = document.getElementById('chatViewList');
    if (!list || list.getAttribute('data-built') === '1') { return; }
    var group = '';
    for (var i = 0; i < VIEW_SPECS.length; i++) {
        var s = VIEW_SPECS[i];
        if (s.group !== group) {
            group = s.group;
            list.appendChild(elText('div', 'ch-vp-group', group));
        }
        var item = el('div', 'ch-vp-item');
        item.setAttribute('data-view-id', s.id);
        item.appendChild(elText('span', 'ch-vp-name', s.name));
        item.appendChild(elText('span', 'ch-vp-hint', s.hint));
        if (s.keys) {
            item.appendChild(elText('span', 'ch-vp-keyb', s.keys));
        }
        item.addEventListener('click', (function (id) {
            return function () { chatViewModePick(id); };
        })(s.id));
        list.appendChild(item);
    }
    list.setAttribute('data-built', '1');
}

/// 面板显隐——贴视图按钮右侧（左缘 = 按钮右缘 + 6px，顶对齐）
function viewPanelShow() {
    viewPanelBuild();
    var panel = document.getElementById('chatViewPanel');
    var head = document.getElementById('chatViewModes');
    if (!panel || !head) { return; }
    var r = head.getBoundingClientRect();
    panel.style.left = Math.round(r.right + 6) + 'px';
    panel.style.top = Math.round(r.top) + 'px';
    panel.style.display = 'block';
    head.classList.add('on');
    var cur = viewSpecOf(viewMode);
    if (cur) { viewModeChrome(cur); }
}

function viewPanelHide() {
    var panel = document.getElementById('chatViewPanel');
    if (panel) { panel.style.display = 'none'; }
    var head = document.getElementById('chatViewModes');
    if (head) { head.classList.toggle('on', viewMode !== 'all'); }
}

function chatViewPanelToggle() {
    var panel = document.getElementById('chatViewPanel');
    if (panel && panel.style.display !== 'none') {
        viewPanelHide();
        return;
    }
    viewPanelShow();
}

/// 模式选择——面板条目点击 / 数字快捷键共用
function chatViewModePick(id) {
    viewModeSwap(id);
    viewPanelHide();
}

/// Think 折叠开关——左预留带「全部 / 精简」下方（整体点击翻转：展开 ⇄ 折叠）
function chatThinkToggle() {
    thinkCollapseSwap(thinkCollapsed !== true);
}

/// Think 折叠单点——全局切档：落盘 + 已渲染块同批切 .full + 开关态 / 标签随动
/// 块语义（blocks/reason.js::thinkToggle 同一口径）：`.chat-think.done.full` = 展开档；无 .full = 压缩档
/// 🔴 点一下全局生效——遍历 #chatMsgs 内全部 Think 块；此后新块由挂载口（persist.js → thinkCollapseApplyNode）沿用当前态
function thinkCollapseSwap(on) {
    thinkCollapsed = (on === true);
    // 浏览态留存——展开即删键（缺省态不落盘，存储里只留「折叠」这一种偏离）
    viewstateSet(VIEWSTATE_THINK_KEY, thinkCollapsed ? '1' : '');
    var msgs = document.getElementById('chatMsgs');
    if (msgs) {
        thinkCollapseApplyNode(msgs);
    }
    var sw = document.getElementById('chatThinkToggle');
    if (sw) {
        if (thinkCollapsed) {
            sw.classList.add('on');
        } else {
            sw.classList.remove('on');
        }
    }
    var label = document.getElementById('chatThinkLabel');
    if (label) {
        label.textContent = thinkCollapsed ? '折叠思考' : '展开思考';
    }
    if (typeof vmAltReset === 'function' && viewMode !== 'all') {
        vmAltReset();   // 替代视图跟随——折叠态在重绘时由 thinkCollapseApplyNode 应用到每块
    }
    if (typeof bandScheduleRebuild === 'function') {
        bandScheduleRebuild();
    }
}

/// Think 默认档应用——新块挂载口（persist.js 逐条调用）：按当前全局态给块内 .chat-think 切 .full
/// 默认（thinkCollapsed = false）= 加 .full 展开；折叠态 = 去 .full 走压缩档（单块点头行仍可单独切）
function thinkCollapseApplyNode(node) {
    if (!node || typeof node.querySelectorAll !== 'function') {
        return;
    }
    var boxes = node.querySelectorAll('.chat-think.done');
    for (var i = 0; i < boxes.length; i = i + 1) {
        if (thinkCollapsed) {
            boxes[i].classList.remove('full');
        } else {
            boxes[i].classList.add('full');
        }
    }
}

/// Think 懒展开（2026-11-19 用户定）——底部 THINK_LAZY_TAIL 条完整展开，更早的历史块保持压缩摘要，
/// 只在用户滚动到该块附近时才就地展开（IntersectionObserver 触发一次即保持，不收回）。
/// 目的：超长会话首屏只让少量展开块进样式+布局，避免数百个全文块造成 5s+ 巨帧；
/// 🔴 不做限高——展开后仍是全文完整显示，只是时机从「一次性全展开」改成「按需展开」。
/// 与全局折叠开关共存：thinkCollapsed=true（用户手动折叠）时全部压缩、不懒展开，尊重用户意图。
var THINK_LAZY_TAIL = 30;
var thinkLazyObserver = null;

function thinkLazyReset() {
    if (thinkLazyObserver) {
        thinkLazyObserver.disconnect();
        thinkLazyObserver = null;
    }
}

/// 在 display:none 包裹内调用（首帧整树重建时）：除尾部 N 条外，其余 .chat-think.done 去 .full 并标记待触发。
/// 这样恢复可见时只有尾部 N 条全展开进布局，其余是压缩摘要（低成本）。
function thinkLazySetup(box) {
    if (thinkCollapsed || !box || typeof box.querySelectorAll !== 'function') {
        return;
    }
    var boxes = box.querySelectorAll('.chat-think.done');
    var n = boxes.length;
    if (n <= THINK_LAZY_TAIL) {
        return;   // 不超过阈值——全部保持展开（thinkCollapseApplyNode 已加 .full）
    }
    var i;
    for (i = 0; i < n - THINK_LAZY_TAIL; i = i + 1) {
        boxes[i].classList.remove('full');
        boxes[i].setAttribute('data-think-lazy', '1');
    }
    for (i = n - THINK_LAZY_TAIL; i < n; i = i + 1) {
        boxes[i].classList.add('full');
        boxes[i].removeAttribute('data-think-lazy');
    }
}

/// 恢复可见后调用：观察待触发块，滚动到视口附近（上下各 600px 缓冲）即就地展开一次并停止观察。
function thinkLazyObserve(box) {
    if (thinkCollapsed || !box || typeof box.querySelectorAll !== 'function' || typeof IntersectionObserver !== 'function') {
        return;
    }
    var targets = box.querySelectorAll('.chat-think.done[data-think-lazy="1"]');
    if (!targets.length) {
        return;
    }
    if (!thinkLazyObserver) {
        thinkLazyObserver = new IntersectionObserver(function (entries) {
            for (var k = 0; k < entries.length; k = k + 1) {
                if (!entries[k].isIntersecting) { continue; }
                var el = entries[k].target;
                el.classList.add('full');
                el.removeAttribute('data-think-lazy');
                if (thinkLazyObserver) { thinkLazyObserver.unobserve(el); }
                // 窗口化（2026-11-20）——展开改变行高，把实测高回写行模型（否则滚动窗口二分错位）
                var row = (typeof el.closest === 'function') ? el.closest('.chat-row') : null;
                if (row && typeof walReevaluate === 'function') { walReevaluate(row); }
            }
            // 展开改变几何——重算滚动带刻度（下一帧，节流）
            if (typeof bandScheduleRebuild === 'function') { bandScheduleRebuild(); }
        }, { root: box, rootMargin: '600px 0px 600px 0px' });
    }
    for (var j = 0; j < targets.length; j = j + 1) {
        thinkLazyObserver.observe(targets[j]);
    }
}

/// 弹层占正文区（2026-11-15 用户要求）——Note / 定时两弹层不再从侧栏右侧弹出（侧面大竖排），
/// 改为覆盖消息正文区（刚开新会话正文区本就空）；左右宽度由 CSS 变量负责，这里只写 top / height。
/// 基准 = 顶栏底 + 8 → 输入区顶 − 8；替代视图（消息流 display:none）下仍用顶栏与输入区，不会飞到顶部。
function chatPopPlace(el) {
    if (!el) { return; }
    var top = 8;
    var bottom = (window.innerHeight || 0) - 8;
    var bar = document.getElementById('chatbar');
    if (bar && typeof bar.getBoundingClientRect === 'function') {
        var bb = bar.getBoundingClientRect();
        if (bb.height > 0) { top = Math.round(bb.bottom + 8); }
    }
    var input = document.getElementById('chatinput');
    if (input && typeof input.getBoundingClientRect === 'function') {
        var ib = input.getBoundingClientRect();
        if (ib.height > 0) { bottom = Math.round(ib.top - 8); }
    }
    if (bottom - top < 80) { bottom = top + 80; }
    el.style.top = top + 'px';
    el.style.height = (bottom - top) + 'px';
}

/// 视图模式按钮定位——fixed 顶边对齐内容区顶部；Think 折叠开关叠在其正下方，间距 6px——同一条竖轴
/// 🔴 基准 = 顶栏（#chatbar）底边 + 8，不用 #chatMsgs：替代视图（body.vm-alt）下消息流 display:none，
///    getBoundingClientRect 全 0 → load / resize 时两枚按钮会飞到页面顶部（2026-11-15 用户报「有些会话飘到上面」）
/// 顶栏高度随字体加载 / 信息位文本变化——ResizeObserver + fonts.ready 双触发重排（见 inputBind）
function coreToggleLayout() {
    var head = document.getElementById('chatViewModes');
    if (!head) {
        return;
    }
    var top = 8;
    var bar = document.getElementById('chatbar');
    if (bar && typeof bar.getBoundingClientRect === 'function') {
        var bb = bar.getBoundingClientRect();
        if (bb.height > 0) {
            top = Math.round(bb.bottom + 8);
        }
    }
    head.style.top = top + 'px';
    var thinkSw = document.getElementById('chatThinkToggle');
    var thinkTop = Math.round(top + (head.offsetHeight || 24) + 6);
    if (thinkSw) {
        thinkSw.style.top = thinkTop + 'px';
    }
    // 模型指纹按钮（2026-12-26）——左预留带第三枚：展开思考正下方（工具包上方）
    var fpSw = document.getElementById('chatFingerprint');
    var fpTop = Math.round(thinkTop + (thinkSw ? (thinkSw.offsetHeight || 22) : 0) + 6);
    if (fpSw) {
        fpSw.style.top = fpTop + 'px';
    }
    // 工具包按钮（2026-12-19）——串在模型指纹下方
    var packSw = document.getElementById('chatToolPack');
    var packTop = Math.round(fpTop + (fpSw ? (fpSw.offsetHeight || 22) : 0) + 6);
    if (packSw) {
        packSw.style.top = packTop + 'px';
    }
    // 左预留带竖排（2026-11-15 v2）：视图模式 → 展开思考 → 模型指纹 → 工具包 → Note 气泡 → 定时 → 跳底
    // 逐件串联（高度实测）——字号缩放 / 顶栏变高 / 弹层显隐都不叠压
    var noteWrap = document.getElementById('noteWrap');
    if (noteWrap && thinkSw) {
        var noteTop = Math.round(packTop + (packSw ? (packSw.offsetHeight || 22) : 0) + 6);
        noteWrap.style.top = noteTop + 'px';
        var jump = document.getElementById('chatJumpBottom');
        if (jump) {
            jump.style.top = Math.round(noteTop + (noteWrap.offsetHeight || 50) + 6) + 'px';
        }
    }
    var panel = document.getElementById('chatViewPanel');
    if (panel && panel.style.display !== 'none') {
        viewPanelShow();
    }
    var packPanel = document.getElementById('chatToolPackPanel');
    if (packPanel && packPanel.style.display !== 'none' && typeof toolPackPanelShow === 'function') {
        toolPackPanelShow();
    }
    var fpPanel = document.getElementById('chatFpPanel');
    if (fpPanel && fpPanel.style.display !== 'none' && typeof fingerprintPanelPlace === 'function') {
        fingerprintPanelPlace();
    }
    // 弹层占正文区（2026-11-15）——窗口 / 顶栏 / 输入区变化时同步重排（只在展开态）
    var np = document.getElementById('notePopover');
    if (np && np.style.display === 'flex') { chatPopPlace(np); }
    var dp = document.getElementById('delayPopover');
    if (dp && dp.style.display === 'flex') { chatPopPlace(dp); }
}

/// 视图模式快捷键——Alt+V 开合面板；面板内数字 1–9 选模式；Esc 关
function viewModeKeydown(e) {
    if (!e || !e.key) { return; }
    if (e.altKey && (e.key === 'v' || e.key === 'V')) {
        e.preventDefault();
        chatViewPanelToggle();
        return;
    }
    var panel = document.getElementById('chatViewPanel');
    if (!panel || panel.style.display === 'none') { return; }
    if (e.key === 'Escape') {
        viewPanelHide();
        return;
    }
    // 数字快切只在非文本输入面生效——面板开着时用户回到输入框打字，不能被吃掉按键
    var t = e.target;
    if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable)) { return; }
    if (!e.altKey && !e.ctrlKey && !e.metaKey && /^[1-9]$/.test(e.key)) {
        for (var i = 0; i < VIEW_SPECS.length; i++) {
            if (VIEW_SPECS[i].keys === e.key) {
                e.preventDefault();
                chatViewModePick(VIEW_SPECS[i].id);
                return;
            }
        }
    }
}

/// 输入区接线——元素缺失即跳过（防御式）；本件加载于页面尾部，DOM 已就绪
function inputBind() {
    var send = document.getElementById('chatSendBtn');
    if (send) {
        send.addEventListener('click', chatSend);
    }
    var input = document.getElementById('chatSendInput');
    if (input) {
        // 输入草稿——逐键写盘（刷新 / 误关页不丢未发送内容）
        input.addEventListener('input', function () {
            draftSync();
            // 终端档镜像——两个输入面同一份内容（唯一源仍是本框 / draftSync）
            if (cmdbarActive()) {
                var cmd = document.getElementById('chatCmdInput');
                if (cmd && cmd.value !== input.value) {
                    cmd.value = input.value;
                    cmdbarGrow(cmd);
                }
            }
        });
        input.addEventListener('keydown', function (e) {
            // Enter 发送（阻止 textarea 插入换行）；Shift+Enter 走默认换行
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                chatSend();
            }
        });
    }
    // 终端输入条（2026-11-15 v6）——Enter 发送 / Shift+Enter 换行 / 随内容增高 / 双按钮
    var cmdInput = document.getElementById('chatCmdInput');
    if (cmdInput) {
        cmdInput.addEventListener('input', function () {
            var big = document.getElementById('chatSendInput');
            if (big) {
                big.value = cmdInput.value;   // 草稿唯一源仍是 #chatSendInput（刷新恢复同一条通道）
            }
            draftSync();
            cmdbarGrow(cmdInput);
        });
        cmdInput.addEventListener('keydown', function (e) {
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                chatSendFrom(cmdInput);
                cmdbarGrow(cmdInput);
            }
        });
    }
    var cmdSendBtn = document.getElementById('chatCmdSend');
    if (cmdSendBtn) {
        cmdSendBtn.addEventListener('click', function () {
            chatSendFrom(document.getElementById('chatCmdInput'));
        });
    }
    var cmdStopBtn = document.getElementById('chatCmdStop');
    if (cmdStopBtn) {
        cmdStopBtn.addEventListener('click', chatPause);
    }
    var pause = document.getElementById('chatPause');
    if (pause) {
        pause.addEventListener('click', chatPause);
    }
    var cont = document.getElementById('chatContinue');
    if (cont) {
        cont.addEventListener('click', chatContinue);
    }
    var fresh = document.getElementById('chatNew');
    if (fresh) {
        fresh.addEventListener('click', chatNewSession);
    }
    var reload = document.getElementById('chatRefresh');
    if (reload) {
        reload.addEventListener('click', chatRefresh);
    }
    var toggle = document.getElementById('chatLiveToggle');
    if (toggle) {
        // 开关点击——单按钮：整体点击即在输入 / 流式之间翻转（标签随态改字，位置归 CSS）
        toggle.addEventListener('click', chatLiveToggle);
    }
    var viewHead = document.getElementById('chatViewModes');
    if (viewHead) {
        // 视图模式——点按钮开合模式面板；顶边对齐对话区（字号缩放 / 窗口变化时重算）
        viewHead.addEventListener('click', chatViewPanelToggle);
        coreToggleLayout();
        if (typeof window.addEventListener === 'function') {
            window.addEventListener('resize', coreToggleLayout);
            window.addEventListener('load', coreToggleLayout);
        }
        // 顶栏高度是定位基准（底边）——字体加载 / 信息位文本变化都会改它，尺寸一变即重排
        var barEl = document.getElementById('chatbar');
        if (barEl && typeof ResizeObserver === 'function') {
            new ResizeObserver(function () { coreToggleLayout(); }).observe(barEl);
        }
        if (document.fonts && document.fonts.ready && typeof document.fonts.ready.then === 'function') {
            document.fonts.ready.then(function () { coreToggleLayout(); });
        }
    }
    if (typeof document.addEventListener === 'function') {
        // 快捷键——Alt+V 开合 / 数字 1–9 快切 / Esc 关
        document.addEventListener('keydown', viewModeKeydown);
        // 点面板外关闭（面板条目点击自己处理，交给 chatViewModePick）
        document.addEventListener('click', function (e) {
            var panel = document.getElementById('chatViewPanel');
            if (!panel || panel.style.display === 'none') { return; }
            var t = e && e.target;
            if (panel.contains(t)) { return; }
            var head = document.getElementById('chatViewModes');
            if (head && head.contains(t)) { return; }
            viewPanelHide();
        });
    }
    var thinkSw = document.getElementById('chatThinkToggle');
    if (thinkSw) {
        // Think 折叠开关——整体点击翻转（全局生效；定位随视图模式按钮同一排版函数）
        thinkSw.addEventListener('click', chatThinkToggle);
    }
    // 跳底按钮（2026-11-15 用户要求）——点击即点亮并持续跟随；滚动监听同步亮灭（两个滚动容器都听）
    var jump = document.getElementById('chatJumpBottom');
    if (jump) {
        jump.addEventListener('click', jumpFollowClick);
    }
    var scrollBoxes = [document.getElementById('chatMsgs'), document.getElementById('chatViewAlt')];
    for (var sb = 0; sb < scrollBoxes.length; sb++) {
        if (scrollBoxes[sb]) {
            scrollBoxes[sb].addEventListener('scroll', jumpFollowScroll);
        }
    }
    if (typeof jumpFollowSync === 'function') {
        jumpFollowSync();
    }
    // URL 预填优先（面板「交接收工」带 ?draft= 打开）——先填，draftRestore 见非空即让位
    urlDraftApply();
    // 浏览态恢复——页面加载一次（此处早于 SSE 首帧的注入报告重放，故草稿优先于挂载预填）
    draftRestore();
    // 代码档三项开关（v10）——先读回开关再恢复视图模式：旧档 id（codetool*）迁移时会覆盖这三项
    if (typeof vmCodeOptsRestore === 'function') {
        vmCodeOptsRestore();
    }
    viewModeRestore();
    thinkCollapseRestore();
}

inputBind();
