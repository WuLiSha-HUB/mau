// ═══════════════════════════════════════════
// chat/live.js —— 临时区（契约 §12.5）
//
// 定位：临时区的唯一应用入口。**状态投影**——后端只给两个字符串（type + context），
//   输入面恒为「该 type 的当前整段」（全集）——协议面不做合并、不下发增量。
//   **呈现面两路**：
//     · 挂载件（`stream.js::STREAM_TYPES` 白名单——当前 `thinksse` / `replysse`）：交给
//       **流式呈现机制**（前缀增量 + 打字机 + 跟随 + 段期光标——整套效果的单点承载处）；
//     · 其余件（`toolrun` / `empty` / 非白名单流）：**整体替换**（状态投影原语义——清区重绘）。
//
// 物理位置（2026-11-15 莎定「流式区直接映射到上面、不要双份」）：
//     · `thinksse`（思考流）——**消息流末尾的临时宿主**（`#chatThinkLiveHost`）：思考直接显示在
//       对话内容里对应的位置（与完成态 reason 块同构），底部面板保持空；持久 reason 块到达即摘除
//       （同一段思考只出现一份）；
//     · 其余 type——输入区内、与输入框**同区域互斥**（同一列同位——显隐由 input.js 切内联 display）；
//       不参与对话流、不进会话存档。
// 切换开关：本件每帧把当前 type 标到输入区容器上（`#chatinput` 的 `data-live`）——开关流式页签色
//           与临时区气泡描边同源（chat.css `--ch-live-color`），有内容时描边呼吸高亮。
//
// 语义（A196 · 契约 §12.5）：type ∈ {thinksse, replysse, toolcallsse, toolrun, empty}
//   thinksse / replysse——context = 该流当前全文（文本，直接投给对应渲染件）
//   toolcallsse——context = 工具决策流增量 JSON（name / chars / tail——与思考流同落点：消息流末尾临时宿主）
//   toolrun——context = 未完成工具卡数组 JSON（逐卡复用持久区工具卡渲染件）
//   empty——链路正常、内容为空：不产元素（面板无内容即零高，不占位）
// ═══════════════════════════════════════════

/// 临时区容器——输入区切换面板
function liveContainer() {
    return document.getElementById('chatLivePanel');
}

/// 已落块思考全文（前端防御）——最后一次落成持久 reason 块的文本；
/// 迟到 / 同批回放的 live.thinksse 若被它覆盖则不重建临时块（防同一段思考在屏上两处）。
/// 新一轮 user 块 / 全量重绘时清零（persist.js 调用 thinkSealedMark）。
var thinkSealedText = '';

/// 记录已落块文本（persist.js 在 reason 块挂载后调用）
function thinkSealedMark(text) {
    thinkSealedText = (typeof text === 'string') ? text : '';
}

/// 覆盖判定——ctx 是已落块文本的前缀（含全等）即视为同一段
function thinkSealedCovered(ctx) {
    if (!thinkSealedText || !ctx) {
        return false;
    }
    return ctx.length <= thinkSealedText.length && thinkSealedText.slice(0, ctx.length) === ctx;
}

/// 思考流临时宿主——消息流末尾（#chatMsgs 内）；固定 id 便于自愈：
/// persist 全量重绘会连它一起清掉，下次应用按 id 找不到即重建（不缓存引用）
function thinkLiveHost() {
    var msgs = document.getElementById('chatMsgs');
    if (!msgs) {
        return null;
    }
    var host = document.getElementById('chatThinkLiveHost');
    if (!host) {
        host = el('div', 'chat-think-live');
        host.id = 'chatThinkLiveHost';
        msgs.appendChild(host);
    }
    return host;
}

/// 思考临时块摘除——持久 reason 块到达 / 断线 / empty 时调用；
/// 只在当前流式段是 thinksse 时停泵（他件段不被误停）
function thinkLiveClear() {
    if (streamState.type === 'thinksse') {
        streamReset();
    }
    var host = document.getElementById('chatThinkLiveHost');
    if (host && host.parentNode) {
        host.parentNode.removeChild(host);
    }
}

/// 思考临时块保持末尾——持久块追加后调用（临时块语义 =「本轮最新内容」，永远排在已落块之后）
function thinkLiveRaise() {
    var host = document.getElementById('chatThinkLiveHost');
    var msgs = document.getElementById('chatMsgs');
    if (host && msgs && host.parentNode === msgs) {
        msgs.appendChild(host);
    }
}

/// 工具决策流临时宿主——消息流末尾（#chatMsgs 内）；固定 id 便于自愈（同 chatThinkLiveHost）
function toolcallsLiveHost() {
    var msgs = document.getElementById('chatMsgs');
    if (!msgs) {
        return null;
    }
    var host = document.getElementById('chatToolcallsLiveHost');
    if (!host) {
        host = el('div', 'chat-toolcalls-live');
        host.id = 'chatToolcallsLiveHost';
        msgs.appendChild(host);
    }
    return host;
}

/// 工具决策流临时块摘除——离开 toolcallsse（换他件 / empty / 断线）时调用
function toolcallsLiveClear() {
    var host = document.getElementById('chatToolcallsLiveHost');
    if (host && host.parentNode) {
        host.parentNode.removeChild(host);
    }
}

/// 工具决策流临时块保持末尾——持久块追加后调用（语义同 thinkLiveRaise）
function toolcallsLiveRaise() {
    var host = document.getElementById('chatToolcallsLiveHost');
    var msgs = document.getElementById('chatMsgs');
    if (host && msgs && host.parentNode === msgs) {
        msgs.appendChild(host);
    }
}

