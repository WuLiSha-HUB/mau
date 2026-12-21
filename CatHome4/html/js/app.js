// CH4 外观层 v2——app.js：全局状态 + SSE 连接 + 快照/patch + 状态区 + 日志区 + 指令 + 配置区（2026-08-25 拆分自 index.html）
// 加载顺序：app.js 最先（全局变量与公共函数在此定义；chat.js/panel.js 依赖本文件）

// [段1] 全局状态与 DOM 引用
var metaEl = document.getElementById('meta');
var catsEl = document.getElementById('cats');
var oaEl = document.getElementById('oa');
var boxesEl = document.getElementById('boxes');
var sessionsEl = document.getElementById('sessions');
var toolregEl = document.getElementById('toolreg');
var boxFilterEl = document.getElementById('boxFilter');
var boxCountEl = document.getElementById('boxCount');
boxFilterEl.addEventListener('input', function () { renderBoxFiltered(); });
var logEvents = document.getElementById('logevents');
var logFilterEl = document.getElementById('logFilter');
var rawJsonEl = document.getElementById('rawJson');
var rawInfoEl = document.getElementById('rawInfo');
var rawPauseBtn = document.getElementById('rawPause');
var cmdResultEl = document.getElementById('cmdResult');
var rawPaused = false;
var lastFrame = -1;          // 快照帧号守卫——旧快照不覆盖新快照
var fullSnapshot = null;     // 本地全快照——增量流式接收层维护（各页面渲染唯一数据源）
var logs = [];               // 内存日志数组（Log 区真相源）
var logDedupeKey = '';       // 已渲染最后一条日志的 key——拉取合并去重（同帧精确比对）
var logDedupeFrame = -1;     // 已渲染最后一条日志的帧号——拉取合并去重（数值单调比较，不受字典序影响）

// [段2] 侧栏页签切换
var tabs = document.querySelectorAll('#sidebar button');
for (var i = 0; i < tabs.length; i++) {
    tabs[i].addEventListener('click', function () {
        for (var j = 0; j < tabs.length; j++) { tabs[j].classList.remove('active'); }
        this.classList.add('active');
        var target = this.getAttribute('data-tab');
        var sections = document.querySelectorAll('.tab');
        for (var k = 0; k < sections.length; k++) { sections[k].classList.remove('active'); }
        document.getElementById('tab-' + target).classList.add('active');
    });
}

// [段3] SSE 事件流——四类事件分派
// A141——按订阅推送：面板只订阅四类（对话页另订阅 view/note——管理面事件不入 chat 流，A181）
// A372/A373——断联即视为未认证：连接一断即清令牌并切断联态（auth.js consoleSseDown）；恢复后须重输口令，
// 由 auth.js 回调 consoleReconnectSse 用新令牌重建连接（旧连接的 URL 里带的是已作废令牌）
var ES_TOPICS = 'snapshot,patch,log,cmd,state';
var es = null;

// [段3a] 建连——可重入（重连时先关旧实例，避免同一页面挂着两条流）
function connectSse() {
    if (es) { es.close(); }
    es = new EventSource('/api/v1/stream?topics=' + ES_TOPICS);
    es.addEventListener('snapshot', function (ev) {
        // 增量流式——全量快照到达（helloFrame 重连兜底）整体替换本地全快照
        var s = JSON.parse(ev.data);
        fullSnapshot = s;
        applySnapshot(s);
    });
    es.addEventListener('patch', function (ev) { applyPatch(JSON.parse(ev.data)); });   // 增量流式——变化段合并进本地全快照
    es.addEventListener('state', function (ev) {
        // A225c——猫卡实时状态（后端多猫列表变化即推；管理页猫卡自动跟随，不再靠手动刷新）
        var d = JSON.parse(ev.data);
        if (typeof applyCatState === 'function') { applyCatState(d.cats || []); }
    });
    es.addEventListener('log', function (ev) {
        // A141——服务端批量合帧：载荷为数组（兼容单条形态）
        var d = JSON.parse(ev.data);
        if (Object.prototype.toString.call(d) === '[object Array]') {
            for (var i = 0; i < d.length; i++) { pushLog(d[i]); }
        } else {
            pushLog(d);
        }
    });
    es.addEventListener('cmd', function (ev) {
        var d = JSON.parse(ev.data);
        pushLog({ time: '', frame: d.frame, level: d.ok ? 'INFO' : 'ERROR', category: 'CMD', module: d.cmdId, message: d.ok ? 'ok' : ('err=' + (d.error || '')) });
        cmdResultEl.textContent = '回执: ' + d.cmdId + ' ok=' + d.ok + ' frame=' + d.frame + (d.error ? ' error=' + d.error : '');
    });
    es.onerror = function () {
        metaEl.textContent = 'SSE 断线——自动重连...';
        if (typeof consoleSseDown === 'function') { consoleSseDown(); }
    };
    es.onopen = function () {
        // 对话已迁 chat.html 独立页（F2.1 主面板纯管理面）——重连无需对话历史兜底（A162：落差检测已退役）
        metaEl.textContent = '';
        if (typeof consoleSseUp === 'function') { consoleSseUp(); }
    };
}

