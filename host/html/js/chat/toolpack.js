// ═══════════════════════════════════════════
// chat/toolpack.js —— 工具包按钮（侧翼件 · 2026-12-19）
//
// 定位：左预留带第三枚按钮 #chatToolPack 的唯一实现处——显示本猫工具包（mau 模式 / 各家包）；
//       点击弹出面板 #chatToolPackPanel（与视图模式面板同形态）：mau 模式 + 八家 tools schema 包。
// 数据源：GET  /api/v1/toolpack?cat=<catId> → {ok, cat, toolPack, packs:[{id,name,short,toolCount,source,note}]}
// 写面：  POST /api/v1/toolpack {cat, pack} → 落盘 cat.cfg.toolPack（新会话生效，同 toolNames 语义）
// 边界：只换 tools 声明面（不含各家 system / 计费头 / 身份头）；真源在后端——前端只渲染与投递，写后重读
// 失败面：读取失败出声（不静默显示假值）；写入失败出声并在提示行直读原因
// ═══════════════════════════════════════════

var toolPackState = { cat: '', current: 'mau', packs: [], loaded: false, busy: false };

/// 本猫 catId——取自 state 段 meta（与 inject-report / auto 识别同源）
function toolPackCatId() {
    return (typeof appState !== 'undefined' && appState && appState.meta && appState.meta.catId)
        ? appState.meta.catId : '';
}

/// 当前包条目——按 id 查 packs
function toolPackCurItem() {
    for (var i = 0; i < toolPackState.packs.length; i++) {
        if (toolPackState.packs[i].id === toolPackState.current) { return toolPackState.packs[i]; }
    }
    return null;
}

/// 按钮文案——mau 模式固定「工具包 mau」；厂商包用 short
function toolPackLabel() {
    var item = toolPackCurItem();
    if (item) {
        return (item.id === 'mau') ? '工具包 mau' : ('工具包 ' + (item.short || item.id));
    }
    return '工具包 ' + (toolPackState.current || '…');
}

/// 投影——按钮文案 + 高亮态（非 mau 模式高亮）+ title
function toolPackPaint() {
    var node = document.getElementById('chatToolPack');
    if (!node) { return; }
    var label = document.getElementById('chatToolPackLabel');
    if (label) { label.textContent = toolPackLabel(); }
    var item = toolPackCurItem();
    var tip = '工具包——' + (item ? item.name : toolPackState.current);
    if (item && item.note) { tip = tip + '：' + item.note; }
    node.title = tip + '\n点击打开工具包面板（mau 模式 / 八家 tools schema 包）';
    node.classList.toggle('on', toolPackState.current !== 'mau');
}

/// 面板列表构建——mau 模式在首位（packs 顺序即后端返回序：mau + 八家）
function toolPackPanelBuild() {
    var list = document.getElementById('chatToolPackList');
    if (!list) { return; }
    list.textContent = '';
    if (!toolPackState.loaded) {
        var loading = document.createElement('div');
        loading.className = 'ch-vp-group';
        loading.textContent = '读取中…';
        list.appendChild(loading);
        return;
    }
    for (var i = 0; i < toolPackState.packs.length; i++) {
        var item = toolPackState.packs[i];
        var row = document.createElement('div');
        row.className = 'ch-vp-item' + (item.id === toolPackState.current ? ' on' : '');
        row.setAttribute('data-pack', item.id);
        row.title = item.note || '';
        var name = document.createElement('span');
        name.className = 'ch-vp-name';
        name.textContent = item.name || item.id;
        row.appendChild(name);
        var count = document.createElement('span');
        count.className = 'ch-tp-count';
        count.textContent = (Number(item.toolCount) || 0) + ' 件';
        row.appendChild(count);
        if (item.id === toolPackState.current) {
            var cur = document.createElement('span');
            cur.className = 'ch-vp-hint';
            cur.textContent = '当前';
            row.appendChild(cur);
        }
        row.addEventListener('click', (function (id) {
            return function () { toolPackChoose(id); };
        })(item.id));
        list.appendChild(row);
    }
}

