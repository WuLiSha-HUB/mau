// chat/tools/go/go-build.js —— go-build / Go 编译裁决（GoCat）
// 声明：输入意图行（模块目录 + 产物）+ 折叠行读 exit / 用时 + 输出 stdout / stderr；
//       段结构归骨架 `diagnostics`（诊断列表）。
// 回执形态（gotools-service build）：十二键 JSON {id,ok,tool,dir,exit,timeout,stdout,stderr,
//       stdoutLines,stderrLines,truncated,elapsedMs,argv}

/// 执行类回执 → 逐行（状态行 + stdout / stderr 逐行 + 超时 / 截断注记）
function goExecLines(o) {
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
    if (out.length <= 1 && so.length === 0 && se.length === 0) {
        out.push('（无输出）');
    }
    return out;
}

toolDecl('go-build', {
    inputLines: function (a) {
        var extra = (typeof a.output === 'string' && a.output.length > 0) ? ' → ' + ovText(a.output) : '';
        return ['Go 编译 ' + ovText(a.dir) + extra];
    },
    headline: function (a, r) {
        var head = 'Go 编译 ' + ovShort(a.dir);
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
        return head + ' · exit ' + ovMetaNum(o, 'exit', 0) + (o.ok === true ? '' : ' · 失败');
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o || o.ok === false) {
            return '';
        }
        return ' · exit ' + ovMetaNum(o, 'exit', 0);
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
        return goExecLines(o);
    }
});
