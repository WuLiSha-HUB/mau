// ═══════════════════════════════════════════
// chat/apirole.js —— 现用的运行模式标签（侧翼件）
//
// 定位：顶栏 `[端点：模型：思考]` 标签的**唯一实现处**——只显模式本体（无「运行模式」四字、无小三角）。
// 交互：左键点击 = 默认运行模式 ⇄ 备用运行模式（会话级角色，兼清本猫独立设置）；右键 = 两栏小窗：
//       上栏 当前使用的运行模式（跟随 / 独立 徽标 · 运行模式 / 模型 / 思考 本猫调整）；
//       下栏 全部运行模式（一键设默认 / 设备用 / 取消备用 · 本猫用此方案 · 行内编辑）。
// 数据源：GET  /api/v1/api-role → {role, active, modeId, modeLabel, endpointName, model, thinking, mountLevel,
//         baseMountId, projectMount, toolPack, toolPacks:[{id,name}], override, catModeId, independent, catModel, catThinking,
//         modes:[…{modeId, endpointName, model, thinking, mountLevel, baseMountId, projectMount, toolPack, label, isDefault, isBackup}],
//         endpoints:[{endpointName, models}]} · GET /api/v1/inject-profiles（基础挂载下拉：前文方案池）
// 写面：  POST /api/v1/api-role/toggle（默认 ⇄ 备用）· POST /api/v1/api-mode {modeId}（会话级选定；空串 = 清除）
//         · POST /api/v1/api-mode/cat {modeId, model, thinking}（本猫独立：modeId 非空 = 选定该方案；
//           三字段全空 = 清除回到跟随）
//         · POST /api/v1/llm-modes/default {modeId} · POST /api/v1/llm-modes/backup {modeId}（空 = 取消备用）
//         · POST /api/v1/llm-modes/edit {modeId, endpointName, model, thinking, mountLevel, baseMountId, projectMount, toolPack}
//           （行内编辑 · 上栏 基础挂载 / 项目挂载 / L3挂载 / 工具包 change 即提交——模式级）
// 失败面：读取失败回落占位并出声（不静默显示假值）；写入失败出声（不静默翻转）。
// ═══════════════════════════════════════════

/// 最近一次读取的运行模式状态（下拉数据源 + 当前选中判据）
var apiRoleState = {
    active: false, modeId: '', modeLabel: '', endpointName: '', model: '', thinking: '',
    mountLevel: 0, baseMountId: '', projectMount: '', toolPack: '',
    override: '', catModeId: '', independent: false, catModel: '', catThinking: '',
    role: '主要', modes: [], endpoints: [], toolPacks: [], injectDirty: false
};

/// 前文方案池（运行模式「基础挂载」下拉数据源——GET /api/v1/inject-profiles）
var apiRoleProfiles = [];
var apiRoleProfilesLoaded = false;

/// 读前文方案池——成功填 apiRoleProfiles；失败出声（保留空表，不清旧值）
function apiRoleProfilesRefresh() {
    return fetch('/api/v1/inject-profiles')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apiRoleProfiles = (d && Array.isArray(d.items)) ? d.items : [];
            apiRoleProfilesLoaded = true;
        })
        .catch(function (e) {
            apiRoleProfilesLoaded = true;
            if (typeof warn === 'function') { warn('前文方案池读取失败', e); }
        });
}

/// L3挂载档位文案（与配置页四档名同口径）
function apiRoleMountLabel(level) {
    if (level === 0) { return '无：不携带'; }
    if (level === 1) { return '普通：仅readme'; }
    if (level === 2) { return '专家：L3主目录'; }
    return '精通：L3全目录+skill';
}

