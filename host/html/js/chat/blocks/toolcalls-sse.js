// ═══════════════════════════════════════════
// chat/blocks/toolcalls-sse.js —— toolcallsse（live 类 · 工具决策流 · 消息流内呈现）
//
// 契约（design-ch4-protocol §12.5 live 段扩展）：live 段 = { type:'toolcallsse', context }
//   context = JSON：{"calls":[{"name":"text-write","chars":12345,"tail":"…arguments 尾巴…"}]}
//   后端（host/session/toolcallslive.go）按 tool_call index 聚合 arguments 分片：
//   name 取首帧、chars 为 arguments 累计字符数、tail 为末 N 字符（默认 2000——全量可到数百 KB，只送尾巴）。
//
// 呈现（与 thinksse 同落点：消息流末尾临时宿主 #chatToolcallsLiveHost）：
//   气泡 + 头行「工具决策 · <工具名> · N 字符」+ 参数尾巴正文（等宽、限高滚动）。
//   不走 stream.js 打字机——context 是「尾巴窗口」，前缀会随窗口滑动漂移，不适用前缀增量。
//
// 纯渲染（同 reply-sse）：payload → 行元素一次成型，不持句柄；
//   live.js 对 toolcallsse 走整体替换（每帧重建一次），片段由本件与 toolCallsLiveDigest 承担。
// ═══════════════════════════════════════════

/// toolCallsLiveDigest —— toolcallsse 上下文 JSON → 摘要（块渲染件与替代视图共用）
/// 入参 text = live.context 原文；返回 { names, chars, body }（解析失败按空处理，不抛）
function toolCallsLiveDigest(text) {
    var out = { names: [], chars: 0, body: '' };
    var parsed = null;
    try {
        parsed = JSON.parse((text === undefined || text === null) ? '' : String(text));
    } catch (e) {
        parsed = null;
    }
    var calls = (parsed && parsed.calls instanceof Array) ? parsed.calls : [];
    var parts = [];
    for (var i = 0; i < calls.length; i++) {
        var c = calls[i] || {};
        var name = (typeof c.name === 'string' && c.name.length > 0) ? c.name : '?';
        var tail = (typeof c.tail === 'string') ? c.tail : '';
        var chars = Number(c.chars);
        if (!isFinite(chars) || chars < tail.length) {
            chars = tail.length;
        }
        out.names.push(name);
        out.chars = out.chars + chars;
        var piece = '';
        if (calls.length > 1) {
            piece = piece + '[' + name + ']\n';
        }
        var omitted = chars - tail.length;
        if (omitted > 0) {
            piece = piece + '…（前 ' + omitted + ' 字符省略）\n';
        }
        parts.push(piece + tail);
    }
    out.body = parts.join('\n\n');
    return out;
}

/// live 段入口——toolcallsse：气泡 + 头行（工具决策 · 名 · N 字符）+ 参数尾巴正文
function liveToolCallsSse(payload) {
    var p = payload || {};
    var row = blockRow('toolcallsse');
    var bubble = el('div', bodyClass('toolcallsse'));
    var box = el('div', 'chat-toolcalls');

    var head = el('div', 'tc-head');
    head.appendChild(elText('span', 'tc-label', '工具决策'));
    var stat = elText('span', 'tc-stat', '');
    head.appendChild(stat);
    box.appendChild(head);

    var body = el('div', 'tc-body');
    box.appendChild(body);

    var dig = toolCallsLiveDigest(p.text);
    var headText = '';
    if (dig.names.length > 0) {
        headText = headText + ' · ' + dig.names.join(' / ');
    }
    stat.textContent = headText + ' · ' + dig.chars + ' 字符';
    body.textContent = dig.body;
    if (dig.body.length === 0) {
        body.style.display = 'none';
    }

    bubble.appendChild(box);
    row.appendChild(bubble);
    return row;
}
