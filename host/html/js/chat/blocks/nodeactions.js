// ═══════════════════════════════════════════
// blocks/nodeactions.js —— 节点操作条（回滚 / 编辑 / 分支）
//
// 交互（2026-11-15 莎定）：**点一下块，块左侧外面浮出竖排按钮**——不常驻、不占位、不影响阅读。
//   再点同一块 / 点别处 / 滚动 / 改窗口尺寸 → 收起。
//   🔴 回滚 = **两段式**：第一次点 ⟲ 按钮变红「确认」（不执行），再点一次才回滚；4 秒无操作自动复位。
//   🔴 编辑 = **原位改**：直接在块自己的渲染 DOM 上开 contenteditable（**样式一律不变**），
//      操作条就地换成 ✓ 保存 / ✕ 取消；Ctrl+Enter 保存 · Esc 取消。
//
// 定位：会话里**所有持久块**共用。入口 `appendNodeActions(container, item)`（container = 气泡）：
//   · item.msgIndex ≥ 0 → 按消息索引回滚（session.rollback——切点语义由后端按角色判定）
//   · item.msgIndex < 0 且 item.ts > 0 → 按块时间戳回滚（session.rollbackat——非前文派生块）
//   · 可编辑面：user（编辑并重发 session.resend）/ text（正文 session.edit）/
//       reason（思考 session.editreason）/ toolcard（结果 session.edit）
//
// 实现要点：
//   · 操作条**默认不进 DOM**（零占位），浮出时挂 body + fixed 定位——避开 #chatMsgs 的滚动裁剪。
//   · 编辑目标 = 块内已有的内容元素（.md-block / .chat-user-text / .ct-full / .seg-out .tr）；
//     保存取渲染文本（innerText），Markdown 语法会按所见即所得落成纯文本。
//   · 含图片的消息 / 结构化工具结果不就地编辑（图片引用与结构化头无法用纯文本回写）——出声拒绝。
// 指令一律走指令总线（postCommand）——本件不拼网络请求；投递回执走通知面（warn）。
// 加载顺序：本件在 blocks 段最前——各渲染件加载后即可调用（函数声明全局可见）。
// ═══════════════════════════════════════════

/// 可编辑块型——user 走「编辑并重发」，text / reason / toolcard 走「只改内容」
var NODE_EDIT_KIND = { 'user': 'user', 'text': 'text', 'reason': 'reason', 'toolcard': 'toolcard' };

/// 点击块时**不弹操作条**的热区——块自身的交互面（折叠头 / 链接 / 按钮 / 输入件 / 编辑中内容）
var NODE_ACTIONS_SKIP_SEL = '.node-actions, summary, button, a, input, label, .ct-head, .sy-head, .node-edit-live';

/// 当前浮出的操作条（同刻最多一条）
var nodeActionsBar = null;
/// 浮出条来源气泡（点击外部判定用）
var nodeActionsBubble = null;
/// 滚动 / 尺寸监听是否已绑（只绑一次）
var nodeActionsDismissBound = false;
/// 回滚确认态（{ btn, timer }）——同一时刻只一个按钮待确认
var nodeActionsArmed = { btn: null, timer: 0 };
/// 进行中的就地编辑会话（{ bubble, els, backup, box, wasFull, exit }；null = 无编辑）
var nodeActionsEditing = null;

/// 节点操作条——为一个块登记操作能力（默认零 DOM）
/// 替代视图（视图层适配器）也挂操作条（2026-11-15 v9 用户要求）——渲染期由各视图函数按块挂载；
/// nodeActionsSuppressed 保留为通用抑制开关（当前无调用面置 true）
var nodeActionsSuppressed = false;