// [段3b] 重建入口——auth.js 登录成功后调用（令牌已换新）
function consoleReconnectSse() {
    connectSse();
}

connectSse();

// 初始兜底——帧号守卫（旧快照不覆盖新）
fetch('/api/v1/snapshot?logs=200')
    .then(function (r) { return r.json(); })
    .then(function (s) {
        for (var i = 0; i < s.logs.length; i++) { unshiftLog(s.logs[i]); }
        if (s.frame >= lastFrame) { fullSnapshot = s; applySnapshot(s); lastFrame = s.frame; }
        refreshLogView();
    })
    .catch(function (e) { uiWarn('初始快照', e); });

// [段3b] patch 合并——变化段合并进本地全快照（增量流式：接收层处理，页面渲染逻辑不变）
function applyPatch(p) {
    if (!fullSnapshot) { return; }                    // 全量未到——忽略（helloFrame 会来）
    if (p.frame <= fullSnapshot.frame) { return; }    // 过期帧忽略
    if (p.cats) { fullSnapshot.cats = p.cats; }
    if (p.sessions) { fullSnapshot.sessions = p.sessions; }
    if (p.oa) { fullSnapshot.oa = p.oa; }
    if (p.deps) { fullSnapshot.deps = p.deps; }
    if (p.res) { fullSnapshot.res = p.res; }
    if (p.boxes) {
        var map = {};
        var cur = fullSnapshot.boxes || [];
        for (var i = 0; i < cur.length; i++) {
            map[cur[i].scope + '\u0001' + cur[i].key] = cur[i];
        }
        var set = p.boxes.set || [];
        for (var j = 0; j < set.length; j++) {
            map[set[j].scope + '\u0001' + set[j].key] = set[j];
        }
        var del = p.boxes.del || [];
        for (var k = 0; k < del.length; k++) {
            delete map[del[k].scope + '\u0001' + del[k].key];
        }
        var arr = [];
        for (var mk in map) {
            if (Object.prototype.hasOwnProperty.call(map, mk)) { arr.push(map[mk]); }
        }
        fullSnapshot.boxes = arr;
    }
    fullSnapshot.frame = p.frame;
    applySnapshot(fullSnapshot);
}

// [段4] 快照应用——状态区 + 原始区（同源渲染）
function applySnapshot(s) {
    if (s.frame < lastFrame) { return; }   // 帧号守卫
    lastFrame = s.frame;
    metaEl.textContent = 'pid=' + s.pid + ' frame=' + s.frame + ' version=' + s.version;
    renderCats(s.cats);
    renderSessions(s.sessions || []);
    renderTools(s.tools || []);
    oaEl.textContent = 'Open=' + s.oa.open + ' Work=' + s.oa.work + ' Closed=' + s.oa.closed + ' Timeout=' + s.oa.timeout;
    renderBoxes(s.boxes || []);
    if (typeof renderDeps === 'function') { renderDeps(s.deps || []); }
    if (typeof renderRes === 'function') { renderRes(s.res || null); }
    if (typeof renderBoot === 'function') { renderBoot(s.boot || null); }
    if (!rawPaused) {
        rawJsonEl.textContent = JSON.stringify(s, null, 2);
        rawInfoEl.textContent = 'frame=' + s.frame + ' · ' + s.cats.length + ' cats · ' + (s.boxes ? s.boxes.length : 0) + ' boxes';
    }
}

