// ═══════════════════════════════════════════
// lib/images.js —— 对话图片附件（包裹解析 + 缩略图组）
// 来源：chat-view.js 第 496-644 行（A65 对话图片附件）· 规格 design-ch4-chat-images.md §四/§六
// 契约：包裹格式（严格门：段头 + ≥1 条目 + 段尾齐备，包裹内部无杂行；不成立 = 整段按普通文本）
//   包裹识别**优先于代码围栏**——围栏内的上述三行照样命中出图，紧邻的围栏行一并吞掉（2026-11-06 莎裁：图片渲染高优先级）
//   [image-open]
//   图片<前文条数>-<批内序号>：<路径>
//   [image-end]
//   <正文>
// 取舍：保留整节（解析 + 路径→URL 四态 + 缩略图）——去掉 chat 前缀；取图端点路径为宿主契约，保留
// ═══════════════════════════════════════════

var IMG_OPEN = '[image-open]';
var IMG_END = '[image-end]';
var IMG_ITEM = /^图片(\d+)-(\d+)：(.+)$/;

function imgSplit(text) {
    // 包裹解析——包裹可位于文本**任意位置**（行粒度；2026-10-06 放宽——原「必须首行」退役）
    //   命中   → { items:[{ref,path}], before, after }（包裹前 / 后文本，各去首尾空行）
    //   不成立 → { items:[], before:原文, after:'' }（整段按普通文本）
    // 严格门保留：段头 + ≥1 条目 + 段尾**齐备**且包裹内部无杂行（空行 / 非条目行 → 此候选不成立，
    // 继续向后找下一处段头；全部候选不成立才整段按普通文本）
    var raw = (text === undefined || text === null) ? '' : String(text);
    var lines = raw.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n');
    // 🔴 图片渲染优先级最高（2026-11-06 莎裁）——三行齐备即命中，**不受代码围栏限制**：
    //   包裹被 ``` 包住时照样出图；围栏行只在这时吞掉（否则残留孤围栏各开空 code 块、后段正文被吞）
    //   围栏状态预扫——inCodeAt[i] = 第 i 行之前是否处于代码围栏内（只用于吞并判定，不参与命中判定）
    var inCodeAt = [];
    var inCode = false;
    for (var f = 0; f < lines.length; f = f + 1) {
        inCodeAt.push(inCode);
        if (lines[f].trim().indexOf('```') === 0) { inCode = !inCode; }
    }
    for (var s = 0; s < lines.length; s = s + 1) {
        if (lines[s].trim() !== IMG_OPEN) { continue; }
        var items = [];
        var i = s + 1;
        var broken = false;
        while (i < lines.length) {
            var t = lines[i].trim();
            if (t === IMG_END) { break; }
            if (t === '') { broken = true; break; }
            var m = IMG_ITEM.exec(t);
            if (!m) { broken = true; break; }
            items.push({ ref: m[1] + '-' + m[2], path: m[3].trim() });
            i = i + 1;
        }
        if (broken || items.length === 0 || i >= lines.length) { continue; }
        // 围栏行吞并——仅当包裹被代码围栏包住时才吞紧邻的那对围栏行；
        // 包裹在围栏外时，相邻的 ``` 属于真正的代码块，必须原样保留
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

function imgTrimBlank(text) {
    // 首尾空行剥离——包裹前后段的标准化（内部空行保留）
    return String(text).replace(/^\s*\n+/, '').replace(/\n+\s*$/, '').replace(/^\s+$/, '');
}

function imgName(path) {
    // 路径末段——文件名（本地路径与 http(s) URL 通用；查询串剥离）
    var parts = String(path === undefined || path === null ? '' : path).split(/[\\/]/);
    var name = parts.length > 0 ? parts[parts.length - 1] : '';
    if (name.indexOf('?') >= 0) { name = name.split('?')[0]; }
    return name;
}

function imgIsAbsolutePath(path) {
    // 本地绝对路径判定——UNC `\\host\share` / 正斜杠根 `/x` / 盘符 `C:\` 或 `C:/`
    var raw = String(path === undefined || path === null ? '' : path);
    if (raw.length === 0) { return false; }
    if (raw.indexOf('\\\\') === 0) { return true; }
    if (raw.indexOf('/') === 0) { return true; }
    return /^[a-zA-Z]:[\\/]/.test(raw);
}

function imgIsRootAddress(path) {
    // 受控根寻址判定——首个冒号在首个分隔符之前（Windows 盘符 C:\ 不算）；与宿主 RootPathResolver.IsRootAddress 同判据（A257 收口锁定——JS 不能引用程序集，判据须手工同步）
    var raw = String(path === undefined || path === null ? '' : path);
    var colon = raw.indexOf(':');
    if (colon <= 0) { return false; }
    var slash = raw.indexOf('/');
    var back = raw.indexOf('\\');
    var sep = -1;
    if (slash >= 0 && back >= 0) { sep = slash < back ? slash : back; }
    else if (slash >= 0) { sep = slash; }
    else { sep = back; }
    if (sep >= 0 && sep < colon) { return false; }
    if (colon === 1 && sep === 2) { return false; }
    return true;
}

function imgRootUrl(path) {
    // 受控根 URL 段——分隔符统一为 /；首段（含根 id 与冒号）原样，其余逐段编码（保 / 不被转义）
    var raw = String(path === undefined || path === null ? '' : path).trim().replace(/\\/g, '/');
    var parts = raw.split('/');
    var out = [];
    for (var i = 0; i < parts.length; i++) {
        if (i === 0) { out.push(parts[i]); } else { out.push(encodeURIComponent(parts[i])); }
    }
    return out.join('/');
}

function imgUrl(path) {
    // 路径 → 可渲染 URL（单一出口）——四态：
    // ① http(s) 直通；② 受控根寻址 `<rootId>:<rel>` 整串进端点；③ 本地绝对路径整串进端点
    //   （宿主按受控根前缀匹配，不在根内则回落缓存目录文件名）；④ 裸文件名进缓存目录分支
    var raw = String(path === undefined || path === null ? '' : path).trim();
    if (raw.length === 0) { return ''; }
    if (raw.indexOf('http://') === 0 || raw.indexOf('https://') === 0) { return raw; }
    if (imgIsRootAddress(raw) || imgIsAbsolutePath(raw)) {
        return '/api/v1/cache-image/' + imgRootUrl(raw);
    }
    var name = imgName(raw);
    if (name === '') { return ''; }
    return '/api/v1/cache-image/' + encodeURIComponent(name);
}

function imgThumb(item) {
    // 缩略图——角标（包裹条目）/ 文件名（工具输入） + 点击开浮层大图（A459 全页收集 · ← → 切换 · 定位）
    //   （2026-11-20 用户要求：原「点击新标签开原图」退役）；取图失败原位回落原始路径文本
    var label = item.ref ? ('图片' + item.ref) : imgName(item.path);
    var fig = el('figure', 'chat-img');
    // A459——原始路径随节点携带：浮层「定位」要用原件（href 是编码后的取图 URL，裸文件名分支已丢原路径）
    fig.setAttribute('data-path', item.path || '');
    var url = imgUrl(item.path);
    var a = el('a');
    a.href = url;   // 保留真实地址——右键「复制链接」/ 中键新标签仍可用
    a.rel = 'noopener';
    a.title = (label ? (label + '：') : '') + '点击预览';
    a.addEventListener('click', function (ev) {
        // 普通左键 → 页内浮层；修饰键 / 中键保留浏览器原语义（新标签 / 下载）
        if (ev.button !== 0 || ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey) {
            return;
        }
        ev.preventDefault();
        ev.stopPropagation();   // 不冒泡到块点击——避免同时浮出节点操作条
        imgPreviewOpenFrom(fig);
    });
    var img = el('img');
    img.src = url;
    img.alt = item.ref ? ('图片' + item.ref) : '输入图片';
    img.addEventListener('error', function () {
        fig.className = 'chat-img missing';
        fig.textContent = (label ? (label + '：') : '') + item.path + '（取图失败）';
    });
    a.appendChild(img);
    fig.appendChild(a);
    if (label) {
        fig.appendChild(elText('figcaption', '', label));
    }
    return fig;
}

function imageGroup(items) {
    // 缩略图组——包裹命中时的图片块（各泡共用）
    var wrap = el('div', 'chat-imgs');
    for (var i = 0; i < items.length; i++) {
        wrap.appendChild(imgThumb(items[i]));
    }
    return wrap;
}

function imageGroupFromPaths(paths) {
    // 工具输入图片组——路径列表 → 缩略图组（无编号：非包裹条目，标题走文件名）
    var items = [];
    for (var i = 0; i < paths.length; i++) { items.push({ ref: '', path: paths[i] }); }
    return imageGroup(items);
}

// ═══════════════════════════════════════════
// 图片查看器（imgPreview · A459 升级）——全页收集 · ← → 切换 · 定位到文件管理器
//   入口：点击 `.chat-imgs .chat-img`（气泡内已发出的图；待发图片条 #chatImages 不在 .chat-imgs 内）
//   收集：打开时刻遍历 DOM 全部 `.chat-imgs .chat-img`（对话页无虚拟滚动——DOM 即全集），按文档序成列表
//   定位：节点 data-path 原件 → POST /api/v1/paths/reveal（服务端重校验：根归属 + 存在性）
//   关闭：点遮罩空白 / × / Esc；点大图不关（便于细看）
//   边界：不做路径解析（imgUrl 单点出口）、不做可达判定（服务端单点）
// ═══════════════════════════════════════════

var imgBoxEl = null;        // 单例浮层（懒创建；hidden 复用，不每次点图重建 DOM）
var imgPreviewItems = [];   // 全页收集的图片条目（打开时遍历 .chat-imgs .chat-img）
var imgPreviewIndex = 0;    // 当前项下标
var imgPreviewToastTimer = 0;

// 全页收集——已渲染的气泡图片组（文档序）；取图失败（无 img）的条目不进列表
function imgPreviewCollect() {
    var out = [];
    var figs = document.querySelectorAll('.chat-imgs .chat-img');
    for (var i = 0; i < figs.length; i = i + 1) {
        var img = figs[i].querySelector('img');
        if (!img) { continue; }
        var src = img.getAttribute('src') || '';
        if (src === '') { continue; }
        var cap = figs[i].querySelector('figcaption');
        out.push({
            el: figs[i],
            src: src,
            path: figs[i].getAttribute('data-path') || '',
            label: cap ? cap.textContent : ''
        });
    }
    return out;
}

function imgPreviewRoot() {
    // 浮层单例——首次打开时创建并挂 body；Esc / 点遮罩空白 / 点 × 关闭
    if (imgBoxEl) { return imgBoxEl; }
    var box = el('div', 'chat-imgbox');
    box.hidden = true;
    box.setAttribute('role', 'dialog');
    box.setAttribute('aria-label', '图片预览');

    var stage = el('div', 'chat-imgbox-stage');
    var prev = elText('button', 'chat-imgbox-nav prev', '‹');
    prev.type = 'button';
    prev.title = '上一张（←）';
    prev.addEventListener('click', function (ev) { ev.stopPropagation(); imgPreviewStep(-1); });
    stage.appendChild(prev);
    var img = el('img', 'chat-imgbox-img');
    img.alt = '图片预览';
    img.addEventListener('error', function () {
        // 取图失败必须可见（与缩略图同判据：error 出声，不伪装成空白大图）
        if (box.hidden) { return; }
        var errEl = box.querySelector('.chat-imgbox-err');
        if (errEl) { errEl.textContent = '取图失败——路径可能已失效或不在受控根内'; }
    });
    stage.appendChild(img);
    var next = elText('button', 'chat-imgbox-nav next', '›');
    next.type = 'button';
    next.title = '下一张（→）';
    next.addEventListener('click', function (ev) { ev.stopPropagation(); imgPreviewStep(1); });
    stage.appendChild(next);
    box.appendChild(stage);

    var bar = el('div', 'chat-imgbox-bar');
    var count = el('span', 'chat-imgbox-count');
    var name = el('span', 'chat-imgbox-name');
    var err = el('span', 'chat-imgbox-err');
    var reveal = elText('button', 'chat-imgbox-reveal', '定位');
    reveal.type = 'button';
    reveal.title = '在文件管理器中定位';
    reveal.addEventListener('click', function (ev) { ev.stopPropagation(); imgPreviewReveal(); });
    var close = elText('button', 'chat-imgbox-close', '×');
    close.type = 'button';
    close.title = '关闭（Esc）';
    close.setAttribute('aria-label', '关闭');
    bar.appendChild(count);
    bar.appendChild(name);
    bar.appendChild(err);
    bar.appendChild(reveal);
    bar.appendChild(close);
    box.appendChild(bar);

    box.addEventListener('click', function (ev) {
        if (ev.target === box) { imgPreviewClose(); }   // 只认遮罩空白处——点大图 / 点底条不关
    });
    close.addEventListener('click', function (ev) {
        ev.stopPropagation();
        imgPreviewClose();
    });
    document.addEventListener('keydown', function (ev) {
        if (box.hidden) { return; }
        if (ev.key === 'Escape') { imgPreviewClose(); return; }
        if (ev.key === 'ArrowLeft') { imgPreviewStep(-1); return; }
        if (ev.key === 'ArrowRight') { imgPreviewStep(1); }
    });
    document.body.appendChild(box);
    imgBoxEl = box;
    return box;
}

// 渲染当前项——图 / 计数 / 标签 / 定位可用性（无原件路径则按钮禁显）
function imgPreviewRender() {
    var box = imgPreviewRoot();
    var it = imgPreviewItems[imgPreviewIndex];
    if (!it) { imgPreviewClose(); return; }
    var img = box.querySelector('.chat-imgbox-img');
    img.src = it.src;
    img.alt = (it.label ? (it.label + '：') : '') + '图片预览';
    box.querySelector('.chat-imgbox-name').textContent = it.label || imgName(it.src);
    box.querySelector('.chat-imgbox-err').textContent = '';   // 上一张的失败提示不复用
    var multi = imgPreviewItems.length > 1;
    box.querySelector('.chat-imgbox-count').textContent = multi ? ((imgPreviewIndex + 1) + ' / ' + imgPreviewItems.length) : '';
    var prev = box.querySelector('.chat-imgbox-nav.prev');
    var next = box.querySelector('.chat-imgbox-nav.next');
    if (prev) { prev.style.display = multi ? '' : 'none'; }
    if (next) { next.style.display = multi ? '' : 'none'; }
    var reveal = box.querySelector('.chat-imgbox-reveal');
    if (it.path) {
        reveal.removeAttribute('disabled');
        reveal.setAttribute('data-path', it.path);
    } else {
        reveal.setAttribute('disabled', 'disabled');
        reveal.removeAttribute('data-path');
    }
    box.hidden = false;
    document.body.classList.add('chat-imgbox-open');
}

// 打开——从被点节点定位（收集后按节点引用找下标，不靠选择器重查）
function imgPreviewOpenFrom(fig) {
    imgPreviewItems = imgPreviewCollect();
    imgPreviewIndex = 0;
    for (var i = 0; i < imgPreviewItems.length; i = i + 1) {
        if (imgPreviewItems[i].el === fig) { imgPreviewIndex = i; break; }
    }
    imgPreviewRender();
}

// 切换——首尾循环
function imgPreviewStep(delta) {
    if (imgPreviewItems.length === 0) { return; }
    imgPreviewIndex = (imgPreviewIndex + delta + imgPreviewItems.length) % imgPreviewItems.length;
    imgPreviewRender();
}

function imgPreviewClose() {
    // 关闭预览——复位显隐与 body 滚动锁
    if (!imgBoxEl) { return; }
    imgBoxEl.hidden = true;
    document.body.classList.remove('chat-imgbox-open');
}

// 定位——原始路径交 POST /api/v1/paths/reveal（服务端重校验根归属与存在性）
function imgPreviewReveal() {
    var it = imgPreviewItems[imgPreviewIndex];
    if (!it || !it.path) { imgPreviewToast('这条图片没有原始路径'); return; }
    fetch('/api/v1/paths/reveal', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: it.path })
    }).then(function (r) {
        return r.json().then(function (d) {
            return { status: r.status, ok: (d && d.ok), code: (d && d.code) };
        });
    }).then(function (x) {
        if (x.status === 200 && x.ok) { return; }
        if (x.status === 501) { imgPreviewToast('当前服务端无桌面——无法定位'); return; }
        if (x.status === 403) { imgPreviewToast('路径不在受控根内，已拒绝定位'); return; }
        if (x.status === 404) { imgPreviewToast('文件已不存在（可能已被移动或删除）'); return; }
        imgPreviewToast('定位失败：' + (x.code || x.status));
    }).catch(function () {
        imgPreviewToast('定位请求失败——宿主可能未运行');
    });
}

// 轻量提示——底条 err 行（2 秒自动清除）
function imgPreviewToast(text) {
    if (!imgBoxEl) { return; }
    var errEl = imgBoxEl.querySelector('.chat-imgbox-err');
    if (!errEl) { return; }
    errEl.textContent = text;
    if (imgPreviewToastTimer) { clearTimeout(imgPreviewToastTimer); }
    imgPreviewToastTimer = setTimeout(function () { errEl.textContent = ''; }, 2000);
}
