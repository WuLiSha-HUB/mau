// ═══════════════════════════════════════════
// chat/tools/dbadmin/dbAdmin-reindex.js —— 向量表重建（DbAdmin）
// 声明：专属图标 🧮 + 输入意图行（库名）+ 折叠行读条目数 / 维度
//       + 输出一行（条目 / 模型 / 维度 / 耗时）；段结构归骨架 `text`。
// 回执形态（DbService.ToToolText）：结构化头 {ok,tool,target} + 摘要行「向量表已重建 <lib>：条目 N · 模型 X · D 维 · Mms」+ 载荷 {lib,entries,model,dim,ms}
// ═══════════════════════════════════════════

toolDecl('dbAdmin-reindex', {
    icon: '🧮',
    inputLines: function (a) {
        return ['重建向量表 ' + ovText(a.lib)];
    },
    headline: function (a, r) {
        var head = '重建向量表 ' + ovText(a.lib);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovPayload(r);
        if (!o) {
            return head;
        }
        return head + ' · 条目 ' + ovMetaNum(o, 'entries', 0) + ' · ' + ovMetaNum(o, 'dim', 0) + ' 维';
    },
    badge: function (r) {
        var o = ovPayload(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'entries', 0) + ' 条';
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
        if (!o) {
            return [ovBodyFirst(r)];
        }
        return ['库 ' + ovMetaStr(h.meta, 'target') + ' · 条目 ' + ovMetaNum(o, 'entries', 0)
            + ' · 模型 ' + ovMetaStr(o, 'model')
            + ' · ' + ovMetaNum(o, 'dim', 0) + ' 维 · ' + ovMetaNum(o, 'ms', 0) + 'ms'];
    }
});
