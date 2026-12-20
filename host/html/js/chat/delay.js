// ═══════════════════════════════════════════
// chat/delay.js —— 定时指令面板（侧翼件 A170 · 规格 design-ch4-delay §六）
//
// 数据源：state 段 `delay` 字段（A185——原 GET /api/v1/delay 旁路端点退役；条目含绝对 dueAt，
//         倒计时本地自算，1 秒粒度，页面不可见停表）——本件退化为纯显示（经主干 stateRenderDelay 分发）
// 写面：指令总线（delay.add|sec|content · delay.addat · delay.addatloop · delay.set · delay.cancel · delay.loop）
//       ——复用 input.js 的 postCommand，零新写端点；变更后列表由 state 帧推送自更新（不回拉）
// 交互：按钮展开弹层（与 Note 弹层互斥）；分区 = 待触发（列表 · 倒计时主信息）+ 插入指令（分钟窗口 · 快捷档填值 · 循环）
//
// 形态：弹层——DOM 在 chat.html（#delayWrap 段），样式 chat.css「延迟指令队列」段；本件零新增样式
// ═══════════════════════════════════════════

/// 当前列表（数据源快照——state 段投影）
var delayEntries = [];
/// 倒计时句柄（有可见条目且页面可见才跑）
var delayTimer = null;
/// 行内编辑中的条目 id（null = 无）
var delayEditingId = null;

/// 快捷档（相对时长·秒）——单一出口：新建区与行内编辑条共用
var delayQuickDefs = [
    { label: '5m', sec: 300 },
    { label: '15m', sec: 900 },
    { label: '30m', sec: 1800 },
    { label: '1h', sec: 3600 },
    { label: '2h', sec: 7200 },
    { label: '6h', sec: 21600 },
    { label: '12h', sec: 43200 }
];

/// state 段投影——整段接收（由主干 stateRenderDelay 分发；空段 = 空表）
///
/// 编辑态守卫（2026-12-03）：内容就地编辑 / 改时刻编辑条进行中不重建列表——
/// state 帧 250ms 级推送，重建会销毁输入框（输入被回填值冲掉，编辑活不过 1 秒）；
/// 编辑结束（保存 / 取消）由 finish 侧调 delayRender 重建，数据已在 delayEntries 里。
function delayApplyState(d) {
    delayEntries = (d && d.entries) ? d.entries : [];
    if (delayListEditing()) {
        return;
    }
    delayRender();
}

/// 列表是否处于编辑态——内容就地编辑（输入框在盘）/ 行内改时刻编辑条打开
function delayListEditing() {
    if (delayEditingId !== null) {
        return true;
    }
    var list = document.getElementById('delayList');
    if (!list) {
        return false;
    }
    return list.getElementsByClassName('delay-text-input').length > 0;
}

/// 面板展开 / 收起——与 Note 弹层互斥（两弹层同位置）
function delayToggle() {
    var pop = document.getElementById('delayPopover');
    if (!pop) {
        return;
    }
    if (pop.style.display === 'none' || pop.style.display === '') {
        noteClose();
        delayRender();
        pop.style.display = 'flex';
        if (typeof chatPopPlace === 'function') { chatPopPlace(pop); }
        delaySyncTimer();
    } else {
        delayClose();
    }
}

/// 收起——按钮切换 / 外部点击 / 与 Note 互斥三处共用
function delayClose() {
    var pop = document.getElementById('delayPopover');
    if (!pop) {
        return;
    }
    pop.style.display = 'none';
    delayEditingId = null;
    delaySyncTimer();
}

/// 倒计时文本——剩余时长（>1 天显示天 + 时）
function delayFmtRemain(ms) {
    var s = Math.floor(Math.max(0, ms) / 1000);
    var d = Math.floor(s / 86400);
    var h = Math.floor((s % 86400) / 3600);
    var m = Math.floor((s % 3600) / 60);
    var sec = s % 60;
    if (d > 0) {
        return d + '天' + h + '时';
    }
    if (h > 0) {
        return h + ':' + delayPad(m) + ':' + delayPad(sec);
    }
    return m + ':' + delayPad(sec);
}

/// 两位补零
function delayPad(n) {
    return (n < 10 ? '0' : '') + n;
}

/// 到点时刻文本——本机时区（今天只显时刻，跨天带日期）
function delayFmtDue(ms) {
    var d = new Date(ms);
    var now = new Date();
    var hm = delayPad(d.getHours()) + ':' + delayPad(d.getMinutes()) + ':' + delayPad(d.getSeconds());
    if (d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate()) {
        return hm;
    }
    return (d.getMonth() + 1) + '-' + delayPad(d.getDate()) + ' ' + hm;
}

