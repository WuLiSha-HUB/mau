// ═══════════════════════════════════════════
// chat/tools/py/py-read.js —— py-read / py 符号源码（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 read op）：
//   符号模式 {ok, file, symbol, startLine, endLine, lines, source}（source 已带行号标注）
//   概览模式 {ok, file, module, lines, docstring, imports[], symbols[], count}
// 段结构归骨架 `lines`；本件补图标 / 输入意图行 / 折叠行（含行号区间）。
// ═══════════════════════════════════════════

toolDecl('py-read', {
    inputLines: function (a) {
        var symbol = (typeof a.symbol === 'string' && a.symbol.length > 0) ? a.symbol : '（文件概览）';
        return ['读 py 源码 · ' + ovText(a.file) + ' · ' + symbol];
    },
    headline: function (a, r) {
        var head = '读取 ' + ovShort(a.file);
        if (r === undefined) {
            return head + ' · 读取中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var symbol = ovMetaStr(o, 'symbol');
        if (symbol.length > 0) {
            return head + ' · ' + symbol + '（' + ovMetaNum(o, 'startLine', 0) + '–' + ovMetaNum(o, 'endLine', 0) + ' 行）';
        }
        return head + ' · 概览（' + ovMetaNum(o, 'lines', 0) + ' 行 / ' + ovMetaNum(o, 'count', 0) + ' 符号）';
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
            return ['失败 │ ' + ovMetaStr(o, 'error') + ' · ' + ovMetaStr(o, 'message')];
        }
        if (typeof o.source === 'string' && o.source.length > 0) {
            return o.source.split('\n');
        }
        var out = ['文件 ' + ovShort(o.file) + ' · ' + ovMetaNum(o, 'lines', 0) + ' 行'];
        var doc = ovMetaStr(o, 'docstring');
        if (doc.length > 0) {
            out.push('docstring ｜ ' + ovPeek(doc));
        }
        var imports = Array.isArray(o.imports) ? o.imports : [];
        var i;
        for (i = 0; i < imports.length; i = i + 1) {
            out.push(ovPeek(imports[i]));
        }
        var symbols = Array.isArray(o.symbols) ? o.symbols : [];
        for (i = 0; i < symbols.length; i = i + 1) {
            var it = symbols[i];
            var end = (typeof it.end_line === 'number') ? it.end_line : ovMetaNum(it, 'endLine', 0);
            out.push('L' + ovMetaNum(it, 'line', 0) + '–' + end + ' [' + ovMetaStr(it, 'kind') + '] ' + ovMetaStr(it, 'signature'));
        }
        if (symbols.length === 0) {
            out.push('（无符号）');
        }
        return out;
    }
});
