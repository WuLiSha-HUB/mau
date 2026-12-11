// ═══════════════════════════════════════════
// chat/tools/py/py-docstring.js —— py-docstring / py 注释覆盖（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 docstring op）：{ok, files, total, items[{file,line,kind,name,missing[]}], parseFailed?}
//   kind ∈ module / class / function / method；missing ∈ docstring / Args / Returns / Raises
// 段结构归骨架 `diagnostics`；本件补图标 / 输入意图行 / 折叠行（缺口数）。
// ═══════════════════════════════════════════

toolDecl('py-docstring', {
    inputLines: function (a) {
        return ['扫描 py docstring 缺口 · ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var head = '注释覆盖 ' + ovShort(a.path);
        if (r === undefined) {
            return head + ' · 扫描中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var total = ovMetaNum(o, 'total', 0);
        return head + ((total === 0) ? ' · 齐备' : (' · ' + total + ' 处缺口'));
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var total = ovMetaNum(o, 'total', 0);
        var out = ['扫描 ' + ovMetaNum(o, 'files', 0) + ' 文件 · ' + total + ' 处 docstring 缺口'];
        var items = Array.isArray(o.items) ? o.items : [];
        for (var i = 0; i < items.length; i = i + 1) {
            var it = items[i];
            var who = ovMetaStr(it, 'kind') + ((ovMetaStr(it, 'name').length > 0) ? (' ' + ovMetaStr(it, 'name')) : '');
            var miss = Array.isArray(it.missing) ? it.missing.join(' / ') : '';
            out.push(ovWhere(it, false) + ' [' + who + '] 缺 ' + miss);
        }
        if (items.length === 0) {
            out.push('（docstring 齐备）');
        }
        return out;
    }
});
