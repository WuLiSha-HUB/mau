// ═══════════════════════════════════════════
// lib/lightbox.js —— 对话图片查看器（A459）
// 定位：气泡内图片组的浮层大图——全页收集 · ← → 切换 · 定位到文件管理器（复用 paths.js）
// 契约：
//   入口 = 点击 `.chat-imgs .chat-img`（气泡内已发出的图；待发图片条 #chatImages 不在 .chat-imgs 内，不触发）
//   收集 = 打开时刻遍历 DOM 全部 `.chat-imgs .chat-img`（对话页无虚拟滚动——DOM 即全集），按文档序成列表
//   定位 = 节点 data-path 原件 → pathReveal（服务端重校验：根归属 + 存在性）
//   关闭 = 点遮罩 / 关闭钮 / Esc
// 边界：不做路径解析（imgUrl 单点出口）、不做可达判定（内核 + reveal 端点单点）
// ═══════════════════════════════════════════

var LB_ID = 'imgLightbox';
var lbItems = [];
var lbIndex = 0;

/// 全页收集——已渲染的气泡图片组（文档序）；取图失败（无 img）的条目不进列表
function lbCollect() {
    var out = [];
    var figs = document.querySelectorAll('.chat-imgs .chat-img');
    for (var i = 0; i < figs.length; i = i + 1) {
        var img = figs[i].querySelector('img');
        if (!img) {
            continue;
        }
        var src = img.getAttribute('src') || '';
        if (src === '') {
            continue;
        }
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

/// 浮层根——懒建单例（内部按钮只绑一次）
function lbRoot() {
    var box = document.getElementById(LB_ID);
    if (box) {
        return box;
    }
    box = el('div', 'imgbox');
    box.id = LB_ID;

    var stage = el('div', 'imgbox-stage');
    var img = el('img', 'imgbox-img');
    img.alt = '图片大图';
    stage.appendChild(img);

    var prev = elText('button', 'imgbox-nav prev', '‹');
    prev.type = 'button';
    prev.title = '上一张（←）';
    prev.addEventListener('click', function () { lbStep(-1); });
    stage.appendChild(prev);

    var next = elText('button', 'imgbox-nav next', '›');
    next.type = 'button';
    next.title = '下一张（→）';
    next.addEventListener('click', function () { lbStep(1); });
    stage.appendChild(next);

    box.appendChild(stage);

    var close = elText('button', 'imgbox-close', '×');
    close.type = 'button';
    close.title = '关闭（Esc）';
    close.addEventListener('click', function () { lbClose(); });
    box.appendChild(close);

    var bar = el('div', 'imgbox-bar');
    bar.appendChild(elText('span', 'imgbox-count', ''));
    bar.appendChild(elText('span', 'imgbox-label', ''));
    var reveal = elText('button', 'imgbox-reveal', '定位');
    reveal.type = 'button';
    reveal.title = '在文件管理器中定位';
    reveal.addEventListener('click', function () { lbReveal(); });
    bar.appendChild(reveal);
    box.appendChild(bar);

    // 点遮罩关闭——点图 / 点条不关（target 只认浮层根自身）
    box.addEventListener('click', function (ev) {
        if (ev.target === box) {
            lbClose();
        }
    });

    document.body.appendChild(box);
    return box;
}

/// 打开——从被点节点定位（收集后按节点引用找下标，不靠选择器重查）
function lbOpenFrom(fig) {
    lbItems = lbCollect();
    lbIndex = 0;
    for (var i = 0; i < lbItems.length; i = i + 1) {
        if (lbItems[i].el === fig) {
            lbIndex = i;
            break;
        }
    }
    lbRender();
}

/// 渲染当前项——图 / 计数 / 标签 / 定位可用性（无原件路径则按钮禁显）
function lbRender() {
    var box = lbRoot();
    var it = lbItems[lbIndex];
    if (!it) {
        lbClose();
        return;
    }
    box.querySelector('.imgbox-img').src = it.src;
    box.querySelector('.imgbox-count').textContent = (lbIndex + 1) + ' / ' + lbItems.length;
    box.querySelector('.imgbox-label').textContent = it.label;
    var reveal = box.querySelector('.imgbox-reveal');
    if (it.path) {
        reveal.removeAttribute('disabled');
        reveal.setAttribute('data-path', it.path);
    } else {
        reveal.setAttribute('disabled', 'disabled');
        reveal.removeAttribute('data-path');
    }
    box.classList.add('on');
}

/// 切换——首尾循环
function lbStep(delta) {
    if (lbItems.length === 0) {
        return;
    }
    lbIndex = (lbIndex + delta + lbItems.length) % lbItems.length;
    lbRender();
}

/// 关闭——只摘 src（不留惰性请求），列表与下标保留到下次打开时重建
function lbClose() {
    var box = document.getElementById(LB_ID);
    if (!box) {
        return;
    }
    box.classList.remove('on');
    box.querySelector('.imgbox-img').removeAttribute('src');
}

/// 定位——原始路径交 paths.js 单一出口（服务端重校验根归属与存在性）
function lbReveal() {
    var it = lbItems[lbIndex];
    if (!it || !it.path) {
        pathToast('这条图片没有原始路径');
        return;
    }
    pathReveal(it.path);
}

/// 点击分派——只认 `.chat-imgs` 组内的 `.chat-img`（待发图片条 #chatImages 不在组内，天然排除）
function lbOnClick(ev) {
    var node = ev.target;
    var fig = null;
    var inGroup = false;
    while (node && node !== document) {
        if (node.classList) {
            if (node.classList.contains('chat-imgs')) {
                inGroup = true;
            }
            if (fig === null && node.classList.contains('chat-img')) {
                fig = node;
            }
        }
        node = node.parentNode;
    }
    if (fig === null || !inGroup || fig.classList.contains('missing')) {
        return;
    }
    ev.preventDefault();
    lbOpenFrom(fig);
}

/// 键盘——Esc 关闭 / ← → 切换（仅浮层打开时响应）
function lbOnKey(ev) {
    var box = document.getElementById(LB_ID);
    if (!box || !box.classList.contains('on')) {
        return;
    }
    if (ev.key === 'Escape') {
        lbClose();
        return;
    }
    if (ev.key === 'ArrowLeft') {
        lbStep(-1);
        return;
    }
    if (ev.key === 'ArrowRight') {
        lbStep(1);
    }
}

document.addEventListener('click', lbOnClick);
document.addEventListener('keydown', lbOnKey);
