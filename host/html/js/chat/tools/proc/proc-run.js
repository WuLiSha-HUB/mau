// ═══════════════════════════════════════════
// chat/tools/proc/proc-run.js —— proc-run / 同步执行 exe 到退出（ProcCat）
// 声明：图标 🖥️ + 输入意图行（路径 / 参数）+ 折叠行退出码与耗时；输出 = stdout / stderr 分行。
// 回执形态（ProcService.Run）：{exit, timeout, stdout, stderr, stdoutLines, stderrLines, truncated, elapsedMs, path}
// ═══════════════════════════════════════════

toolDecl('proc-run', {
    icon: '🖥️',
    inputLines: function (a) {
        var head = '执行 ' + ovText(a.path);
        var tail = (typeof a.args === 'string' && a.args.length > 0) ? (' · 参数 ' + ovPeek(a.args)) : '';
        return [head + tail];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '执行 ' + name + ' · 运行中';
        }
        var o = ovJson(r);
        if (!o) {
            return '执行 ' + name + ovStat(r);
        }
        var ms = (typeof o.elapsedMs === 'number') ? o.elapsedMs : 0;
        if (o.timeout === true) {
            return '执行 ' + name + ' · 超时（已杀） · ' + ms + 'ms';
        }
        return '执行 ' + name + ' · 退出 ' + ((typeof o.exit === 'number') ? o.exit : '?') + ' · ' + ms + 'ms';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        if (o.timeout === true) {
            return ' · 超时';
        }
        return ' · 退出 ' + ((typeof o.exit === 'number') ? o.exit : '?');
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['运行中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        if (o.truncated === true) {
            out.push('[截断] 输出超上限（stdout 60000 字符 / stderr 60000 字符）');
        }
        var stdout = String(o.stdout || '').replace(/\r/g, '');
        var stderr = String(o.stderr || '').replace(/\r/g, '');
        if (stdout.length > 0) {
            var lines = stdout.split('\n');
            for (var i = 0; i < lines.length; i = i + 1) {
                if (lines[i].length > 0) {
                    out.push(lines[i]);
                }
            }
        }
        if (stderr.length > 0) {
            out.push('── stderr ──');
            var errLines = stderr.split('\n');
            for (var k = 0; k < errLines.length; k = k + 1) {
                if (errLines[k].length > 0) {
                    out.push(errLines[k]);
                }
            }
        }
        if (out.length === 0) {
            return ['（无输出；退出 ' + ((typeof o.exit === 'number') ? o.exit : '?') + '）'];
        }
        return out;
    }
});