// [段5] Cat 卡片渲染——DOM API + textContent（安全铁律）；全字段消费：stateLines/sensors/slots/wires
function renderCats(cats) {
    catsEl.textContent = '';
    for (var i = 0; i < cats.length; i++) {
        var c = cats[i];
        var card = document.createElement('div');
        card.className = 'cat-card';
        var head = document.createElement('div');
        head.className = 'cat-head';
        var name = document.createElement('span');
        name.className = 'cat-name';
        name.textContent = c.name;
        var id = document.createElement('span');
        id.className = 'cat-id';
        id.textContent = '#' + c.id;
        head.appendChild(name);
        head.appendChild(id);
        if (c.type) {
            var type = document.createElement('span');
            type.className = 'cat-type';
            type.textContent = c.type + (c.kind ? ' · ' + c.kind : '');
            head.appendChild(type);
        }
        card.appendChild(head);
        if (c.faulted) {
            var fault = document.createElement('div');
            fault.className = 'cat-faulted';
            fault.textContent = 'FAULTED: ' + c.faultReason;
            card.appendChild(fault);
        } else {
            var st = c.status || {};
            // 自述行——实体声音（状态前醒目展示——先听它说什么，再看细节；多行自由形态；desc 在 cats[i] 顶层非 status）
            var descs = c.desc || [];
            for (var j = 0; j < descs.length; j++) {
                var d = document.createElement('div');
                d.className = 'cat-desc';
                d.textContent = descs[j];
                card.appendChild(d);
            }
            // 状态机行
            var states = document.createElement('div');
            states.className = 'cat-states';
            states.textContent = (st.stateLines || []).join('  ');
            card.appendChild(states);
            // 传感器行——信号真相（bool 着色）
            var sens = (st.sensors || []).map(function (x) {
                var span = document.createElement('span');
                span.className = (x.value === true || x.value === 'true') ? 'sen-on' : 'sen-off';
                span.textContent = (x.value === true || x.value === 'true') ? '● ' : '○ ';
                span.appendChild(document.createTextNode(x.name + '=' + String(x.value)));
                return span;
            });
            appendRow(card, 'sensors', sens);
            // 槽位行
            appendRow(card, 'slots', (st.slots || []).map(function (x) { return x.name + ' ' + x.available + '/' + x.capacity; }));
            // 导线行——busy/timedOut/lastTriggerFrame 全展示
            var wires = (st.wires || []).map(function (w) {
                var span = document.createElement('span');
                span.className = w.timedOut ? 'wire-timeout' : (w.busy ? 'wire-busy' : '');
                span.textContent = w.name + (w.busy ? '(busy)' : '') + (w.timedOut ? '(timeout)' : '') + '@' + w.lastTriggerFrame;
                return span;
            });
            appendRow(card, 'wires', wires);
        }
        catsEl.appendChild(card);
    }
}
function appendRow(card, label, spans) {
    if (spans.length === 0) { return; }
    var row = document.createElement('div');
    row.className = 'cat-row';
    var k = document.createElement('span');
    k.className = 'k';
    k.textContent = label + ': ';
    row.appendChild(k);
    for (var i = 0; i < spans.length; i++) {
        if (i > 0) { row.appendChild(document.createTextNode(' · ')); }
        // 条目兼容——DOM 元素（sensors/wires 着色 span）与纯文本（slots 字符串数组）
        var item = spans[i];
        if (typeof item === 'string') { row.appendChild(document.createTextNode(item)); }
        else { row.appendChild(item); }
    }
    card.appendChild(row);
}

// [段6] 盒子渲染——分组折叠 + 类型着色 + 过滤（外观层重构；textContent 防 XSS）
var boxGroupsCache = { groups: {}, order: [] };

function renderBoxes(boxes) {
    // FlowId → Flow 名映射（cats 段——数字 scope 显示为 Flow 名）
    var flowMap = {};
    if (fullSnapshot && fullSnapshot.cats) {
        for (var i = 0; i < fullSnapshot.cats.length; i++) {
            flowMap[String(fullSnapshot.cats[i].id)] = fullSnapshot.cats[i].name;
        }
    }
    // 按 scope 分组——global 优先；数字 scope 映射 Flow 名；其余原样
    var groups = {};
    var order = [];
    for (var j = 0; j < boxes.length; j++) {
        var b = boxes[j];
        var gName = b.scope;
        // 数字 scope → Flow 名（global / 未命中 scope 原样显示）
        if (flowMap[gName]) {
            gName = flowMap[gName];
        }
        if (!groups[gName]) {
            groups[gName] = [];
            order.push(gName);
        }
        groups[gName].push(b);
    }
    boxGroupsCache = { groups: groups, order: order };
    renderBoxFiltered();
}

// 盒子过滤渲染——按 #boxFilter 输入过滤（key/scope 包含匹配）+ 组折叠
function renderBoxFiltered() {
    var filter = boxFilterEl.value;
    boxesEl.textContent = '';
    var total = 0;
    var groups = boxGroupsCache.groups || {};
    var order = boxGroupsCache.order || [];
    for (var i = 0; i < order.length; i++) {
        var gName = order[i];
        var items = groups[gName];
        var kept = [];
        for (var k = 0; k < items.length; k++) {
            if (filter === '' || (items[k].scope + '.' + items[k].key).indexOf(filter) >= 0) {
                kept.push(items[k]);
            }
        }
        if (kept.length === 0) {
            continue;
        }
        total = total + kept.length;
        var head = document.createElement('div');
        head.className = 'box-group-head';
        head.textContent = '▾ ' + gName + '（' + kept.length + '）';
        head._open = true;
        head._gname = gName;
        head._kept = kept;
        var body = document.createElement('div');
        body.className = 'box-group-body';
        for (var m = 0; m < kept.length; m++) {
            body.appendChild(buildBoxItem(kept[m]));
        }
        head.addEventListener('click', function () {
            this._open = !this._open;
            this.textContent = (this._open ? '▾ ' : '▸ ') + this._gname + '（' + this._kept.length + '）';
            var b = this.nextSibling;
            if (b) {
                b.style.display = this._open ? '' : 'none';
            }
        });
        boxesEl.appendChild(head);
        boxesEl.appendChild(body);
    }
    boxCountEl.textContent = '共 ' + total + ' 条';
}

