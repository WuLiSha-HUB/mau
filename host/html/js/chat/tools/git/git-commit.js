// ═══════════════════════════════════════════
// chat/tools/git/git-commit.js —— git-commit / 提交（GitCat）
// 声明：图标 💾 + 输入意图行（仓库 / 提交信息 / 暂存范围）+ 折叠行摘要（已提交）。
// 回执形态（积木）：MetaHead + `path | 已提交 · [分支 短哈希] 标题` + `--- commit ---` 正文
// ═══════════════════════════════════════════

toolDecl('git-commit', {
    icon: '💾',
    inputLines: function (a) {
        var scope = (a.add_all === true) ? '全量暂存' : ('路径 ' + ovPeek(a.paths === undefined ? '(未指定)' : a.paths));
        return ['提交 ' + ovShort(a.path) + ' · ' + ovPeek(a.message) + ' · ' + scope];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '仓库 ' + name + ' · 提交中';
        }
        var h = ovHead(r);
        var body = h ? h.body : (typeof r === 'string' ? r : '');
        var i = body.indexOf(' | ');
        var line = i >= 0 ? body.substring(i + 3).split('\n')[0] : '';
        return '仓库 ' + name + (line.length > 0 ? ' · ' + line : ovStat(r));
    }
});
