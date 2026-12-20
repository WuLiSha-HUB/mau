// ═══════════════════════════════════════════
// chat/note.js —— Note 面板（侧翼件 A169）
//
// 数据源：state 段的 note 字段（唯一状态源——state.js 的 stateRenderNote 钩子调入本件）
// 写面：指令总线（note.add <文本> / note.start）——复用 input.js 的 postCommand
// 交互：气泡（条数 + 当前任务摘要）点击展开弹层；再点 / 点外部收起；与定时弹层互斥
//
// 形态：气泡 + 弹层——DOM 在 chat.html（#noteWrap 段），样式 chat.css「M4c Note」段；本件零新增样式
// 载荷：{ tasks:[…], current, done, justCompleted }（后端 ChatSession.BuildNoteJson）
// ═══════════════════════════════════════════

/// 弹层展开态——只由点击控制（状态变动不自动展开）
var noteOpen = false;

// ── 完成态展示窗口（2026-11-15 用户要求）─────────────────────
// 后端 justCompleted 一旦置 true 就不会自动清（只有 set / Clear 复位）——「🎉 全部完成」会常驻气泡。
// 展示窗口归前端：首帧见到即起 10 秒定时，到点落「已过期」标记并回落「Note · 空」；
// 🔴 过期标记挡住后续 state 帧重开窗口（真链路实测：只复位窗口时下一帧又亮回去）；重新立计划 / justCompleted 转 false 才复位。
var NOTE_DONE_SHOW_MS = 10000;
var noteDoneUntil = 0;
var noteDoneTimer = 0;
var noteDoneExpired = false;

/// 完成态到点回落——只改气泡与标题（列表本就为空）
function noteIdlePaint() {
    var text = document.getElementById('noteBubbleText');
    var title = document.getElementById('noteTitle');
    if (text) { text.textContent = 'Note · 空'; }
    if (title) { title.textContent = 'Note · 空'; }
}

/// 起定时——到点置过期标记 + 回落
function noteScheduleIdle() {
    if (noteDoneTimer) {
        clearTimeout(noteDoneTimer);
    }
    noteDoneTimer = setTimeout(function () {
        noteDoneTimer = 0;
        noteDoneUntil = 0;
        noteDoneExpired = true;
        noteIdlePaint();
    }, NOTE_DONE_SHOW_MS);
}

/// 状态投影——state 段每次应用后调用（无容器时零动作）
function noteRenderFromState(note) {
    var d = note || {};
    var tasks = d.tasks || [];
    var current = d.current || 0;
    var text = document.getElementById('noteBubbleText');
    var title = document.getElementById('noteTitle');
    var list = document.getElementById('noteList');
    // 空计划——区分「刚全部完成」与「本来就是空」（Q7：完成态外观层匹配）
    // 2026-11-15 用户要求：完成态定时——展示 10 秒后自动回落空态（后端 justCompleted 常驻不清，展示窗口归前端）
    if (tasks.length === 0) {
        if (d.justCompleted === true) {
            // 首次见到完成态才开窗口；已过期则不再重开（后端 justCompleted 常驻 true）
            if (!noteDoneExpired && noteDoneUntil === 0) {
                noteDoneUntil = Date.now() + NOTE_DONE_SHOW_MS;
                noteScheduleIdle();
            }
        } else {
            // 完成态已结束（Clear / 新计划）——过期标记与窗口一并复位，下次完成可重新展示
            noteDoneExpired = false;
            noteDoneUntil = 0;
            if (noteDoneTimer) {
                clearTimeout(noteDoneTimer);
                noteDoneTimer = 0;
            }
        }
        var completed = (d.justCompleted === true) && !noteDoneExpired && (noteDoneUntil === 0 || Date.now() < noteDoneUntil);
        if (text) { text.textContent = completed ? '🎉 全部完成' : 'Note · 空'; }
        if (title) { title.textContent = completed ? 'Note · 全部完成' : 'Note · 空'; }
        if (list) {
            list.innerHTML = '<div class="note-row" style="color:var(--ch-fg-weak);font-size:var(--ch-fs-tag)">暂无计划——可手动新增任务</div>';
        }
        return;
    }
    // 有任务——完成态窗口作废（重新立计划）
    noteDoneExpired = false;
    noteDoneUntil = 0;
    if (noteDoneTimer) {
        clearTimeout(noteDoneTimer);
        noteDoneTimer = 0;
    }
    // 气泡——条数 + 当前任务摘要（30 字截断——固定大小不撑布局）
    var summary = tasks[current] || '';
    if (summary.length > 30) {
        summary = summary.substring(0, 30) + '…';
    }
    if (text) { text.textContent = 'Note ' + (current + 1) + '/' + tasks.length + ' · ' + summary; }
    if (title) { title.textContent = 'Note (' + (current + 1) + '/' + tasks.length + ')'; }
    var html = '';
    for (var i = 0; i < tasks.length; i = i + 1) {
        var cls = 'note-row';
        var mark = '[ ]';
        if (i < current) {
            cls = cls + ' done';
            mark = '[x]';
        } else if (i === current) {
            cls = cls + ' current';
            mark = '[>]';
        }
        html = html + '<div class="' + cls + '"><span class="mark">' + mark + '</span><span>'
            + mdEscapeHtml(tasks[i]) + '</span></div>';
    }
    if (list) { list.innerHTML = html; }
}

