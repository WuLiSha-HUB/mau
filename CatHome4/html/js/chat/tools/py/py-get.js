// ═══════════════════════════════════════════
// chat/tools/py/py-get.js —— py-get / 拉取 py 任务回执（PyCat）
// 声明：图标 🐍 + 输入意图行（任务号）+ 折叠行与输出自然语言化；段结构归骨架 `json`。
// 回执形态：运行中 = {id, state:"running", pid, script, elapsedMs, note}
//           已完成 = {id, state:"finished", script, exit, timeout, elapsedMs, stdout, stderr, stdoutLines, stderrLines, outTruncated, errTruncated, drained}
// ═══════════════════════════════════════════

toolDecl('py-get', {
    icon: '🐍',
    inputLines: function (a) {
        return ['py 回执 ' + ovText(a.id)];
    },
    headline: function (a, r) {
        var head = 'py 回执 ' + ovShort(a.id);
        if (r === undefined) {
            return head + ' · 拉取中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ovStat(r);
        }
        if (ovMetaStr(o, 'state') === 'running') {
            return head + ' · 运行中';
        }
        if (o.timeout === true) {
            return head + ' · 超时';
        }
        return head + ' · exit ' + ovMetaNum(o, 'exit', -1);
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        if (ovMetaStr(o, 'state') === 'running') {
            return ' · 运行中';
        }
        if (o.timeout === true) {
            return ' · 超时';
        }
        return ' · exit ' + ovMetaNum(o, 'exit', -1);
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['拉取中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        if (ovMetaStr(o, 'state') === 'running') {
            var runOut = ['任务 ' + ovMetaStr(o, 'id') + ' 仍在运行 · 已运行 '
                + (ovMetaNum(o, 'elapsedMs', 0) / 1000).toFixed(1) + 's · pid ' + ovMetaNum(o, 'pid', 0)];
            var note = ovMetaStr(o, 'note');
            if (note.length > 0) {
                runOut.push(note);
            }
            return runOut;
        }
        var so = ovMetaStr(o, 'stdout').replace(/\n+$/, '');
        var se = ovMetaStr(o, 'stderr').replace(/\n+$/, '');
        var soArr = (so.length > 0) ? so.split('\n') : [];
        var seArr = (se.length > 0) ? se.split('\n') : [];
        var ms = ovMetaNum(o, 'elapsedMs', -1);
        var head = '任务 ' + ovMetaStr(o, 'id') + ' 完成 · '
            + ((ms >= 0) ? ('耗时 ' + (ms / 1000).toFixed(1) + 's · ') : '')
            + 'stdout ' + soArr.length + ' 行 / stderr ' + seArr.length + ' 行';
        if (o.timeout === true) {
            head = head + '（超时终止）';
        }
        if (o.outTruncated === true || o.errTruncated === true) {
            head = head + '（输出截断）';
        }
        if (o.drained === false) {
            head = head + '（排空不完整）';
        }
        var out = [head];
        var i;
        for (i = 0; i < soArr.length; i = i + 1) {
            out.push(soArr[i]);
        }
        for (i = 0; i < seArr.length; i = i + 1) {
            out.push('stderr │ ' + seArr[i]);
        }
        return out;
    }
});
