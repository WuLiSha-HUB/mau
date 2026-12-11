// ═══════════════════════════════════════════
// chat/tools/py/py-lint.js —— py-lint / py 规范扫描（PyCat 书写工具面 · A443）
// 回执形态（pytools 服务 lint op）：{ok, total, items[{file,line,col,code,message}], truncated?}
//   规则族在服务侧写死（E/W/F/I/N/UP/B/SIM/C4/RUF/PERF/BLE，排除 RUF001-003 与 E501 以兼容中文）
// 段结构归骨架 `diagnostics`；本件补图标 / 输入意图行 / 折叠行（问题数）。
// ═══════════════════════════════════════════

toolDecl('py-lint', {
    inputLines: function (a) {
        return ['py 规范扫描 · ' + ovText(a.path)];
    },
    headline: function (a, r) {
        var head = '规范扫描 ' + ovShort(a.path);
        if (r === undefined) {
            return head + ' · 扫描中';
        }
        var o = ovJson(r);
        if (!o) {
            return head + ' · 失败';
        }
        var total = ovMetaNum(o, 'total', 0);
        return head + ((total === 0) ? ' · 通过' : (' · ' + total + ' 处问题'));
    },
    badge: function (r) {
        var o = ovJson(r);
        if (!o) {
            return '';
        }
        return ' · ' + ovMetaNum(o, 'total', 0) + ' 问题';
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
        var out = ['合计 ' + ovMetaNum(o, 'total', 0) + ' 处问题'];
        var items = Array.isArray(o.items) ? o.items : [];
        for (var i = 0; i < items.length; i = i + 1) {
            out.push(ovWhere(items[i], true) + ' [' + ovMetaStr(items[i], 'code') + '] ' + ovMetaStr(items[i], 'message'));
        }
        if (items.length === 0) {
            out.push('（无问题）');
        }
        if (o.truncated === true) {
            out.push('⚠️ 已截断——后续条目未回传');
        }
        return out;
    }
});
