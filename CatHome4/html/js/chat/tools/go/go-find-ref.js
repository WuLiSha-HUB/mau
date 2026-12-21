// chat/tools/go/go-find-ref.js —— go-find-ref / Go 引用查找（GoCat·读写面）
// 回执形态（gotools-service findRef）：{ok,tool,path,text,count}

toolDecl('go-find-ref', {
    inputLines: function (a) {
        return ['查引用 ' + ovText(a.dir) + ' · ' + ovText(a.symbol)];
    },
    headline: function (a, r) {
        var head = '引用 ' + ovShort(a.dir) + ' · ' + ovText(a.symbol);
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
        return head + ' · ' + ovMetaNum(o, 'count', 0) + ' 处';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'count', 0) + ' 处';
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
            return ['ERR|' + ovMetaStr(o, 'error') + '|' + ovMetaStr(o, 'message')];
        }
        var text = ovMetaStr(o, 'text');
        return text.length > 0 ? text.split('\n') : ['（无引用）'];
    }
});