/// 来源标记——delay（人工）/ sleep（等待）/ timer（排程）/ restart（宿主重启）
function delaySrcMark(source) {
    if (source === 'sleep') { return '💤'; }
    if (source === 'restart') { return '🔄'; }
    if (source === 'timer') { return '⏳'; }
    return '⏰';
}

/// 副列文本——到点时刻 + 循环 / 已响标记（渲染与测试共用单一出口）
function delayDueText(e) {
    var t = delayFmtDue(e.dueAt);
    if (e.loop) { t = t + ' 🔁'; }
    if (e.fired > 0) { t = t + ' 已响 ' + e.fired; }
    return t;
}

/// 即将触发判据——倒计时 ≤60 秒高亮
function delayCdSoon(ms) {
    return ms <= 60000;
}

/// 快捷档 → 绝对时刻（同刻取值——循环时长精确等于档位）
function delayQuickDueAt(sec, now) {
    var base = (typeof now === 'number') ? now : Date.now();
    return base + sec * 1000;
}

/// 分钟输入取值——正整数字符串 → 分钟数；空 / 非法返回 null
function delayParseMinutes(v) {
    var t = (v || '').trim();
    if (t.length === 0) {
        return null;
    }
    var n = parseInt(t, 10);
    if (isNaN(n) || n <= 0) {
        return null;
    }
    return n;
}

/// 自定义分钟后数 → 实际触发时刻文本（灰字预览；非法 = 占位）
function delayMinutesHint(min) {
    if (min === null) {
        return '= --:--';
    }
    return '= ' + delayFmtDue(delayQuickDueAt(min * 60));
}

/// 指令行拼装——单一出口（格式漂移防线）
function delayAddLine(sec, content) {
    return 'delay.add|' + String(sec) + '|' + content;
}

function delayAddAtLoopLine(dueAt, content) {
    return 'delay.addatloop|' + String(dueAt) + '|' + content;
}

function delaySetLine(id, dueAt) {
    return 'delay.set|' + String(id) + '|' + String(dueAt);
}

function delayContentLine(id, content) {
    return 'delay.content|' + String(id) + '|' + content;
}

function delayCancelLine(id) {
    return 'delay.cancel|' + String(id);
}

function delayLoopLine(id, on) {
    return 'delay.loop|' + String(id) + '|' + (on ? '1' : '0');
}

/// 快捷档 chips HTML——单一出口（新建区与行内编辑条共用）
function delayChipsHtml(act, id) {
    var html = '<div class="delay-chips">';
    for (var i = 0; i < delayQuickDefs.length; i = i + 1) {
        var d = delayQuickDefs[i];
        html = html + '<button class="delay-chip" data-act="' + act + '" data-sec="' + String(d.sec) + '"';
        if (id !== null && id !== undefined) {
            html = html + ' data-id="' + String(id) + '"';
        }
        html = html + '>' + d.label + '</button>';
    }
    html = html + '</div>';
    return html;
}

/// 列表渲染——重建（数据变化时调用）；倒计时由 delayTick 原地更新
function delayRender() {
    var list = document.getElementById('delayList');
    if (!list) {
        return;
    }
    var count = document.getElementById('delayCount');
    if (count) {
        count.textContent = delayEntries.length > 0 ? (' ' + delayEntries.length) : '';
    }
    var secCount = document.getElementById('delaySecCount');
    if (secCount) {
        secCount.textContent = delayEntries.length > 0 ? (' · ' + delayEntries.length + ' 条') : '';
    }
    list.textContent = '';
    if (delayEntries.length === 0) {
        var empty = document.createElement('div');
        empty.className = 'delay-empty';
        empty.textContent = '（空）';
        list.appendChild(empty);
        delaySyncTimer();
        return;
    }
    for (var i = 0; i < delayEntries.length; i = i + 1) {
        list.appendChild(delayBuildRow(delayEntries[i]));
        if (delayEditingId === delayEntries[i].id) {
            list.appendChild(delayBuildEditRow(delayEntries[i]));
            delayEditHint();
        }
    }
    delaySyncTimer();
}

