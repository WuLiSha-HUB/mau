// chat/tools/go/go-fmt.js —— go-fmt / Go 格式门禁（GoCat）
// 声明：输入意图行（目标路径 + check / apply）+ 折叠行读列出文件数 + 输出逐文件；
//       段结构归骨架 `diagnostics`（诊断列表）。
// 回执形态（gotools-service fmt）：十二键 JSON（check=gofmt -l 列出未格式化文件，apply=gofmt -w 写盘）

/// 执行类回执 → 逐行（状态行 + stdout / stderr 逐行 + 超时 / 截断注记）
function goFmtLines(o) {
    var out = [];
    out.push('exit ' + ovMetaNum(o, 'exit', 0) + ' · ' + ovMetaNum(o, 'elapsedMs', 0) + ' ms · stdout '
        + ovMetaNum(o, 'stdoutLines', 0) + ' 行 / stderr ' + ovMetaNum(o, 'stderrLines', 0) + ' 行');
    if (o.timeout === true) {
        out.push('超时——子进程树已终止');
    }
    var so = ovMetaStr(o, 'stdout');
    if (so.length > 0) {
        var soLines = so.split('\n');
        for (var i = 0; i < soLines.length; i = i + 1) {
            if (soLines[i].length > 0) {
                out.push(soLines[i]);
            }
        }
    } else if (o.timeout !== true && o.ok === true) {
        out.push('（零差异——无需规整）');
    }
    var se = ovMetaStr(o, 'stderr');
    if (se.length > 0) {
        var seLines = se.split('\n');
        for (var j = 0; j < seLines.length; j = j + 1) {
            if (seLines[j].length > 0) {
                out.push('⚠ ' + seLines[j]);
            }
        }
    }
    if (o.truncated === true) {
        out.push('（输出超过 20000 字符上限——已截断）');
    }
    return out;
}

toolDecl('go-fmt', {
    inputLines: function (a) {
        var mode = (typeof a.mode === 'string' && a.mode.length > 0) ? a.mode : 'check';
        return ['Go 格式规整 ' + ovText(a.path) + ' · ' + mode];
    },
    headline: function (a, r) {
        var head = 'Go 格式 ' + ovShort(a.path);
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
        var mode = (typeof a.mode === 'string' && a.mode.length > 0) ? a.mode : 'check';
        return head + ' · ' + mode + ' · exit ' + ovMetaNum(o, 'exit', 0);
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'stdoutLines', 0) + ' 文件';
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        if (o.ok === false && ovMetaStr(o, 'error').length > 0) {
            return ['ERR|' + ovMetaStr(o, 'error') + '|' + ovMetaStr(o, 'message')];
        }
        return goFmtLines(o);
    }
});
