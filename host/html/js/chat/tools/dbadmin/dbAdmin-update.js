// ═══════════════════════════════════════════
// chat/tools/dbadmin/dbAdmin-update.js —— dbAdmin-update / 按 ID 改条目（DbAdmin）
// 声明：专属图标 ✏️ + 输入意图行（库名 / 条目 ID / 新标题 / 新正文规模）+ 折叠行与输出自然语言化；段结构归骨架 `text`。
// 回执形态（DbService.ToToolText）：结构化头 {ok,tool,target[,badLines]} + 摘要行 + 载荷 {id,v}
// ═══════════════════════════════════════════

toolDecl('dbAdmin-update', {
    icon: '✏️',
    inputLines: function (a) {
        var lines = ['更新库 ' + ovText(a.lib) + ' · 条目 #' + ovText(a.id)];
        if (typeof a.title === 'string') {
            lines.push('新标题 ' + ((a.title.length > 0) ? ovPeek(a.title) : '（清空）'));
        }
        if (typeof a.body === 'string') {
            lines.push('新正文 ' + ovSize(a.body));
        }
        return lines;
    },
    headline: function (a, r) {
        var head = '更新 ' + ovText(a.lib) + ' · #' + ovText(a.id);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovPayload(r);
        if (!o) {
            return head;
        }
        return head + ' · v' + ovMetaNum(o, 'v', 0);
    },
    badge: function (r) {
        var o = ovPayload(r);
        if (!o) {
            return '';
        }
        return ' · v' + ovMetaNum(o, 'v', 0);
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
        var out = ['库 ' + ovMetaStr(h.meta, 'target') + ' · 条目 #' + id
            + ' 已更新至 v' + ovMetaNum(o, 'v', 0)];
        var bad = ovMetaNum(h.meta, 'badLines', 0);
        if (bad > 0) {
            out.push('⚠️ 库文件有 ' + bad + ' 行坏行已跳过');
        }
        return out;
    }
});
