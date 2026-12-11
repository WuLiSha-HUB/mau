// ═══════════════════════════════════════════
// chat/tools/py/py-find-ref.js —— py-find-ref / py 引用查找（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 find_ref op）：{ok, symbol, scanned, total, items[{file,line,kind}], parseFailed?, truncated?}
//   kind ∈ decl（声明）/ ref（使用）/ store（赋值目标）/ import（导入别名）
// 段结构归骨架 `matches`；本件补图标 / 输入意图行 / 折叠行（按 kind 计数）。
// ═══════════════════════════════════════════

toolDecl('py-find-ref', {
    icon: '🔍',
    inputLines: function (a) {
        return ['查 py 引用 · ' + ovText(a.symbol) + ' · 范围 ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var head = '引用查找 ' + ovShort(a.symbol);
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
        var order = ['decl', 'ref', 'store', 'import'];
        for (i = 0; i < order.length; i = i + 1) {
            if (kinds[order[i]] > 0) {
                parts.push(order[i] + ' ' + kinds[order[i]]);
            }
        }
        return head + ' · ' + ovMetaNum(o, 'total', items.length) + ' 处'
            + ((parts.length > 0) ? (' · ' + parts.join(' / ')) : '');
    }
});
