// ═══════════════════════════════════════════
// chat/state/info.js —— 顶栏信息位投影（A194 自 state.js 迁出）
//
// 输入：state 段 `tokens`（`context` 前文长度 · `sessionPrompt` 会话输入总量 · `sessionCacheHit` 会话缓存命中量 ·
//       `sessionRate` 会话命中率 · `lastRate` 上次调用命中率）
//       `meta`（`contextChars` 前文字符数）
// 输出：#chatInfo——「前文 X.XX （Y.YYK字符）| 缓存X.XX/Y.YYK（ZZ.ZZ%）[上次调用命中率ZZ.ZZ%]」（经信息位单点 `chatInfoSet`）
// 判据：只读自己声明的字段、只写自己的输出面（对应 `state/registry.js::STATE_DECL` 的 `info` 行）
// 归位（A179）：告警 / 提示不走此处（→ 通知面 `chatPetSay` 桌宠气泡）——本条信息位是 state 段专属
// 格式化（A201）：统计数字一律走 `fmtCount`（两位小数 + K/M 进位）
// 结构改版（2026-12-31）：去「token」与「N 条」· 去 Hit/Miss/Down· 缓存行 = 左输入总量 / 右缓存命中量（括号内为会话命中率）
//   + 方括号给上次调用命中率（`tokens.lastRate`）
// ═══════════════════════════════════════════

/// 头部信息位——前文长度、前文字符数、会话级（全局）token 消耗与命中率
/// 富文本分片（2026-10-06）：数值包 `.ci-num`（随正文高亮色）· 命中率包 `.ci-rate`（淡紫）；
///   小数分片（2026-10-06 · 莎定）：整数与小数独立渲染——小数（含小数点）包 `.num-frac`（同文字灰 + 小 1px，
///   含百分比小数；单位 K/M 与 % 留在整数侧）
///   片段 = 固定字面量 + `fmtCount` 数值（无用户文本）——组装侧无需转义
/// @param {object} st state 段整段（分发器传入；只读 tokens / meta）
function stateRenderInfo(st) {
    var t = st.tokens || {};
    var m = st.meta || {};
    var num = function (v) {
        return '<span class="ci-num">' + fmtNumHtml(fmtCount(v)) + '</span>';
    };
    var pct = function (rate) {
        return fmtNumHtml(((Number(rate) || 0) * 100).toFixed(2) + '%');
    };
    var html = '前文 ' + num(t.context)
        + ' （' + num(m.contextChars) + '字符）'
        + '| 缓存' + num(t.sessionPrompt) + '/' + num(t.sessionCacheHit)
        + '（<span class="ci-rate">' + pct(t.sessionRate) + '</span>）'
        + '[上次调用命中率<span class="ci-rate">' + pct(t.lastRate) + '</span>]';
    if (typeof chatInfoSet === 'function') {
        chatInfoSet(html);
    }
}