// 单盒子条目——类型着色（b bool ●○ / n number / s string / o object）
function buildBoxItem(b) {
    var row = document.createElement('div');
    row.className = 'box-item';
    if (b.t === 'b') {
        var dot = document.createElement('span');
        dot.className = (b.value === true) ? 'box-bool-on' : 'box-bool-off';
        dot.textContent = (b.value === true) ? '● ' : '○ ';
        row.appendChild(dot);
    }
    var key = document.createElement('span');
    key.className = 'box-key';
    key.textContent = b.scope + '.' + b.key + ' = ';
    var val = document.createElement('span');
    val.className = 'box-val-' + b.t;
    val.textContent = String(b.value);
    row.appendChild(key);
    row.appendChild(val);
    return row;
}

// [段6b] 会话状态渲染——Majordomo + 多猫四相环预览（快照 sessions 段）
// 距今文本——绝对毫秒戳 → 人读时长（刚刚 / N 分钟前 / N 小时前 / N 天前）；0/缺省 → 空串（不显示）
function fmtAgo(ms) {
    if (!ms || ms <= 0) { return ''; }
    var delta = Date.now() - ms;
    if (delta < 0) { delta = 0; }
    var sec = Math.floor(delta / 1000);
    if (sec < 60) { return '刚刚'; }
    var min = Math.floor(sec / 60);
    if (min < 60) { return min + ' 分钟前'; }
    var hour = Math.floor(min / 60);
    if (hour < 24) { return hour + ' 小时前'; }
    return Math.floor(hour / 24) + ' 天前';
}

function renderSessions(sessions) {
    sessionsEl.textContent = '';
    if (!sessions || sessions.length === 0) {
        var empty = document.createElement('div');
        empty.className = 'session-empty';
        empty.textContent = '无活跃会话';
        sessionsEl.appendChild(empty);
        return;
    }
    for (var i = 0; i < sessions.length; i++) {
        var s = sessions[i];
        var card = document.createElement('div');
        card.className = 'session-card';
        var head = document.createElement('div');
        head.className = 'session-head';
        var name = document.createElement('span');
        name.className = 'session-name';
        name.textContent = s.name;
        head.appendChild(name);
        var badge = document.createElement('span');
        badge.className = 'session-badge ph-' + (s.phase || 'Idle');
        badge.textContent = s.phase || 'Idle';
        head.appendChild(badge);
        if (s.noteActive) {
            var noteTag = document.createElement('span');
            noteTag.className = 'session-note';
            noteTag.textContent = '📋 Note';
            head.appendChild(noteTag);
        }
        card.appendChild(head);
        var info = document.createElement('div');
        info.className = 'session-info';
        info.textContent = '轮次 ' + s.round + ' · 消息 ' + s.msgCount + ' · 待处理 ' + s.pending;
        // 最近前文变动——绝对毫秒戳由后端给（快照 sessions 段），距今文本前端自算
        var ago = fmtAgo(s.lastContextChangeAt);
        if (ago) {
            info.textContent += ' · 前文变动 ' + ago;
        }
        card.appendChild(info);
        sessionsEl.appendChild(card);
    }
}

// [段6c] 工具注册表渲染——按组分类 chips（快照 tools 段）
function renderTools(tools) {
    toolregEl.textContent = '';
    if (!tools || tools.length === 0) {
        return;
    }
    var groups = {};
    var order = [];
    for (var i = 0; i < tools.length; i++) {
        var t = tools[i];
        var gName = t.builtin ? '内置' : (t.group || '其他');
        if (!groups[gName]) {
            groups[gName] = [];
            order.push(gName);
        }
        groups[gName].push(t.name);
    }
    for (var g = 0; g < order.length; g++) {
        var gn = order[g];
        var names = groups[gn];
        var block = document.createElement('div');
        block.className = 'tool-group';
        var head = document.createElement('span');
        head.className = 'tool-group-name';
        head.textContent = gn + '（' + names.length + '）';
        block.appendChild(head);
        for (var n = 0; n < names.length; n++) {
            var chip = document.createElement('span');
            chip.className = 'tool-chip';
            chip.textContent = names[n];
            block.appendChild(chip);
        }
        toolregEl.appendChild(block);
    }
}

// [段7] Log 流——内存数组 + 筛选 + 去重
// 日志批量渲染（A143）——原实现每条日志一次 DOM 追加 + 一次强制滚动（日志爆发时拖垮主线程）；
// 合并到一帧一批（rAF 不可用时同步执行，行为保真）
var logPending = [];
var logFlushRaf = 0;

function pushLog(e) {
    logs.push({ time: e.time, frame: e.frame, level: e.level, category: e.category, module: e.module, message: e.message });
    if (logs.length > 3000) { logs.shift(); }
    logPending.push(logs[logs.length - 1]);
    scheduleLogFlush();
}

function scheduleLogFlush() {
    if (typeof requestAnimationFrame !== 'function') { flushLogDom(); return; }
    if (logFlushRaf !== 0) { return; }
    logFlushRaf = requestAnimationFrame(function () {
        logFlushRaf = 0;
        flushLogDom();
    });
}

