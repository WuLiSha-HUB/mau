// ═══════════════════════════════════════════
// chat/tools/py/py-info.js —— py-info / py 工程口径（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 info op）：{ok, python, executable, protocol, deps{}, depsMissing[], target{input,base,count,files[]}, ruff{select,ignore,targetVersion}}
// 段结构归骨架 `json`（逐字段摊平由骨架接管）；本件只补图标 / 输入意图行 / 折叠行。
// ═══════════════════════════════════════════

toolDecl('py-info', {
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
        var deps = (o.deps && typeof o.deps === 'object') ? o.deps : {};
        var depKeys = Object.keys(deps);
        var depParts = [];
        var i;
        for (i = 0; i < depKeys.length; i = i + 1) {
            depParts.push(depKeys[i] + ' ' + ovMetaStr(deps, depKeys[i]));
        }
        var target = (o.target && typeof o.target === 'object') ? o.target : {};
        var ruff = (o.ruff && typeof o.ruff === 'object') ? o.ruff : {};
        var out = ['Python ' + ovMetaStr(o, 'python') + ' · 协议 ' + ovMetaStr(o, 'protocol')];
        out.push('依赖 ' + depParts.join(' / '));
        var missing = Array.isArray(o.depsMissing) ? o.depsMissing : [];
        if (missing.length > 0) {
            out.push('⚠️ 缺依赖 ' + missing.join(' / '));
        }
        out.push('目标 ' + ovMetaStr(target, 'base') + ' · ' + ovMetaNum(target, 'count', 0) + ' 文件');
        out.push('ruff ' + ovMetaStr(ruff, 'select') + ' · 忽略 ' + ovMetaStr(ruff, 'ignore') + ' · 目标 ' + ovMetaStr(ruff, 'targetVersion'));
        return out;
    }
});