/// 弹层开关——两弹层同位置，展开即收起定时（反向见 delay.js）
function noteToggle() {
    noteOpen = (noteOpen !== true);
    var pop = document.getElementById('notePopover');
    if (pop) {
        pop.style.display = noteOpen ? 'flex' : 'none';
        if (noteOpen && typeof chatPopPlace === 'function') { chatPopPlace(pop); }
    }
    if (noteOpen && typeof delayClose === 'function') {
        delayClose();
    }
}

/// 收起——互斥面调用（幂等）
function noteClose() {
    if (noteOpen !== true) {
        return;
    }
    noteOpen = false;
    var pop = document.getElementById('notePopover');
    if (pop) { pop.style.display = 'none'; }
}

/// 新增任务——投递 note.add（列表刷新走 state 帧，前端不本地追加）
function noteAddSubmit() {
    var input = document.getElementById('noteAddInput');
    if (!input) {
        return;
    }
    var text = (input.value || '').replace(/^\s+|\s+$/g, '');
    if (text.length === 0) {
        return;
    }
    input.value = '';
    postCommand('note.add ' + text);
}

/// 开始 Note——把计划拼接进度推给 LLM 执行（忙时按钮禁用——stateSyncControls）
function noteStart() {
    postCommand('note.start');
}

/// 接线——气泡 / 按钮 / 输入 + 外部点击收起（本件加载于页面尾部，DOM 已就绪）
function noteBind() {
    var bubble = document.getElementById('noteBubble');
    if (bubble) {
        bubble.addEventListener('click', noteToggle);
    }
    var addBtn = document.getElementById('noteAddBtn');
    if (addBtn) {
        addBtn.addEventListener('click', noteAddSubmit);
    }
    var startBtn = document.getElementById('noteStartBtn');
    if (startBtn) {
        startBtn.addEventListener('click', noteStart);
    }
    var input = document.getElementById('noteAddInput');
    if (input) {
        input.addEventListener('keydown', function (e) {
            if (e.key === 'Enter') {
                e.preventDefault();
                noteAddSubmit();
            }
        });
    }
    // 外部点击收起——展开态点击 wrap 外任意处关闭
    document.addEventListener('click', function (e) {
        if (noteOpen !== true) {
            return;
        }
        var wrap = document.getElementById('noteWrap');
        if (wrap && wrap.contains(e.target)) {
            return;
        }
        noteClose();
    });
}

noteBind();