function flushLogDom() {
    if (logPending.length === 0) { return; }
    var batch = logPending;
    logPending = [];
    var frag = document.createDocumentFragment();
    for (var i = 0; i < batch.length; i++) {
        var div = document.createElement('div');
        div.className = logClass(batch[i]);
        div.textContent = logText(batch[i]);
        frag.appendChild(div);
        applyFilterToEl(div);
    }
    logEvents.appendChild(frag);
    while (logEvents.children.length > 2000) { logEvents.removeChild(logEvents.firstChild); }
    logEvents.scrollTop = logEvents.scrollHeight;
}
function unshiftLog(e) {
    // 拉取合并去重——帧号数值单调比较（旧实现用字符串字典序，帧号位数变化时判定失真）
    var f = (typeof e.frame === 'number') ? e.frame : (parseInt(e.frame, 10) || 0);
    if (logDedupeFrame >= 0 && f < logDedupeFrame) { return; }
    var key = e.time + '|' + e.frame + '|' + e.message;
    if (f === logDedupeFrame && key === logDedupeKey) { return; }
    logDedupeFrame = f;
    logDedupeKey = key;
    logs.push(e);
}
function logText(e) {
    var t = e.time ? e.time + ' ' : '';
    return t + (e.frame ? 'F' + e.frame + ' ' : '') + e.level + ' | ' + (e.category || '-') + ' | ' + (e.module || '') + (e.message ? ' ' + e.message : '');
}
function logClass(e) {
    if (e.level === 'ERROR') { return 'lg lg-error'; }
    if (e.level === 'WARN') { return 'lg lg-warn'; }
    if (e.category === 'CMD') { return 'lg lg-cmd'; }
    if (e.category === 'LLM') { return 'lg lg-llm'; }
    return 'lg';
}

// [段8] 筛选——level=X / cat=X / 裸词=关键词（重新渲染）
logFilterEl.addEventListener('input', refreshLogView);
function refreshLogView() {
    logEvents.textContent = '';
    // 与 appendLogDom 的 DOM 上限一致——只渲染最近 2000 条（防重建后 DOM 膨胀到内存上限 3000）
    var start = logs.length > 2000 ? logs.length - 2000 : 0;
    for (var i = start; i < logs.length; i++) {
        var div = document.createElement('div');
        div.className = logClass(logs[i]);
        div.textContent = logText(logs[i]);
        logEvents.appendChild(div);
    }
    var filter = logFilterEl.value.trim();
    if (filter.length > 0) { applyFilterAll(filter); }
    logEvents.scrollTop = logEvents.scrollHeight;
}
function applyFilterAll(filter) {
    var tokens = filter.split(/\s+/);
    var children = logEvents.children;
    for (var i = 0; i < children.length; i++) {
        var el = children[i];
        var text = el.textContent;
        var pass = true;
        for (var j = 0; j < tokens.length; j++) {
            var t = tokens[j];
            if (t.indexOf('level=') === 0) {
                if (text.indexOf('| ' + t.substring(6).toUpperCase() + ' |') < 0) { pass = false; break; }
            } else if (t.indexOf('cat=') === 0) {
                if (text.indexOf('| ' + t.substring(4).toUpperCase() + ' |') < 0) { pass = false; break; }
            } else {
                if (text.indexOf(t) < 0) { pass = false; break; }
            }
        }
        el.style.display = pass ? '' : 'none';
    }
}
function applyFilterToEl(el) {
    var filter = logFilterEl.value.trim();
    if (filter.length === 0) { return; }
    var tokens = filter.split(/\s+/);
    var text = el.textContent;
    for (var j = 0; j < tokens.length; j++) {
        var t = tokens[j];
        if (t.indexOf('level=') === 0) {
            if (text.indexOf('| ' + t.substring(6).toUpperCase() + ' |') < 0) { el.style.display = 'none'; return; }
        } else if (t.indexOf('cat=') === 0) {
            if (text.indexOf('| ' + t.substring(4).toUpperCase() + ' |') < 0) { el.style.display = 'none'; return; }
        } else {
            if (text.indexOf(t) < 0) { el.style.display = 'none'; return; }
        }
    }
}

// [段9] 拉取 N 条——?logs=N 服务端合成 + 尾部去重合并
document.getElementById('logRefresh').addEventListener('click', function () {
    fetch('/api/v1/snapshot?logs=200')
        .then(function (r) { return r.json(); })
        .then(function (s) {
            logs = [];
            logDedupeKey = '';
            logDedupeFrame = -1;
            for (var i = 0; i < s.logs.length; i++) { unshiftLog(s.logs[i]); }
            refreshLogView();
        })
        .catch(function (e) { uiWarn('日志拉取', e); });
});

// [段10] 原始区暂停/继续
rawPauseBtn.addEventListener('click', function () {
    rawPaused = !rawPaused;
    rawPauseBtn.textContent = rawPaused ? '继续' : '暂停';
    rawPauseBtn.classList.toggle('paused', rawPaused);
    if (!rawPaused) {
        fetch('/api/v1/snapshot')
            .then(function (r) { return r.json(); })
            .then(function (s) { if (s.frame >= lastFrame) { fullSnapshot = s; applySnapshot(s); } })
            .catch(function (e) { uiWarn('原始区快照恢复', e); });
    }
});

