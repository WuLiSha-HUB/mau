// ═══════════════════════════════════════════
// blocks/text.js —— text 块（persist 类）
//
// 契约：
//   item = { type:'text', ts, msgIndex, round, payload:{ text } }
//   text = Markdown 原文（含图片包裹时先出缩略图组）
//
// 产出：.chat-row.assistant > .chat-bubble > (图片组?) + .md-block[.md-copy] + (.node-actions?)
//   操作条——`msgIndex ≥ 0` 时底部按钮（⟲ 回滚 / ✎ 编辑 / ⧉ 分支）；统一实现在 blocks/nodeactions.js
//   （所有持久块共用；指令走指令总线 `postCommand`，回执走通知面 `warn`）
//
// 来源：chat-view.js chatMdFill（第 714-726 行）+ chatAppendHistoryBlock「text」分支
//       + chatAppendNodeActions（第 389-426 行）——操作条复归（旧版直写 fetch / chatInfo，本版改走总线与通知面）
//
// 丢弃（属主干，不入素材）：
//   · DOM 挂载 / 滚动跟随
//   · 历史收尾（chatHistoryFinish / chatRenderHistory）—— 属主编排
//   · 顶部信息行（前文 N 条 / tokens）—— 属主干状态面
// ═══════════════════════════════════════════

function buildTextBlock(payload, item) {
    // payload.text = Markdown 原文；item = 整条条目（块级 msgIndex 决定是否挂节点操作条）
    var p = payload || {};
    var row = blockRow('text');
    var bubble = el('div', bodyClass('text'));
    row.appendChild(bubble);
    fillMdBlock(bubble, p.text || '');
    appendNodeActions(bubble, item);
    return row;
}

// 节点操作条（⟲ 回滚 / ✎ 编辑 / ⧉ 分支）——统一实现在 blocks/nodeactions.js：
// 本件只调用 `appendNodeActions(bubble, item)`（见 buildTextBlock）。

function fillMdBlock(bubble, content) {
    // assistant 泡内容填充——无附件包裹走原路径（md-block 单块）；有包裹 = 前段/文件组/图片组/后段
    // （包裹可位于任意位置——各段成 MD 块，顺序即原文顺序；fillAttachments 统一入口）
    var filled = fillAttachments(bubble, content, function (box, text) {
        fillMdPart(box, text);
    });
    if (!filled) {
        fillMdPart(bubble, content);
    }
}

function fillMdPart(bubble, text) {
    // MD 块填充——代码块 / 表格挂复制按钮（整块渲染后一次性挂载）
    var md = el('div', 'md-block');
    md.innerHTML = mdToHtml(text);
    mdBindCopy(md);
    bubble.appendChild(md);
    return md;
}