/// 单行构造——来源标记 / 倒计时 / 到点 / 内容 / 循环 · 改 · 取消
function delayBuildRow(e) {
    var remain = e.dueAt - Date.now();
    var row = document.createElement('div');
    row.className = 'delay-row';
    row.setAttribute('data-id', String(e.id));
    var mark = document.createElement('span');
    mark.className = 'delay-mark';
    mark.textContent = delaySrcMark(e.source);
    var cd = document.createElement('span');
    cd.className = delayCdSoon(remain) ? 'delay-cd soon' : 'delay-cd';
    cd.setAttribute('data-due', String(e.dueAt));
    cd.textContent = delayFmtRemain(remain);
    var due = document.createElement('span');
    due.className = 'delay-due';
    due.textContent = delayDueText(e);
    var text = document.createElement('span');
    text.className = 'delay-text';
    text.textContent = e.content;
    text.title = '点击修改注入内容（Enter 保存 / Esc 取消）';
    text.setAttribute('data-act', 'content-edit');
    text.setAttribute('data-id', String(e.id));
    var loopBtn = document.createElement('button');
    loopBtn.className = 'delay-act';
    loopBtn.textContent = e.loop ? '🔁' : '单次';
    loopBtn.title = '切换循环（触发后按相同时长重排，不自动移除）';
    loopBtn.setAttribute('data-act', 'loop');
    loopBtn.setAttribute('data-id', String(e.id));
    loopBtn.setAttribute('data-loop', e.loop ? '1' : '0');
    var edit = document.createElement('button');
    edit.className = 'delay-act';
    edit.textContent = '改';
    edit.title = '改触发时刻（快捷档为相对当前时刻；也可直接选时刻）';
    edit.setAttribute('data-act', 'edit');
    edit.setAttribute('data-id', String(e.id));
    var cancel = document.createElement('button');
    cancel.className = 'delay-act';
    cancel.textContent = '×';
    cancel.title = '取消该条目';
    cancel.setAttribute('data-act', 'cancel');
    cancel.setAttribute('data-id', String(e.id));
    row.appendChild(mark);
    row.appendChild(cd);
    row.appendChild(due);
    row.appendChild(text);
    row.appendChild(loopBtn);
    row.appendChild(edit);
    row.appendChild(cancel);
    return row;
}

/// 行内编辑条——快捷档（相对当前时刻）+ 自定义分钟（回填剩余分钟，灰字预览实际时刻）
function delayBuildEditRow(e) {
    var wrap = document.createElement('div');
    wrap.className = 'delay-edit';
    wrap.innerHTML = '<span class="delay-edit-label">改为</span>'
        + delayChipsHtml('edit-quick', e.id)
        + '<input type="number" min="1" step="1" class="delay-edit-min" id="delayEditMin" placeholder="分钟" value="' + delayRemainMinutes(e.dueAt) + '">'
        + '<span class="delay-edit-label">分钟后</span>'
        + '<span class="delay-hint" id="delayEditHint">= --:--</span>'
        + '<button class="delay-act" data-act="edit-ok" data-id="' + String(e.id) + '">确定</button>'
        + '<button class="delay-act" data-act="edit-cancel">取消</button>';
    return wrap;
}

/// 行内编辑灰字刷新——分钟 → 实际触发时刻（输入事件与打开编辑条时调用）
function delayEditHint() {
    var hint = document.getElementById('delayEditHint');
    var input = document.getElementById('delayEditMin');
    if (!hint || !input) {
        return;
    }
    hint.textContent = delayMinutesHint(delayParseMinutes(input.value));
}

/// 剩余分钟回填——行内编辑默认值（≥1 的整数分钟；已过时刻按 1）
function delayRemainMinutes(dueAt) {
    var n = Math.ceil((dueAt - Date.now()) / 60000);
    if (isNaN(n) || n < 1) {
        return 1;
    }
    return n;
}

/// 新建区快捷档渲染——四档（点击即把分钟数填进下方自定义窗口，不直接提交）
function delayRenderQuick() {
    var row = document.getElementById('delayQuickRow');
    if (!row) {
        return;
    }
    row.innerHTML = delayChipsHtml('quick-pick', null);
    delayRenderCustom();
}

/// 选中态标记——分钟值与某档位相等时高亮该 chip（单一出口）
function delayMarkQuickSel() {
    var row = document.getElementById('delayQuickRow');
    if (!row) {
        return;
    }
    var minInput = document.getElementById('delayCustomMin');
    var cur = minInput ? delayParseMinutes(minInput.value) : null;
    var chips = row.getElementsByClassName('delay-chip');
    for (var i = 0; i < chips.length; i = i + 1) {
        var sec = chips[i].getAttribute('data-sec');
        var on = (sec !== null && cur !== null && parseInt(sec, 10) === cur * 60);
        chips[i].className = on ? 'delay-chip on' : 'delay-chip';
    }
}

/// 自定义窗口常显——默认 30 分钟（仅空值回填，不覆盖用户输入）；灰字预览实际时刻
function delayRenderCustom() {
    var min = document.getElementById('delayCustomMin');
    if (min && min.value.length === 0) {
        min.value = '30';
    }
    delayCustomHint();
    delayMarkQuickSel();
}

