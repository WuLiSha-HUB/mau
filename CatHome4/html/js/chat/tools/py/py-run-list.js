// ═══════════════════════════════════════════
// chat/tools/py/py-run-list.js —— py-run-list / py 异步任务清单（PyCat）
// 声明：图标 📋 + 输入意图行 + 折叠行与输出自然语言化；段结构归骨架 `listing`。
// 回执形态（PyService.List）：{running:[{id, script, args, pid, elapsedMs}],
//   finished:[{id, script, exit, timeout, elapsedMs, stdoutLines, stderrLines, truncated}],
//   runningLimit, finishedCapacity}
// ═══════════════════════════════════════════

/// 秒化显示——毫秒 → "1.2s"
function pyJobSec(ms) {
    var v = Number(ms) || 0;
    return (v / 1000).toFixed(1) + 's';
}

toolDecl('py-run-list', {
    icon: '📋',
    inputLines: function () {
        return ['py 任务清单'];
    },
    headline: function (a, r) {
        if (r === undefined) {
            return 'py 任务清单 · 查询中';
        }
        var o = ovJson(r);
        if (!o) {
            return 'py 任务清单 · 失败';
        }
        var run = Array.isArray(o.running) ? o.running.length : 0;
        var fin = Array.isArray(o.finished) ? o.finished.length : 0;
        return 'py 任务清单 · 运行中 ' + run + ' / 已完成 ' + fin;
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || !Array.isArray(o.running)) {
            return '';
        }
        return ' · 运行中 ' + o.running.length;
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['查询中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        var running = Array.isArray(o.running) ? o.running : [];
        var finished = Array.isArray(o.finished) ? o.finished : [];
        var i;
        for (i = 0; i < running.length; i = i + 1) {
            var job = running[i] || {};
            var line = '▶ ' + ovMetaStr(job, 'id') + ' · ' + ovShort(job.script)
                + ' · 已运行 ' + pyJobSec(job.elapsedMs) + ' · pid ' + ovMetaNum(job, 'pid', 0);
            var jargs = ovMetaStr(job, 'args');
            if (jargs.length > 0) {
                line = line + ' · ' + jargs;
            }
            out.push(line);
        }
        for (i = 0; i < finished.length; i = i + 1) {
            var done = finished[i] || {};
            var state = (done.timeout === true) ? '超时' : ('exit ' + ovMetaNum(done, 'exit', -1));
            var fline = '■ ' + ovMetaStr(done, 'id') + ' · ' + ovShort(done.script)
                + ' · ' + state + ' · 耗时 ' + pyJobSec(done.elapsedMs)
                + ' · 输出 ' + ovMetaNum(done, 'stdoutLines', 0) + '/' + ovMetaNum(done, 'stderrLines', 0) + ' 行';
            if (done.truncated === true) {
                fline = fline + ' · ⚠️ 截断';
            }
            out.push(fline);
        }
        if (out.length === 0) {
            out.push('（当前无 py 任务）');
        } else {
            var lim = ovMetaNum(o, 'runningLimit', -1);
            var cap = ovMetaNum(o, 'finishedCapacity', -1);
            if (lim >= 0 || cap >= 0) {
                out.push('上限 运行 ' + lim + ' / 保留 ' + cap);
            }
        }
        return out;
    }
});