// [段11] 指令入口——POST /api/v1/command
function sendCmd() {
    var input = document.getElementById('cmdInput');
    var text = input.value.trim();
    if (text.length === 0) { return; }
    input.value = '';
    fetch('/api/v1/command', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text: text })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            cmdResultEl.textContent = '回执: cmdId=' + d.cmdId + ' ok=' + d.ok + ' frame=' + d.frame + (d.error ? ' error=' + d.error : '');
        })
        .catch(function (err) {
            cmdResultEl.textContent = '请求失败: ' + err;
        });
}
// 指令入口按钮绑定（F2.3 内联 onclick 迁出——与 chat.html 规范统一）
document.getElementById('cmdBtn').addEventListener('click', sendCmd);
document.getElementById('cmdInput').addEventListener('keydown', function (e) {
    if (e.key === 'Enter') { sendCmd(); }
});

// [段12] 配置区——纯 KV（A364）：后端只存已落盘 key=value；键清单 / 说明 / 默认值文案全登记在本段
// schema 模板已退役——新增配置项 = 本表加一行（说明写这里，默认值写在消费侧代码里）
var configTableBody = document.querySelector('#configTable tbody');
var configMsg = document.getElementById('configMsg');
// 配置项登记表——k=键 d=说明 e=空值语义（作 placeholder）c=控件（text 缺省 / sel）o=下拉项 ro=只读
var CONFIG_ITEMS = [
    { k: 'llm.thinking', d: '思考模式（默认开启、运行时常开不可关闭；只读项）', ro: true },
    { k: 'llm.reasoning_effort', d: '思考强度（low / high / max；运行时实时读取——写盘即生效）', e: '空=回落 high', c: 'sel', o: [{ v: 'low', t: 'low' }, { v: 'high', t: 'high' }, { v: 'max', t: 'max' }] },
    { k: 'llm.max_tokens', d: '单次输出上限（1..131072；不传时上游按自家默认截断，回复与工具参数会被切断）', e: '空=回落 131072' },
    { k: 'http.port', d: 'HTTP 端口——显式覆盖端口段主端口（启动时读取，改后重启生效）', e: '空=按端口段取值（开发区 8079 / 部署区 8080）', ro: true },
    { k: 'llm.cache_isolation', d: 'LLM 缓存隔离粒度（cat=按猫 key / off=不隔离）', e: '空=运行时回落 cat', c: 'sel', o: [{ v: 'cat', t: 'cat' }, { v: 'off', t: 'off' }] },
    { k: 'ui.font_scale', d: '界面字号缩放（百分比）——本地适配不同桌面缩放倍率；100=基准', e: '空=100' },
    { k: 'ui.user_name', d: '使用者显示名——群聊页人消息的署名（改后刷新页面即生效）', e: '空=回落「默认用户」' },
    { k: 'ui.host', d: '前端端点 host 段——打开对话 / 群聊页时拼为 http://<host>:<端口>/（远程访问填机器地址；改后刷新页面即生效）', e: '空=回落当前页面地址的 host' },
    { k: 'app.autostart', d: '开机自启（注册 HKCU Run）', e: '空=false', c: 'sel', o: [{ v: 'true', t: 'true' }, { v: 'false', t: 'false' }] },
    { k: 'app.round_notify', d: '本轮结束系统通知（托盘 BalloonTip）', e: '空=true', c: 'sel', o: [{ v: 'true', t: 'true' }, { v: 'false', t: 'false' }] },
    { k: 'search.api_config_id', d: '搜索 API 池配置 ID', e: '空=未配置 → 搜索工具明示不可用' },
    { k: 'search.endpoint', d: '搜索端点——含 /anthropic/ 走 Anthropic 消息协议，否则走 OpenAI Responses', e: '空=取 LLM 池配置端点原值' },
    { k: 'search.model', d: '搜索模型', e: '空=池配置默认模型' },
    { k: 'search.timeout_ms', d: '搜索超时毫秒（1000..120000）', e: '空=120000' },
    { k: 'vision.api_config_id', d: '视觉 API 池配置 ID', e: '空=未配置 → 识图工具明示不可用' },
    { k: 'vision.endpoint', d: '视觉端点', e: '空=按池配置推导 /chat/completions' },
    { k: 'vision.model', d: '视觉模型', e: '空=池配置默认模型' },
    { k: 'vision.detail', d: '图片细节（low/high/original/auto）', e: '空=auto', c: 'sel', o: [{ v: 'low', t: 'low' }, { v: 'high', t: 'high' }, { v: 'original', t: 'original' }, { v: 'auto', t: 'auto' }] },
    { k: 'vision.timeout_ms', d: '视觉超时毫秒（1000..120000）', e: '空=120000' },
    { k: 'ps.pwsh_path', d: 'PowerShell 7 可执行路径（pwsh.exe 全路径）', e: '空=未配置 → powershell7 工具明示不可用' },
    { k: 'sh.shell_path', d: 'bash 可执行路径（Linux sh-exec 使用；Windows 侧不读）', e: '空=缺省 /bin/bash' },
    { k: 'browser.kernel_path', d: '浏览器内核可执行路径（Chromium 系全路径）', e: '空=未配置 → browser-* 工具明示不可用' },
    { k: 'audio.voice', d: '播报默认音色（stella 海星·女声 / tide 暗潮·男声；云端 TTS 仅此二音色）', e: '（空 = 服务默认音色）', c: 'sel', o: [{ v: 'stella', t: 'stella · 海星·女声' }, { v: 'tide', t: 'tide · 暗潮·男声' }] },
    { k: 'audio.tts_endpoint', d: 'TTS 端点（云端语音合成完整 URL）', e: '空=未配置 → 播报明示不可用' },
    { k: 'audio.tts_api_config_id', d: 'TTS 所用 API 池配置 ID（Key 从 Data/secrets 同源取）', e: '空=未配置 → 播报明示不可用' },
    { k: 'py.python_path', d: 'Python 解释器路径（python.exe 全路径；获取方式 py -0p）', e: '空=未配置 → py 工具明示不可用' },
    { k: 'py.service.pytools.script', d: 'pytools 常驻服务入口脚本（受控根寻址 mau:tools/py/pytools_service.py，或全路径）', e: '空=服务未配置 → py 常驻服务不可用' },
    { k: 'py.service.pytools.timeout_ms', d: 'pytools 服务单次调用超时毫秒（1000..120000，含冷启动）', e: '空=120000' },
    { k: 'py.service.pytools.follow', d: 'pytools 服务随宿主启动拉起（改后需重启宿主）', e: '空=false（首次调用时按需拉起）', c: 'sel', o: [{ v: 'true', t: 'true' }, { v: 'false', t: 'false' }] },
    { k: 'node.node_path', d: 'Node.js 解释器路径（node.exe 全路径；获取方式 where node）', e: '空=未配置 → node 服务明示不可用' },
    { k: 'node.service.ts.node', d: 'ts 服务解释器覆盖', e: '空=取 node.node_path' },
    { k: 'node.service.ts.script', d: 'ts 服务入口脚本（受控根寻址 mau:tools/ts/stdio_server.js，或全路径）', e: '空=服务未配置 → ts 服务不可用' },
    { k: 'node.service.ts.home', d: 'ts 服务环境目录（起服务时以 --home 传入）', e: '空=不传 --home' },
    { k: 'node.service.ts.args', d: 'ts 服务启动参数（命令行附加串）', e: '空=无附加启动参数' },
    { k: 'node.service.ts.out_dir', d: 'ts 服务产物目录（业务侧消费）', e: '空=业务侧自行兜底' },
    { k: 'node.service.ts.timeout_ms', d: 'ts 服务单次调用超时毫秒（1000..120000，含冷启动）', e: '空=120000' },
    { k: 'node.service.ts.follow', d: 'ts 服务随宿主启动拉起', e: '空=false（首次调用时按需拉起）', c: 'sel', o: [{ v: 'true', t: 'true' }, { v: 'false', t: 'false' }] },
    { k: 'go.path', d: 'Go 工具链路径（go.exe 全路径；gofmt.exe 取同目录；期望 go1.27.4——不一致即报错）', e: '空=未配置 → go-* 工具明示不可用' },
    { k: 'go.service.exe', d: 'Gotools 常驻服务 exe 路径（受控根寻址 mau:tools/go/bin/gotools-service.exe，或全路径）', e: '空=服务未配置 → Go 服务不可用' },
    { k: 'go.service.timeout_ms', d: 'Gotools 服务单次调用超时毫秒（1000..120000，含冷启动）', e: '空=120000' },
    { k: 'go.service.follow', d: 'Gotools 服务随宿主启动拉起（改后需重启宿主）', e: '空=false（首次调用时按需拉起）', c: 'sel', o: [{ v: 'true', t: 'true' }, { v: 'false', t: 'false' }] },
    { k: 'go.cc', d: 'C 编译器路径（gcc.exe 全路径；-race 需要 cgo 链接，例：C:/Users/ASUS/Desktop/MauTest/WorkSpace/mingw64/bin/gcc.exe）', e: '空=回落 go env CC；解析不到可执行 → ERR|GO_CC_MISSING' },
    { k: 'auth.console_hash', d: 'Console 口令哈希（PBKDF2-SHA256 编码串——仅由登录层写入；手工改坏会登录失败）', e: '空=未设置 → console 免认证' }
];
function loadConfig() {
    fetch('/api/v1/config')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            var items = d.items || [];
            renderConfig(items);
            applyUiConfig(items);
        })
        .catch(function (e) { uiWarn('配置加载', e); });
}
function renderConfig(items) {
    configTableBody.textContent = '';
    var map = {};
    var i;
    for (i = 0; i < items.length; i = i + 1) { map[items[i].key] = items[i].value; }
    var known = {};
    for (i = 0; i < CONFIG_ITEMS.length; i = i + 1) {
        known[CONFIG_ITEMS[i].k] = true;
        configTableBody.appendChild(buildConfigRow(CONFIG_ITEMS[i], map[CONFIG_ITEMS[i].k]));
    }
    // 已落盘但本表未登记——照旧列出（说明标未登记），提示补登记
    var extra = [];
    for (i = 0; i < items.length; i = i + 1) {
        if (!known[items[i].key]) { extra.push(items[i].key); }
    }
    for (i = 0; i < extra.length; i = i + 1) {
        configTableBody.appendChild(buildConfigRow({ k: extra[i], d: '未在本页登记（后端已有落盘值）' }, map[extra[i]]));
    }
}
/**
 * 单行渲染——按登记表构造控件（sel 下拉 / 缺省文本框），值来自后端落盘 map
 * @param {Object} item 登记项
 * @param {*} value 落盘值（undefined = 未落盘）
 * @returns {HTMLElement} 表格行
 */
