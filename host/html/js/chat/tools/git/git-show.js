// ═══════════════════════════════════════════
// chat/tools/git/git-show.js —— git-show / 提交详情（GitCat）
// 声明：图标 🔍 + 输入意图行（仓库 / 提交引用）+ 折叠行摘要（rev + 首行）。
// 回执形态（积木）：MetaHead + `path | rev · 首行` + `--- show ---` 正文
// ═══════════════════════════════════════════

toolDecl('git-show', {
    icon: '🔍',
    inputLines: function (a) {
        return ['提交 ' + ovText(a.rev === undefined ? 'HEAD' : a.rev) + ' · 仓库 ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        var rev = ovText(a.rev === undefined ? 'HEAD' : a.rev);
        if (r === undefined) {
            return '仓库 ' + name + ' · 读 ' + rev;
        }
        var h = ovHead(r);
        var body = h ? h.body : (typeof r === 'string' ? r : '');
        var i = body.indexOf(' | ');
        var line = i >= 0 ? body.substring(i + 3).split('\n')[0] : '';
        return '仓库 ' + name + (line.length > 0 ? ' · ' + line : ' · ' + rev + ovStat(r));
    }
});
