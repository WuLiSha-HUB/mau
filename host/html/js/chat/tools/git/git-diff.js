// ═══════════════════════════════════════════
// chat/tools/git/git-diff.js —— git-diff / 工作区差异（GitCat）
// 声明：图标 🧾 + 输入意图行（暂存态 / 仓库 / 过滤）+ 折叠行摘要（文件数 / 增删行）。
// 回执形态（积木）：MetaHead + `path | 未暂存 · N 个文件 · +A −D` + `--- diff ---` 正文
// ═══════════════════════════════════════════

toolDecl('git-diff', {
    icon: '🧾',
    inputLines: function (a) {
        var s = (a.staged === true ? '已暂存' : '未暂存') + '差异 · 仓库 ' + ovText(a.path);
        if (typeof a.path_filter === 'string' && a.path_filter.length > 0) {
            s = s + ' · 路径 ' + a.path_filter;
        }
        return [s];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '仓库 ' + name + ' · 读差异中';
        }
        var h = ovHead(r);
        var body = h ? h.body : (typeof r === 'string' ? r : '');
        var i = body.indexOf(' | ');
        var line = i >= 0 ? body.substring(i + 3).split('\n')[0] : '';
        return '仓库 ' + name + (line.length > 0 ? ' · ' + line : ovStat(r));
    }
});
