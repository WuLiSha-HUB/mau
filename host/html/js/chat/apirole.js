// ═══════════════════════════════════════════
// chat/apirole.js —— 现用的运行模式标签（侧翼件）
//
// 定位：顶栏 `[端点：模型：思考]` 标签的**唯一实现处**——只显模式本体（无「运行模式」四字、无小三角）。
// 交互：左键点击 = 默认运行模式 ⇄ 备用运行模式（会话级角色）；右键 = 两栏小窗（上栏 当前使用的运行模式 · 本猫调整；
//       下栏 默认模式的快速配置）。本猫调整落 cat.cfg（新会话保持）；默认模式快速配置写回默认模式条目（全局）。
// 数据源：GET  /api/v1/api-role → {role, active, modeId, modeLabel, endpointName, model, thinking, override,
//         catModel, catThinking, modes:[…], endpoints:[{endpointName, models}]}
// 写面：  POST /api/v1/api-role/toggle（默认 ⇄ 备用）· POST /api/v1/api-mode {modeId}（会话级选定；空串 = 清除）
//         · POST /api/v1/api-mode/cat {modeId, model, thinking}（本猫调整；全空 = 清除）
//         · POST /api/v1/llm-modes/edit {modeId, endpointName, model, thinking}（默认模式的快速配置）
// 失败面：读取失败回落占位并出声（不静默显示假值）；写入失败出声（不静默翻转）。
// ═══════════════════════════════════════════

/// 最近一次读取的运行模式状态（下拉数据源 + 当前选中判据）
var apiRoleState = {
    active: false, modeId: '', modeLabel: '', endpointName: '', model: '', thinking: '',
    override: '', catModel: '', catThinking: '', role: '主要', modes: [], endpoints: []
};

/// 标签文本——只显模式本体（端点：模型：思考）；未命中运行模式回落空串（调用方给占位）
function apiRoleText(d) {
    if (!d || !d.active || !d.modeLabel) {
        return '';
    }
    return d.modeLabel;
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
        main.textContent = (text.length > 0) ? text : '—';
    }
    if (d && d.role === '备用') {
        node.classList.add('backup');
    } else {
        node.classList.remove('backup');
    }
}

/// 读取——运行模式真源投影；失败出声（回落占位）；小窗开着时随之重绘
function apiRoleRefresh() {
    return fetch('/api/v1/api-role')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apiRoleState = {
                active: !!(d && d.active),
                modeId: (d && typeof d.modeId === 'string') ? d.modeId : '',
                modeLabel: (d && typeof d.modeLabel === 'string') ? d.modeLabel : '',
                endpointName: (d && typeof d.endpointName === 'string') ? d.endpointName : '',
                model: (d && typeof d.model === 'string') ? d.model : '',
                thinking: (d && typeof d.thinking === 'string') ? d.thinking : '',
                override: (d && typeof d.override === 'string') ? d.override : '',
                catModel: (d && typeof d.catModel === 'string') ? d.catModel : '',
                catThinking: (d && typeof d.catThinking === 'string') ? d.catThinking : '',
                role: (d && typeof d.role === 'string') ? d.role : '主要',
                modes: (d && Array.isArray(d.modes)) ? d.modes : [],
                endpoints: (d && Array.isArray(d.endpoints)) ? d.endpoints : []
            };
            apiRoleRender(d);
            var pop = document.getElementById('apiModePop');
            if (pop && pop.style.display === 'flex') {
                apiModePopShow();
            }
        })
        .catch(function (e) {
            apiRoleRender(null);
            if (typeof warn === 'function') { warn('运行模式读取失败', e); }
        });
}

/// 手动切换——默认运行模式 ⇄ 备用运行模式（投递后重读，真源在后端；不做本地翻转）
function apiRoleToggle() {
    return fetch('/api/v1/api-role/toggle', { method: 'POST' })
        .then(function (r) { return r.json(); })
        .then(function () {
            apiModePopClose();
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('运行模式切换失败', e); }
        });
}

/// 端点别名 → 绑定模型清单（测试报告绑定的模型——运行模式模型下拉候选源）
function apiRoleEndpointModels(endpointName) {
    var list = apiRoleState.endpoints || [];
    for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].endpointName === endpointName) {
            return Array.isArray(list[i].models) ? list[i].models : [];
        }
    }
    return [];
}

/// 端点别名清单（LLM API 池——默认模式快速配置的端点下拉源）
function apiRoleEndpointNames() {
    var list = apiRoleState.endpoints || [];
    var out = [];
    for (var i = 0; i < list.length; i++) {
        if (list[i] && typeof list[i].endpointName === 'string' && list[i].endpointName.length > 0) {
            out.push(list[i].endpointName);
        }
    }
    return out;
}

