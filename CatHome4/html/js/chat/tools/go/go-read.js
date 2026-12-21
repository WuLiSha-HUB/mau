// chat/tools/go/go-read.js —— go-read / Go 符号源码（GoCat·读写面）
// 回执形态（gotools-service read）：{ok,tool,path,text}（text 行首自带 `N: ` 前缀）

toolDecl('go-read', {
    inputLines: function (a) {
        var sym = (typeof a.symbol === 'string' && a.symbol.length > 0) ? (' · 符号 ' + a.symbol) : ' · 文件概览';
        return ['读 ' + ovText(a.file) + sym];
    },
    headline: function (a, r) {
        var head = '读取 ' + ovShort(a.file);
        var sym = (typeof a.symbol === 'string' && a.symbol.length > 0) ? (' · ' + a.symbol) : ' · 概览';
        if (r === undefined) {
            return head + sym + ' · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + sym + ovStat(r);
        }
        if (o.ok === false) {
            return head + sym + ' · ' + ovMetaStr(o, 'error');
        }
        return head + sym;
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return '';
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
        return text.length > 0 ? text.split('\n') : ['（无源码内容）'];
    }
});
