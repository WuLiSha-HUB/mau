// ═══════════════════════════════════════════
// chat/tools/ww/ww-events.js —— ww-events / 狼人杀增量事件（WwCat · A409）
// 声明：图标 🐺 + 输入意图行（after）+ 折叠行读条数 + 输出正文行。
// 回执形态：事件数组 JSON（已按视角裁剪）或 ERR| 文本。
// ═══════════════════════════════════════════

toolDecl('ww-events', {
    icon: '🐺',
    inputLines: function (a) {
        var after = Number(a.after);
        var tail = (after > 0) ? ('（after ' + after + '）') : '';
        return ['拉取狼人杀事件' + tail];
    },
    headline: function (a, r) {
        var head = '狼人杀事件';
        if (r === undefined) {
            return head + ' · 读取中';
        }
        var o = ovJson(r);
        if (!o) {
            return head;
        }
        if (Object.prototype.toString.call(o) === '[object Array]') {
            return head + ' · ' + o.length + ' 条';
        }
        return head;
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        return ovBodyLines(r);
    }
});
