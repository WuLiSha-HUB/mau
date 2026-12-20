// ═══════════════════════════════════════════
// chat/tools/search/http-post.js —— http-post / HTTP POST（WebCat）
// 声明：专属图标 ✉️ + 折叠行自然语言（状态码 / 字数 / 耗时）+ 输入意图行（POST + 目标 + 正文形态）。
// ═══════════════════════════════════════════

toolDecl('http-post', {
    icon: '✉️',
    inputLines: function (a) {
        var s = 'POST ' + ovText(a.url);
        var ct = ovText(a.content_type);
        if (ct.length > 0) {
            s = s + ' · ' + ct.split(';')[0];
        }
        var body = ovText(a.body);
        if (body.length > 0) {
            s = s + ' · 正文 ' + body.length + ' 字符';
        }
        return [s];
    },
    headline: function (a, r) {
        var h = ovHead(r);
        var body = h ? h.body : r;
        var resp = ovLineField(body, '响应:');
        var tail = resp.length > 0 ? ' · ' + resp.split(' · ')[0] : ovStat(r);
        return 'POST ' + ovShort(a.url) + tail;
    }
});
