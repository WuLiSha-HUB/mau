// ═══════════════════════════════════════════
// chat/tools/ww/ww-whoami.js —— ww-whoami / 狼人杀身份自省（WwCat · A409）
// 声明：图标 🐺 + 输入意图行 + 折叠行读座位名 / 角色 + 输出正文行。
// 回执形态：纯 JSON（局号 / 座位 / 角色 / 存活）或 ERR| 文本。
// ═══════════════════════════════════════════

toolDecl('ww-whoami', {
    icon: '🐺',
    inputLines: function () {
        return ['查看我是谁'];
    },
    headline: function (a, r) {
        var head = '狼人杀身份';
        if (r === undefined) {
            return head + ' · 读取中';
        }
        var o = ovJson(r);
        if (!o) {
            return head;
        }
        var seat = ovMetaStr(o, 'seat');
        var role = ovMetaStr(o, 'role');
        var tail = '';
        if (seat.length > 0) {
            tail += ' · ' + seat;
        }
        if (role.length > 0) {
            tail += '（' + role + '）';
        }
        return head + tail;
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        return ovBodyLines(r);
    }
});
