// ═══════════════════════════════════════════
// chat/apirole.js —— 现用的运行模式标签（侧翼件）
//
// 定位：顶栏 `[运行模式:端点名称：模型：思考]` 标签的**唯一实现处**——显示当前生效的运行模式。
// 分区点击：左段 = 默认运行模式 ⇄ 备用运行模式（会话级）；右段小三角 = 运行模式下拉（本会话选定）。
// 数据源：GET  /api/v1/api-role → {role, active, modeId, modeLabel, endpointName, model, thinking, override, modes:[{modeId,label,endpointName,model,thinking,isDefault,isBackup}]}
// 写面：  POST /api/v1/api-role/toggle（默认模式 ⇄ 备用模式）· POST /api/v1/api-mode {modeId}（会话级选定；空串 = 清除选定、跟随默认 / 备用）
// 失败面：读取失败回落占位并出声（不静默显示假值）；切换 / 选定失败出声（不静默翻转）。
// ═══════════════════════════════════════════

/// 最近一次读取的运行模式状态（下拉数据源 + 当前选中判据）
var apiRoleState = { active: false, modeId: '', override: '', modes: [] };

/// 标签文本——`运行模式:端点名称：模型：思考`；未命中运行模式回落空串（调用方给占位）
function apiRoleText(d) {
    if (!d || !d.active || !d.modeLabel) {
        return '';
    }
    return '运行模式:' + d.modeLabel;
}

/// 投影——文本 + 备用态类（role=备用）；元素缺失零动作
function apiRoleRender(d) {
    var node = document.getElementById('chatApiRole');
    if (!node) {
        return;
    }
    var main = node.querySelector('.apirole-main');
    if (main) {
        var text = apiRoleText(d);
        main.textContent = (text.length > 0) ? text : '运行模式 —';
    }
    if (d && d.role === '备用') {
        node.classList.add('backup');
    } else {
        node.classList.remove('backup');
    }
}

/// 读取——运行模式真源投影 + 下拉数据缓存；失败出声（回落占位）
function apiRoleRefresh() {
    fetch('/api/v1/api-role')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apiRoleState = {
                active: !!(d && d.active),
                modeId: (d && typeof d.modeId === 'string') ? d.modeId : '',
                override: (d && typeof d.override === 'string') ? d.override : '',
                modes: (d && Array.isArray(d.modes)) ? d.modes : []
            };
            apiRoleRender(d);
        })
        .catch(function (e) {
            apiRoleRender(null);
            if (typeof warn === 'function') { warn('运行模式读取失败', e); }
        });
}

/// 手动切换——默认运行模式 ⇄ 备用运行模式（投递后重读，真源在后端；不做本地翻转）
function apiRoleToggle() {
    fetch('/api/v1/api-role/toggle', { method: 'POST' })
        .then(function (r) { return r.json(); })
        .then(function () {
            apiRoleRefresh();
            apiModesClose();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('运行模式切换失败', e); }
        });
}

/// 运行模式下拉——浮层容器（DOM 已就绪则复用）
function apiModesPanel() {
    var panel = document.getElementById('apiModesPanel');
    if (!panel) {
        panel = document.createElement('div');
        panel.id = 'apiModesPanel';
        panel.className = 'apirole-models';
        panel.style.display = 'none';
        document.body.appendChild(panel);
    }
    return panel;
}

/// 关闭运行模式下拉
function apiModesClose() {
    var panel = document.getElementById('apiModesPanel');
    if (panel) {
        panel.style.display = 'none';
        panel.textContent = '';
    }
}

/// 选定运行模式——会话级（空串 = 清除选定，跟随默认 / 备用角色）；写后重读标签
function apiModeSelect(modeId) {
    var value = (typeof modeId === 'string') ? modeId : '';
    return fetch('/api/v1/api-mode', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: value })
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false && typeof warn === 'function') {
                warn('运行模式选定失败', res.error || '');
            }
            apiModesClose();
            apiRoleRefresh();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('运行模式选定失败', e); }
        });
}

/// 展开运行模式下拉——清单来自 api-role 载荷的 modes；单选 radio；当前生效项打勾
function apiModesOpen() {
    var panel = apiModesPanel();
    panel.textContent = '';
    panel.style.display = 'block';
    var head = document.createElement('div');
    head.className = 'apirole-models-head';
    head.textContent = '运行模式（本会话有效 · 新会话重置）';
    panel.appendChild(head);
    var body = document.createElement('div');
    body.className = 'apirole-models-body';
    panel.appendChild(body);
    var anchor = document.getElementById('chatApiRole');
    if (anchor && anchor.getBoundingClientRect) {
        var rect = anchor.getBoundingClientRect();
        panel.style.left = rect.left + 'px';
        panel.style.top = (rect.bottom + 4) + 'px';
    }
    var modes = apiRoleState.modes || [];
    if (modes.length === 0) {
        var empty = document.createElement('div');
        empty.className = 'apirole-models-err';
        empty.textContent = '未配置运行模式（配置页 → 运行模式 添加）';
        body.appendChild(empty);
        return;
    }
    for (var i = 0; i < modes.length; i++) {
        var mode = modes[i];
        var item = document.createElement('label');
        item.className = 'apirole-models-item';
        var radio = document.createElement('input');
        radio.type = 'radio';
        radio.name = 'apiModePick';
        radio.value = mode.modeId;
        var isCurrent = (apiRoleState.override !== '')
            ? (mode.modeId === apiRoleState.override)
            : (mode.modeId === apiRoleState.modeId);
        radio.checked = isCurrent;
        // 取事件源自身 value——不用循环变量（var 为函数作用域单变量，闭包会全落到末项）
        radio.addEventListener('change', function () { apiModeSelect(this.value); });
        item.appendChild(radio);
        var text = document.createElement('span');
        var label = (typeof mode.label === 'string' && mode.label.length > 0)
            ? mode.label
            : (mode.endpointName + '：' + mode.model + '：' + mode.thinking);
        if (mode.isDefault) { label = label + ' · 默认'; }
        if (mode.isBackup) { label = label + ' · 备用'; }
        text.textContent = label;
        item.appendChild(text);
        body.appendChild(item);
    }
}

/// 接线——左段切换默认/备用 + 右段下拉；点击外部关闭；页载只读
function apiRoleBind() {
    var node = document.getElementById('chatApiRole');
    if (!node) {
        return;
    }
    var main = node.querySelector('.apirole-main');
    var caret = node.querySelector('.apirole-caret');
    if (main) {
        main.addEventListener('click', apiRoleToggle);
    }
    if (caret) {
        caret.addEventListener('click', function (e) {
            e.stopPropagation();
            var panel = document.getElementById('apiModesPanel');
            if (panel && panel.style.display === 'block') {
                apiModesClose();
            } else {
                apiModesOpen();
            }
        });
    }
    document.addEventListener('click', function (e) {
        var panel = document.getElementById('apiModesPanel');
        if (!panel || panel.style.display !== 'block') {
            return;
        }
        var el = e.target;
        while (el && el.tagName) {
            if (el.id === 'apiModesPanel' || el.id === 'chatApiRole') {
                return;
            }
            el = el.parentNode;
        }
        apiModesClose();
    });
    apiRoleRefresh();
}

apiRoleBind();