/// 自定义灰字刷新——分钟 → 实际触发时刻（输入事件与展开时调用）
function delayCustomHint() {
    var hint = document.getElementById('delayCustomHint');
    var input = document.getElementById('delayCustomMin');
    if (!hint || !input) {
        return;
    }
    hint.textContent = delayMinutesHint(delayParseMinutes(input.value));
}

/// 倒计时刷新——原地更新（不重建 DOM）
function delayTick() {
    var list = document.getElementById('delayList');
    if (!list) {
        return;
    }
    var nodes = list.getElementsByClassName('delay-cd');
    for (var i = 0; i < nodes.length; i = i + 1) {
        var due = parseInt(nodes[i].getAttribute('data-due'), 10);
        var remain = due - Date.now();
        nodes[i].textContent = delayFmtRemain(remain);
        var want = delayCdSoon(remain) ? 'delay-cd soon' : 'delay-cd';
        if (nodes[i].className !== want) {
            nodes[i].className = want;
        }
    }
}

/// 计时器同步——有可见条目且页面可见才跑表（空表 / 隐藏页零开销）
function delaySyncTimer() {
    var need = false;
    if (delayEntries.length > 0 && document.visibilityState !== 'hidden') {
        var pop = document.getElementById('delayPopover');
        if (pop && pop.style.display === 'flex') {
            need = true;
        }
    }
    if (need && delayTimer === null) {
        delayTimer = setInterval(delayTick, 1000);
    }
    if (!need && delayTimer !== null) {
        clearInterval(delayTimer);
        delayTimer = null;
    }
}

/// 事件委托——列表行 / 编辑条 / 快捷档三面统一分派（列表重建无需重绑）
function delayOnClick(ev) {
    var t = ev.target;
    if (!t || !t.getAttribute) {
        return;
    }
    var act = t.getAttribute('data-act');
    if (!act) {
        return;
    }
    var id = t.getAttribute('data-id');
    if (act === 'cancel') {
        delaySend(delayCancelLine(id));
        return;
    }
    if (act === 'content-edit') {
        delayContentEdit(id);
        return;
    }
    if (act === 'loop') {
        delayLoopClick(t);
        return;
    }
    if (act === 'edit') {
        delayToggleEdit(id);
        return;
    }
    if (act === 'edit-cancel') {
        delayEditingId = null;
        delayRender();
        return;
    }
    if (act === 'edit-ok') {
        delayEditOk(id);
        return;
    }
    if (act === 'edit-quick') {
        delayEditQuick(id, t.getAttribute('data-sec'));
        return;
    }
    if (act === 'quick-pick') {
        delayPickQuick(t.getAttribute('data-sec'));
        return;
    }
}

/// 输入事件委托——自定义分钟 / 行内编辑分钟变化即刷灰字（列表重建无需重绑）
function delayOnInput(ev) {
    var t = ev.target;
    if (!t || !t.id) {
        return;
    }
    if (t.id === 'delayCustomMin') {
        delayCustomHint();
        delayMarkQuickSel();
        return;
    }
    if (t.id === 'delayEditMin') {
        delayEditHint();
    }
}

/// 内容就地编辑——点击内容格换输入框（Enter / 失焦保存，Esc 取消，空内容不提交）
function delayContentEdit(id) {
    var list = document.getElementById('delayList');
    if (!list) {
        return;
    }
    var row = list.querySelector('.delay-row[data-id="' + String(id) + '"]');
    if (!row) {
        return;
    }
    var span = row.getElementsByClassName('delay-text')[0];
    if (!span || span.getAttribute('data-editing') === '1') {
        return;
    }
    var old = span.textContent;
    span.setAttribute('data-editing', '1');
    span.textContent = '';
    var input = document.createElement('input');
    input.type = 'text';
    input.className = 'delay-text-input';
    input.value = old;
    span.appendChild(input);
    input.focus();
    input.select();
    var closed = false;
    function finish(commit) {
        if (closed) {
            return;
        }
        closed = true;
        var next = input.value.trim();
        if (!commit || next.length === 0 || next === old) {
            delayRender();
            return;
        }
        // 乐观更新——列表立即显示新内容（后端失败只进日志，state 帧回来时覆盖）
        var n = parseInt(id, 10);
        for (var i = 0; i < delayEntries.length; i = i + 1) {
            if (delayEntries[i].id === n) {
                delayEntries[i].content = next;
                break;
            }
        }
        delaySend(delayContentLine(id, next));
        delayRender();
    }
    input.addEventListener('keydown', function (ev) {
        if (ev.key === 'Enter') {
            ev.preventDefault();
            finish(true);
            return;
        }
        if (ev.key === 'Escape') {
            ev.preventDefault();
            finish(false);
        }
    });
    input.addEventListener('blur', function () {
        finish(true);
    });
}