/// 面板显隐——贴工具包按钮右侧（与视图模式面板同口径）
function toolPackPanelShow() {
    toolPackPanelBuild();
    var panel = document.getElementById('chatToolPackPanel');
    var head = document.getElementById('chatToolPack');
    if (!panel || !head) { return; }
    var r = head.getBoundingClientRect();
    panel.style.left = Math.round(r.right + 6) + 'px';
    panel.style.top = Math.round(r.top) + 'px';
    panel.style.display = 'block';
    head.classList.add('on');
}

function toolPackPanelHide() {
    var panel = document.getElementById('chatToolPackPanel');
    if (panel) { panel.style.display = 'none'; }
    var head = document.getElementById('chatToolPack');
    if (head) { head.classList.toggle('on', toolPackState.current !== 'mau'); }
}

function toolPackPanelToggle() {
    var panel = document.getElementById('chatToolPackPanel');
    if (panel && panel.style.display !== 'none') {
        toolPackPanelHide();
        return;
    }
    toolPackPanelShow();
    if (!toolPackState.loaded) {
        toolPackRefresh();
    }
}

/// 读取真源——GET /api/v1/toolpack?cat=<catId>（失败出声，不显示假值）
function toolPackRefresh() {
    var cat = toolPackCatId();
    toolPackState.cat = cat;
    fetch('/api/v1/toolpack?cat=' + encodeURIComponent(cat))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) {
                if (typeof warn === 'function') { warn('工具包读取失败', (d && d.error) || ''); }
                return;
            }
            toolPackState.current = d.toolPack || 'mau';
            toolPackState.packs = d.packs || [];
            toolPackState.loaded = true;
            toolPackPaint();
            var panel = document.getElementById('chatToolPackPanel');
            if (panel && panel.style.display !== 'none') { toolPackPanelBuild(); }
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('工具包读取失败', e); }
        });
}

/// 面板底部提示行
function toolPackHint(text) {
    var hint = document.getElementById('chatToolPackHint');
    if (hint) { hint.textContent = text; }
}

/// 选择工具包——POST → 回执即真相（更新本页态并重绘；写失败出声不翻转）
function toolPackChoose(id) {
    if (toolPackState.busy) { return; }
    if (id === toolPackState.current) {
        toolPackHint('当前已是 ' + id + '——新会话生效（点顶栏「新会话」）');
        return;
    }
    toolPackState.busy = true;
    var cat = toolPackCatId();
    fetch('/api/v1/toolpack', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ cat: cat, pack: id })
    }).then(function (r) { return r.json(); }).then(function (d) {
        toolPackState.busy = false;
        if (!d || !d.ok) {
            toolPackHint('切换失败：' + ((d && d.error) || '未知错误'));
            return;
        }
        toolPackState.current = d.toolPack || id;
        if (d.packs && d.packs.length) { toolPackState.packs = d.packs; }
        toolPackState.loaded = true;
        toolPackPaint();
        toolPackPanelBuild();
        toolPackHint('已切换为 ' + toolPackState.current + ' —— 新会话生效（点顶栏「新会话」；当前会话仍是旧工具面）');
    }).catch(function (e) {
        toolPackState.busy = false;
        toolPackHint('切换失败：' + e);
    });
}

/// 接线——按钮点击开合 + 点外关闭 + Esc 关闭 + 页载读真源
function toolPackBind() {
    var head = document.getElementById('chatToolPack');
    if (!head) { return; }
    head.addEventListener('click', function (e) {
        e.stopPropagation();
        toolPackPanelToggle();
    });
    document.addEventListener('click', function (e) {
        var panel = document.getElementById('chatToolPackPanel');
        if (!panel || panel.style.display === 'none') { return; }
        var t = e && e.target;
        if (panel.contains(t) || (head && head.contains(t))) { return; }
        toolPackPanelHide();
    });
    document.addEventListener('keydown', function (e) {
        if (e && e.key === 'Escape') {
            var panel = document.getElementById('chatToolPackPanel');
            if (panel && panel.style.display !== 'none') { toolPackPanelHide(); }
        }
    });
    // 与视图模式面板互斥——打开视图面板时收起工具包面板（两枚浮层不叠）
    var viewHead = document.getElementById('chatViewModes');
    if (viewHead) {
        viewHead.addEventListener('click', function () { toolPackPanelHide(); });
    }
    toolPackRefresh();
}

toolPackBind();
