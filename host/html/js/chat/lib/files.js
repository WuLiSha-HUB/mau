// ═══════════════════════════════════════════
// lib/files.js —— 对话文件附件（包裹解析 + 文件条渲染）
// 来源：lib/images.js 同构件（图片包裹 → 文件包裹，2026-11-20 全类型文件附件）
// 契约：
//   [file-open]
//   文件<前文条数>-<批内序号>：<路径>
//   [file-end]
//   <正文>
// 判据：严格门（段头 + ≥1 条目 + 段尾齐备，包裹内部无杂行）与围栏吞并与图片包裹一致——
//       包裹可在消息任意位置；围栏内的段头照样命中并吞掉紧邻围栏行。
// 取文件端点 /api/v1/cache-file/——宿主只服务文件缓存目录裸名（契约在宿主侧）。
// ═══════════════════════════════════════════

var FILE_OPEN = '[file-open]';
var FILE_END = '[file-end]';
var FILE_ITEM = /^文件(\d+)-(\d+)：(.+)$/;

function fileSplit(text) {
    // 包裹解析——与 imgSplit 同构
    //   命中   → { items:[{ref,path}], before, after }（包裹前 / 后文本，各去首尾空行）
    //   不成立 → { items:[], before:原文, after:'' }（整段按普通文本）
    var raw = (text === undefined || text === null) ? '' : String(text);
    var lines = raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n');
    // 围栏状态预扫——只用于吞并判定，不参与命中判定（文件渲染优先，围栏内照样命中）
    var inCodeAt = [];
    var inCode = false;
    for (var f = 0; f < lines.length; f = f + 1) {
        inCodeAt.push(inCode);
        if (lines[f].trim().indexOf('```') === 0) { inCode = !inCode; }
    }
    for (var s = 0; s < lines.length; s = s + 1) {
        if (lines[s].trim() !== FILE_OPEN) { continue; }
        var items = [];
        var i = s + 1;
        var broken = false;
        while (i < lines.length) {
            var t = lines[i].trim();
            if (t === FILE_END) { break; }
            if (t === '') { broken = true; break; }
            var m = FILE_ITEM.exec(t);
            if (!m) { broken = true; break; }
            items.push({ ref: m[1] + '-' + m[2], path: m[3].trim() });
            i = i + 1;
        }
        if (broken || items.length === 0 || i >= lines.length) { continue; }
        var fenced = inCodeAt[s] === true;
        var bEnd = s;
        if (fenced && bEnd > 0 && lines[bEnd - 1].trim().indexOf('```') === 0) { bEnd = bEnd - 1; }
        var aStart = i + 1;
        if (fenced && aStart < lines.length && lines[aStart].trim().indexOf('```') === 0) { aStart = aStart + 1; }
        return {
            items: items,
            before: imgTrimBlank(lines.slice(0, bEnd).join('\n')),
            after: imgTrimBlank(lines.slice(aStart).join('\n'))
        };
    }
    return { items: [], before: raw, after: '' };
}

function fileUrl(path) {
    // 路径 → 取文件 URL（单一出口）——四态同 imgUrl：http(s) 直通 / 受控根寻址 / 本地绝对路径 / 裸名
    var raw = String(path === undefined || path === null ? '' : path).trim();
    if (raw.length === 0) { return ''; }
    if (raw.indexOf('http://') === 0 || raw.indexOf('https://') === 0) { return raw; }
    if (imgIsRootAddress(raw) || imgIsAbsolutePath(raw)) {
        return '/api/v1/cache-file/' + imgRootUrl(raw);
    }
    var name = imgName(raw);
    if (name === '') { return ''; }
    return '/api/v1/cache-file/' + encodeURIComponent(name);
}

function fileCard(item) {
    // 文件条——图标 + 文件名（点击打开 / 下载）+ 编号角标
    var name = imgName(item.path);
    var box = el('span', 'chat-file');
    var a = el('a');
    a.href = fileUrl(item.path);
    a.target = '_blank';
    a.rel = 'noopener';
    a.title = item.path;
    a.textContent = '📄 ' + (name || item.path);
    box.appendChild(a);
    if (item.ref) {
        box.appendChild(elText('span', 'chat-file-ref', item.ref));
    }
    return box;
}

function fileGroup(items) {
    // 文件组——包裹命中时的文件条块（各泡共用）
    var wrap = el('div', 'chat-files');
    for (var i = 0; i < items.length; i++) {
        wrap.appendChild(fileCard(items[i]));
    }
    return wrap;
}

function fillAttachments(bubble, content, fillText) {
    // 附件渲染统一入口（user / assistant 泡共用）——顺序即原文顺序：
    //   图片包裹前段（可能含文件包裹）→ 图片组 → 图片包裹后段（可能含文件包裹）
    //   无图片包裹时：文件包裹前段 → 文件组 → 文件包裹后段
    // 返回 false = 无任何附件（调用方走各自的原路径，零回归）。
    function pushFileSplit(part) {
        var rf = fileSplit(part);
        if (rf.items.length === 0) {
            if (part) { fillText(bubble, part); }
            return;
        }
        if (rf.before) { fillText(bubble, rf.before); }
        bubble.appendChild(fileGroup(rf.items));
        if (rf.after) { fillText(bubble, rf.after); }
    }
    var ri = imgSplit(content);
    if (ri.items.length === 0) {
        var only = fileSplit(content);
        if (only.items.length === 0) { return false; }
        pushFileSplit(content);
        return true;
    }
    pushFileSplit(ri.before);
    bubble.appendChild(imageGroup(ri.items));
    pushFileSplit(ri.after);
    return true;
}
