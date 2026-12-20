// ═══════════════════════════════════════════
// chat/tools/sh/shexec.js —— sh-exec / bash（ShCat · 仅 Linux 入池）
// 声明：折叠行变体标签 `SH`（与 PowerShell 双线区分）+ 输入意图行（命令）+ 输出正文行。
// 回执形态（A214）：首行元数据头 {ok,tool,exit,truncated,timeout,stdoutLines,stderrLines} + 摘要行 + 正文。
// 平台：本工具仅在 Linux 侧入池（工具定义 platforms:["linux"]，宿主 ToolPool 单点过滤）。
// ═══════════════════════════════════════════

toolDecl('sh-exec', {
    icon: '🐚',
    tag: 'SH',
    tagCls: 'sh',
    inputLines: function (a) {
        return ['bash ' + ovText(a.command)];
    },
    headline: function (a, r) {
        var head = 'sh ' + ovShort(a.command);
        if (r === undefined) {
            return head + ' · 执行中';
        }
        var h = ovHead(r);
        if (!h) {
            return head + ovStat(r);
        }
        var timeout = (h.meta.timeout === true) ? ' · 超时终止' : '';
        return head + ' · 退出 ' + ovMetaNum(h.meta, 'exit', 0) + ' · ' + ovMetaNum(h.meta, 'stdoutLines', 0) + ' 行' + timeout;
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        return ovBodyLines(r);
    }
});
