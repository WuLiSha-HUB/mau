// ═══════════════════════════════════════════
// chat/tools/git/git-log.js —— git-log / 提交历史（GitCat）
// 声明：图标 📜 + 输入意图行（仓库 / 条数 / 路径过滤）+ 折叠行摘要（条数）。
// 回执形态（积木）：MetaHead + `path | 最近 N 条提交` + 逐条 `短哈希 日期 作者 标题`
// ═══════════════════════════════════════════

toolDecl('git-log', {
    icon: '📜',
    inputLines: function (a) {
        var s = '仓库 ' + ovText(a.path) + ' · 最近 ' + ovText(a.count === undefined ? 20 : a.count) + ' 条提交';
        if (typeof a.path_filter === 'string' && a.path_filter.length > 0) {
            s = s + ' · 路径 ' + a.path_filter;
        }
        return [s];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '仓库 ' + name + ' · 读取历史';
        }
        var h = ovHead(r);
        var count = (h && typeof h.meta.items === 'number') ? h.meta.items : -1;
        if (count >= 0) {
            return '仓库 ' + name + ' · ' + count + ' 条提交';
        }
        return '仓库 ' + name + ovStat(r);
    }
});