/// 流式态标记——把当前 live type 写到输入区容器上（`#chatinput` 的 `data-live`）：
/// 色映射归 chat.css 单一色源 `--ch-live-color`——切换开关流式页签 / 滑块与临时区气泡描边共用，本件不碰色值
function liveMarkType(type) {
    var box = document.getElementById('chatinput');
    if (box) {
        box.setAttribute('data-live', type);
    }
}

/// 临时段入口——挂载件走流式呈现机制（stream.js），其余走整体替换；**功能隔离**：单段异常不中断其他
function liveApply(seg) {
    var type = seg ? (seg.type || 'empty') : 'empty';
    var ctx = seg ? ((seg.context === undefined || seg.context === null) ? '' : String(seg.context)) : '';
    // 离开工具决策流（换他件 / empty / 迟到回放）——消息流内临时块摘除（与 thinksse 的持久块驱动摘除不同，
    // toolcallsse 的收口点是 live 段换型：toolrun / empty / 其它）
    if (type !== 'toolcallsse') {
        toolcallsLiveClear();
    }
    // 已落块的思考段（迟到 / 同批回放帧）——主消息流与替代视图都不重建临时块（同一段思考只留一份）
    // 2026-11-15 v7：守卫必须在 vmAltLiveApply 之前——否则迟到帧先复活替代视图的实时段，等 empty 到达又消失
    if (type === 'thinksse' && thinkSealedCovered(ctx)) {
        var sealedPanel = liveContainer();
        if (sealedPanel) {
            sealedPanel.textContent = '';
        }
        liveMarkType(type);
        return;
    }
    liveMarkType(type);
    // 替代视图实时尾块（2026-11-15 v3 用户要求）——视图正用时也实时渲染（只更新末尾块，不重建整屏）
    if (typeof vmAltLiveApply === 'function') {
        vmAltLiveApply(type, ctx);
    }
    // 流式工具计时锚清零（A263）——离开 toolrun 面（空 / 其它类型）即让下一轮同名同序工具重新起算
    if (type !== 'toolrun' && typeof toolRunForgetAll === 'function') {
        toolRunForgetAll();
    }

    // ① 思考流——直接映射到消息流内（底部面板保持空：同一段思考绝不两处出现）
    if (type === 'thinksse') {
        var panel = liveContainer();
        if (panel) {
            panel.textContent = '';
        }
        // 新段开始：上一段的落块标记退场
        thinkSealedText = '';
        var host = thinkLiveHost();
        if (host && streamWanted(type)) {
            try {
                streamApply(host, type, ctx, document.getElementById('chatMsgs'));
            } catch (e) {
                streamReset();
                host.textContent = '';
                host.appendChild(buildRenderErrorBlock({ type: type, payload: { text: ctx } }, e));
            }
        }
        return;
    }

    // ② 离开思考流——未吐完的尾巴立即铺满（临时块保留到持久块替换，不留半句），再停泵让位
    if (streamState.type === 'thinksse') {
        if (typeof streamFlush === 'function') {
            streamFlush();
        }
        streamReset();
    }

    // ②b 工具决策流——直接映射到消息流内（临时宿主 #chatToolcallsLiveHost）；整段替换（无打字机——
    //     context 是「尾巴窗口」，前缀随窗口滑动漂移，不适用 stream.js 的前缀增量）
    if (type === 'toolcallsse') {
        var tcPanel = liveContainer();
        if (tcPanel) {
            tcPanel.textContent = '';
        }
        var tcHost = toolcallsLiveHost();
        if (tcHost) {
            tcHost.textContent = '';
            try {
                liveRender(type, ctx, tcHost);
            } catch (e) {
                tcHost.appendChild(buildRenderErrorBlock({ type: type, payload: { text: ctx } }, e));
            }
        }
        return;
    }

    var box = liveContainer();
    if (!box) {
        return;
    }
    if (streamWanted(type)) {
        try {
            streamApply(box, type, ctx);
        } catch (e) {
            streamReset();
            box.textContent = '';
            box.appendChild(buildRenderErrorBlock({ type: type, payload: { text: ctx } }, e));
        }
        return;
    }
    streamReset();
    box.textContent = '';
    if (type === 'empty') {
        // 思考临时块兜底收口——正常情况下持久 reason 块到达时已摘除；无块落下的异常路径在此收干净
        thinkLiveClear();
        return;
    }
    try {
        liveRender(type, ctx, box);
    } catch (e) {
        box.appendChild(buildRenderErrorBlock({ type: type, payload: { text: ctx } }, e));
    }
}

/// 渲染分发——按 type 把 context 投给对应结构（toolrun 为数组：逐卡复用持久区工具卡渲染件）
function liveRender(type, ctx, box) {
    if (type === 'toolrun') {
        // 后端保证合法 JSON 数组（空数组 = 无在途工具，阵列零卡）；解析异常由 liveApply 兜底
        var cards = JSON.parse(ctx.length > 0 ? ctx : '[]');
        for (var i = 0; i < cards.length; i++) {
            box.appendChild(buildToolBlock(cards[i], null, 'toolrun'));
        }
        return;
    }
    var fn = LIVE_RENDERERS[type];
    if (typeof fn !== 'function') {
        box.appendChild(buildUnknownBlock({ type: type, payload: { text: ctx } }));
        return;
    }
    box.appendChild(fn({ text: ctx }));
}

/// 断线收尾（A206）——SSE 断开时把临时区收干净：停打字机 + 清面板 + 摘流式态标记；
/// 思考临时块（消息流内）同批摘除——半句残影与进行中光标都不留到重连。
/// 持久区不受影响（重连后全量首帧重建），故此处只动临时面。
function chatLiveAbort() {
    streamReset();
    thinkLiveClear();
    toolcallsLiveClear();
    var box = liveContainer();
    if (box) {
        box.textContent = '';
    }
    liveMarkType('empty');
}
