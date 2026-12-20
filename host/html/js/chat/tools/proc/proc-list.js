// ═══════════════════════════════════════════
// chat/tools/proc/proc-list.js —— proc-list / 进程台账清单（ProcCat）
// 声明：图标 📋 + 折叠行条数与活体数；输出 = 逐条「id · 活/死 · 路径 · 起时刻」。
// 回执形态（ProcService.List）：{count, alive, procs:[{id, pid, alive, path, args, cwd, window, startedAt, readyPort, ready}]}
// ═══════════════════════════════════════════

toolDecl('proc-list', {
    icon: '📋',
    headline: function (a, r) {
        if (r === undefined) {
            return '进程台账 · 读取中';
        }
        var o = ovJson(r);
        if (!o) {
            return '进程台账' + ovStat(r);
        }
        return '进程台账 · ' + ovMetaNum(o, 'count', 0) + ' 条（活 ' + ovMetaNum(o, 'alive', 0) + '）';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'alive', 0) + ' 活 / ' + ovMetaNum(o, 'count', 0) + ' 条';
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['读取中…'];
        }
        var o = ovJson(r);
        if (!o || !Array.isArray(o.procs)) {
            return null;
        }
        if (o.procs.length === 0) {
            return ['（台账为空——未用 proc-start 起过进程）'];
        }
        var out = [];
        for (var i = 0; i < o.procs.length; i = i + 1) {
            var p = o.procs[i] || {};
            var alive = (p.alive === true) ? '活' : '死';
            var port = (typeof p.readyPort === 'number' && p.readyPort > 0) ? (' · :' + p.readyPort) : '';
            out.push(ovText(p.id) + ' · ' + alive + ' · pid ' + ovText(p.pid) + ' · ' + ovText(p.path) + port);
            if (typeof p.startedAt === 'string' && p.startedAt.length > 0) {
                out.push('    起于 ' + p.startedAt + (p.window === 'normal' ? ' · 窗口 normal' : ''));
            }
        }
        return out;
    }
});