/// 行内编辑开关——同一条目再点收起
function delayToggleEdit(id) {
    var n = parseInt(id, 10);
    delayEditingId = (delayEditingId === n) ? null : n;
    delayRender();
}

/// 新建区快捷档——把档位分钟数填进自定义窗口（不直接提交；可再手改）
function delayPickQuick(secRaw) {
    var input = document.getElementById('delayCustomMin');
    if (input) {
        input.value = String(Math.round(parseInt(secRaw, 10) / 60));
    }
    delayRenderCustom();
}

/// 新建提交——自定义窗口的分钟数（相对时长·后端算 dueAt，零漂移）
function delayAddSubmit() {
    var textInput = document.getElementById('delayText');
    if (!textInput) {
        return;
    }
    var content = textInput.value.trim();
    if (content.length === 0) {
        warn('延迟指令新建：内容为空');
        return;
    }
    var minInput = document.getElementById('delayCustomMin');
    var minutes = minInput ? delayParseMinutes(minInput.value) : null;
    if (minutes === null) {
        warn('延迟指令新建：分钟后数须为正整数');
        return;
    }
    var loopInput = document.getElementById('delayLoop');
    var loop = (loopInput && loopInput.checked) ? true : false;
    var sec = minutes * 60;
    var line = loop ? delayAddAtLoopLine(delayQuickDueAt(sec), content) : delayAddLine(sec, content);
    textInput.value = '';
    delaySend(line);
}

/// 行内改时刻——快捷档（相对当前时刻，点即提交）
function delayEditQuick(id, secRaw) {
    delayEditingId = null;
    delaySend(delaySetLine(id, delayQuickDueAt(parseInt(secRaw, 10))));
}

/// 行内改时刻——自定义分钟（相对当前时刻，灰字已预览实际时刻）
function delayEditOk(id) {
    var input = document.getElementById('delayEditMin');
    var minutes = input ? delayParseMinutes(input.value) : null;
    if (minutes === null) {
        warn('延迟指令改时刻：自定义分钟后数须为正整数');
        return;
    }
    delayEditingId = null;
    delaySend(delaySetLine(id, delayQuickDueAt(minutes * 60)));
}

/// 循环开关——切换条目 loop 标记（触发后按相同时长重排）
function delayLoopClick(t) {
    var id = t.getAttribute('data-id');
    var next = t.getAttribute('data-loop') === '1' ? '0' : '1';
    delaySend(delayLoopLine(id, next === '1'));
}

/// 指令投递——写面复用指令总线；列表变更由 state 帧推送自更新（A185：不再回拉列表）
function delaySend(line) {
    postCommand(line);
}

/// 初始化——按钮 / 输入绑定 + 快捷档渲染 + 首次拉取 + 页面可见性联动
function delayInit() {
    var btn = document.getElementById('delayBtn');
    if (btn) {
        btn.addEventListener('click', function (e) {
            e.stopPropagation();
            delayToggle();
        });
    }
    var pop = document.getElementById('delayPopover');
    if (pop) {
        pop.addEventListener('click', delayOnClick);
        pop.addEventListener('input', delayOnInput);
    }
    var addBtn = document.getElementById('delayAddBtn');
    if (addBtn) {
        addBtn.addEventListener('click', delayAddSubmit);
    }
    var textInput = document.getElementById('delayText');
    if (textInput) {
        textInput.addEventListener('keydown', function (e) {
            if (e.key === 'Enter') {
                delayAddSubmit();
            }
        });
    }
    delayRenderQuick();
    // 外部点击收起
    document.addEventListener('click', function (e) {
        var p = document.getElementById('delayPopover');
        var wrap = document.getElementById('delayWrap');
        if (!p || !wrap) {
            return;
        }
        if (p.style.display !== 'flex') {
            return;
        }
        if (wrap.contains(e.target)) {
            return;
        }
        delayClose();
    });
    // 页面可见性——隐藏停表（dueAt 权威，回来自算补齐）
    document.addEventListener('visibilitychange', function () {
        if (document.visibilityState === 'hidden') {
            if (delayTimer !== null) {
                clearInterval(delayTimer);
                delayTimer = null;
            }
        } else {
            delayTick();
            delaySyncTimer();
        }
    });
}

delayInit();
