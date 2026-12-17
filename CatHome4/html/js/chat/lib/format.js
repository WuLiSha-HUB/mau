// ═══════════════════════════════════════════
// lib/format.js —— 数字与时长格式化（A469 起含时刻格式化）
// 来源：chat-view.js chatFmtCount（第 6-12 行）· chatFmtMs（第 428-445 行）
// 取舍：原样保留（纯函数，无耦合）——去掉 chat 前缀
// ═══════════════════════════════════════════

// 计数格式化 fmtCount / 数字分片 fmtNumHtml——已迁 js/ui-common.js（A225b：两页共用，主面板猫卡复用）

// 数字分片 fmtNumHtml——已迁 js/ui-common.js（A225b）

// 时长格式化——毫秒 → 可读（<60s → x.xs；≥60s → xm x.xs；≥3600s → xh xm x.xs——hour 最高单位不再进位）
function fmtMs(ms) {
    var s = (ms || 0) / 1000;
    if (s >= 3600) {
        var hours = Math.floor(s / 3600);
        var rest = s - hours * 3600;
        var mins = Math.floor(rest / 60);
        var secs = rest - mins * 60;
        return hours + 'h' + mins + 'm' + secs.toFixed(1) + 's';
    }
    if (s >= 60) {
        var mins2 = Math.floor(s / 60);
        var secs2 = s - mins2 * 60;
        return mins2 + 'm' + secs2.toFixed(1) + 's';
    }
    return s.toFixed(1) + 's';
}

// 两位补零——时刻格式化共用
function fmtTimePad(n) {
    if (n < 10) {
        return '0' + n;
    }
    return String(n);
}

// 短时刻——本地时区 MM-DD HH:mm（完整时刻挂 title）；≤0 返回空串（调用方据此不渲染时间节点）
// 口径照 group.js::gShortTime（A469 统一；月日扩展——时刻带上日期）
function fmtShortTime(unixMs) {
    var ms = Number(unixMs) || 0;
    if (ms <= 0) {
        return '';
    }
    var d = new Date(ms);
    return fmtTimePad(d.getMonth() + 1) + '-' + fmtTimePad(d.getDate())
        + ' ' + fmtTimePad(d.getHours()) + ':' + fmtTimePad(d.getMinutes());
}

// 完整时刻——本地时区 yyyy-MM-dd HH:mm:ss；≤0 返回 '-'
// 口径照 group.js::gTimeText（A469 统一）
function fmtTimeText(unixMs) {
    var ms = Number(unixMs) || 0;
    if (ms <= 0) {
        return '-';
    }
    var d = new Date(ms);
    return d.getFullYear() + '-' + fmtTimePad(d.getMonth() + 1) + '-' + fmtTimePad(d.getDate())
        + ' ' + fmtTimePad(d.getHours()) + ':' + fmtTimePad(d.getMinutes()) + ':' + fmtTimePad(d.getSeconds());
}

// 块时间节点——块头右上角统一时间显示（.msg-time）：item.ts → MM-DD HH:mm，title 挂完整时刻
// ts 缺 / 非正数 → 返回 null（调用方据此不渲染节点）；块头容器需 display:flex（margin-left:auto 靠右）
function blockTimeNode(item) {
    var ms = (item && typeof item.ts === 'number') ? item.ts : 0;
    var shortText = fmtShortTime(ms);
    if (shortText.length === 0) {
        return null;
    }
    var n = el('span', 'msg-time');
    n.textContent = shortText;
    n.title = fmtTimeText(ms);
    return n;
}
