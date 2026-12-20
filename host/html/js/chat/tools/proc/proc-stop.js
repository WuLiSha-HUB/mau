// ═══════════════════════════════════════════
// chat/tools/proc/proc-stop.js —— proc-stop / 停掉 proc-start 起的进程（ProcCat）
// 声明：图标 🛑 + 输入意图行（id / force）+ 折叠行停止方式。
// 回执形态（ProcService.Stop）：{id, pid, stopped, mode}
// ═══════════════════════════════════════════

toolDecl('proc-stop', {
    icon: '🛑',
    inputLines: function (a) {
        var head = '停进程 ' + ovText(a.id);
        return [head + (a.force === true ? ' · 强制' : '')];
    },
    headline: function (a, r) {
        var id = ovText(a.id);
        if (r === undefined) {
            return '停进程 ' + id + ' · 停止中';
        }
        var o = ovJson(r);
        if (!o) {
            return '停进程 ' + id + ovStat(r);
        }
        if (o.stopped === true) {
            return '停进程 ' + id + ' · 已停（' + ovText(o.mode) + '）';
        }
        return '停进程 ' + id + ' · 未停（' + ovText(o.mode) + '）';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return o.stopped === true ? ' · 已停' : ' · 未停';
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['停止中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        out.push('台账 id：' + ovText(o.id));
        out.push('pid：' + ((typeof o.pid === 'number') ? o.pid : 0));
        out.push('结果：' + (o.stopped === true ? '已停' : '未停'));
        out.push('方式：' + ovText(o.mode) + (o.mode === 'graceful' ? '（关窗口）' : (o.mode === 'kill' ? '（强杀）' : '')));
        if (typeof o.note === 'string' && o.note.length > 0) {
            out.push('备注：' + o.note);
        }
        return out;
    }
});