function appendNodeActions(container, item, opts) {
    if (nodeActionsSuppressed) {
        return;
    }
    if (!container || !item) {
        return;
    }
    var idx = item.msgIndex;
    var ts = item.ts;
    var hasIndex = (typeof idx === 'number' && idx >= 0);
    var hasTs = (typeof ts === 'number' && ts > 0);
    if (!hasIndex && !hasTs) {
        return;
    }
    var type = item.type || '';
    var bar = el('div', 'node-actions');
    // 回滚 / 撤回——两段式确认（第一次变红，第二次执行）
    var btnRollback = nodeActionBtn('⟲', 'node-btn-rollback', nodeRollbackHint(item), function () {
        armNodeRollback(btnRollback, function () { nodeRollback(item); });
    });
    bar.appendChild(btnRollback);
    // 编辑——可编辑块型（有前文索引才可编辑）；原位改，不换样式
    // opts.edit === false —— 调用面显式关闭：终端档 / 表格档是**裁剪渲染面**（只显示代码段 / 首行 / 聚合行），
    // 就地编辑会把裁剪文本回写成全文（丢内容），这些视图只挂回滚
    var kind = (opts && opts.edit === false) ? '' : NODE_EDIT_KIND[type];
    if (kind && hasIndex) {
        bar.appendChild(nodeActionBtn('✎', 'node-btn-edit', nodeEditHint(kind), function (e) {
            // 编辑会就地重建操作条（自身按钮被移除）——阻止冒泡到全局收起监听
            if (e && e.stopPropagation) {
                e.stopPropagation();
            }
            nodeEdit(container, item, kind, bar);
        }));
    }
    // 分支——沿用原 text 块语义（⧉ 从该回复新建独立猫）
    if (type === 'text' && hasIndex) {
        bar.appendChild(nodeActionBtn('⧉', 'node-btn-fork',
            '从此处新建独立猫（以该回复为起点分支新实例，继承配置与前文）',
            function () { nodeFork(idx); }));
    }
    bindNodeActionsToggle(container, bar);
}

/// 回滚提示文案——user 是撤销输入，其余是保留切点 / 清界面块
function nodeRollbackHint(item) {
    var type = item ? item.type : '';
    if (type === 'user') {
        return '撤回这条输入？点一次变红确认，再点一次执行（不可恢复）。';
    }
    if (typeof item.msgIndex !== 'number' || item.msgIndex < 0) {
        return '回滚到该块之前？点一次变红确认，再点一次执行（该块及其后的界面记录丢弃，前文按时刻同步截断）。';
    }
    if (type === 'reason') {
        return '回滚到这条思考？点一次变红确认，再点一次执行（该节点的回复与其后的消息丢弃）。';
    }
    return '回滚到此处？点一次变红确认，再点一次执行（该节点之后的消息丢弃）。';
}

/// 编辑提示文案——按块型
function nodeEditHint(kind) {
    if (kind === 'user') {
        return '原位编辑这条输入（样式不变）：保存可选「只改」或「改完回滚到本条」';
    }
    if (kind === 'reason') {
        return '原位编辑这条思考（样式不变）：保存可选「只改」或「改完回滚到本条」';
    }
    if (kind === 'toolcard') {
        return '原位编辑这条工具结果（样式不变）：保存可选「只改」或「改完回滚到本条」';
    }
    return '原位编辑这条回复（样式不变）：保存可选「只改」或「改完回滚到本条」';
}

/// 操作条按钮——图标 + 悬浮提示 + 点击回调（回调收到 click 事件，可自行 stopPropagation）
function nodeActionBtn(label, variant, title, onClick) {
    var b = el('button', 'node-btn ' + variant);
    b.type = 'button';
    b.title = title;
    b.textContent = label;
    b.addEventListener('click', function (e) { onClick(e); });
    return b;
}

