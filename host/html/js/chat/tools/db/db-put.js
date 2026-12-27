// ═══════════════════════════════════════════
// chat/tools/db/db-put.js —— db-put / 条目库新增（DbCat）
// 声明：专属图标 ➕ + 输入意图行（库名 / 标题 / 正文规模）+ 折叠行与输出自然语言化；段结构归骨架 `text`。
// 回执形态（DbService.ToToolText）：结构化头 {ok,tool,target[,badLines]} + 摘要行 + 载荷 {id,v}
// ═══════════════════════════════════════════

toolDecl('db-put', {
    icon: '➕',
    inputLines: function (a) {
        var title = (typeof a.title === 'string' && a.title.length > 0) ? ovPeek(a.title) : '（无标题）';
        return ['写入库 ' + ovText(a.lib), '标题 ' + title, '正文 ' + ovSize(a.body)];
    },
    headline: function (a, r) {
        var title = (typeof a.title === 'string' && a.title.length > 0) ? ovPeek(a.title) : '（无标题）';
        var head = '写入 ' + ovText(a.lib) + ' · ' + title;
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovPayload(r);
        var id = o ? ovMetaNum(o, 'id', 0) : 0;
        return (id > 0) ? (head + ' · #' + id) : head;
    },
    badge: function (r) {
        var o = ovPayload(r);
        var id = o ? ovMetaNum(o, 'id', 0) : 0;
        return (id > 0) ? (' · #' + id) : '';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var h = ovHead(r);
        if (!h) {
            return null;
        }
        var o = ovPayload(r);
        var id = o ? ovMetaNum(o, 'id', 0) : 0;
        if (id <= 0) {
            return [ovBodyFirst(r)];
        }
        var v = o ? ovMetaNum(o, 'v', 0) : 0;
        var out = ['库 ' + ovMetaStr(h.meta, 'target') + ' · 条目 #' + id + '（v' + v + '）已写入'];
        var bad = ovMetaNum(h.meta, 'badLines', 0);
        if (bad > 0) {
            out.push('⚠️ 库文件有 ' + bad + ' 行坏行已跳过');
        }
        return out;
    }
});
