// ═══════════════════════════════════════════
// chat/tools/dbadmin/dbAdmin-stats.js —— 库统计（DbAdmin）
// 声明：专属图标 📊 + 输入意图行（库名）+ 折叠行读活跃 / 墓碑
//       + 输出一行（活跃 / 墓碑 / 坏行 / 字节）；段结构归骨架 `text`。
// 回执形态（DbService.ToToolText）：结构化头 {ok,tool,target} + 摘要行「统计 <lib>：活跃 N / 墓碑 M / 坏行 K / 字节 B」+ 载荷 {lib,entries,tombstones,badLines,bytes}
// ═══════════════════════════════════════════

toolDecl('dbAdmin-stats', {
    icon: '📊',
    inputLines: function (a) {
        return ['统计库 ' + ovText(a.lib)];
    },
    headline: function (a, r) {
        var head = '统计 ' + ovText(a.lib);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovPayload(r);
        if (!o) {
            return head;
        }
        return head + ' · 活跃 ' + ovMetaNum(o, 'entries', 0) + ' / 墓碑 ' + ovMetaNum(o, 'tombstones', 0);
    },
    badge: function (r) {
        var o = ovPayload(r);
        if (!o) {
            return '';
        }
        return ' · 活跃 ' + ovMetaNum(o, 'entries', 0) + ' / 墓碑 ' + ovMetaNum(o, 'tombstones', 0);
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
        return ['活跃 ' + ovMetaNum(o, 'entries', 0)
            + ' · 墓碑 ' + ovMetaNum(o, 'tombstones', 0)
            + ' · 坏行 ' + ovMetaNum(o, 'badLines', 0)
            + ' · ' + dbAdminBytes(o.bytes)];
    }
});
