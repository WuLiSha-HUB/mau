// ═══════════════════════════════════════════
// chat/tools/ww/ww-whoami.js —— ww-whoami / 我是谁（WwCat · A422）
// 声明：输入无参意图行 + 折叠行读局号与座位 + 输出单行（局号 / 座位 / 角色 / 生死）。
// 回执形态（WhoAmIView · 本体 GET /api/v1/whoami）：{gameId, displayName, role, isAlive}
// ═══════════════════════════════════════════

toolDecl('ww-whoami', {
    icon: '🪪',
    inputLines: function () {
        return [];
    },
    headline: function (a, r) {
        if (r === undefined) {
            return '我是谁 · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return '我是谁' + ovStat(r);
        }
        var name = ovMetaStr(o, 'displayName');
        if (name.length === 0) {
            return '我是谁';
        }
        return '我是 ' + name + ' · ' + ovText(wwRoleName(o.role));
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var line = '局号    ' + ovText(ovMetaStr(o, 'gameId'));
        line = line + ' ｜ 座位 ' + ovText(ovMetaStr(o, 'displayName'));
        line = line + ' ｜ 角色 ' + ovText(wwRoleName(o.role));
        line = line + ' ｜ ' + ((o.isAlive === true) ? '存活' : '出局');
        return [line];
    }
});
