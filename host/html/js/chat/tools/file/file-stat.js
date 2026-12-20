// ═══════════════════════════════════════════
// chat/tools/file/file-stat.js —— file-stat / 路径状态读取（FileCat）
// 声明：专属图标 📏 + 折叠行自然语言（类型 + 大小 / 递归合计）+ 输入意图行（递归时明示）。
// ═══════════════════════════════════════════

toolDecl('file-stat', {
    icon: '📏',
    inputLines: function (a) {
        var s = '读取路径状态 ' + ovText(a.path);
        if (a.recursive === true) {
            s = s + ' · 递归统计';
        }
        return [s];
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var kind = ovLineField(body, '类型:');
        var size = ovLineField(body, '大小:');
        if (kind === '目录') {
            var rec = ovLineField(body, '[递归] 合计');
            size = rec.length > 0 ? '合计 ' + rec.split(' · ')[0] : '未递归统计';
        }
        var tail = (kind.length > 0 && size.length > 0) ? ' · ' + kind + ' · ' + size : ovStat(r);
        return '路径状态 ' + ovShort(a.path) + tail;
    }
});
