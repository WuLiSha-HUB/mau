// ═══════════════════════════════════════════
// chat/tools/git/git-status.js —— git-status / 工作区状态（GitCat）
// 声明：图标 🌿 + 输入意图行（仓库路径）+ 折叠行摘要（分支 / 领先落后 / 变更数）。
// 回执形态（积木）：MetaHead + `path | 分支 X → Y · 领先 N · 变更 N 项` + 逐条短格式行
// ═══════════════════════════════════════════

toolDecl('git-status', {
    icon: '🌿',
    inputLines: function (a) {
        return ['仓库 ' + ovText(a.path) + ' · 工作区状态'];
    },
    headline: function (a, r) {
        var name = ovShort(a.path);
        if (r === undefined) {
            return '仓库 ' + name + ' · 读取中';
        }
        var h = ovHead(r);
        var body = h ? h.body : (typeof r === 'string' ? r : '');
        var i = body.indexOf(' | ');
        var line = i >= 0 ? body.substring(i + 3).split('\n')[0] : '';
        return '仓库 ' + name + (line.length > 0 ? ' · ' + line : ovStat(r));
    }
});
