// ═══════════════════════════════════════════
// chat/tools/file/file-diff.js —— file-diff / 两文件或两目录对比（FileCat）
// 声明：专属图标 🔀 + 折叠行自然语言（判定行原样引用）+ 输入意图行（两行：左 / 右）。
// ═══════════════════════════════════════════

toolDecl('file-diff', {
    icon: '🔀',
    inputLines: function (a) {
        var lines = ['对比 ' + ovText(a.left), '↔ ' + ovText(a.right)];
        if (a.content === true) {
            lines.push('· 逐字节比对同大小文件');
        }
        return lines;
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var verdict = ovLineField(body, '判定:');
        var tail = verdict.length > 0 ? ' · ' + verdict : ovStat(r);
        return '对比 ' + ovShort(a.left) + ' ↔ ' + ovShort(a.right) + tail;
    }
});
