// ═══════════════════════════════════════════
// blocks/toolcalls.js —— toolcalls 块（persist 类 · 完成态工具决策块）
//
// 契约：
//   item = { type:'toolcalls', ts, msgIndex:-1, round,
//            payload:{ calls:[{name, chars, tail}] } }
//   · calls = 工具调用列表（与 live 段 toolcallsse 的 context 同形，摘要解析共用 toolCallsLiveDigest）
//   · name = 工具名；chars = arguments 累计字符数；tail = arguments 末段窗口（≤2000 字符）
//
// 产出：.chat-row.assistant.tool[data-type=toolcalls] > .chat-bubble > .chat-toolcalls
//         └ .tc-head（「工具决策」+ 工具名 + N 字符） + .tc-body（参数尾巴正文 · 限高滚动）
//
// 来源：后端 sealToolCallsLive 落盘（离开 tool 态 / 进工具批 / 错误中止 / 暂停 / 续传前）——
//   与 reason 块同口径：live 投影收口成持久块（同一段工具决策不留两份）。
// ═══════════════════════════════════════════

/// 持久工具决策块——气泡 + 头行（工具决策 · 工具名 · N 字符）+ 参数尾巴正文
function buildToolCallsBlock(payload, item) {
    var row = blockRow('toolcalls');
    var bubble = el('div', bodyClass('toolcalls'));
    var box = el('div', 'chat-toolcalls');

    var head = el('div', 'tc-head');
    head.appendChild(elText('span', 'tc-label', '工具决策'));
    var stat = elText('span', 'tc-stat', '');
    head.appendChild(stat);
    box.appendChild(head);

    var body = el('div', 'tc-body');
    box.appendChild(body);

    var dig = toolCallsLiveDigest(JSON.stringify(payload || {}));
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
    // 节点操作条（⟲ 回滚）——独立块按 ts 切点；工具决策面无编辑（NODE_EDIT_KIND 无登记）
    appendNodeActions(bubble, item);
    row.appendChild(bubble);
    return row;
}
