// ═══════════════════════════════════════════
// chat/tools/py/py-list.js —— py-list / py 符号清单（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 list op）：{ok, items[{kind,name,signature,line,endLine,file?}], count, parseFailed?, truncated?}
// 段结构归骨架 `listing`；本件只补图标 / 输入意图行 / 折叠行（按 kind 计数）。
// ═══════════════════════════════════════════

toolDecl('py-list', {
    inputLines: function (a) {
        var kind = (typeof a.kind === 'string' && a.kind.length > 0) ? a.kind : 'all';
        return ['列出 py 符号 · ' + ovText(a.path) + ' · 过滤 ' + kind];
    },
    headline: function (a, r) {
        var head = '符号清单 ' + ovShort(a.path);
        if (r === undefined) {
            return head + ' · 扫描中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var items = o.items || [];
        var kinds = {};
        var i;
        for (i = 0; i < items.length; i = i + 1) {
            var k = items[i].kind || '?';
            kinds[k] = (kinds[k] || 0) + 1;
        }
        var parts = [];
        var order = ['class', 'function', 'method', 'const'];
        for (i = 0; i < order.length; i = i + 1) {
            if (kinds[order[i]] > 0) {
                parts.push(order[i] + ' ' + kinds[order[i]]);
            }
        }
        return head + ' · ' + ovMetaNum(o, 'count', items.length) + ' 项'
            + ((parts.length > 0) ? ('（' + parts.join(' / ') + '）') : '');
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
        var items = Array.isArray(o.items) ? o.items : [];
        var out = [ovMetaNum(o, 'count', items.length) + ' 项符号'];
        for (var i = 0; i < items.length; i = i + 1) {
            var it = items[i];
            out.push('L' + ovMetaNum(it, 'line', 0) + '–' + ovMetaNum(it, 'endLine', 0)
                + ' [' + ovMetaStr(it, 'kind') + '] ' + ovMetaStr(it, 'signature'));
        }
        if (items.length === 0) {
            out.push('（无符号）');
        }
        return out;
    }
});