/// 模型控件——有绑定模型清单用下拉（快速选）；无绑定回落文本输入（当前值不在清单里时并入选项）
function apiRoleModelControl(current, models) {
    var value = (typeof current === 'string') ? current : '';
    if (!Array.isArray(models) || models.length === 0) {
        var inp = document.createElement('input');
        inp.className = 'apirole-pop-input';
        inp.value = value;
        inp.placeholder = '模型（先测试端点绑定模型）';
        return inp;
    }
    var names = [];
    for (var i = 0; i < models.length; i++) {
        if (typeof models[i] === 'string' && models[i].length > 0) { names.push(models[i]); }
    }
    if (names.length === 0) {
        var fallback = document.createElement('input');
        fallback.className = 'apirole-pop-input';
        fallback.value = value;
        fallback.placeholder = '模型（先测试端点绑定模型）';
        return fallback;
    }
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    if (value.length > 0 && names.indexOf(value) < 0) { names.push(value); }
    for (var j = 0; j < names.length; j++) {
        var opt = document.createElement('option');
        opt.value = names[j];
        opt.textContent = names[j];
        if (names[j] === value) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

/// 小窗容器（DOM 已就绪则复用）
function apiModePop() {
    var panel = document.getElementById('apiModePop');
    if (!panel) {
        panel = document.createElement('div');
        panel.id = 'apiModePop';
        panel.className = 'apirole-pop';
        panel.style.display = 'none';
        document.body.appendChild(panel);
    }
    return panel;
}

/// 关闭运行模式小窗
function apiModePopClose() {
    var panel = document.getElementById('apiModePop');
    if (panel) {
        panel.style.display = 'none';
        panel.textContent = '';
    }
}

/// 定位小窗——贴运行模式按钮下方，右溢时向左收
function apiModePopPlace(panel) {
    var anchor = document.getElementById('chatApiRole');
    if (!anchor || !anchor.getBoundingClientRect) {
        return;
    }
    var rect = anchor.getBoundingClientRect();
    var left = rect.left;
    if (typeof window.innerWidth === 'number' && left + 392 > window.innerWidth) {
        left = Math.max(8, window.innerWidth - 392);
    }
    panel.style.left = left + 'px';
    panel.style.top = (rect.bottom + 4) + 'px';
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
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('运行模式选定失败', e); }
        });
}

/// 本猫调整保存——对当前生效模式的 模型 / 思考 覆盖（落 cat.cfg，新会话保持）
function apiModeCatSave() {
    if (!apiRoleState.active || apiRoleState.modeId === '') {
        var noMode = document.getElementById('apiPopMsg');
        if (noMode) { noMode.textContent = '无生效运行模式（配置页 → 运行模式 添加）'; }
        return;
    }
    var modelEl = document.getElementById('apiPopModel');
    var thinkEl = document.getElementById('apiPopThinking');
    var msgEl = document.getElementById('apiPopMsg');
    var payload = {
        modeId: apiRoleState.modeId,
        model: modelEl ? modelEl.value.trim() : '',
        thinking: thinkEl ? thinkEl.value : ''
    };
    if (payload.model === '' && payload.thinking === '') {
        if (msgEl) { msgEl.textContent = '模型与思考都未填——用「清除本猫调整」'; }
        return;
    }
    fetch('/api/v1/api-mode/cat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false) {
                if (msgEl) { msgEl.textContent = '保存失败: ' + (res.error || ''); }
                if (typeof warn === 'function') { warn('本猫调整保存失败', res.error || ''); }
                return;
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (msgEl) { msgEl.textContent = '请求失败: ' + e.message; }
            if (typeof warn === 'function') { warn('本猫调整保存失败', e); }
        });
}

/// 本猫调整清除——全空（回到跟随当前模式自身的 模型 / 思考）
function apiModeCatClear() {
    var msgEl = document.getElementById('apiPopMsg');
    fetch('/api/v1/api-mode/cat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: '', model: '', thinking: '' })
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false) {
                if (msgEl) { msgEl.textContent = '清除失败: ' + (res.error || ''); }
                return;
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (msgEl) { msgEl.textContent = '请求失败: ' + e.message; }
        });
}