/// 回滚确认态——第一次点击变红「确认」，第二次点击执行；4 秒无操作复位
function armNodeRollback(btn, onConfirm) {
    if (!btn) {
        return;
    }
    if (nodeActionsArmed.btn === btn) {
        disarmNodeRollback();
        onConfirm();
        return;
    }
    disarmNodeRollback();
    btn.__nodeLabel = btn.textContent;
    btn.textContent = '确认';
    btn.classList.add('armed');
    nodeActionsArmed.btn = btn;
    nodeActionsArmed.timer = setTimeout(function () { disarmNodeRollback(); }, 4000);
}

/// 回滚确认态复位——文案 / 红色态还原
function disarmNodeRollback() {
    var state = nodeActionsArmed;
    if (state.timer) {
        clearTimeout(state.timer);
        state.timer = 0;
    }
    if (state.btn) {
        state.btn.classList.remove('armed');
        if (state.btn.__nodeLabel) {
            state.btn.textContent = state.btn.__nodeLabel;
            state.btn.__nodeLabel = '';
        }
    }
    state.btn = null;
}

/// 点击切换——点块浮出，再点收起；块内交互热区（折叠头 / 链接 / 按钮 / 编辑中内容）不触发
function bindNodeActionsToggle(bubble, bar) {
    if (!bubble || bubble.__nodeActionsBound) {
        return;
    }
    bubble.__nodeActionsBound = true;
    bubble.addEventListener('click', function (e) {
        // 编辑中——点击落点归 contenteditable（不切换操作条）
        if (bubble.__nodeEditing) {
            return;
        }
        var target = e.target;
        if (target && target.closest && target.closest(NODE_ACTIONS_SKIP_SEL)) {
            return;
        }
        var sel = null;
        try {
            sel = window.getSelection ? window.getSelection() : null;
        } catch (err) {
            sel = null;
        }
        if (sel && String(sel).length > 0) {
            return;
        }
        if (nodeActionsBar === bar && nodeActionsBubble === bubble) {
            hideNodeActions();
            return;
        }
        showNodeActions(bubble, bar);
    });
}

/// 浮出——挂 body + fixed 定位：气泡左侧外面、竖排（不受滚动容器裁剪）
function showNodeActions(bubble, bar) {
    hideNodeActions();
    var rect = bubble.getBoundingClientRect();
    document.body.appendChild(bar);
    bar.classList.add('node-actions-float');
    var w = bar.offsetWidth || 30;
    var h = bar.offsetHeight || 60;
    var left = rect.left - w - 6;
    if (left < 4) {
        left = rect.right + 6;
    }
    var top = rect.top + Math.min(12, Math.max(0, (rect.height - h) / 2));
    if (top + h > window.innerHeight - 4) {
        top = Math.max(4, window.innerHeight - h - 4);
    }
    if (top < 4) {
        top = 4;
    }
    bar.style.left = Math.round(left) + 'px';
    bar.style.top = Math.round(top) + 'px';
    nodeActionsBar = bar;
    nodeActionsBubble = bubble;
    bindNodeActionsDismiss();
}

/// 收起——移除浮出条并复位确认态；进行中的编辑按「取消」处理（恢复原内容）
function hideNodeActions() {
    disarmNodeRollback();
    if (nodeActionsEditing) {
        nodeActionsEditing.exit(true);
    }
    if (nodeActionsBar && nodeActionsBar.parentNode) {
        nodeActionsBar.parentNode.removeChild(nodeActionsBar);
    }
    nodeActionsBar = null;
    nodeActionsBubble = null;
}

