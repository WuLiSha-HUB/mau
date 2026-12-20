// ═══════════════════════════════════════════
// chat/tools/search/http-get.js —— http-get / HTTP GET（WebCat）
// 声明：专属图标 🌐 + 折叠行自然语言（状态码 / 字数 / 耗时）+ 输入意图行（GET + 目标，跟随重定向时明示）。
// ═══════════════════════════════════════════

toolDecl('http-get', {
    icon: '🌐',
    inputLines: function (a) {
        var s = 'GET ' + ovText(a.url);
        if (a.follow === false) {
            s = s + ' · 不跟随重定向';
        }
        if (a.max_body === 0) {
            s = s + ' · 只取响应头';
        }
        return [s];
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var resp = ovLineField(body, '响应:');
        var tail = resp.length > 0 ? ' · ' + resp.split(' · ')[0] : ovStat(r);
        return 'GET ' + ovShort(a.url) + tail;
    }
});