/// 默认模式快速配置——写回默认模式条目（全局）；成功后重读
function apiModeDefaultSave(modeId) {
    var endEl = document.getElementById('apiPopDefEndpoint');
    var modelEl = document.getElementById('apiPopDefModel');
    var thinkEl = document.getElementById('apiPopDefThinking');
    var msgEl = document.getElementById('apiPopDefMsg');
    if (!endEl || !modelEl || !thinkEl) {
        return;
    }
    var payload = {
        modeId: modeId,
        endpointName: endEl.value.trim(),
        model: modelEl.value.trim(),
        thinking: thinkEl.value
    };
    fetch('/api/v1/llm-modes/edit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false) {
                if (msgEl) { msgEl.textContent = '保存失败: ' + (res.error || ''); }
                if (typeof warn === 'function') { warn('默认模式保存失败', res.error || ''); }
                return;
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (msgEl) { msgEl.textContent = '请求失败: ' + e.message; }
        });
}

/// 小窗行构造——label + 控件
function apiModePopRow(label, control) {
    var row = document.createElement('div');
    row.className = 'apirole-pop-row';
    var lab = document.createElement('span');
    lab.className = 'apirole-pop-label';
    lab.textContent = label;
    row.appendChild(lab);
    row.appendChild(control);
    return row;
}