/// 全局收起——点别处 / 滚动 / 窗口尺寸变化（只绑一次）
function bindNodeActionsDismiss() {
    if (nodeActionsDismissBound) {
        return;
    }
    nodeActionsDismissBound = true;
    document.addEventListener('click', function (e) {
        if (!nodeActionsBar) {
            return;
        }
        if (nodeActionsBar.contains(e.target)) {
            // 点按钮自身——待确认态不收起（等第二次点击）；其余（已执行 / 编辑 / 保存 / 取消）收起
            if (nodeActionsArmed.btn) {
                return;
            }
            hideNodeActions();
            return;
        }
        if (nodeActionsBubble && nodeActionsBubble.contains(e.target)) {
            return;
        }
        hideNodeActions();
    });
    if (typeof persistContainer === 'function') {
        var box = persistContainer();
        if (box) {
            box.addEventListener('scroll', hideNodeActions, { passive: true });
        }
    }
    // 替代视图容器（#chatViewAlt）——同一收起语义（滚动即收起；2026-11-15 v9）
    var altBox = document.getElementById('chatViewAlt');
    if (altBox) {
        altBox.addEventListener('scroll', hideNodeActions, { passive: true });
    }
    window.addEventListener('resize', hideNodeActions);
}

/// 回滚——忙时先拦；有前文索引走 session.rollback，否则走 session.rollbackat
function nodeRollback(item) {
    if (typeof fxControlsRunning === 'function' && fxControlsRunning(appState)) {
        warn('会话忙——回滚仅空闲时可用，等本轮结束再点');
        return;
    }
    var idx = item.msgIndex;
    var cmd;
    if (typeof idx === 'number' && idx >= 0) {
        cmd = 'session.rollback ' + idx;
    } else {
        cmd = 'session.rollbackat ' + item.ts;
    }
    postCommand(cmd).then(function (got) {
        if (got && got.ok === true) {
            warn((item.type === 'user') ? '撤回已受理——会话将按切点重绘' : '回滚已受理——会话将按切点重绘');
        }
    });
}

/// 分支——从该回复新建独立猫（session.fork 同族；后端未落地时由回执提示）
function nodeFork(idx) {
    var name = window.prompt('新猫显示名：', 'fork-' + idx);
    if (!name || name.length === 0) {
        return;
    }
    postCommand('session.fork ' + name + ' ' + idx).then(function (got) {
        if (got && got.ok === true) {
            warn('分支指令已受理——请回主控界面启动新猫');
        }
    });
}

/// 编辑目标解析——返回 { els, value(), box, wasFull } 或 null（不支持就地编辑）
///
/// 目标一律取块内**已有内容元素**（不新建容器）：contenteditable 挂在它们身上，外观 / 字号 / 配色不变。
function nodeEditTarget(bubble, kind) {
    if (!bubble) {
        return null;
    }
    // 替代视图（终端档）——编辑目标由渲染面显式标注（data-vm-edit）：装饰前缀（❯ / ⏺）在容器外或由 CSS 出，
    // 编辑文本只含正文（否则前缀会被当内容写回）
    var marked = bubble.querySelector('[data-vm-edit]');
    if (marked) {
        if (bubble.querySelector('.chat-imgs')) {
            return null;
        }
        return nodeEditBulk([marked]);
    }
    if (kind === 'user') {
        if (bubble.querySelector('.chat-imgs')) {
            return null;   // 含图片：图片引用无法用纯文本回写
        }
        var parts = bubble.querySelectorAll('.chat-user-text');
        if (parts.length === 0) {
            return nodeEditBulk([bubble]);
        }
        return nodeEditBulk(Array.prototype.slice.call(parts));
    }
    if (kind === 'text') {
        if (bubble.querySelector('.chat-imgs')) {
            return null;
        }
        var blocks = bubble.querySelectorAll('.md-block');
        if (blocks.length === 0) {
            return null;
        }
        return nodeEditBulk(Array.prototype.slice.call(blocks));
    }
    if (kind === 'reason') {
        var full = bubble.querySelector('.ct-full');
        if (!full) {
            return null;
        }
        var box = bubble.querySelector('.chat-think');
        var wasFull = box ? box.classList.contains('full') : false;
        if (box) {
            box.classList.add('full');   // 压缩档下 .ct-full 不可见，先展开（编辑后按原状态复位）
        }
        return {
            els: [full],
            box: box,
            wasFull: wasFull,
            value: function () { return nodeEditText(full); }
        };
    }
    if (kind === 'toolcard') {
        var trs = bubble.querySelectorAll('.seg-out .seg-body .tr');
        if (trs.length === 0) {
            return null;
        }
        return nodeEditBulk(Array.prototype.slice.call(trs));
    }
    return null;
}

