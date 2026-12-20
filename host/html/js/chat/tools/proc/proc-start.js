// ═══════════════════════════════════════════
// chat/tools/proc/proc-start.js —— proc-start / 脱手起常驻进程（ProcCat）
// 声明：图标 🚀 + 输入意图行（路径 / 参数 / 就绪探测）+ 折叠行 pid 与就绪态。
// 回执形态（ProcService.Start）：{id, pid, started, ready, port, elapsedMs, path}
// ═══════════════════════════════════════════

toolDecl('proc-start', {
    icon: '🚀',
    inputLines: function (a) {
        var head = '起进程 ' + ovText(a.path);
        var tail = '';
        if (typeof a.ready === 'string' && a.ready.length > 0) {
            tail = ' · 等 ' + a.ready;
        }
        return [head + tail];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '起进程 ' + name + ' · 启动中';
        }
        var o = ovJson(r);
        if (!o) {
            return '起进程 ' + name + ovStat(r);
        }
        var pid = (typeof o.pid === 'number') ? o.pid : 0;
        var tail = ' · pid ' + pid;
        if (o.port > 0) {
            tail = tail + (o.ready === true ? (' · 就绪 :' + o.port) : ' · 未就绪');
        }
        return '起进程 ' + name + tail;
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · pid ' + ((typeof o.pid === 'number') ? o.pid : 0);
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['启动中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        out.push('台账 id：' + ovText(o.id));
        out.push('pid：' + ((typeof o.pid === 'number') ? o.pid : 0));
        out.push('路径：' + ovText(o.path));
        if (o.port > 0) {
            out.push('就绪端口：:' + o.port + (o.ready === true ? '（已连通）' : '（未连通）'));
        }
        if (typeof o.elapsedMs === 'number') {
            out.push('耗时：' + o.elapsedMs + 'ms');
        }
        out.push('（停用 proc-stop；查用 proc-list）');
        return out;
    }
});