/// 思考下拉——low / high / max（初值 = 当前生效思考）
function apiModeThinkingControl(current) {
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    var values = ['low', 'high', 'max'];
    for (var i = 0; i < values.length; i++) {
        var opt = document.createElement('option');
        opt.value = values[i];
        opt.textContent = values[i];
        if (values[i] === current) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

/// 展开运行模式小窗——上下两栏：上栏 当前使用的运行模式（本猫调整）；下栏 默认模式的快速配置
function apiModePopShow() {
    var panel = apiModePop();
    panel.textContent = '';
    panel.style.display = 'flex';
    apiModePopPlace(panel);

    // ── 上栏：当前使用的运行模式（本猫调整——模型 / 思考；新会话保持） ──
    var sec1 = document.createElement('div');
    sec1.className = 'apirole-pop-sec';
    var head1 = document.createElement('div');
    head1.className = 'apirole-pop-head';
    head1.textContent = '当前使用的运行模式' + ((apiRoleState.catModel !== '' || apiRoleState.catThinking !== '') ? ' · 已本猫调整' : '');
    sec1.appendChild(head1);

    var modeSel = document.createElement('select');
    modeSel.id = 'apiPopMode';
    modeSel.className = 'apirole-pop-input';
    var followOpt = document.createElement('option');
    followOpt.value = '';
    followOpt.textContent = '（跟随默认 / 备用角色）';
    modeSel.appendChild(followOpt);
    var modes = apiRoleState.modes || [];
    for (var i = 0; i < modes.length; i++) {
        var m = modes[i];
        var opt = document.createElement('option');
        opt.value = m.modeId;
        var text = (typeof m.label === 'string' && m.label.length > 0) ? m.label : (m.endpointName + '：' + m.model + '：' + m.thinking);
        if (m.isDefault) { text = text + ' · 默认'; }
        if (m.isBackup) { text = text + ' · 备用'; }
        opt.textContent = text;
        modeSel.appendChild(opt);
    }
    if (apiRoleState.override !== '') {
        modeSel.value = apiRoleState.override;
    } else if (apiRoleState.modeId !== '') {
        modeSel.value = apiRoleState.modeId;
    } else {
        modeSel.value = '';
    }
    modeSel.addEventListener('change', function () { apiModeSelect(this.value); });
    sec1.appendChild(apiModePopRow('运行模式', modeSel));

    var boundModels = apiRoleEndpointModels(apiRoleState.endpointName);
    var modelCtl = apiRoleModelControl(apiRoleState.model, boundModels);
    modelCtl.id = 'apiPopModel';
    sec1.appendChild(apiModePopRow('模型', modelCtl));

    var thinkCtl = apiModeThinkingControl(apiRoleState.thinking || 'high');
    thinkCtl.id = 'apiPopThinking';
    sec1.appendChild(apiModePopRow('思考', thinkCtl));

    var actions1 = document.createElement('div');
    actions1.className = 'apirole-pop-actions';
    var saveBtn = document.createElement('button');
    saveBtn.className = 'apirole-pop-btn primary';
    saveBtn.textContent = '保存本猫调整';
    saveBtn.onclick = apiModeCatSave;
    actions1.appendChild(saveBtn);
    var clearBtn = document.createElement('button');
    clearBtn.className = 'apirole-pop-btn';
    clearBtn.textContent = '清除本猫调整';
    clearBtn.onclick = apiModeCatClear;
    actions1.appendChild(clearBtn);
    var msg1 = document.createElement('span');
    msg1.id = 'apiPopMsg';
    msg1.className = 'apirole-pop-msg';
    actions1.appendChild(msg1);
    sec1.appendChild(actions1);
    var hint1 = document.createElement('div');
    hint1.className = 'apirole-pop-hint';
    hint1.textContent = '本猫调整——仅本猫生效、新会话保持（落 cat.cfg）；模型 / 思考空 = 不覆盖';
    sec1.appendChild(hint1);
    panel.appendChild(sec1);

    // ── 下栏：默认模式的快速配置（写回默认模式条目；全局） ──
    var sec2 = document.createElement('div');
    sec2.className = 'apirole-pop-sec';
    var head2 = document.createElement('div');
    head2.className = 'apirole-pop-head';
    head2.textContent = '默认模式的快速配置';
    sec2.appendChild(head2);

    var defMode = null;
    for (var j = 0; j < modes.length; j++) {
        if (modes[j] && modes[j].isDefault) { defMode = modes[j]; break; }
    }
    if (!defMode) {
        var none = document.createElement('div');
        none.className = 'apirole-pop-msg';
        none.textContent = '未配置默认运行模式（配置页 → 运行模式 添加）';
        sec2.appendChild(none);
        panel.appendChild(sec2);
        return;
    }

    var endSel = document.createElement('select');
    endSel.id = 'apiPopDefEndpoint';
    endSel.className = 'apirole-pop-input';
    var endNames = apiRoleEndpointNames();
    if (defMode.endpointName && endNames.indexOf(defMode.endpointName) < 0) {
        endNames.push(defMode.endpointName);
    }
    for (var k = 0; k < endNames.length; k++) {
        var eOpt = document.createElement('option');
        eOpt.value = endNames[k];
        eOpt.textContent = endNames[k];
        if (endNames[k] === defMode.endpointName) { eOpt.selected = true; }
        endSel.appendChild(eOpt);
    }
    sec2.appendChild(apiModePopRow('端点别名', endSel));

    var defModelCtl = apiRoleModelControl(defMode.model, apiRoleEndpointModels(defMode.endpointName));
    defModelCtl.id = 'apiPopDefModel';
    sec2.appendChild(apiModePopRow('模型', defModelCtl));

    var defThinkCtl = apiModeThinkingControl(defMode.thinking || 'high');
    defThinkCtl.id = 'apiPopDefThinking';
    sec2.appendChild(apiModePopRow('思考', defThinkCtl));

    // 端点别名切换 → 模型下拉候选随端点绑定模型重建
    endSel.addEventListener('change', function () {
        var wrap = document.getElementById('apiPopDefModel');
        if (!wrap || !wrap.parentNode) {
            return;
        }
        var next = apiRoleModelControl('', apiRoleEndpointModels(endSel.value));
        next.id = 'apiPopDefModel';
        wrap.parentNode.replaceChild(next, wrap);
    });

    var actions2 = document.createElement('div');
    actions2.className = 'apirole-pop-actions';
    var defSave = document.createElement('button');
    defSave.className = 'apirole-pop-btn primary';
    defSave.textContent = '保存默认模式';
    defSave.onclick = function () { apiModeDefaultSave(defMode.modeId); };
    actions2.appendChild(defSave);
    var msg2 = document.createElement('span');
    msg2.id = 'apiPopDefMsg';
    msg2.className = 'apirole-pop-msg';
    actions2.appendChild(msg2);
    sec2.appendChild(actions2);
    var hint2 = document.createElement('div');
    hint2.className = 'apirole-pop-hint';
    hint2.textContent = '默认模式——全局（所有未选定模式的猫都走它）';
    sec2.appendChild(hint2);
    panel.appendChild(sec2);
}

/// 接线——左键切换默认/备用 + 右键小窗；点击外部关闭；页载只读
function apiRoleBind() {
    var node = document.getElementById('chatApiRole');
    if (!node) {
        return;
    }
    var main = node.querySelector('.apirole-main');
    if (main) {
        main.addEventListener('click', apiRoleToggle);
    }
    node.addEventListener('contextmenu', function (e) {
        e.preventDefault();
        var panel = document.getElementById('apiModePop');
        if (panel && panel.style.display === 'flex') {
            apiModePopClose();
            return;
        }
        apiModePopShow();
        apiRoleRefresh();
    });
    document.addEventListener('click', function (e) {
        var panel = document.getElementById('apiModePop');
        if (!panel || panel.style.display !== 'flex') {
            return;
        }
        var el = e.target;
        while (el && el.tagName) {
            if (el.id === 'apiModePop' || el.id === 'chatApiRole') {
                return;
            }
            el = el.parentNode;
        }
        apiModePopClose();
    });
    apiRoleRefresh();
}

apiRoleBind();