/// L3挂载下拉——0 无：不携带 / 1 普通：仅readme / 2 专家：L3主目录 / 3 精通：L3全目录+skill
function apiRoleMountLevelControl(current) {
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    var values = [0, 1, 2, 3];
    for (var i = 0; i < values.length; i++) {
        var opt = document.createElement('option');
        opt.value = String(values[i]);
        opt.textContent = apiRoleMountLabel(values[i]);
        if (Number(current || 0) === values[i]) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

/// 基础挂载下拉——首项空（未设——用猫自身前文）+ 前文方案池（Mau默认 等）
function apiRoleBaseMountControl(current) {
    var value = (typeof current === 'string') ? current : '';
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    var noneOpt = document.createElement('option');
    noneOpt.value = '';
    noneOpt.textContent = '（未设——用猫自身前文）';
    if (value === '') { noneOpt.selected = true; }
    sel.appendChild(noneOpt);
    var matched = (value === '');
    for (var i = 0; i < apiRoleProfiles.length; i++) {
        var p = apiRoleProfiles[i];
        var opt = document.createElement('option');
        opt.value = p.id;
        opt.textContent = p.name || p.id;
        if (p.id === value) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched) {
        var extra = document.createElement('option');
        extra.value = value;
        extra.textContent = value + '（不在方案池）';
        extra.selected = true;
        sel.appendChild(extra);
    }
    return sel;
}

/// 项目挂载范围五档文案（与配置页同口径）
function apiRoleProjectMountLabel(value) {
    if (value === 'none') { return '无：不带档案与Job'; }
    if (value === 'readme') { return 'readme：项目readme+Jobreadme'; }
    if (value === 'project') { return 'project：仅Project档案'; }
    if (value === 'l2job') { return 'L2Job：仅Job三件'; }
    return '完整：档案+Job';
}

/// 项目挂载范围下拉——无 / readme / project / L2Job / 完整（"" 缺省 = 完整）
function apiRoleProjectMountControl(current) {
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    var values = ['none', 'readme', 'project', 'l2job', 'full'];
    var value = (typeof current === 'string' && current.length > 0) ? current : 'full';
    for (var i = 0; i < values.length; i++) {
        var opt = document.createElement('option');
        opt.value = values[i];
        opt.textContent = apiRoleProjectMountLabel(values[i]);
        if (values[i] === value) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

/// 工具包下拉——跟随本猫（""）/ Mau CLI / 各厂商包（选项 = api-role.toolPacks）
function apiRoleToolPackControl(current) {
    var sel = document.createElement('select');
    sel.className = 'apirole-pop-input';
    var value = (typeof current === 'string') ? current : '';
    var list = Array.isArray(apiRoleState.toolPacks) ? apiRoleState.toolPacks : [];
    if (list.length === 0) {
        list = [{ id: '', name: '跟随本猫' }, { id: 'mau', name: 'Mau CLI' }];
    }
    var matched = false;
    for (var i = 0; i < list.length; i++) {
        var opt = document.createElement('option');
        opt.value = list[i].id;
        opt.textContent = list[i].name || list[i].id || '跟随本猫';
        if (list[i].id === value) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched) {
        var extra = document.createElement('option');
        extra.value = value;
        extra.textContent = value + '（不在池）';
        extra.selected = true;
        sel.appendChild(extra);
    }
    return sel;
}

/// 标签文本——只显模式本体（端点：模型：思考）；未命中运行模式回落空串（调用方给占位）
function apiRoleText(d) {
    if (!d || !d.active || !d.modeLabel) {
        return '';
    }
    return d.modeLabel;
}

/// 投影——文本 + 备用态类（role=备用）；元素缺失零动作
function apiRoleRender(d) {
    // 注入报告紫区「还原默认」按钮可见性——本猫有修改（独立态）才显示（本文件是独立态刷新面）
    if (typeof irRestoreDefaultSync === 'function') { irRestoreDefaultSync(); }
    // 注入报告紫区「已修改，新会话生效」提示 + 「立刻生效」按钮可见性（injectDirty = 注入面落后于生效模式）
    if (typeof irDirtySync === 'function') { irDirtySync(); }
    // 注入报告紫区 运行模式（端点）/ 当前模型 下拉选项补全（apiRoleState.endpoints 刷新面）
    if (typeof irRoleSelectsSync === 'function') { irRoleSelectsSync(); }
    var node = document.getElementById('chatApiRole');
    if (!node) {
        return;
    }
    var main = node.querySelector('.apirole-main');
    if (main) {
        var text = apiRoleText(d);
        main.textContent = (text.length > 0) ? text : '—';
    }
    // 备用态 = 绿（与 API 池备用标记同色系）；本猫独立（非备用）= 紫（--ch-identity）——备用优先
    var isBackup = !!(d && d.role === '备用');
    node.classList.toggle('backup', isBackup);
    node.classList.toggle('independent', !!(d && d.independent) && !isBackup);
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
                mountLevel: (d && typeof d.mountLevel === 'number') ? d.mountLevel : 0,
                baseMountId: (d && typeof d.baseMountId === 'string') ? d.baseMountId : '',
                projectMount: (d && typeof d.projectMount === 'string') ? d.projectMount : '',
                toolPack: (d && typeof d.toolPack === 'string') ? d.toolPack : '',
                override: (d && typeof d.override === 'string') ? d.override : '',
                catModeId: (d && typeof d.catModeId === 'string') ? d.catModeId : '',
                independent: !!(d && d.independent),
                catModel: (d && typeof d.catModel === 'string') ? d.catModel : '',
                catThinking: (d && typeof d.catThinking === 'string') ? d.catThinking : '',
                role: (d && typeof d.role === 'string') ? d.role : '主要',
                modes: (d && Array.isArray(d.modes)) ? d.modes : [],
                endpoints: (d && Array.isArray(d.endpoints)) ? d.endpoints : [],
                toolPacks: (d && Array.isArray(d.toolPacks)) ? d.toolPacks : [],
                injectDirty: !!(d && d.injectDirty)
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

/// 端点别名清单（LLM API 池——模式编辑的端点下拉源）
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

/// 本猫选定运行模式方案 / 清除——POST /api/v1/api-mode/cat（modeId 空 = 清除本猫独立设置 → 跟随）
// 下栏「本猫用此方案」与上栏「运行模式」下拉共用（均为本猫独立·新会话保持）
function apiModeCatSelect(modeId) {
    var value = (typeof modeId === 'string') ? modeId : '';
    return fetch('/api/v1/api-mode/cat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: value, model: '', thinking: '' })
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

/// 跟随——清会话级选定 + 本猫独立设置（上栏「独立」徽标 / 「清除本猫调整」共用）
// 还原回默认运行模式（角色 默认 / 备用 仍按左键切换）
function apiModeFollow() {
    var msgEl = document.getElementById('apiPopMsg');
    var chain = Promise.resolve();
    if (apiRoleState.override !== '') {
        chain = chain.then(function () {
            return fetch('/api/v1/api-mode', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ modeId: '' })
            });
        });
    }
    return chain
        .then(function () {
            return fetch('/api/v1/api-mode/cat', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ modeId: '', model: '', thinking: '' })
            });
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

/// 上栏 模型 / 思考 change 即提交——本猫调整（落 cat.cfg，新会话保持；改动立即应用，无保存按钮）
// 跟随态下把值改回模式自身 = 无调整 → 不提交（保持跟随）；无生效模式时出声。
function apiModeCatApply() {
    var msgEl = document.getElementById('apiPopMsg');
    if (!apiRoleState.active || apiRoleState.modeId === '') {
        if (msgEl) { msgEl.textContent = '无生效运行模式（配置页 → 运行模式 添加）'; }
        return;
    }
    var modelEl = document.getElementById('apiPopModel');
    var thinkEl = document.getElementById('apiPopThinking');
    var model = modelEl ? String(modelEl.value).trim() : '';
    var thinking = thinkEl ? thinkEl.value : '';
    if (!apiRoleState.independent) {
        var cur = null;
        for (var i = 0; i < apiRoleState.modes.length; i++) {
            var m = apiRoleState.modes[i];
            if (m && m.modeId === apiRoleState.modeId) { cur = m; break; }
        }
        if (cur && model === (cur.model || '') && thinking === (cur.thinking || '')) {
            return; // 未调整——保持跟随
        }
    }
    var payload = { modeId: apiRoleState.modeId, model: model, thinking: thinking };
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

/// 上栏 L3挂载 / 基础挂载 change 即提交——模式级字段（POST /api/v1/llm-modes/edit，全字段整行送）
// 取 apiRoleState.modes 里当前生效模式的原值（端点 / 模型 / 思考——不经本猫调整覆盖）。
function apiModeActiveMountApply() {
    var msgEl = document.getElementById('apiPopMsg');
    var m = null;
    for (var i = 0; i < apiRoleState.modes.length; i++) {
        if (apiRoleState.modes[i] && apiRoleState.modes[i].modeId === apiRoleState.modeId) {
            m = apiRoleState.modes[i];
            break;
        }
    }
    if (!m) {
        if (msgEl) { msgEl.textContent = '无生效运行模式（配置页 → 运行模式 添加）'; }
        return;
    }
    var mountEl = document.getElementById('apiPopMountLevel');
    var baseEl = document.getElementById('apiPopBaseMount');
    var projectEl = document.getElementById('apiPopProjectMount');
    var toolPackEl = document.getElementById('apiPopToolPack');
    var payload = {
        modeId: m.modeId,
        endpointName: m.endpointName || '',
        model: m.model || '',
        thinking: m.thinking || 'high',
        mountLevel: mountEl ? (parseInt(mountEl.value, 10) || 0) : (m.mountLevel || 0),
        baseMountId: baseEl ? baseEl.value : (m.baseMountId || ''),
        projectMount: projectEl ? projectEl.value : (m.projectMount || 'full'),
        toolPack: toolPackEl ? toolPackEl.value : (m.toolPack || '')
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
                if (typeof warn === 'function') { warn('模式挂载保存失败', res.error || ''); }
                return;
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (msgEl) { msgEl.textContent = '请求失败: ' + e.message; }
            if (typeof warn === 'function') { warn('模式挂载保存失败', e); }
        });
}

/// 一键设默认模式——POST /api/v1/llm-modes/default
function apiModeSetDefault(modeId) {
    return fetch('/api/v1/llm-modes/default', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: modeId })
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false && typeof warn === 'function') {
                warn('设默认模式失败', res.error || '');
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('设默认模式失败', e); }
        });
}

