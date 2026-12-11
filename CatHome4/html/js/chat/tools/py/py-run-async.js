// ═══════════════════════════════════════════
// chat/tools/py/py-run-async.js —— py-run-async / 异步投递 py 脚本（PyCat）
// 声明：图标 🐍 + 输入意图行（脚本 / 参数 / cwd）+ 折叠行与输出自然语言化；段结构归骨架 `json`。
// 回执形态（PyService.RunAsync）：{id, pid, script, state:"running", startedAt, timeoutMs}
//   ——script 为解析后的绝对路径；timeoutMs 为固定 120s（异步面不提供 timeout_ms 参数）；
//      startedAt 为宿主 TickCount64（进程内计时基准，无墙钟语义，不展示）。
// ═══════════════════════════════════════════

toolDecl('py-run-async', {
    icon: '🐍',
    inputLines: function (a) {
        var args = (typeof a.args === 'string') ? a.args : '';
        var tail = (args.length > 0) ? (' ' + args) : '';
        var lines = ['异步运行 py 脚本 ' + ovText(a.script) + tail];
        if (typeof a.cwd === 'string' && a.cwd.length > 0) {
            lines.push('cwd ' + a.cwd);
        }
        return lines;
    },
    headline: function (a, r) {
        var head = '异步运行 ' + ovShort(a.script);
        if (r === undefined) {
            return head + ' · 提交中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var id = ovMetaStr(o, 'id');
        return head + ((id.length > 0) ? (' · 已提交 ' + id) : '');
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        var id = ovMetaStr(o, 'id');
        return (id.length > 0) ? (' · ' + id) : '';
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
        var id = ovMetaStr(o, 'id');
        var state = ovMetaStr(o, 'state');
        var out = ['任务 ' + id + ' 已提交 · pid ' + ovMetaNum(o, 'pid', 0)
            + ' · 超时 ' + (ovMetaNum(o, 'timeoutMs', 0) / 1000).toFixed(0) + 's'
            + ((state.length > 0) ? (' · 状态 ' + state) : '')];
        var script = ovMetaStr(o, 'script');
        if (script.length > 0) {
            out.push('脚本 ' + script);
        }
        out.push('用 py-list 查看运行时长与状态，py-get 拉取完成回执');
        return out;
    }
});