function buildConfigRow(item, value) {
    var v = (value === undefined || value === null) ? '' : String(value);
    var tr = document.createElement('tr');
    var td1 = document.createElement('td');
    td1.className = 'box-key';
    td1.textContent = item.k;
    var noteEl = document.createElement('div');
    noteEl.className = 'cfg-note';
    noteEl.textContent = item.d || '';
    td1.appendChild(noteEl);
    var td2 = document.createElement('td');
    var inp;
    if (item.c === 'sel') {
        inp = document.createElement('select');
        inp.className = 'input-mini';
        inp.style.width = '100%';
        var emptyOpt = document.createElement('option');
        emptyOpt.value = '';
        emptyOpt.textContent = item.e ? item.e : '（未设置）';
        inp.appendChild(emptyOpt);
        var opts = item.o || [];
        for (var oi = 0; oi < opts.length; oi = oi + 1) {
            var opt = document.createElement('option');
            opt.value = opts[oi].v;
            opt.textContent = opts[oi].t;
            inp.appendChild(opt);
        }
        inp.value = v;
        inp.title = item.d || '';
    } else {
        inp = document.createElement('input');
        inp.value = v;
        inp.className = 'input-mini text';
        inp.style.width = '100%';
        inp.title = item.e ? ((item.d || '') + '｜' + item.e) : (item.d || '');
        if (item.e) { inp.placeholder = item.e; }
    }
    td2.appendChild(inp);
    var td3 = document.createElement('td');
    td3.className = 'box-tag';
    td3.textContent = v.length > 0 ? '已设置' : '未设置';
    var td4 = document.createElement('td');
    var btn = document.createElement('button');
    btn.textContent = '保存';
    btn.className = 'btn-mini tight';
    if (item.ro) {
        // 只读项（显式登记 ro）——控件禁用 + 可见标注（避免「可改却点不动」的错觉）
        inp.disabled = true;
        inp.classList.add('ro');
        inp.title = (item.d || '') + '（只读项）';
        btn.disabled = true;
        btn.title = '只读项';
        td3.textContent = td3.textContent + '·只读';
    }
    btn.addEventListener('click', (function (k, input) {
        return function () { saveConfig(k, input.value); };
    })(item.k, inp));
    if (!item.ro) {
        btn.title = '保存；清空输入框后保存 = 清除该项落盘值（回到默认）';
    }
    td4.appendChild(btn);
    tr.appendChild(td1); tr.appendChild(td2); tr.appendChild(td3); tr.appendChild(td4);
    return tr;
}
function saveConfig(key, value) {
    fetch('/api/v1/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ key: key, value: value })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d.ok) {
                if (d.cleared) {
                    configMsg.textContent = '已清除 ' + key + ' 的落盘值（回到默认）@F' + d.frame;
                } else {
                    configMsg.textContent = '已保存 ' + key + ' @F' + d.frame + '（即时生效：llm.* 实时读取 / ui.* 前端刷新可见）';
                }
                loadConfig();
            } else {
                configMsg.textContent = '失败: ' + (d.error || '未知错误');
            }
        })
        .catch(function (err) { configMsg.textContent = '请求失败: ' + err; });
}
document.getElementById('configRefresh').addEventListener('click', loadConfig);
// 打开数据目录——调后端端点（浏览器 JS 沙箱无法直接开资源管理器，必须后端 explorer.exe）
var openDataBtn = document.getElementById('openDataDir');
if (openDataBtn) {
    openDataBtn.addEventListener('click', function () {
        fetch('/api/v1/open-data-dir', { method: 'POST' })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                if (d.ok) {
                    configMsg.textContent = '已打开数据目录: ' + d.path;
                } else {
                    configMsg.textContent = '打开失败: ' + (d.error || '未知错误');
                }
            })
            .catch(function (err) { configMsg.textContent = '请求失败: ' + err; });
    });
}
loadConfig();
