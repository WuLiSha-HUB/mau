// ═══════════════════════════════════════════
// chat/tools/group/group-delegate.js —— group-delegate / 派活并唤醒（GroupCat）
// 声明：专属图标 📤 + 输入意图行（组名 / @ 目标 / 正文字数）+ **派单正文逐行**（A423）
//       + 折叠行读落位序号与正文摘要 + 输出两行（已入组 / 已唤醒目标）。
// 命名（2026-11-05 莎裁 β）：旧名 group-send——"send" 读不出「叫醒某只猫干活」这层语义。
// 回执形态（A214）：首行元数据头 {ok,tool,target,seq,to} + 摘要行（无载荷正文）。
// A423：派单正文原先只以字数出现——回执里本就没有正文，正文只在参数面（arguments.text）；
//       故本件从参数侧取原文摊进输入段，并在折叠行给一句摘要——后端零改动。
// ═══════════════════════════════════════════

/// 派单正文摘要——单行压平 + 40 字符截断（进折叠行；全文在输入段）
function delegatePeek(text) {
    if (typeof text !== 'string' || text.length === 0) {
        return '';
    }
    var t = text.replace(/\r/g, '').replace(/\n/g, ' ').replace(/\s+/g, ' ');
    return (t.length > 40) ? (t.substring(0, 40) + '…') : t;
}

/// 派单正文行——逐行加边栏前缀（空正文返回空数组：不臆造占位行）
function delegateTextLines(text) {
    if (typeof text !== 'string' || text.length === 0) {
        return [];
    }
    var body = text.replace(/\r/g, '').replace(/\s+$/, '');
    if (body.length === 0) {
        return [];
    }
    var lines = body.split('\n');
    var out = [];
    for (var i = 0; i < lines.length; i = i + 1) {
        out.push('正文 │ ' + lines[i]);
    }
    return out;
}

toolDecl('group-delegate', {
    icon: '📤',
    inputLines: function (a) {
        var len = (typeof a.text === 'string') ? a.text.length : 0;
        var line = '派活 → ' + ovText(a.to) + ' · 组 ' + ovText(a.group) + ' · 正文 ' + len + ' 字符';
        if (typeof a.refs === 'string' && a.refs.length > 0) {
            line = line + ' · 关联 ' + a.refs;
        }
        var out = [line];
        var body = delegateTextLines(a.text);
        for (var i = 0; i < body.length; i = i + 1) {
            out.push(body[i]);
        }
        return out;
    },
    headline: function (a, r) {
        var head = '派活 → ' + ovText(a.to);
        var peek = delegatePeek(a.text);
        if (peek.length > 0) {
            head = head + ' ·「' + peek + '」';
        }
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var h = ovHead(r);
        if (!h) {
            return head;
        }
        return head + ' · #' + ovMetaNum(h.meta, 'seq', 0) + ' 已唤醒';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var h = ovHead(r);
        if (!h) {
            return null;
        }
        var to = ovMetaStr(h.meta, 'to');
        if (to.length === 0) {
            to = ovText(a.to);
        }
        return ['已入组 #' + ovMetaNum(h.meta, 'seq', 0) + '（组 ' + ovMetaStr(h.meta, 'target') + '）', '已唤醒 ' + to + ' —— 目标猫轮末自动回执'];
    }
});
