// ═══════════════════════════════════════════
// chat/tools/py/py-run-get.js —— py-run-get / 拉取 py 任务回执（PyCat）
// 声明：图标 🐍 + 输入意图行（任务号）+ 折叠行与输出自然语言化；段结构归骨架 `json`。
// 回执形态：运行中 = {id, state:"running", pid, script, elapsedMs, note}
//           已完成 = {id, state:"finished", script, exit, timeout, elapsedMs, stdout, stderr,
//                     stdoutLines, stderrLines, outTruncated, errTruncated, drained}
//   ——行数以回执权威字段为准（缺字段的旧回执按内容自算兜底）；script 为解析后的绝对路径。
// ═══════════════════════════════════════════

toolDecl('py-run-get', {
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
            return head + ' · 失败';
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
        var id = ovMetaStr(o, 'id');
        var script = ovMetaStr(o, 'script');
        var ms = ovMetaNum(o, 'elapsedMs', -1);
        if (ovMetaStr(o, 'state') === 'running') {
            var runOut = ['任务 ' + id + ' 仍在运行 · 已运行 '
                + ((ms >= 0) ? ((ms / 1000).toFixed(1) + 's') : '(未记录)')
                + ' · pid ' + ovMetaNum(o, 'pid', 0)];
            if (script.length > 0) {
                runOut.push('脚本 ' + script);
            }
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
        var soCount = ovMetaNum(o, 'stdoutLines', soArr.length);
        var seCount = ovMetaNum(o, 'stderrLines', seArr.length);
        var head = '任务 ' + id + ' 完成 · exit ' + ovMetaNum(o, 'exit', -1)
            + ((ms >= 0) ? (' · 耗时 ' + (ms / 1000).toFixed(1) + 's') : '')
            + ' · stdout ' + soCount + ' 行 / stderr ' + seCount + ' 行';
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
        if (script.length > 0) {
            out.push('脚本 ' + script);
        }
        var i;
        for (i = 0; i < soArr.length; i = i + 1) {
            out.push(soArr[i]);
        }
        for (i = 0; i < seArr.length; i = i + 1) {
            out.push('stderr │ ' + seArr[i]);
        }
        if (soArr.length === 0 && seArr.length === 0) {
            out.push('（无输出）');
        }
        return out;
    }
});