/// 多段目标——逐段 contenteditable，保存时按原顺序用换行拼接
function nodeEditBulk(els) {
    return {
        els: els,
        box: null,
        wasFull: false,
        value: function () {
            var parts = [];
            for (var i = 0; i < els.length; i++) {
                parts.push(nodeEditText(els[i]));
            }
            return parts.join('\n').replace(/\s+$/, '');
        }
    };
}

/// 元素当前可编辑文本——浏览器用 innerText（带块级换行），环境不支持时回落 textContent
function nodeEditText(el) {
    if (!el) {
        return '';
    }
    var text = (typeof el.innerText === 'string') ? el.innerText : el.textContent;
    return String(text === undefined || text === null ? '' : text);
}

/// 恢复内容后重挂 MD 复制按钮事件——innerHTML 复原会丢监听（按钮节点在备份里，不重复插入）
function nodeEditRebindCopy(root) {
    if (!root || typeof mdCopySource !== 'function' || typeof mdWriteClipboard !== 'function') {
        return;
    }
    var btns = root.querySelectorAll('.md-copy-btn');
    for (var i = 0; i < btns.length; i++) {
        (function (btn) {
            var wrap = btn.parentNode;
            btn.addEventListener('click', function () {
                mdWriteClipboard(mdCopySource(wrap)).then(function () {
                    btn.classList.add('done');
                    window.setTimeout(function () { btn.classList.remove('done'); }, 1200);
                }).catch(function (e) { console.warn('复制原文失败', e); });
            });
        })(btns[i]);
    }
}

/// 会话是否在跑（本轮进行中）——编辑前需先中止并停推请求
function nodeEditBusy() {
    return (typeof fxControlsRunning === 'function') && fxControlsRunning(appState) === true;
}

/// 等本轮收尾后进入编辑——点编辑时若在跑：发 cat.pause 停止继续推请求，轮询到 Idle 再进
function waitIdleThenEdit(bubble, item, kind, bar) {
    var deadline = Date.now() + 15000;
    var timer = setInterval(function () {
        if (!document.body.contains(bubble) || !bar || !bar.parentNode) {
            clearInterval(timer);
            warn('会话已重绘 / 操作条已收起——请重新点块再点 ✎');
            return;
        }
        if (!nodeEditBusy()) {
            clearInterval(timer);
            nodeEdit(bubble, item, kind, bar);
            return;
        }
        if (Date.now() > deadline) {
            clearInterval(timer);
            warn('等待本轮收尾超时——收尾后再点 ✎');
        }
    }, 300);
}

