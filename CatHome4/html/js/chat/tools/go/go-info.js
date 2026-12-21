// chat/tools/go/go-info.js —— go-info / Go 工程口径（GoCat·读写面）
// 回执形态（gotools-service info）：{ok,tool,path,text,count}

toolDecl('go-info', {
    inputLines: function (a) {
        return ['Go 工程口径 ' + ovText(a.dir)];
    },
    headline: function (a, r) {
        var head = '口径 ' + ovShort(a.dir);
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
        return head + ' · ' + ovMetaNum(o, 'count', 0) + ' 包';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'count', 0) + ' 包';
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
        return text.length > 0 ? text.split('\n') : ['（无内容）'];
    }
});
