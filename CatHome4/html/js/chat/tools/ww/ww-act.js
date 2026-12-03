// ═══════════════════════════════════════════
// chat/tools/ww/ww-act.js —— ww-act / 动作提交（WwCat · A422）
// 声明：输入意图行（动作 / 目标 / 正文字数）+ 折叠行读动作与受理序 + 输出回执行（受理 + 牌面摘要）。
// 回执形态（ActionAckView · 本体 POST /api/v1/action）：
//       成功 {accepted, seq?, state?<GameStateView>}；
//       失败 ERR|WW_<code>|message（可能第二行「当前牌面：{…}」）——失败态本件不接管，走骨架原文
//       （机器码与被拒原因、牌面回显一律可见，不吞、不美化）。
// 中文名映射来自 ww-state.js（组内先加载）——缺失时回落原始动作名，不抛。
// ═══════════════════════════════════════════

/// 动作显示名——映射缺失（单独加载本件）时回落原始值
function wwActName(v) {
    if (typeof wwActionName === 'function') {
        return wwActionName(v);
    }
    return (typeof v === 'string') ? v : '';
}

/// 牌面摘要——回执带 state 回显时给出「阶段 · 轮次 · 下一手」一行
function wwActStateLine(state) {
    if (!state || typeof state !== 'object') {
        return '';
    }
    var phase = (typeof wwPhaseName === 'function') ? wwPhaseName(state.phase) : ovMetaStr(state, 'phase');
    var line = '牌面    ' + ovText(phase) + ' · 第 ' + ovMetaNum(state, 'turn', 0) + ' 轮';
    var next = [];
    if (Array.isArray(state.legalActions)) {
        for (var i = 0; i < state.legalActions.length; i = i + 1) {
            var item = state.legalActions[i];
            if (item && typeof item.action === 'string') {
                next.push(wwActName(item.action));
            }
        }
    }
    line = line + ' ｜ 可做 ' + ((next.length > 0) ? next.join(' / ') : '（只能等）');
    return line;
}

toolDecl('ww-act', {
    icon: '🎭',
    inputLines: function (a) {
        var line = '动作 ' + ovText(wwActName(a.action));
        line = line + ' · 目标 ' + ovText(a.target);
        var len = (typeof a.text === 'string') ? a.text.length : 0;
        if (len > 0) {
            line = line + ' · 正文 ' + len + ' 字符';
        }
        return [line];
    },
    headline: function (a, r) {
        var head = ovText(wwActName(a.action));
        if (typeof a.target === 'string' && a.target.length > 0) {
            head = head + ' → ' + a.target;
        }
        if (r === undefined) {
            return head + ' · 处理中';
        }
        var o = ovJson(r);
        if (!o) {
            return head;
        }
        if (o.accepted !== true) {
            return head;
        }
        var seq = ovMetaNum(o, 'seq', 0);
        return head + ((seq > 0) ? (' · 已受理 #' + seq) : ' · 已受理');
    },
    outputLines: function (r, a, isErr) {
        if (isErr || r === undefined) {
            return null;
        }
        var o = ovJson(r);
        if (!o) {
            return null;
        }
        var out = [];
        var seq = ovMetaNum(o, 'seq', 0);
        out.push('已受理  ' + ((o.accepted === true) ? '是' : '否') + ((seq > 0) ? (' · 序号 #' + seq) : ''));
        var stateLine = wwActStateLine(o.state);
        if (stateLine.length > 0) {
            out.push(stateLine);
        }
        return out;
    }
});
