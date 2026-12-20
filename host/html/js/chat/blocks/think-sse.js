// ═══════════════════════════════════════════
// chat/blocks/think-sse.js —— thinksse（live 类 · 思考流 · 消息流内呈现）
//
// 契约（design-ch4-protocol §12.5）：live 段 = { type:'thinksse', context }（A196 状态投影）
//   context = 该流当前整段全文——后端给全集，前端整段替换。
//
// 呈现（2026-11-15 莎定「流式区直接映射到上面、不要双份」）：思考流不再进底部临时面板，
//   改在**消息流末尾**的临时宿主内成形——与完成态 reason 块同构（气泡 + Think 头行 + 正文），
//   差别只在统计位写「思考中…」（无字符 / 用时）与正文由打字机逐帧写入。
//   持久 reason 块到达即由 persist.js 摘除本临时块（同一段思考在屏上只出现一份）。
// 🔴 写入点约定（stream.js 白名单挂载件）：带 `data-stream-write` 的容器即打字机写入点——
//   其首个文本节点由 stream.js 承载（空文本亦建出，走步逐帧写 node.data）；
//   进行中光标由 stream.js 挂 `.streaming`（CSS `.chat-think .ct-body.streaming::after` 单点出 ▌）。
// ═══════════════════════════════════════════

/// live 段入口——thinksse：气泡 + Think 头行 + 正文写入点（registry.js 的 LIVE_RENDERERS 消费）
function liveThinkSse(payload) {
    var p = payload || {};
    var row = blockRow('thinksse');
    var bubble = el('div', bodyClass('thinksse'));
    var box = el('div', 'chat-think stream');

    var head = el('div', 'ct-head');
    head.appendChild(elText('span', 'ct-label', 'Think'));
    head.appendChild(elText('span', 'ct-stat', '思考中…'));
    box.appendChild(head);

    var body = el('div', 'ct-body');
    body.setAttribute('data-stream-write', '1');
    var text = (p.text === undefined || p.text === null) ? '' : String(p.text);
    body.appendChild(document.createTextNode(text));
    box.appendChild(body);

    bubble.appendChild(box);
    row.appendChild(bubble);
    return row;
}
