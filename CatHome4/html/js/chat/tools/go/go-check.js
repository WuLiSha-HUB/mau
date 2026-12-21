// chat/tools/go/go-check.js —— go-check / Go 语法层诊断（GoCat·读写面）
// 回执形态（gotools-service check）：{ok,tool,path,text,count}

toolDecl('go-check', {
    inputLines: function (a) {
        return ['语法检查 ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var head = '语法 ' + ovShort(a.path);
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ovStat(r);
        }
        if (o.ok === false && ovMetaStr(o, 'error').length > 0) {
            return head + ' · ' + ovMetaStr(o, 'error');
        }
        var count = ovMetaNum(o, 'count', 0);
        return head + (count === 0 ? ' · 0 错误' : (' · ' + count + ' 错误'));
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'count', 0) + ' 错误';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        if (ovMetaStr(o, 'error').length > 0) {
            return ['ERR|' + ovMetaStr(o, 'error') + '|' + ovMetaStr(o, 'message')];
        }
        var text = ovMetaStr(o, 'text');
        if (text.length === 0) {
            return ['（0 错误）'];
        }
        return text.split('\n');
    }
});
