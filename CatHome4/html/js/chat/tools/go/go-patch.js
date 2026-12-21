// chat/tools/go/go-patch.js —— go-patch / Go 符号级替换（GoCat·读写面）
// 回执形态（gotools-service patch）：{ok,tool,path,text,changedLines}

toolDecl('go-patch', {
    inputLines: function (a) {
        var head = '改写 ' + ovText(a.file);
        if (typeof a.symbol === 'string' && a.symbol.length > 0) {
            return [head + ' · 符号 ' + a.symbol];
        }
        return [head + ' · 文本替换'];
    },
    headline: function (a, r) {
        var head = '改写 ' + ovShort(a.file);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ovStat(r);
        }
        if (o.ok === false) {
            return head + ' · ' + ovMetaStr(o, 'error');
        }
        return head + ' · ' + ovMetaNum(o, 'changedLines', 0) + ' 行变更';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'changedLines', 0) + ' 行';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        if (o.ok === false) {
            if (ovMetaStr(o, 'error').length > 0) {
                return ['ERR|' + ovMetaStr(o, 'error') + '|' + ovMetaStr(o, 'message')];
            }
            var textErr = ovMetaStr(o, 'text');
            return textErr.length > 0 ? ['写后诊断：', textErr] : ['（写后诊断失败）'];
        }
        var text = ovMetaStr(o, 'text');
        if (text.length > 0) {
            return ['写后诊断：', text];
        }
        return ['（已落盘 · 写后语法诊断 0）'];
    }
});
