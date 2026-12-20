// ═══════════════════════════════════════════
// chat/tools/ww/ww-act.js —— ww-act / 狼人杀动作提交（WwCat · A409）
// 声明：图标 🐺 + 输入意图行（action · target）+ 折叠行读受理态 + 输出正文行。
// 回执形态：受理回执 JSON 或 ERR| 文本（本体错误码直通不吞）。
// 门禁：target 传座位名不传号；合法性由本体裁决。
// ═══════════════════════════════════════════

toolDecl('ww-act', {
    icon: '🐺',
    inputLines: function (a) {
        var action = ovText(a.action);
        var target = ovText(a.target);
        var line = '狼人杀动作 ' + action;
        if (target.length > 0) {
            line += ' → ' + target;
        }
        var text = (typeof a.text === 'string') ? a.text : '';
        if (text.length > 0) {
            line += ' · ' + ovShort(text);
        }
        return [line];
    },
    headline: function (a, r) {
        var head = '动作 ' + ovText(a.action);
        if (r === undefined) {
            return head + ' · 提交中';
        }
        var o = ovJson(r);
        if (!o) {
            return head;
        }
        return head + ' · 已受理';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        return ovBodyLines(r);
    }
});
