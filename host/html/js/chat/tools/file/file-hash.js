// ═══════════════════════════════════════════
// chat/tools/file/file-hash.js —— file-hash / SHA256 摘要（FileCat）
// 声明：专属图标 🔑 + 折叠行自然语言（摘要前 12 位）+ 输入意图行。
// ═══════════════════════════════════════════

toolDecl('file-hash', {
    icon: '🔑',
    inputLines: function (a) {
        return ['计算摘要 ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var digest = ovLineField(body, '摘要:');
        if (digest.length > 0) {
            return 'SHA256 ' + ovShort(a.path) + ' · ' + digest.substring(0, 12) + '…';
        }
        return 'SHA256 ' + ovShort(a.path) + ovStat(r);
    }
});
