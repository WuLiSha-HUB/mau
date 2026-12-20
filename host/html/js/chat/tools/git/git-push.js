// ═══════════════════════════════════════════
// chat/tools/git/git-push.js —— git-push / 推送（GitCat）
// 声明：图标 🚀 + 输入意图行（仓库 / 远端 / 分支）+ 折叠行摘要（推送目标与耗时）。
// 回执形态（积木）：MetaHead + `path | 推送 origin/当前分支 · N ms` + `--- push ---` 正文
// ═══════════════════════════════════════════

toolDecl('git-push', {
    icon: '🚀',
    inputLines: function (a) {
        var remote = ovText(a.remote === undefined ? 'origin' : a.remote);
        var branch = (typeof a.branch === 'string' && a.branch.length > 0) ? a.branch : '当前分支';
        return ['推送 仓库 ' + ovText(a.path) + ' → ' + remote + '/' + branch];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '仓库 ' + name + ' · 推送中';
        }
        var h = ovHead(r);
        var body = h ? h.body : (typeof r === 'string' ? r : '');
        var i = body.indexOf(' | ');
        var line = i >= 0 ? body.substring(i + 3).split('\n')[0] : '';
        return '仓库 ' + name + (line.length > 0 ? ' · ' + line : ovStat(r));
    }
});
