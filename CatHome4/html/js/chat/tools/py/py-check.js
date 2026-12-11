// ═══════════════════════════════════════════
// chat/tools/py/py-check.js —— py-check / py 语法诊断（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 check op）：{ok, files, errors, diagnostics[{file,line,col,code,message}], truncated?}
// 段结构归骨架 `diagnostics`；本件只补图标 / 输入意图行 / 折叠行与输出首行摘要。
// ═══════════════════════════════════════════

toolDecl('py-check', {
    icon: '🐍',
    inputLines: function (a) {
        return ['py 语法诊断 · ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var head = '语法诊断 ' + ovShort(a.path);
        if (r === undefined) {
            return head + ' · 检查中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var errors = ovMetaNum(o, 'errors', 0);
        return head + ((errors === 0) ? ' · 通过' : (' · ' + errors + ' 处语法错'));
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'errors', 0) + ' 错';
    }
});
