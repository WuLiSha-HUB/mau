// panel-archive.js —— 会话归档页（会话快照列表 / 查看 / fork 还原）
(function () {
  function el(id) { return document.getElementById(id); }
  function esc(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }
  function fmtTime(ms) {
    if (!ms) { return '—'; }
    var d = new Date(ms);
    function p(n) { return (n < 10 ? '0' : '') + n; }
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' +
      p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds());
  }
  function msg(t) { var m = el('archiveMsg'); if (m) { m.textContent = t || ''; } }

  function loadArchive() {
    fetch('/api/v1/archive/list').then(function (r) { return r.json(); }).then(function (j) {
      var body = el('archiveBody');
      if (!body) { return; }
      body.textContent = '';
      if (!j || !j.ok) { msg('列表失败: ' + ((j && j.error) || '')); return; }
      var items = j.items || [];
      msg('共 ' + items.length + ' 份快照');
      for (var i = 0; i < items.length; i++) {
        var it = items[i];
        var tr = document.createElement('tr');
        tr.innerHTML = '<td>' + fmtTime(it.savedAt) + '</td><td>' + esc(it.cat) + '</td><td>' +
          esc(it.displayName) + '</td><td>' + esc(String(it.sessionId || '').slice(0, 10)) + '…</td><td>' +
          it.messages + '</td><td>' + it.bytes + '</td><td></td>';
        var ops = tr.lastChild;
        var bView = document.createElement('button');
        bView.className = 'btn-mini';
        bView.textContent = '查看';
        bView.onclick = (function (file) { return function () { viewArchive(file); }; })(it.file);
        var bFork = document.createElement('button');
        bFork.className = 'btn-mini';
        bFork.textContent = 'fork 还原';
        bFork.onclick = (function (file) { return function () { forkArchive(file); }; })(it.file);
        ops.appendChild(bView);
        ops.appendChild(document.createTextNode(' '));
        ops.appendChild(bFork);
        body.appendChild(tr);
      }
    }).catch(function (e) { msg('列表失败: ' + e); });
  }

  function viewArchive(file) {
    fetch('/api/v1/archive/detail?file=' + encodeURIComponent(file))
      .then(function (r) { return r.json(); })
      .then(function (j) {
        var pre = el('archiveDetail');
        pre.style.display = 'block';
        pre.textContent = JSON.stringify(j, null, 2).slice(0, 200000);
      }).catch(function (e) { msg('读取失败: ' + e); });
  }

  function forkArchive(file) {
    var name = window.prompt('fork 新猫显示名（空＝自动）：', '');
    if (name === null) { return; }
    msg('fork 中…');
    fetch('/api/v1/archive/fork', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ file: file, name: name })
    }).then(function (r) { return r.json(); }).then(function (j) {
      if (!j || !j.ok) { msg('fork 失败: ' + ((j && j.error) || '')); return; }
      msg('已 fork：' + j.cat);
      loadArchive();
    }).catch(function (e) { msg('fork 失败: ' + e); });
  }

  var btn = document.getElementById('archiveRefresh');
  if (btn) { btn.addEventListener('click', loadArchive); }
  var tabBtn = document.querySelector('#sidebar button[data-tab="archive"]');
  if (tabBtn) { tabBtn.addEventListener('click', loadArchive); }
  document.addEventListener('DOMContentLoaded', loadArchive);
})();
