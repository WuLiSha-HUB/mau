// panel-archive.js —— 会话归档页（会话快照列表 / 查看方式切换 / fork 还原 / SSE 自动更新）
// 约束：查看方式切换与详情渲染全部是纯前端只读展示，不改 sessions_ctx 下的任何原始文件。
(function () {
  var VIEW_KEY = 'ch.archive.viewMode';
  var VIEW_MODES = ['overview', 'messages', 'simple', 'calls', 'body', 'view', 'raw'];
  var ROLE_NAMES = { 0: 'system', 1: 'user', 2: 'assistant', 3: 'tool' };
  var RELOAD_DEBOUNCE_MS = 500;

  var state = {
    items: [],
    detail: null,
    detailRaw: '',
    detailFile: '',
    viewMode: 'overview',
    loadSeq: 0,
    detailSeq: 0,
    reloadTimer: 0,
    pendingEvent: null
  };

  function el(id) { return document.getElementById(id); }
  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }
  function pad2(n) { return (n < 10 ? '0' : '') + n; }
  function fmtTime(ms) {
    if (!ms) { return '—'; }
    var d = new Date(ms);
    return d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' +
      pad2(d.getHours()) + ':' + pad2(d.getMinutes()) + ':' + pad2(d.getSeconds());
  }
  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) { return n + ' B'; }
    if (n < 1024 * 1024) { return (n / 1024).toFixed(1) + ' KB'; }
    return (n / 1024 / 1024).toFixed(2) + ' MB';
  }
  function shortId(s) {
    s = String(s || '');
    if (s.length <= 14) { return s; }
    return s.slice(0, 8) + '…' + s.slice(-4);
  }
  function msg(text, kind) {
    var m = el('archiveMsg');
    if (!m) { return; }
    m.textContent = text || '';
    m.className = 'arc-msg' + (kind ? ' ' + kind : '');
  }
  function roleName(role) {
    var n = Number(role);
    return ROLE_NAMES[n] || ('role-' + String(role));
  }
  function chip(text, cls) {
    return '<span class="arc-chip' + (cls ? ' ' + cls : '') + '">' + esc(text) + '</span>';
  }
  function kvTable(rows) {
    var html = '<table class="arc-kv">';
    for (var i = 0; i < rows.length; i++) {
      html += '<tr><th>' + esc(rows[i][0]) + '</th><td>' + rows[i][1] + '</td></tr>';
    }
    return html + '</table>';
  }
  function prettyJson(text) {
    try { return JSON.stringify(JSON.parse(text), null, 2); } catch (e) { return String(text == null ? '' : text); }
  }
  function briefValue(v) {
    if (v == null) { return ''; }
    if (typeof v === 'object') {
      try { return JSON.stringify(v); } catch (e) { return String(v); }
    }
    return String(v);
  }
  function foldBlock(label, text) {
    if (!text) { return ''; }
    return '<details class="arc-fold"><summary>' + esc(label) + '</summary><pre class="arc-code">' + esc(text) + '</pre></details>';
  }
  function textBlock(text) {
    if (!text) { return '<div class="arc-empty">（空）</div>'; }
    if (text.length > 1600) {
      return '<div class="arc-preview">' + esc(text.slice(0, 200).replace(/\s+/g, ' ')) + '…</div>' +
        foldBlock('展开全文（' + text.length + ' 字符）', text);
    }
    return '<div class="arc-text">' + esc(text) + '</div>';
  }
  function tile(label, value, sub) {
    return '<div class="arc-tile"><div class="arc-tile-label">' + esc(label) + '</div>' +
      '<div class="arc-tile-val">' + esc(value) + '</div>' +
      '<div class="arc-tile-sub">' + esc(sub) + '</div></div>';
  }

  // ── 列表 ─────────────────────────────────────────────

  function renderList() {
    var body = el('archiveBody');
    if (!body) { return; }
    body.textContent = '';
    if (!state.items.length) {
      var emptyRow = document.createElement('tr');
      emptyRow.innerHTML = '<td colspan="6" class="arc-empty">暂无快照——后台每 30 秒扫描一次，会话有变化即落一份</td>';
      body.appendChild(emptyRow);
      return;
    }
    for (var i = 0; i < state.items.length; i++) {
      var it = state.items[i];
      var tr = document.createElement('tr');
      tr.className = 'arc-row' + (it.file === state.detailFile ? ' is-active' : '');
      tr.setAttribute('data-file', it.file);
      tr.title = '点击整行查看该快照';
      var noRound = typeof it.roundStart === 'number' && it.roundStart < 0;
      tr.innerHTML =
        '<td class="arc-td-time">' + esc(fmtTime(it.savedAt)) + '</td>' +
        '<td class="arc-td-cat"><div class="arc-cat-name">' + esc(it.displayName || it.cat) + '</div>' +
        '<div class="arc-cat-id">' + esc(it.cat) + ' · <span class="arc-mono arc-sid" title="会话 ID ' + esc(it.sessionId || '') + '">' + esc(shortId(it.sessionId)) + '</span></div></td>' +
        '<td class="arc-td-num">' + esc(String(it.messages)) + '</td>' +
        '<td class="arc-td-num arc-td-calls" title="' + (noRound
          ? '该快照识别不到本回合输入（视图与消息不同代，或会话刚重建）——不是 0 次'
          : '本回合向 LLM 的调用次数（同「消息序列(调用)」头行）') + '">' +
        (noRound ? '—' : esc(String(Number(it.requests) || 0))) + '</td>' +
        '<td class="arc-td-num arc-td-muted" title="' + esc(String(it.bytes)) + ' 字节">' + esc(fmtBytes(it.bytes)) + '</td>' +
        '<td class="arc-td-ops"></td>';
      var ops = tr.lastChild;
      var bView = document.createElement('button');
      bView.className = 'btn-mini info';
      bView.textContent = '查看';
      bView.onclick = (function (file) { return function (ev) { if (ev) { ev.stopPropagation(); } viewArchive(file); }; })(it.file);
      var bFork = document.createElement('button');
      bFork.className = 'btn-mini';
      bFork.textContent = 'fork 还原';
      bFork.onclick = (function (file) { return function (ev) { if (ev) { ev.stopPropagation(); } forkArchive(file); }; })(it.file);
      ops.appendChild(bView);
      ops.appendChild(bFork);
      // 整行点击（查看 / fork 按钮之外任何地方）→ 选中并查看该快照
      tr.addEventListener('click', (function (file) {
        return function () { viewArchive(file); };
      })(it.file));
      body.appendChild(tr);
    }
  }

  function markActiveRow() {
    var rows = document.querySelectorAll('#archiveBody tr.arc-row');
    for (var i = 0; i < rows.length; i++) {
      if (rows[i].getAttribute('data-file') === state.detailFile) {
        rows[i].classList.add('is-active');
      } else {
        rows[i].classList.remove('is-active');
      }
    }
  }

  function loadArchive(opts) {
    var seq = ++state.loadSeq;
    fetch('/api/v1/archive/list').then(function (r) { return r.json(); }).then(function (j) {
      if (seq !== state.loadSeq) { return; }   // 旧请求让位最新请求
      if (!j || !j.ok) { msg('列表失败: ' + ((j && j.error) || ''), 'err'); return; }
      state.items = j.items || [];
      renderList();
      var bytes = 0;
      for (var i = 0; i < state.items.length; i++) { bytes += Number(state.items[i].bytes) || 0; }
      var head = '共 ' + state.items.length + ' 份快照 · ' + fmtBytes(bytes);
      if (state.items.length) { head += ' · 最近 ' + fmtTime(state.items[0].savedAt); }
      if (opts && opts.fromEvent) { head = '新快照已更新 · ' + head; }
      if (opts && opts.forkNote) { head = opts.forkNote + ' · ' + head; }
      msg(head, 'ok');
      if (opts && opts.fromEvent && opts.changedFile && state.detailFile && opts.changedFile === state.detailFile) {
        viewArchive(state.detailFile);
      }
    }).catch(function (e) { msg('列表失败: ' + e, 'err'); });
  }

  // ── 详情（纯前端格式化视图，不改原始文件）──────────

  function renderDetailHead() {
    var d = state.detail;
    var title = el('archiveDetailTitle');
    var meta = el('archiveDetailMeta');
    var copy = el('archiveCopyRaw');
    var fork = el('archiveForkRaw');
    if (!d) {
      if (title) { title.textContent = '未选择快照'; }
      if (meta) { meta.textContent = '点击左侧快照行（或「查看」）打开一份快照'; }
      if (copy) { copy.disabled = true; }
      if (fork) { fork.disabled = true; }
      return;
    }
    if (title) { title.textContent = (d.displayName || d.cat || '未命名') + ' · ' + state.detailFile; }
    if (meta) {
      meta.textContent = '会话 ID ' + (d.sessionId || '—') + ' · 创建 ' + fmtTime(d.createdAt) +
        ' · 落盘 ' + fmtTime(d.savedAt);
    }
    if (copy) { copy.disabled = false; }
    if (fork) { fork.disabled = false; }
  }

  function countRoles(msgs) {
    var out = { system: 0, user: 0, assistant: 0, tool: 0, other: 0 };
    for (var i = 0; i < msgs.length; i++) {
      var name = roleName(msgs[i] && msgs[i].Role);
      if (out[name] == null) { out.other++; } else { out[name]++; }
    }
    return out;
  }

  function renderOverview(d) {
    var msgs = d.messages || [];
    var tools = d.tools || [];
    var files = d.files || {};
    var rc = countRoles(msgs);
    var fileItems = [
      ['cat.cfg', files.catCfg || ''],
      ['session.json', files.sessionMeta || ''],
      ['view.jsonl', files.viewJsonl || ''],
      ['pending', files.pending || ''],
      ['pending-round', files.pendingRound || '']
    ];
    var fileRows = '';
    var fileSum = 0;
    for (var i = 0; i < fileItems.length; i++) {
      var v = fileItems[i][1];
      fileSum += v.length;
      fileRows += '<tr><th>' + esc(fileItems[i][0]) + '</th><td>' +
        (v ? esc(fmtBytes(v.length)) + ' · ' + esc(String(v.split('\n').length)) + ' 行' : '—') +
        '</td></tr>';
    }
    var tag = d.selfTag || {};
    var params = d.params || {};
    var html = '<div class="arc-tiles">' +
      tile('消息', String(msgs.length), 'system ' + rc.system + ' · user ' + rc.user + ' · assistant ' + rc.assistant + ' · tool ' + rc.tool) +
      tile('工具声明', String(tools.length), 'tools[] 全量') +
      tile('请求体', fmtBytes((d.body || '').length), '下一次发送的完整请求体') +
      tile('本地件', fmtBytes(fileSum), '5 件原文') +
      '</div>';
    html += '<div class="arc-ov-cols">';
    html += '<section class="arc-sec"><h3>会话</h3>' + kvTable([
      ['显示名', esc(d.displayName || '—')],
      ['猫 key', '<span class="arc-mono">' + esc(d.cat || '—') + '</span>'],
      ['会话 ID', '<span class="arc-mono arc-id">' + esc(d.sessionId || '—') + '</span>'],
      ['创建时刻', esc(fmtTime(d.createdAt))],
      ['落盘时刻', esc(fmtTime(d.savedAt))],
      ['客户端', '<span class="arc-mono">' + esc(d.clientId || '—') + '</span>'],
      ['user_id', '<span class="arc-mono">' + esc(d.userId || '—') + '</span>'],
      ['cacheUserId', '<span class="arc-mono">' + esc(d.cacheUserId || '—') + '</span>'],
      ['端点角色', '备份=' + esc(d.apiRoleBackup ? 'true' : 'false') +
        ' · modelOverride=' + esc(d.modelOverride || '—') +
        ' · runModeOverride=' + esc(d.runModeOverride || '—')]
    ]) + '</section>';
    html += '<section class="arc-sec"><h3>请求参数</h3>' + kvTable([
      ['model', '<span class="arc-mono">' + esc(params.Model || '—') + '</span>'],
      ['maxTokens', esc(params.MaxTokens == null ? '—' : String(params.MaxTokens))],
      ['thinking', esc(params.Thinking == null ? '—' : String(!!params.Thinking))],
      ['reasoningEffort', esc(params.ReasoningEffort || '—')]
    ]) + '<h3>自报身份 selfTag</h3>' + kvTable([
      ['CatID', '<span class="arc-mono">' + esc(tag.CatID || '—') + '</span>'],
      ['CatName', esc(tag.CatName || '—')],
      ['SessionID', '<span class="arc-mono">' + esc(tag.SessionID || '—') + '</span>'],
      ['Project', esc(tag.Project || '—')],
      ['MountMode', esc(tag.MountMode || '—')],
      ['Jobs', esc(tag.Jobs || '—')],
      ['ClientID', '<span class="arc-mono">' + esc(tag.ClientID || '—') + '</span>']
    ]) + '<h3>本地件（files 原文）</h3><table class="arc-kv">' + fileRows + '</table></section>';
    html += '</div>';
    return html;
  }

  function renderMessages(d) {
    var msgs = d.messages || [];
    var html = '<div class="arc-sec-head">前文消息 <b>' + msgs.length + '</b> 条 · 工具声明 <b>' + (d.tools || []).length + '</b> 件</div>';
    if (!msgs.length) { return html + '<div class="arc-empty">（空）</div>'; }
    html += '<div class="arc-msgs">';
    for (var i = 0; i < msgs.length; i++) {
      var m = msgs[i] || {};
      var rn = roleName(m.Role);
      var meta = [];
      if (m.CreatedAt) { meta.push('<span class="arc-mtime">' + esc(fmtTime(m.CreatedAt)) + '</span>'); }
      if (m.ToolName) { meta.push(chip('工具 ' + m.ToolName, 'arc-chip-tool')); }
      if (m.ToolCallID) { meta.push(chip('call ' + m.ToolCallID)); }
      if (m.ImagesJSON) { meta.push(chip('含图', 'arc-chip-warn')); }
      html += '<div class="arc-msg arc-role-' + esc(rn) + '">' +
        '<div class="arc-msg-head"><span class="arc-role-badge">' + esc(rn) + '</span>' +
        '<span class="arc-msg-idx">#' + (i + 1) + '</span>' + meta.join('') + '</div>';
      if (m.ReasoningContent) {
        html += '<div class="arc-msg-part"><span class="arc-part-label">思考</span>' + textBlock(m.ReasoningContent) + '</div>';
      }
      if (m.Content) {
        html += '<div class="arc-msg-part">' + textBlock(m.Content) + '</div>';
      }
      if (m.ToolCallsJSON) {
        html += '<div class="arc-msg-part"><span class="arc-part-label">tool_calls</span>' + textBlock(prettyJson(m.ToolCallsJSON)) + '</div>';
      }
      if (m.ImagesJSON) {
        html += '<div class="arc-msg-part"><span class="arc-part-label">images</span><pre class="arc-code arc-code-inline">' + esc(m.ImagesJSON) + '</pre></div>';
      }
      if (!m.Content && !m.ReasoningContent && !m.ToolCallsJSON) {
        html += '<div class="arc-empty">（无正文）</div>';
      }
      html += '</div>';
    }
    html += '</div>';
    return html;
  }

  // ── 消息序列(简易)——只展示输入与回复；观感对齐猫会话页「只看回复」（user 右气泡 / assistant 左气泡）──

  function renderSimple(d) {
    var msgs = d.messages || [];
    var items = [];
    for (var i = 0; i < msgs.length; i++) {
      var m = msgs[i] || {};
      var role = Number(m.Role);
      if (role !== 1 && role !== 2) { continue; }
      var text = m.Content || '';
      if (!text.replace(/\s+/g, '')) { continue; }
      items.push({ role: role, text: text });
    }
    var users = 0;
    var replies = 0;
    for (i = 0; i < items.length; i++) {
      if (items[i].role === 1) { users++; } else { replies++; }
    }
    var html = '<div class="arc-sec-head">只看输入与回复（同会话页「只看回复」）· 输入 <b>' + users +
      '</b> 条 · 回复 <b>' + replies + '</b> 条</div>';
    if (!items.length) { return html + '<div class="arc-empty">（本快照没有输入 / 回复文本）</div>'; }
    html += '<div class="arc-chat">';
    for (i = 0; i < items.length; i++) {
      var it = items[i];
      if (it.role === 1) {
        html += '<div class="arc-chat-row user"><div class="arc-chat-bubble user">' + esc(it.text) + '</div></div>';
      } else {
        var body = (typeof mdToHtml === 'function')
          ? '<div class="md-block">' + mdToHtml(it.text) + '</div>'
          : esc(it.text);
        html += '<div class="arc-chat-row assistant"><div class="arc-chat-bubble assistant">' + body + '</div></div>';
      }
    }
    html += '</div>';
    return html;
  }

  // ── 消息序列(调用)——一次调用 = 一次发往上游的 request（从发请求到该请求完全结束、下一个请求发出之前） ──

  function parseCallArgs(raw) {
    try {
      var o = JSON.parse(raw);
      if (o && typeof o === 'object') { return o; }
    } catch (e) {}
    return null;
  }

  function argBrief(argsObj, raw) {
    if (argsObj) {
      var keys = ['path', 'file', 'dir', 'script', 'command', 'cmd', 'query', 'url', 'target', 'cat', 'pid', 'title', 'keyword', 'id', 'lib'];
      for (var i = 0; i < keys.length; i++) {
        var v = argsObj[keys[i]];
        if (v != null && String(v) !== '') { return keys[i] + '=' + briefValue(v); }
      }
    }
    var s = String(raw == null ? '' : raw);
    return s.length > 120 ? s.slice(0, 120) + '…' : s;
  }

  function roundStartIndex(d, msgs) {
    // 本回合起点：view.jsonl 末条 user 行的 MsgIndex（与会话页「本轮」过滤同口径）。
    // 同代校验：索引可索引 ≠ 指向同一条消息——视图块 Timestamp 与消息 CreatedAt 必须同拍，
    // 对不上即该块属另一世代，不采信（与后端 archiveRoundStart 同一判据）。
    var vj = (d.files && d.files.viewJsonl) || '';
    var lines = vj.split('\n');
    var best = -1;
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      if (!line || line.indexOf('"user"') < 0) { continue; }
      var o = null;
      try { o = JSON.parse(line); } catch (e) { continue; }
      if (!o || o.RenderType !== 'user') { continue; }
      var mi = o.MsgIndex;
      if (typeof mi !== 'number' || mi < 0 || mi >= msgs.length) { continue; }
      if (!anchorSameBeat(o.Timestamp, msgs[mi] && msgs[mi].CreatedAt)) { continue; }
      best = mi;
    }
    if (best >= 0) { return best; }
    // 回落：最后一条非 systemauto 的 Role=1
    for (i = msgs.length - 1; i >= 0; i--) {
      var m = msgs[i] || {};
      if (Number(m.Role) !== 1) { continue; }
      if (String(m.Content || '').indexOf('[systemauto]') === 0) { continue; }
      return i;
    }
    for (i = msgs.length - 1; i >= 0; i--) {
      if (Number((msgs[i] || {}).Role) === 1) { return i; }
    }
    // -1 = 本快照识别不到「本回合」（只有 system / 视图与 messages 不同代）——不得回落 0 把全快照当本回合
    return -1;
  }

  // anchorSameBeat 视图块与消息是否同一拍——块缺 Timestamp 不采信；消息缺 CreatedAt 采信
  // （旧档 CreatedAt 恒有值，缺的是异常面）。容差 2000 ms，与后端 archiveViewAnchorTS 同值。
  function anchorSameBeat(viewTS, msgCreated) {
    if (!viewTS || viewTS <= 0) { return false; }
    if (!msgCreated || msgCreated <= 0) { return true; }
    return Math.abs(Number(viewTS) - Number(msgCreated)) <= 2000;
  }

  function requestSpans(msgs, from) {
    // 一次请求 = 一条 assistant 消息（上游一次 request 的产出）+ 其后紧随的 tool 回执——
    // 即「从发请求到该请求完全结束、下一个请求发出之前」的全部消息。
    var spans = [];
    var n = msgs.length;
    for (var i = from; i < n; i++) {
      var m = msgs[i] || {};
      if (Number(m.Role) !== 2) { continue; }
      var j = i + 1;
      while (j < n && Number((msgs[j] || {}).Role) === 3) { j++; }
      spans.push({ index: i, end: j });
      i = j - 1;
    }
    return spans;
  }

  function parseToolCallList(raw) {
    if (!raw || !String(raw).replace(/\s+/g, '')) { return []; }
    try {
      var arr = JSON.parse(raw);
      if (arr && arr.length) { return arr; }
    } catch (e) {}
    return [];
  }

  function readRoundRequests(d) {
    var raw = (d.files && d.files.sessionMeta) || '';
    if (!raw) { return null; }
    try {
      var meta = JSON.parse(raw);
      if (meta && typeof meta.RoundRequests === 'number') { return meta.RoundRequests; }
    } catch (e) {}
    return null;
  }

  function renderCalls(d) {
    var msgs = d.messages || [];
    var start = roundStartIndex(d, msgs);
    var hasRound = start >= 0;
    var spans = hasRound ? requestSpans(msgs, start) : [];
    var allSpans = requestSpans(msgs, 0);
    var i;
    var s;
    var toolTotal = 0;
    for (s = 0; s < spans.length; s++) {
      toolTotal += parseToolCallList(msgs[spans[s].index] && msgs[spans[s].index].ToolCallsJSON).length;
    }
    var metaRound = readRoundRequests(d);
    // 请求编号 = 全快照请求序（#1 = 会话里第一次发往上游的请求；不是本回合内重编）
    var ordOf = {};
    for (s = 0; s < allSpans.length; s++) { ordOf[allSpans[s].index] = s + 1; }
    var roundOrds = [];
    for (s = 0; s < spans.length; s++) { roundOrds.push(ordOf[spans[s].index]); }
    var roundRange = roundOrds.length
      ? ('#' + roundOrds[0] + (roundOrds.length > 1 ? '–#' + roundOrds[roundOrds.length - 1] : ''))
      : '';
    var html = '<div class="arc-sec-head">消息序列(调用) · 全快照 <b>' + allSpans.length + '</b> 次请求（向 LLM 的调用）· ' +
      (hasRound
        ? ('本回合（最近一次输入起 #' + (start + 1) + '）<b>' + spans.length + '</b> 次' + (roundRange ? '（' + roundRange + '）' : '') +
           ' · 本回合工具调用 <b>' + toolTotal + '</b> 次')
        : '本回合 <b>—</b>（该快照识别不到本回合输入：视图与消息不同代，或会话刚重建）') +
      (metaRound != null ? chip('轮记账 RoundRequests ' + metaRound) : '') + '</div>';
    if (!allSpans.length) { return html + '<div class="arc-empty">本快照没有向上游发出的请求</div>'; }
    if (!spans.length) { html += '<div class="arc-empty">本回合没有向上游发出的请求（下方为全快照请求）</div>'; }
    var inputMsg = hasRound && msgs[start] && Number(msgs[start].Role) === 1 ? msgs[start] : null;
    var inputPlaced = false;
    html += '<div class="arc-calls">';
    for (s = 0; s < allSpans.length; s++) {
      var sp = allSpans[s];
      var ord = s + 1;
      var inRound = spans.length > 0 && sp.index >= start;
      if (inRound && !inputPlaced) {
        inputPlaced = true;
        if (ord > 1) {
          html += '<div class="arc-round-sep">本回合开始 · 最近一次输入 #' + (start + 1) + ' · 本回合 ' + spans.length + ' 次（' + roundRange + '）</div>';
        }
        if (inputMsg && (inputMsg.Content || '').replace(/\s+/g, '')) {
          html += '<div class="arc-call-input"><div class="arc-chat-row user"><div class="arc-chat-bubble user">' + esc(inputMsg.Content) + '</div></div></div>';
        }
      }
      var a = msgs[sp.index] || {};
      var calls = parseToolCallList(a.ToolCallsJSON);
      var results = {};
      var toolMsgs = [];
      for (i = sp.index + 1; i < sp.end; i++) {
        var t = msgs[i] || {};
        toolMsgs.push(t);
        if (t.ToolCallID) { results[t.ToolCallID] = t; }
      }
      var thinkLen = (a.ReasoningContent || '').length;
      var textLen = (a.Content || '').length;
      var toolChars = 0;
      for (i = 0; i < toolMsgs.length; i++) { toolChars += (toolMsgs[i].Content || '').length; }
      var added = 1 + toolMsgs.length;
      var upd = '更新前文：assistant +1（思考 ' + thinkLen + ' 字 · 文本 ' + textLen + ' 字 · 工具调用 ' + calls.length + ' 个）';
      if (toolMsgs.length) { upd += ' · 工具回执 +' + toolMsgs.length + ' 条'; }
      var parts = '';
      if (thinkLen) {
        parts += '<div class="arc-msg-part"><span class="arc-part-label">思考（' + thinkLen + ' 字）</span>' +
          textBlock(a.ReasoningContent) + '</div>';
      }
      if (textLen) {
        parts += '<div class="arc-msg-part"><span class="arc-part-label">文本 / 回复（' + textLen + ' 字）</span>' +
          textBlock(a.Content) + '</div>';
      }
      for (i = 0; i < calls.length; i++) {
        var c = calls[i] || {};
        var fn = c.function || {};
        var callID = c.id || '';
        var argRaw = fn.arguments == null ? '' : String(fn.arguments);
        var argObj = parseCallArgs(argRaw);
        var brief = argBrief(argObj, argRaw);
        var paired = callID ? results[callID] : null;
        var rtext = paired ? (paired.Content || '') : null;
        parts += '<div class="arc-subcall">' +
          '<div class="arc-subcall-head"><span class="arc-call-name">' + esc(fn.name || '?') + '</span>' +
          (brief ? '<span class="arc-call-args" title="' + esc(argObj ? JSON.stringify(argObj) : argRaw) + '">' + esc(brief) + '</span>' : '') +
          '<span class="arc-call-size">' + (rtext == null ? '无回执' : '回执 ' + esc(fmtBytes(rtext.length))) + '</span></div>';
        if (argRaw) {
          parts += foldBlock('参数（' + argRaw.length + ' 字符）', argObj ? JSON.stringify(argObj, null, 2) : argRaw);
        }
        if (rtext) { parts += textBlock(rtext); }
        parts += '</div>';
      }
      html += '<details class="arc-call' + (inRound ? ' is-round' : '') + '"' + (inRound ? ' open' : '') + '>' +
        '<summary class="arc-call-head"><span class="arc-call-seq">#' + ord + '</span>' +
        '<span class="arc-call-name">请求</span>' +
        (inRound ? '<span class="arc-chip arc-chip-round">本回合</span>' : '') +
        (a.CreatedAt ? '<span class="arc-call-args">' + esc(fmtTime(a.CreatedAt)) + '</span>' : '') +
        '<span class="arc-call-size">' + added + ' 条 · ' + fmtBytes(thinkLen + textLen + toolChars) + '</span></summary>' +
        '<div class="arc-call-upd">' + esc(upd) + '</div>' + parts +
        '</details>';
    }
    html += '</div>';
    return html;
  }

  function renderBody(d) {
    var raw = d.body || '';
    if (!raw) { return '<div class="arc-empty">body 为空</div>'; }
    var pretty = raw;
    var chips = [];
    try {
      var obj = JSON.parse(raw);
      pretty = JSON.stringify(obj, null, 2);
      if (obj.model != null) { chips.push(chip('model ' + briefValue(obj.model))); }
      if (obj.stream != null) { chips.push(chip('stream ' + briefValue(obj.stream))); }
      if (obj.max_tokens != null) { chips.push(chip('max_tokens ' + briefValue(obj.max_tokens))); }
      if (obj.thinking != null) { chips.push(chip('thinking ' + briefValue(obj.thinking))); }
      if (obj.reasoning_effort) { chips.push(chip('reasoning_effort ' + obj.reasoning_effort)); }
      if (obj.messages) { chips.push(chip('messages ' + obj.messages.length)); }
      if (obj.tools) { chips.push(chip('tools ' + obj.tools.length)); }
      if (obj.user_id) { chips.push(chip('user_id ' + obj.user_id)); }
    } catch (e) {
      chips.push(chip('非合法 JSON · 原文直出', 'arc-chip-warn'));
    }
    return '<div class="arc-sec-head">下一次发往 LLM 的完整请求体 <b>' + fmtBytes(raw.length) + '</b> ' + chips.join('') + '</div>' +
      '<pre class="arc-code arc-code-body">' + esc(pretty) + '</pre>';
  }

  function parsePayloadText(raw) {
    try {
      var obj = JSON.parse(raw);
      if (obj && typeof obj.text === 'string') { return obj.text; }
      return JSON.stringify(obj, null, 2);
    } catch (e) {
      return String(raw == null ? '' : raw);
    }
  }

  function renderView(d) {
    var text = (d.files && d.files.viewJsonl) || '';
    var rawLines = text.split(/\r?\n/);
    var lines = [];
    for (var i = 0; i < rawLines.length; i++) {
      if (rawLines[i].trim() !== '') { lines.push(rawLines[i]); }
    }
    if (!lines.length) { return '<div class="arc-empty">view.jsonl 为空</div>'; }
    var counts = {};
    var blocks = [];
    for (i = 0; i < lines.length; i++) {
      var b = null;
      try { b = JSON.parse(lines[i]); } catch (e) { b = null; }
      if (!b || typeof b !== 'object') {
        blocks.push('<div class="arc-vrow"><div class="arc-vrow-head"><span class="arc-vtype">?</span>' +
          '<span class="arc-vmeta">第 ' + (i + 1) + ' 行（非 JSON）</span></div>' +
          '<pre class="arc-code">' + esc(lines[i]) + '</pre></div>');
        continue;
      }
      var rtype = b.RenderType || '?';
      counts[rtype] = (counts[rtype] || 0) + 1;
      var meta = [];
      if (b.Timestamp) { meta.push(fmtTime(b.Timestamp)); }
      if (b.MsgIndex != null && b.MsgIndex >= 0) { meta.push('msg ' + b.MsgIndex); }
      if (b.Round) { meta.push('轮 ' + b.Round); }
      var ptxt = parsePayloadText(b.Payload || '');
      blocks.push('<div class="arc-vrow arc-vt-' + esc(rtype) + '">' +
        '<div class="arc-vrow-head"><span class="arc-vtype">' + esc(rtype) + '</span>' +
        (meta.length ? '<span class="arc-vmeta">' + esc(meta.join(' · ')) + '</span>' : '') + '</div>' +
        (ptxt.length > 1200 ? textBlock(ptxt) : '<div class="arc-vtext">' + esc(ptxt) + '</div>') +
        '</div>');
    }
    var keys = Object.keys(counts);
    var typeChips = [];
    for (i = 0; i < keys.length; i++) { typeChips.push(chip(keys[i] + ' ' + counts[keys[i]])); }
    return '<div class="arc-sec-head">视图块 <b>' + lines.length + '</b> 条 ' + typeChips.join('') + '</div>' +
      '<div class="arc-vlist">' + blocks.join('') + '</div>';
  }

  function renderRaw(d) {
    var raw = state.detailRaw || JSON.stringify(d, null, 2);
    var pretty = raw;
    try { pretty = JSON.stringify(JSON.parse(raw), null, 2); } catch (e) { pretty = raw; }
    return '<div class="arc-sec-head">原始快照 JSON（完整内容 · 仅显示层美化，不改文件）</div>' +
      '<pre class="arc-code">' + esc(pretty) + '</pre>';
  }

  function renderDetail() {
    var box = el('archiveDetail');
    renderDetailHead();
    if (!box) { return; }
    if (!state.detail) {
      box.innerHTML = '<div class="arc-empty arc-empty-big">从左侧列表点「查看」或直接点一行打开一份会话快照<br>' +
        '查看方式可在刷新按钮左侧切换（概览 / 消息序列 / 消息序列(简易) / 消息序列(调用) / 请求体 / 视图 / 原始 JSON）</div>';
      return;
    }
    var d = state.detail;
    var html = '';
    if (state.viewMode === 'messages') { html = renderMessages(d); }
    else if (state.viewMode === 'simple') { html = renderSimple(d); }
    else if (state.viewMode === 'calls') { html = renderCalls(d); }
    else if (state.viewMode === 'body') { html = renderBody(d); }
    else if (state.viewMode === 'view') { html = renderView(d); }
    else if (state.viewMode === 'raw') { html = renderRaw(d); }
    else { html = renderOverview(d); }
    box.innerHTML = html;
  }

  function viewArchive(file) {
    state.detailFile = file;
    markActiveRow();
    var seq = ++state.detailSeq;
    fetch('/api/v1/archive/detail?file=' + encodeURIComponent(file))
      .then(function (r) { return r.text(); })
      .then(function (txt) {
        if (seq !== state.detailSeq) { return; }
        var obj = null;
        try { obj = JSON.parse(txt); } catch (e) { obj = null; }
        if (!obj || typeof obj !== 'object') { msg('快照不是合法 JSON: ' + file, 'err'); return; }
        state.detail = obj;
        state.detailRaw = txt;
        renderDetail();
      })
      .catch(function (e) { msg('读取失败: ' + e, 'err'); });
  }

  function forkArchive(file) {
    var name = window.prompt('fork 新猫显示名（空＝自动）：', '');
    if (name === null) { return; }
    msg('fork 中…', '');
    fetch('/api/v1/archive/fork', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file: file, name: name })
    }).then(function (r) { return r.json(); }).then(function (j) {
      if (!j || !j.ok) { msg('fork 失败: ' + ((j && j.error) || ''), 'err'); return; }
      loadArchive({ forkNote: '已 fork：' + j.cat });
    }).catch(function (e) { msg('fork 失败: ' + e, 'err'); });
  }

  // ── 自动推送（SSE topic=archive）────────────────────

  function scheduleArchiveReload(info) {
    if (info) { state.pendingEvent = info; }
    if (state.reloadTimer) { return; }
    state.reloadTimer = setTimeout(function () {
      state.reloadTimer = 0;
      var ev = state.pendingEvent;
      state.pendingEvent = null;
      loadArchive({ fromEvent: true, changedFile: ev && ev.file });
    }, RELOAD_DEBOUNCE_MS);
  }

  function connectArchiveStream() {
    if (typeof EventSource === 'undefined') { return; }
    try {
      var es = new EventSource('/api/v1/stream?topics=archive');
      es.addEventListener('archive', function (ev) {
        var info = null;
        try { info = JSON.parse(ev.data); } catch (e) { info = null; }
        scheduleArchiveReload(info);
      });
    } catch (e) { /* SSE 不可用时保留手动刷新 */ }
  }

  // ── 启动 ─────────────────────────────────────────────

  function initViewMode() {
    var sel = el('archiveViewMode');
    if (!sel) { return; }
    var saved = '';
    try { saved = localStorage.getItem(VIEW_KEY) || ''; } catch (e) { saved = ''; }
    if (saved && VIEW_MODES.indexOf(saved) >= 0) { state.viewMode = saved; }
    sel.value = state.viewMode;
    sel.addEventListener('change', function () {
      state.viewMode = sel.value;
      try { localStorage.setItem(VIEW_KEY, state.viewMode); } catch (e) {}
      renderDetail();   // 纯前端重绘——不重新拉取、不写任何文件
    });
  }

  function bindCopy() {
    var btn = el('archiveCopyRaw');
    if (!btn) { return; }
    btn.addEventListener('click', function () {
      var text = state.detailRaw || '';
      if (!text) { return; }
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function () { msg('已复制原始快照 JSON', 'ok'); },
          function () { msg('复制失败（剪贴板不可用）', 'err'); });
      } else {
        msg('剪贴板不可用', 'err');
      }
    });
  }

  function bindFork() {
    var btn = el('archiveForkRaw');
    if (!btn) { return; }
    btn.addEventListener('click', function () {
      if (!state.detailFile) { return; }
      forkArchive(state.detailFile);
    });
  }

  function init() {
    initViewMode();
    bindCopy();
    bindFork();
    var btn = el('archiveRefresh');
    if (btn) { btn.addEventListener('click', function () { loadArchive(); }); }
    var tabBtn = document.querySelector('#sidebar button[data-tab="archive"]');
    if (tabBtn) { tabBtn.addEventListener('click', function () { loadArchive(); }); }
    connectArchiveStream();
    renderDetail();
    loadArchive();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
