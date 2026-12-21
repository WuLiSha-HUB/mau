// chat/tools/go/go-list.js —— go-list / Go 声明清单（GoCat·读写面）
// 回执形态（gotools-service list）：{ok,tool,path,text,count}

toolDecl('go-list', {
    inputLines: function (a) {
        var kind = (typeof a.kind === 'string' && a.kind.length > 0 && a.kind !== 'all') ? (' · 仅 ' + a.kind) : '';
        return ['列声明 ' + ovText(a.path) + kind];
    },
    headline: function (a, r) {
        var head = '声明 ' + ovShort(a.path);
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
        return head + ' · ' + ovMetaNum(o, 'count', 0) + ' 项';
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'count', 0) + ' 项';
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
        return text.length > 0 ? text.split('\n') : ['（无声明）'];
    }
});
