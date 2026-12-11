// ═══════════════════════════════════════════
// chat/tools/py/py-info.js —— py-info / py 工程口径（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 info op）：{ok, python, executable, protocol, deps{}, depsMissing[], target{input,base,count,files[]}, ruff{select,ignore,targetVersion}}
// 段结构归骨架 `json`（逐字段摊平由骨架接管）；本件只补图标 / 输入意图行 / 折叠行。
// ═══════════════════════════════════════════

toolDecl('py-info', {
    icon: '🧪',
    inputLines: function (a) {
        var path = (typeof a.path === 'string' && a.path.length > 0) ? a.path : '（服务工作目录）';
        return ['查看 py 工程口径 · ' + path];
    },
    headline: function (a, r) {
        var head = 'py 工程口径';
        if (r === undefined) {
            return head + ' · 查询中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var target = o.target || {};
        var deps = o.deps || {};
        var depNames = Object.keys(deps);
        var missing = (o.depsMissing || []).length;
        return head + ' · ' + ovMetaNum(target, 'count', 0) + ' 文件 · '
            + depNames.length + ' 依赖' + ((missing > 0) ? ('（缺 ' + missing + '）') : '');
    }
});
