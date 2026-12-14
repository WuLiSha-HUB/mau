// ═══════════════════════════════════════════
// lib/paths.js —— 对话内路径链接的点击分派（A453 · design-ch4-chat-paths.md）
//
// 内核在 reply 文本块载荷给出 links（可达路径 → 绝对路径）；md 渲染层把命中片段渲染成
// `span.md-path-wrap`（前置复制按钮 + `a.md-path` 链接，两者都带 data-resolved）。
// 本层做点击分派（A453 莎裁 2026-12-14——不做配置开关，两个动作各有入口）：
//   点链接        ——POST /api/v1/paths/reveal，服务端重校验后在文件管理器中定位
//   点前置复制按钮 ——复制解析后的绝对路径
// 边界：路径识别与可达判定不在前端（内核单点）；本文件零路径解析逻辑。
// ═══════════════════════════════════════════

function pathToast(text) {
    // 轻量提示——固定底部居中，2 秒自动消失（不引入新块型）
    var box = document.getElementById('pathToast');
    if (!box) {
        box = el('div', 'path-toast');
        box.id = 'pathToast';
        document.body.appendChild(box);
    }
    box.textContent = text;
    box.classList.add('on');
    if (box._timer) { clearTimeout(box._timer); }
    box._timer = setTimeout(function () { box.classList.remove('on'); }, 2000);
}

function pathCopy(resolved) {
    // 复制绝对路径——clipboard 需安全上下文（localhost 可用）
    if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(resolved).then(function () {
            pathToast('已复制：' + resolved);
        }, function () {
            pathToast('复制失败——请手动选择文本');
        });
        return;
    }
    pathToast('复制不可用（非安全上下文）');
}

function pathReveal(resolved) {
    // 在文件管理器中定位——服务端重校验（根内 + 存在）；无桌面返回 501
    fetch('/api/v1/paths/reveal', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: resolved })
    }).then(function (r) {
        return r.json().then(function (d) {
            return { status: r.status, ok: (d && d.ok), code: (d && d.code) };
        });
    }).then(function (x) {
        if (x.status === 200 && x.ok) { return; }
        if (x.status === 501) { pathToast('当前服务端无桌面——请用左侧复制按钮'); return; }
        if (x.status === 403) { pathToast('路径不在受控根内，已拒绝定位'); return; }
        if (x.status === 404) { pathToast('文件已不存在（可能已被移动或删除）'); return; }
        pathToast('定位失败：' + (x.code || x.status));
    }).catch(function () {
        pathToast('定位请求失败——宿主可能未运行');
    });
}

function pathOnClick(ev) {
    // 事件委托——路径节点两类动作各自成入口（A453 莎裁 2026-12-14：点链接 = 文件管理器定位，点前置按钮 = 复制绝对路径）
    var node = ev.target;
    while (node && node !== document) {
        if (node.classList && node.classList.contains('md-path-copy')) {
            ev.preventDefault();
            pathCopy(node.getAttribute('data-resolved') || '');
            return;
        }
        if (node.classList && node.classList.contains('md-path')) {
            ev.preventDefault();
            var resolved = node.getAttribute('data-resolved') || node.getAttribute('data-path') || node.textContent;
            pathReveal(resolved);
            return;
        }
        node = node.parentNode;
    }
}

document.addEventListener('click', pathOnClick);
