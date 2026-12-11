// ═══════════════════════════════════════════
// chat/tools/py/py-patch.js —— py-patch / py 符号改写（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 patch op）：{ok, file, mode(symbol|replace), symbol, changedLines, diff[]}
// 失败态：{ok:false, error(PY_SYMBOL_NOT_FOUND / PY_ANCHOR_AMBIGUOUS / PY_BAD_BODY …), message}
// 段结构归骨架 `text`；本件补图标 / 输入意图行 / 折叠行 / 输出首行（diff 摘要）。
// ═══════════════════════════════════════════

toolDecl('py-patch', {
    icon: '🩹',
    inputLines: function (a) {
        if (typeof a.symbol === 'string' && a.symbol.length > 0) {
            return ['改写 py 符号 ' + ovText(a.symbol) + ' · ' + ovText(a.file)];
        }
        return ['替换 py 文本 · ' + ovText(a.file)];
    },
    headline: function (a, r) {
        var head = '改写 ' + ovShort(a.file);
        if (r === undefined) {
            return head + ' · 写入中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        if (o.ok === false) {
            return head + ' · ' + ovMetaStr(o, 'error');
        }
        var mode = ovMetaStr(o, 'mode');
        var symbol = ovMetaStr(o, 'symbol');
        var target = (mode === 'symbol' && symbol.length > 0) ? symbol : '文本';
        return head + ' · ' + target + ' 改 ' + ovMetaNum(o, 'changedLines', 0) + ' 行';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        if (o.ok === false) {
            return ['失败 │ ' + ovMetaStr(o, 'error') + ' · ' + ovMetaStr(o, 'message')];
        }
        var rows = o.diff || [];
        var out = ['改动 ' + ovMetaNum(o, 'changedLines', 0) + ' 行 · ' + ovMetaStr(o, 'file')];
        var i;
        for (i = 0; i < rows.length; i = i + 1) {
            out.push(rows[i]);
        }
        return out;
    }
});
