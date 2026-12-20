// ═══════════════════════════════════════════
// chat/tools/ww/ww-state.js —— ww-state / 狼人杀牌面读取（WwCat · A409）
// 声明：图标 🐺 + 输入意图行 + 折叠行读阶段（phase）+ 输出正文行（本体视图 JSON 原样）。
// 回执形态：纯 JSON（本体按视角裁剪的牌面视图）或 ERR| 文本。
// 门禁：参数面与回执面永不含本体凭证（身份由宿主注入 catId）。
// ═══════════════════════════════════════════

toolDecl('ww-state', {
    icon: '🐺',
    inputLines: function () {
        return ['查看狼人杀牌面'];
    },
    headline: function (a, r) {
        var head = '狼人杀牌面';
        if (r === undefined) {
            return head + ' · 读取中';
        }
        var o = ovJson(r);
        if (!o) {
            return head;
        }
        var phase = ovMetaStr(o, 'phase');
        return head + ((phase.length > 0) ? (' · ' + phase) : '');
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        return ovBodyLines(r);
    }
});
