// ═══════════════════════════════════════════
// chat/tools/db/db-get.js —— db-get / 条目库按 ID 取单条全文（DbCat）
// 声明：专属图标 📖 + 输入意图行（库名 / 条目 ID）+ 折叠行（#ID / 版本）
//       + 输出「标题 / 版本时间 / 正文规模」表头 + 正文；段结构归骨架 `file`。
// 回执形态（DbService.ToToolText）：结构化头 {ok,tool,target[,badLines]} + 摘要行 + 载荷 {id,title,body,v,createdAt,updatedAt}
// ═══════════════════════════════════════════

toolDecl('db-get', {
    icon: '📖',
    inputLines: function (a) {
        return ['读取库 ' + ovText(a.lib) + ' · ID ' + ovText(a.id)];
    },
    headline: function (a, r) {
        var head = '读取 ' + ovText(a.lib) + ' · ID ' + ovText(a.id);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovPayload(r);
        if (!o) {
            return head;
        }
        return head + ' · #' + ovMetaNum(o, 'id', 0) + ' v' + ovMetaNum(o, 'v', 0);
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
        var o = ovPayload(r);
        if (!o) {
            return null;
        }
        var body = ovMetaStr(o, 'body');
        var bodyLines = (body.length === 0) ? [] : body.split('\n');
        var chars = 0;
        for (var i = 0; i < bodyLines.length; i = i + 1) {
            chars = chars + bodyLines[i].length;
        }
        var out = [];
        out.push('标题 ' + ovMetaStr(o, 'title'));
        out.push('#' + ovMetaNum(o, 'id', 0) + ' · v' + ovMetaNum(o, 'v', 0)
            + ' · 更新 ' + ovMetaStr(o, 'updatedAt') + ' · 创建 ' + ovMetaStr(o, 'createdAt'));
        out.push('');
        out.push('正文 · ' + bodyLines.length + ' 行 ' + chars + ' 字符');
        for (var j = 0; j < bodyLines.length; j = j + 1) {
            out.push(bodyLines[j]);
        }
        return out;
    }
});
