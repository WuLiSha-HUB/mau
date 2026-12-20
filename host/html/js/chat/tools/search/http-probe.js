// ═══════════════════════════════════════════
// chat/tools/search/http-probe.js —— http-probe / HTTP 可达性探测（WebCat）
// 声明：专属图标 📡 + 折叠行自然语言（可达 / 状态码 / 耗时，不可达时给原因）+ 输入意图行。
// ═══════════════════════════════════════════

toolDecl('http-probe', {
    icon: '📡',
    inputLines: function (a) {
        var s = '探测 ' + ovText(a.url);
        if (a.follow === true) {
            s = s + ' · 跟随重定向';
        }
        return [s];
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var resp = ovLineField(body, '响应:');
        if (resp.length > 0) {
            return '探测 ' + ovShort(a.url) + ' · 可达 · ' + resp.split(' · ')[0];
        }
        var why = ovLineField(body, '原因:');
        if (why.length > 0) {
            return '探测 ' + ovShort(a.url) + ' · 不可达 · ' + why;
        }
        return '探测 ' + ovShort(a.url) + ' · ' + ovStat(r);
    }
});
