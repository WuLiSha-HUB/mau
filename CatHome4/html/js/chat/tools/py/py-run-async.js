// ═══════════════════════════════════════════
// chat/tools/py/py-run-async.js —— py-run-async / 异步投递 py 脚本（PyCat）
// 声明：图标 🐍 + 输入意图行（脚本 / 参数）+ 折叠行与输出自然语言化；段结构归骨架 `json`。
// 回执形态（PyService.RunAsync）：{id, pid, script, state:"running", startedAt, timeoutMs}
// ═══════════════════════════════════════════

toolDecl('py-run-async', {
    icon: '🐍',
    inputLines: function (a) {
        var args = (typeof a.args === 'string') ? a.args : '';
        var tail = (args.length > 0) ? (' ' + args) : '';
        return ['异步运行 py 脚本 ' + ovText(a.script) + tail];
    },
    headline: function (a, r) {
        var head = '异步运行 ' + ovShort(a.script);
        if (r === undefined) {
            return head + ' · 提交中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ovStat(r);
        }
        return head + ' · 已提交 ' + ovMetaStr(o, 'id');
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaStr(o, 'id');
    },
    outputLines: function (r, a, isErr) {
        if (isErr) {
            return null;
        }
        if (r === undefined) {
            return ['提交中…'];
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = ['任务 ' + ovMetaStr(o, 'id')
            + ' · pid ' + ovMetaNum(o, 'pid', 0)
            + ' · 超时 ' + (ovMetaNum(o, 'timeoutMs', 0) / 1000).toFixed(0) + 's'];
        out.push('用 py-list 查看运行时长与状态，py-get 拉取完成回执');
        return out;
    }
});
