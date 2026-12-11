// ═══════════════════════════════════════════
// chat/tools/py/py-run.js —— py-run / 同步执行 py 脚本（PyCat）
// 声明：图标 🐍 + 输入意图行（脚本 / 参数 / cwd / 超时）+ 折叠行与输出自然语言化；段结构归骨架 `json`。
// 回执形态（PyService.Run 同步）：{exit, timeout, stdout, stderr, stdoutLines, stderrLines,
//   outTruncated, errTruncated, drained, elapsedMs, script}
//   ——行数以回执权威字段为准（缺字段的旧回执按内容自算兜底）；script 为解析后的绝对路径。
// ═══════════════════════════════════════════

toolDecl('py-run', {
    icon: '🐍',
    inputLines: function (a) {
        var args = (typeof a.args === 'string') ? a.args : '';
        var tail = (args.length > 0) ? (' ' + args) : '';
        var lines = ['运行 py 脚本 ' + ovText(a.script) + tail];
        if (typeof a.cwd === 'string' && a.cwd.length > 0) {
            lines.push('cwd ' + a.cwd);
        }
        var to = Number(a.timeout_ms);
        lines.push('超时 ' + ((to > 0) ? ((to / 1000).toFixed(0) + 's') : '30s（默认）'));
        return lines;
    },
    headline: function (a, r) {
        var head = '运行 ' + ovShort(a.script);
        if (r === undefined) {
            return head + ' · 执行中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        if (o.timeout === true) {
            return head + ' · 超时终止';
        }
        return head + ' · exit ' + ovMetaNum(o, 'exit', -1);
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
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
            return ['执行中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var so = ovMetaStr(o, 'stdout').replace(/\n+$/, '');
        var se = ovMetaStr(o, 'stderr').replace(/\n+$/, '');
        var soArr = (so.length > 0) ? so.split('\n') : [];
        var seArr = (se.length > 0) ? se.split('\n') : [];
        var soCount = ovMetaNum(o, 'stdoutLines', soArr.length);
        var seCount = ovMetaNum(o, 'stderrLines', seArr.length);
        var ms = ovMetaNum(o, 'elapsedMs', -1);
        var head = ((ms >= 0) ? ('耗时 ' + (ms / 1000).toFixed(1) + 's · ') : '')
            + 'stdout ' + soCount + ' 行 / stderr ' + seCount + ' 行';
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
        var script = ovMetaStr(o, 'script');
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