/// 一键设备用 / 取消备用（modeId 空 = 取消备用）——POST /api/v1/llm-modes/backup
function apiModeSetBackup(modeId) {
    return fetch('/api/v1/llm-modes/backup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: modeId })
    })
        .then(function (r) { return r.json(); })
        .then(function (res) {
            if (res && res.ok === false && typeof warn === 'function') {
                warn('设备用模式失败', res.error || '');
            }
            return apiRoleRefresh();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('设备用模式失败', e); }
        });
}

/// 模式行内编辑保存——写回 /api/v1/llm-modes/edit（modeId + 端点别名 + 模型 + 思考）
function apiModeDefaultSave(modeId) {
    var endEl = document.getElementById('apiPopDefEndpoint');
    var modelEl = document.getElementById('apiPopDefModel');
    var thinkEl = document.getElementById('apiPopDefThinking');
    var msgEl = document.getElementById('apiPopDefMsg');
    if (!endEl || !modelEl || !thinkEl) {
        return;
    }
    var mountEl = document.getElementById('apiPopDefMountLevel');
    var baseEl = document.getElementById('apiPopDefBaseMount');
    var projectEl = document.getElementById('apiPopDefProjectMount');
    var toolPackEl = document.getElementById('apiPopDefToolPack');
    var payload = {
        modeId: modeId,
        endpointName: endEl.value.trim(),
        model: modelEl.value.trim(),
        thinking: thinkEl.value,
        mountLevel: mountEl ? (parseInt(mountEl.value, 10) || 0) : 0,
        baseMountId: baseEl ? baseEl.value : '',
        projectMount: projectEl ? projectEl.value : 'full',
        toolPack: toolPackEl ? toolPackEl.value : ''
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
                if (typeof warn === 'function') { warn('模式保存失败', res.error || ''); }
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

/// 下栏模式行——标签 + 默认 / 备用标记 + 一键 设默认 / 设备用(取消备用) / 本猫用此方案 / 编辑
function apiModeListRow(mode) {
    var row = document.createElement('div');
    row.className = 'apirole-mode-row';
    if (mode && mode.modeId) {
        row.setAttribute('data-mode-id', mode.modeId);
    }

    var line = document.createElement('div');
    line.className = 'apirole-mode-line';
    var label = document.createElement('span');
    label.className = 'apirole-mode-label';
    label.textContent = (typeof mode.label === 'string' && mode.label.length > 0)
        ? mode.label
        : (mode.endpointName + '：' + mode.model + '：' + mode.thinking);
    line.appendChild(label);
    if (mode.isDefault) {
        var defTag = document.createElement('span');
        defTag.className = 'apirole-mode-tag default';
        defTag.textContent = '默认';
        line.appendChild(defTag);
    }
    if (mode.isBackup) {
        var bakTag = document.createElement('span');
        bakTag.className = 'apirole-mode-tag backup';
        bakTag.textContent = '备用';
        line.appendChild(bakTag);
    }
    row.appendChild(line);

    var actions = document.createElement('div');
    actions.className = 'apirole-pop-actions';
    if (!mode.isDefault) {
        var setDef = document.createElement('button');
        setDef.className = 'apirole-pop-btn';
        setDef.textContent = '设默认';
        setDef.onclick = function () { apiModeSetDefault(mode.modeId); };
        actions.appendChild(setDef);
    }
    if (mode.isBackup) {
        var unBak = document.createElement('button');
        unBak.className = 'apirole-pop-btn';
        unBak.textContent = '取消备用';
        unBak.onclick = function () { apiModeSetBackup(''); };
        actions.appendChild(unBak);
    } else if (!mode.isDefault) {
        var setBak = document.createElement('button');
        setBak.className = 'apirole-pop-btn';
        setBak.textContent = '设备用';
        setBak.onclick = function () { apiModeSetBackup(mode.modeId); };
        actions.appendChild(setBak);
    }
    var useBtn = document.createElement('button');
    useBtn.className = 'apirole-pop-btn';
    useBtn.textContent = '本猫用此方案';
    useBtn.onclick = function () { apiModeCatSelect(mode.modeId); };
    actions.appendChild(useBtn);

    var editBtn = document.createElement('button');
    editBtn.className = 'apirole-pop-btn';
    editBtn.textContent = '编辑';
    editBtn.onclick = function () { apiModeRowEdit(row, mode); };
    actions.appendChild(editBtn);
    row.appendChild(actions);
    return row;
}

/// 行内编辑框（一次只开一个）——端点别名 + 模型 + 思考 + 保存模式
function apiModeRowEdit(row, mode) {
    if (!row || !mode) {
        return;
    }
    var existing = row.querySelector('.apirole-mode-edit');
    if (existing) {
        existing.remove();
        return;
    }
    var panel = document.getElementById('apiModePop');
    if (panel) {
        var opens = panel.querySelectorAll('.apirole-mode-edit');
        for (var i = 0; i < opens.length; i++) { opens[i].remove(); }
    }
    var box = document.createElement('div');
    box.className = 'apirole-mode-edit';

    var endSel = document.createElement('select');
    endSel.id = 'apiPopDefEndpoint';
    endSel.className = 'apirole-pop-input';
    var endNames = apiRoleEndpointNames();
    if (mode.endpointName && endNames.indexOf(mode.endpointName) < 0) {
        endNames.push(mode.endpointName);
    }
    for (var k = 0; k < endNames.length; k++) {
        var eOpt = document.createElement('option');
        eOpt.value = endNames[k];
        eOpt.textContent = endNames[k];
        if (endNames[k] === mode.endpointName) { eOpt.selected = true; }
        endSel.appendChild(eOpt);
    }
    box.appendChild(apiModePopRow('端点别名', endSel));

    var modelCtl = apiRoleModelControl(mode.model, apiRoleEndpointModels(mode.endpointName));
    modelCtl.id = 'apiPopDefModel';
    box.appendChild(apiModePopRow('模型', modelCtl));

    var thinkCtl = apiModeThinkingControl(mode.thinking || 'high');
    thinkCtl.id = 'apiPopDefThinking';
    box.appendChild(apiModePopRow('思考', thinkCtl));

    var baseCtl = apiRoleBaseMountControl(mode.baseMountId || '');
    baseCtl.id = 'apiPopDefBaseMount';
    box.appendChild(apiModePopRow('基础挂载', baseCtl));

    var projectCtl = apiRoleProjectMountControl(mode.projectMount || 'full');
    projectCtl.id = 'apiPopDefProjectMount';
    box.appendChild(apiModePopRow('项目挂载', projectCtl));

    var mountCtl = apiRoleMountLevelControl(mode.mountLevel || 0);
    mountCtl.id = 'apiPopDefMountLevel';
    box.appendChild(apiModePopRow('L3挂载', mountCtl));

    var toolPackCtl = apiRoleToolPackControl(mode.toolPack || '');
    toolPackCtl.id = 'apiPopDefToolPack';
    box.appendChild(apiModePopRow('工具包', toolPackCtl));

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

    var actions = document.createElement('div');
    actions.className = 'apirole-pop-actions';
    var saveBtn = document.createElement('button');
    saveBtn.className = 'apirole-pop-btn primary';
    saveBtn.textContent = '保存模式';
    saveBtn.onclick = function () { apiModeDefaultSave(mode.modeId); };
    actions.appendChild(saveBtn);
    var msg = document.createElement('span');
    msg.id = 'apiPopDefMsg';
    msg.className = 'apirole-pop-msg';
    actions.appendChild(msg);
    box.appendChild(actions);
    row.appendChild(box);
}

/// 展开运行模式小窗——上下两栏：上栏 当前使用的运行模式（跟随 / 独立 · 本猫调整）；下栏 全部运行模式
function apiModePopShow() {
    var panel = apiModePop();
    panel.textContent = '';
    panel.style.display = 'flex';
    apiModePopPlace(panel);

    // ── 上栏：当前使用的运行模式（跟随 / 独立 徽标 · 本猫调整——新会话保持） ──
    var sec1 = document.createElement('div');
    sec1.className = 'apirole-pop-sec';
    var head1 = document.createElement('div');
    head1.className = 'apirole-pop-head';
    var headText = document.createElement('span');
    headText.textContent = '当前使用的运行模式';
    head1.appendChild(headText);
    var badge = document.createElement('button');
    badge.id = 'apiPopFollow';
    badge.className = 'apirole-pop-badge' + (apiRoleState.independent ? ' independent' : '');
    badge.textContent = apiRoleState.independent ? '独立' : '跟随';
    badge.title = apiRoleState.independent
        ? '独立（本猫有调整）——点击回到跟随：清本猫调整 · 还原回默认运行模式'
        : '跟随（未修改——按默认 / 备用角色解析）';
    if (apiRoleState.independent) {
        badge.onclick = apiModeFollow;
    }
    head1.appendChild(badge);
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
    modeSel.addEventListener('change', function () { apiModeCatSelect(this.value); });
    sec1.appendChild(apiModePopRow('运行模式', modeSel));

    var boundModels = apiRoleEndpointModels(apiRoleState.endpointName);
    var modelCtl = apiRoleModelControl(apiRoleState.model, boundModels);
    modelCtl.id = 'apiPopModel';
    modelCtl.addEventListener('change', apiModeCatApply);
    sec1.appendChild(apiModePopRow('模型', modelCtl));

    var thinkCtl = apiModeThinkingControl(apiRoleState.thinking || 'high');
    thinkCtl.id = 'apiPopThinking';
    thinkCtl.addEventListener('change', apiModeCatApply);
    sec1.appendChild(apiModePopRow('思考', thinkCtl));

    var baseCtl = apiRoleBaseMountControl(apiRoleState.baseMountId || '');
    baseCtl.id = 'apiPopBaseMount';
    baseCtl.title = '基础挂载（前文方案 · 模式级——改的是该运行模式自身）';
    baseCtl.addEventListener('change', apiModeActiveMountApply);
    sec1.appendChild(apiModePopRow('基础挂载', baseCtl));

    var projectCtl = apiRoleProjectMountControl(apiRoleState.projectMount || 'full');
    projectCtl.id = 'apiPopProjectMount';
    projectCtl.title = '项目挂载（挂载项目时带哪些项目面 · 模式级——改的是该运行模式自身）';
    projectCtl.addEventListener('change', apiModeActiveMountApply);
    sec1.appendChild(apiModePopRow('项目挂载', projectCtl));

    var mountCtl = apiRoleMountLevelControl(apiRoleState.mountLevel || 0);
    mountCtl.id = 'apiPopMountLevel';
    mountCtl.title = 'L3挂载（模式级——改的是该运行模式自身）';
    mountCtl.addEventListener('change', apiModeActiveMountApply);
    sec1.appendChild(apiModePopRow('L3挂载', mountCtl));

    var toolPackCtl = apiRoleToolPackControl(apiRoleState.toolPack || '');
    toolPackCtl.id = 'apiPopToolPack';
    toolPackCtl.title = '工具包（模式级——改的是该运行模式自身）';
    toolPackCtl.addEventListener('change', apiModeActiveMountApply);
    sec1.appendChild(apiModePopRow('工具包', toolPackCtl));

    var actions1 = document.createElement('div');
    actions1.className = 'apirole-pop-actions';
    var msg1 = document.createElement('span');
    msg1.id = 'apiPopMsg';
    msg1.className = 'apirole-pop-msg';
    actions1.appendChild(msg1);
    sec1.appendChild(actions1);
    panel.appendChild(sec1);

    // ── 下栏：全部运行模式（一键 设默认 / 设备用 / 取消备用 / 本猫用此方案 / 行内编辑） ──
    var sec2 = document.createElement('div');
    sec2.className = 'apirole-pop-sec';
    var head2 = document.createElement('div');
    head2.className = 'apirole-pop-head';
    head2.textContent = '运行模式（设默认 / 备用 · 本猫用此方案）';
    sec2.appendChild(head2);

    if (modes.length === 0) {
        var none = document.createElement('div');
        none.className = 'apirole-pop-msg';
        none.textContent = '未配置运行模式（配置页 → 运行模式 添加）';
        sec2.appendChild(none);
        panel.appendChild(sec2);
        return;
    }
    for (var j = 0; j < modes.length; j++) {
        sec2.appendChild(apiModeListRow(modes[j]));
    }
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
        // 前文方案池（基础挂载下拉数据源）——读完重绘（先开窗再补选项，不等网络）
        apiRoleProfilesRefresh().then(function () {
            var p = document.getElementById('apiModePop');
            if (p && p.style.display === 'flex') { apiModePopShow(); }
        });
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