/// 原位编辑——块自己的 DOM 直接可编辑（样式不变）；操作条就地换 ✓ 只改 / ✓⟲ 改并回滚
function nodeEdit(bubble, item, kind, bar) {
    if (!bubble || bubble.__nodeEditing) {
        return;
    }
    // 本轮在跑：先中止（停推请求），收尾后自动进入编辑
    if (nodeEditBusy()) {
        postCommand('cat.pause');
        warn('本轮在跑——已中止并停止继续推请求，收尾后自动进入编辑');
        waitIdleThenEdit(bubble, item, kind, bar);
        return;
    }
    var target = nodeEditTarget(bubble, kind);
    if (!target) {
        warn('这块内容暂不支持原位编辑（含图片的消息 / 无结果段的工具卡）');
        return;
    }
    var originText = target.value();
    var backup = [];
    for (var i = 0; i < target.els.length; i++) {
        backup.push(target.els[i].innerHTML);
    }
    var barOrigin = [];
    if (bar) {
        while (bar.firstChild) {
            barOrigin.push(bar.removeChild(bar.firstChild));
        }
    }
    var session = {
        bubble: bubble,
        els: target.els,
        backup: backup,
        box: target.box,
        wasFull: target.wasFull,
        exit: null
    };
    var onKey = function (e) {
        if (e.key === 'Escape') {
            e.preventDefault();
            cancel();
            return;
        }
        if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
            e.preventDefault();
            commit(e.shiftKey === true);
        }
    };
    // 进入编辑态——原 DOM 加 contenteditable（样式零变化，仅虚线提示）
    for (var j = 0; j < target.els.length; j++) {
        target.els[j].setAttribute('contenteditable', 'true');
        target.els[j].classList.add('node-edit-live');
        target.els[j].addEventListener('keydown', onKey);
    }
    bubble.__nodeEditing = true;
    nodeActionsEditing = session;
    // 操作条就地换「只改 / 改并回滚 / 取消」（原按钮摘下暂存，退出编辑时放回）
    if (bar) {
        bar.appendChild(nodeActionBtn('✓', 'node-btn-edit-save',
            '只改内容——不重发、不回滚（Ctrl+Enter）', function () { commit(false); }));
        bar.appendChild(nodeActionBtn('✓⟲', 'node-btn-edit-rewind',
            '改完回滚到本条——该条之后的内容全部丢弃（Ctrl+Shift+Enter）', function () { commit(true); }));
        bar.appendChild(nodeActionBtn('✕', 'node-btn-edit-cancel',
            '取消（Esc）', function () { cancel(); }));
    }

    /// 退出编辑态——restore=true 时把原内容写回；无论哪条出口都把操作条按钮复原
    function exit(restore) {
        if (nodeActionsEditing !== session) {
            return;
        }
        nodeActionsEditing = null;
        bubble.__nodeEditing = false;
        for (var k = 0; k < target.els.length; k++) {
            target.els[k].removeAttribute('contenteditable');
            target.els[k].classList.remove('node-edit-live');
            target.els[k].removeEventListener('keydown', onKey);
            if (restore && backup[k] !== undefined) {
                target.els[k].innerHTML = backup[k];
                nodeEditRebindCopy(target.els[k]);
            }
        }
        if (target.box && target.wasFull !== true) {
            target.box.classList.remove('full');
        }
        // 操作条复原——否则下次浮出仍是 ✓ / ✕（点了无效，只能刷新页面）
        if (bar) {
            while (bar.firstChild) {
                bar.removeChild(bar.firstChild);
            }
            for (var m = 0; m < barOrigin.length; m++) {
                bar.appendChild(barOrigin[m]);
            }
        }
    }
    session.exit = exit;
    function cancel() {
        exit(true);
        hideNodeActions();
    }
    function commit(rewind) {
        var text = target.value();
        if (text === originText) {
            warn('内容未变化——未提交');
            cancel();
            return;
        }
        var cmd;
        if (kind === 'reason') {
            cmd = rewind
                ? ('session.editreasonrewind ' + item.msgIndex + ' ' + text)
                : ('session.editreason ' + item.msgIndex + ' ' + text);
        } else {
            cmd = rewind
                ? ('session.editrewind ' + item.msgIndex + ' ' + text)
                : ('session.edit ' + item.msgIndex + ' ' + text);
        }
        postCommand(cmd).then(function (got) {
            if (got && got.ok === true) {
                warn(rewind ? '已提交——内容更新并回滚到本条' : '已提交——内容已更新');
            }
        });
        exit(false);
        hideNodeActions();
    }
    // 聚焦并全选首段内容（直接打字即替换）
    if (target.els[0] && target.els[0].focus) {
        target.els[0].focus();
        try {
            var range = document.createRange();
            range.selectNodeContents(target.els[0]);
            var sel = window.getSelection();
            sel.removeAllRanges();
            sel.addRange(range);
        } catch (e) {
            // 选择失败不影响编辑
        }
    }
}
