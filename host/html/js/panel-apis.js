// CH4 外观层——panel-apis.js：LLM API 池管理（config 页签）——panel.js 拆分（2026-09-08 体量治理）
// 依赖：app.js + panel.js 先加载（全局状态已就位）；本文件承载 API 池的列表（行内编辑）+ 新建 + 删除 + 连通性测试
// 2026-10-01 行内编辑轮：行内「编辑」按钮撤除——可编辑列直接在格内改（配置 ID 只读）；未改动 / 清空 = 不改动（不发请求）
// 2026-10-01 默认列轮：★ 独立为最左「默认」列——紫星=当前默认 / 灰星=非默认；「设为默认 / 已是默认」随星同列（原在操作列）
// 2026-10-01 备用轮：同列增「设为备用 / 取消备用」——绿菱 ◈=当前备用；默认与备用互斥（默认行不出备用入口）
// A299：QQ Bot 池整段撤除（QQ 域从宿主移除）——本文件回归纯 LLM API 面；QQ 侧复用点见 QQBotB 适配文档

// [段14] M3b LLM API 池管理（config 页签——行内编辑 + 新建 + 删除；key 掩码）
var apisTableBody = document.querySelector('#apisTable tbody');
var apisMsgEl = document.getElementById('apisMsg');

function loadApis() {
    fetch('/api/v1/llm-apis')
        .then(function (r) { return r.json(); })
        .then(function (d) { renderApis(d.items || []); })
        .catch(function () { apisMsgEl.textContent = 'API 池加载失败——宿主未运行？'; });
}

function renderApis(items) {
    apisTableBody.textContent = '';
    apisMsgEl.textContent = items.length + ' 组配置';
    apiModelsByName = {};
    for (var i = 0; i < items.length; i++) {
        if (items[i] && items[i].displayName) {
            apiModelsByName[items[i].displayName] = Array.isArray(items[i].models) ? items[i].models : [];
        }
        renderApiRow(items[i]);
    }
    syncApiNamePlaceholder(items);
    syncModeDatalists();
    if (lastModesItems.length > 0) { renderModes(lastModesItems); }
}

// 端点别名 → 测试绑定模型（运行模式模型下拉候选源）——renderApis / renderModes 共用
var apiModelsByName = {};
// 最近一次运行模式列表（端点绑定模型变化后重绘用）
var lastModesItems = [];
// 最近一次运行模式响应带的工具包选项（/api/v1/llm-modes toolPacks——工具包列下拉数据源）
var lastToolPacks = [];

// 工具包下拉选项（跟随本猫 "" + mau + 厂商包）——空清单回落最小两项
function toolPackChoiceList() {
    if (lastToolPacks.length > 0) { return lastToolPacks; }
    return [{ id: '', name: '跟随本猫' }, { id: 'mau', name: 'Mau CLI' }];
}

// 添加表单「工具包」下拉——选项 = 工具包池（首项 跟随本猫）
function syncModeToolPackOptions() {
    var sel = document.getElementById('modeNewToolPack');
    if (!sel) { return; }
    var prev = sel.value;
    sel.textContent = '';
    var list = toolPackChoiceList();
    for (var i = 0; i < list.length; i++) {
        var opt = document.createElement('option');
        opt.value = list[i].id;
        opt.textContent = list[i].name || list[i].id || '跟随本猫';
        sel.appendChild(opt);
    }
    sel.value = prev;
    if (sel.value !== prev) { sel.value = ''; }
}

// 默认端点别名基名——空名新建时后端落的名字（与 host/admin/llmapi.go 同规则）
var API_DEFAULT_NAME_BASE = '默认端点';

// 下一个可用默认端点别名——空名新建的灰字默认名（占用时 默认端点(1) …）
function nextDefaultApiName(items) {
    var used = {};
    for (var i = 0; i < (items || []).length; i++) {
        if (items[i] && items[i].displayName) { used[items[i].displayName] = true; }
    }
    if (!used[API_DEFAULT_NAME_BASE]) { return API_DEFAULT_NAME_BASE; }
    for (var n = 1; n < 1000; n++) {
        var name = API_DEFAULT_NAME_BASE + '(' + n + ')';
        if (!used[name]) { return name; }
    }
    return API_DEFAULT_NAME_BASE;
}

// 空名新建的灰字默认名——placeholder 随池内占用刷新（留空直接提交 = 用这个名字）
function syncApiNamePlaceholder(items) {
    var nameEl = document.getElementById('apiNewName');
    if (nameEl) { nameEl.placeholder = nextDefaultApiName(items); }
}

// 运行模式添加表单——端点别名下拉（选项 = LLM API 池端点）；模型 datalist 来自该端点测试绑定
function syncModeDatalists() {
    var endSel = document.getElementById('modeNewEndpoint');
    if (endSel) {
        var prev = endSel.value;
        endSel.textContent = '';
        // 空选项 = 不选端点（配合空模型 = 全空提交 → 复制默认模式）
        var emptyOpt = document.createElement('option');
        emptyOpt.value = '';
        emptyOpt.textContent = '（不选——复制默认模式）';
        endSel.appendChild(emptyOpt);
        var names = Object.keys(apiModelsByName);
        for (var i = 0; i < names.length; i++) {
            var opt = document.createElement('option');
            opt.value = names[i];
            opt.textContent = names[i];
            endSel.appendChild(opt);
        }
        if (prev && names.indexOf(prev) >= 0) { endSel.value = prev; }
    }
    var modelList = document.getElementById('modeModelList');
    if (modelList) {
        modelList.textContent = '';
        var endEl = document.getElementById('modeNewEndpoint');
        var bound = apiModelsByName[endEl ? endEl.value.trim() : ''] || [];
        for (var j = 0; j < bound.length; j++) {
            var mo = document.createElement('option');
            mo.value = bound[j];
            modelList.appendChild(mo);
        }
    }
}

// 行内模型字段——端点有测试绑定模型时用下拉（快速选，不再手填）；无绑定回落文本输入
function buildModeModelField(current, bound) {
    var value = current || '';
    var names = [];
    for (var i = 0; i < (bound || []).length; i++) {
        if (bound[i]) { names.push(bound[i]); }
    }
    if (names.length === 0) {
        return cellInput(value, '模型（先测试绑定）');
    }
    if (value && names.indexOf(value) < 0) { names.push(value); }
    var sel = document.createElement('select');
    sel.style.width = '100%';
    for (var j = 0; j < names.length; j++) {
        var opt = document.createElement('option');
        opt.value = names[j];
        opt.textContent = names[j];
        if (names[j] === value) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

// 行内端点字段——LLM API 池端点下拉（当前值不在池内时并入，防丢现值）
function buildModeEndpointField(current) {
    var value = current || '';
    var names = Object.keys(apiModelsByName);
    if (value && names.indexOf(value) < 0) { names.push(value); }
    var sel = document.createElement('select');
    sel.className = 'input-mini';
    sel.style.width = '100%';
    for (var i = 0; i < names.length; i++) {
        var opt = document.createElement('option');
        opt.value = names[i];
        opt.textContent = names[i];
        if (names[i] === value) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

// 行内挂载档位字段——L3挂载（项目挂载档位；0 无：不携带 / 1 普通：仅readme / 2 专家：L3主目录 / 3 精通：L3全目录+skill）
function buildModeMountField(current) {
    var sel = document.createElement('select');
    sel.style.width = '100%';
    var opts = [['0', '无：不携带'], ['1', '普通：仅readme'], ['2', '专家：L3主目录'], ['3', '精通：L3全目录+skill']];
    for (var i = 0; i < opts.length; i++) {
        var opt = document.createElement('option');
        opt.value = opts[i][0];
        opt.textContent = opts[i][1];
        if (String(current || 0) === opts[i][0]) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

// 行内项目挂载范围字段——无 / readme / project / L2Job / 完整（挂载项目时带哪些项目面；与 L3挂载正交）
function buildProjectMountField(current) {
    var sel = document.createElement('select');
    sel.style.width = '100%';
    var opts = [
        ['none', '无：不带档案与Job'],
        ['readme', 'readme：项目readme+Jobreadme'],
        ['project', 'project：仅Project档案'],
        ['l2job', 'L2Job：仅Job三件'],
        ['full', '完整：档案+Job']
    ];
    var value = current || 'full';
    for (var i = 0; i < opts.length; i++) {
        var opt = document.createElement('option');
        opt.value = opts[i][0];
        opt.textContent = opts[i][1];
        if (opts[i][0] === value) { opt.selected = true; }
        sel.appendChild(opt);
    }
    return sel;
}

// 行内工具包字段——跟随本猫（""）/ Mau CLI / 各厂商包（选项 = /api/v1/llm-modes 的 toolPacks）
function buildToolPackField(current) {
    var sel = document.createElement('select');
    sel.style.width = '100%';
    var value = (typeof current === 'string') ? current : '';
    var list = toolPackChoiceList();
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

// 前文方案池（基础挂载）——运行模式「基础挂载」下拉数据源（GET /api/v1/inject-profiles）
var injectProfiles = [];

// 方案池赋值 + 重绘（唯一写入点）——loadInjectProfiles 与 panel-catcfg 新建 / 删除 / 保存方案后的
// loadTplProfiles 共用：配置页新建前文方案后运行模式表「基础挂载」下拉即时含新方案（不整页刷新）
function setInjectProfiles(items) {
    injectProfiles = Array.isArray(items) ? items : [];
    syncModeBaseMountOptions();
    if (lastModesItems.length > 0) { renderModes(lastModesItems); }
}

function loadInjectProfiles() {
    return fetch('/api/v1/inject-profiles')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            setInjectProfiles((d && Array.isArray(d.items)) ? d.items : []);
        })
        .catch(function () { injectProfiles = []; });
}

// 添加表单「基础挂载」下拉——选项 = 前文方案池（首项空 = 未设——沿用猫自身前文）
function syncModeBaseMountOptions() {
    var sel = document.getElementById('modeNewBaseMount');
    if (!sel) { return; }
    var prev = sel.value;
    sel.textContent = '';
    var noneOpt = document.createElement('option');
    noneOpt.value = '';
    noneOpt.textContent = '基础挂载（未设）';
    sel.appendChild(noneOpt);
    for (var i = 0; i < injectProfiles.length; i++) {
        var opt = document.createElement('option');
        opt.value = injectProfiles[i].id;
        opt.textContent = injectProfiles[i].name || injectProfiles[i].id;
        sel.appendChild(opt);
    }
    if (prev && sel.querySelector('option[value="' + prev + '"]')) { sel.value = prev; }
}

// 行内基础挂载字段——前文方案下拉（空 = 未设——沿用猫自身前文；Mau默认 = 模板那套加载包 + 前文 List）
function buildBaseMountField(current) {
    var value = current || '';
    var sel = document.createElement('select');
    sel.style.width = '100%';
    var noneOpt = document.createElement('option');
    noneOpt.value = '';
    noneOpt.textContent = '（未设——用猫自身前文）';
    if (value === '') { noneOpt.selected = true; }
    sel.appendChild(noneOpt);
    var matched = (value === '');
    for (var i = 0; i < injectProfiles.length; i++) {
        var p = injectProfiles[i];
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

// 行内文本输入框——撑满单元格（列宽由 thead 控制）
function cellInput(value, placeholder) {
    var inp = document.createElement('input');
    inp.className = 'input-mini';
    inp.style.width = '100%';
    inp.value = value;
    inp.placeholder = placeholder;
    return inp;
}

function renderApiRow(api) {
    var tr = document.createElement('tr');
    // 原值对照面——未改动 / 清空判据；inputs 供整行提交取值
    // 类型 / 模型不再填（运行模式接管）——该表只管 端点别名 / 端点 / 输出上限 / Key
    var cells = {
        displayName: api.displayName || '',
        endpoint: api.endpoint || '',
        maxOutputToken: (api.maxOutputToken > 0) ? String(api.maxOutputToken) : '',
        apiKey: api.apiKey || ''
    };
    var inputs = {};

    // 默认 / 备用列已移至「运行模式」区（该块只管端点与密钥）
    var tdName = document.createElement('td');
    tdName.style.color = 'var(--ch-identity)';
    inputs.displayName = cellInput(cells.displayName, '自填API端点别名');
    tdName.appendChild(inputs.displayName);
    tr.appendChild(tdName);

    var tdId = document.createElement('td');
    tdId.textContent = api.apiConfigId || '';
    tdId.style.color = 'var(--ch-fg-weak)';
    tdId.style.fontSize = '10px';
    tdId.style.wordBreak = 'break-all';
    tr.appendChild(tdId);

    var tdEndpoint = document.createElement('td');
    inputs.endpoint = cellInput(cells.endpoint, '端点 URL');
    tdEndpoint.appendChild(inputs.endpoint);
    tr.appendChild(tdEndpoint);

    var tdMaxOutputToken = document.createElement('td');
    inputs.maxOutputToken = cellInput(cells.maxOutputToken, '输出上限（留空=全局）');
    tdMaxOutputToken.appendChild(inputs.maxOutputToken);
    tr.appendChild(tdMaxOutputToken);

    var tdKey = document.createElement('td');
    inputs.apiKey = cellInput(cells.apiKey, api.hasKey ? '留空=不改' : '（未配置）');
    tdKey.appendChild(inputs.apiKey);
    tr.appendChild(tdKey);

    // 行内编辑接线——未改动 / 清空都不提交（清空回落原值）；类型 / 模型不再提交（后端保留原值）
    wireInlineEdit(inputs.displayName, cells.displayName, function () { submitApiEdit(api, cells, inputs, '端点别名'); });
    wireInlineEdit(inputs.endpoint, cells.endpoint, function () { submitApiEdit(api, cells, inputs, '端点'); });
    wireInlineEdit(inputs.apiKey, cells.apiKey, function () { submitApiEdit(api, cells, inputs, 'Key'); });
    // 输出上限——清空是有效改动（取消端点级上限 → 回落全局）；不走 wireInlineEdit（清空不回落原值）
    inputs.maxOutputToken.addEventListener('change', function () {
        var v = inputs.maxOutputToken.value.trim();
        if (v === cells.maxOutputToken) { return; }
        submitApiEdit(api, cells, inputs, '输出上限');
    });

    var tdOp = document.createElement('td');
    tdOp.style.whiteSpace = 'nowrap';
    var delBtn = document.createElement('button');
    delBtn.textContent = '删除';
    delBtn.className = 'btn-mini danger';
    delBtn.onclick = function () {
        if (!confirm('删除 API 配置「' + api.displayName + '」？引用它的猫将回退空配置。')) { return; }
        fetch('/api/v1/llm-apis/delete', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ apiConfigId: api.apiConfigId })
        })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                apisMsgEl.textContent = d.ok ? '已删除' : '删除失败: ' + d.error;
                loadApis();
            })
            .catch(function (e) {
                apisMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
            });
    };
    tdOp.appendChild(delBtn);
    tr.appendChild(tdOp);

    // 测试列（最右）——未测=「测试」；已测=「内容报告」（点击开弹窗看结果，弹窗内可重新测试）
    var tdTest = document.createElement('td');
    tdTest.style.whiteSpace = 'nowrap';
    var testBtn = document.createElement('button');
    applyProbeButtonState(api, testBtn);
    apiProbeBtns[api.apiConfigId] = testBtn;
    testBtn.onclick = function () {
        var cached = apiProbeCache[api.apiConfigId];
        if (cached) {
            openApiProbe(api, cached);
            return;
        }
        runApiProbe(api);
    };
    tdTest.appendChild(testBtn);
    tr.appendChild(tdTest);

    apisTableBody.appendChild(tr);
}

// 行内提交——整行字段一起送（后端按字段整体写入）；apiKey 未改动送空串（空=保留原 key）
// 类型 / 模型不送（配置页已不填——后端保留原值）
function submitApiEdit(api, cells, inputs, label) {
    var keyVal = inputs.apiKey.value.trim();
    var payload = {
        apiConfigId: api.apiConfigId,
        displayName: inputs.displayName.value.trim(),
        endpoint: inputs.endpoint.value.trim(),
        maxOutputToken: inputs.maxOutputToken.value.trim(),
        apiKey: keyVal === cells.apiKey ? '' : keyVal
    };
    apisMsgEl.textContent = '保存中…（' + label + '）';
    fetch('/api/v1/llm-apis/edit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apisMsgEl.textContent = d.ok ? ('已保存（' + label + '）') : '保存失败: ' + d.error;
            loadApis();
        })
        .catch(function (e) {
            apisMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 新建——底部表单（行内编辑后表单只承担新建；名称可留空 = 灰字默认名称直接新建；Key 可留空）
function apiSubmit() {
    var payload = {
        displayName: document.getElementById('apiNewName').value.trim(),
        endpoint: document.getElementById('apiNewEndpoint').value.trim(),
        maxOutputToken: document.getElementById('apiNewMaxOutputToken').value.trim(),
        apiKey: document.getElementById('apiNewKey').value.trim()
    };
    fetch('/api/v1/llm-apis', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apisMsgEl.textContent = d.ok ? '已新建' : '失败: ' + d.error;
            if (d.ok) {
                document.getElementById('apiNewName').value = '';
                document.getElementById('apiNewEndpoint').value = '';
                document.getElementById('apiNewMaxOutputToken').value = '';
                document.getElementById('apiNewKey').value = '';
                loadApis();
            }
        })
        .catch(function (e) {
            apisMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 设为默认——POST /api/v1/llm-apis/default（默认端点：QuickCat 语料面与未显式配置的猫固定走它；切换立即生效）
function setDefaultApi(api) {
    fetch('/api/v1/llm-apis/default', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiConfigId: api.apiConfigId })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apisMsgEl.textContent = d.ok ? '默认端点已切换: ' + api.displayName : '失败: ' + d.error;
            loadApis();
        })
        .catch(function (e) {
            apisMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 设为备用 / 取消备用——POST /api/v1/llm-apis/backup（唯一备用；与默认互斥——默认端点后端拒绝）
// 备用语义：会话遇上游异常时临时切换的候选站（探测判据成立才切；180 秒后自动回默认）
function setBackupApi(api, clear) {
    var payload = { apiConfigId: clear ? '' : api.apiConfigId };
    fetch('/api/v1/llm-apis/backup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d.ok) {
                apisMsgEl.textContent = clear ? '已取消备用端点' : ('备用端点已设为: ' + api.displayName);
            } else {
                apisMsgEl.textContent = '失败: ' + d.error;
            }
            loadApis();
        })
        .catch(function (e) {
            apisMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// [段14b] 运行模式池管理（config 页签——端点名称 + 模型 + 思考 打包配置）
// 默认 / 备用标记在此（原 LLM API 池「默认/备用」列迁入）；会话页顶栏「现用的运行模式」即本表。
var modesTableBody = document.querySelector('#modesTable tbody');
var modesMsgEl = document.getElementById('modesMsg');

function loadModes() {
    fetch('/api/v1/llm-modes')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d && Array.isArray(d.toolPacks)) {
                lastToolPacks = d.toolPacks;
                syncModeToolPackOptions();
            }
            renderModes(d.items || []);
        })
        .catch(function () { modesMsgEl.textContent = '运行模式加载失败——宿主未运行？'; });
}

function renderModes(items) {
    lastModesItems = Array.isArray(items) ? items : [];
    modesTableBody.textContent = '';
    modesMsgEl.textContent = items.length + ' 个运行模式';
    for (var i = 0; i < items.length; i++) {
        renderModeRow(items[i]);
    }
}

// 模式行——默认/备用列（★ 紫星 / ◈ 绿菱，互斥）+ 端点名称 / 模型 / 思考 行内编辑 + 删除
function renderModeRow(mode) {
    var tr = document.createElement('tr');
    var orig = {
        endpointName: mode.endpointName || '',
        model: mode.model || '',
        thinking: mode.thinking || 'high',
        mountLevel: mode.mountLevel || 0,
        baseMountId: mode.baseMountId || '',
        projectMount: mode.projectMount || 'full',
        toolPack: mode.toolPack || ''
    };

    var tdDefault = document.createElement('td');
    tdDefault.style.whiteSpace = 'nowrap';
    var star = document.createElement('span');
    star.className = mode.isDefault ? 'api-star-on' : 'api-star-off';
    star.textContent = '★';
    tdDefault.appendChild(star);
    if (mode.isDefault) {
        var nowTag = document.createElement('span');
        nowTag.className = 'api-def-now';
        nowTag.textContent = '已是默认';
        tdDefault.appendChild(nowTag);
    } else {
        var defBtn = document.createElement('button');
        defBtn.textContent = '设为默认';
        defBtn.className = 'btn-mini accent';
        defBtn.style.marginLeft = '4px';
        defBtn.onclick = function () { setDefaultMode(mode); };
        tdDefault.appendChild(defBtn);
        if (mode.isBackup) {
            var bStar = document.createElement('span');
            bStar.className = 'api-backup-on';
            bStar.textContent = '◈';
            tdDefault.appendChild(bStar);
            var bOff = document.createElement('button');
            bOff.textContent = '取消备用';
            bOff.className = 'btn-mini';
            bOff.style.marginLeft = '4px';
            bOff.onclick = function () { setBackupMode(mode, true); };
            tdDefault.appendChild(bOff);
        } else {
            var bBtn = document.createElement('button');
            bBtn.textContent = '设为备用';
            bBtn.className = 'btn-mini info';
            bBtn.style.marginLeft = '4px';
            bBtn.onclick = function () { setBackupMode(mode, false); };
            tdDefault.appendChild(bBtn);
        }
    }
    tr.appendChild(tdDefault);

    var tdEndpoint = document.createElement('td');
    tdEndpoint.style.color = 'var(--ch-identity)';
    var selEndpoint = buildModeEndpointField(orig.endpointName);
    tdEndpoint.appendChild(selEndpoint);
    tr.appendChild(tdEndpoint);

    var tdModel = document.createElement('td');
    // 模型列——端点有测试绑定模型时用下拉（快速选，不再手填）；无绑定回落文本输入
    var inpModel = buildModeModelField(orig.model, apiModelsByName[orig.endpointName] || []);
    tdModel.appendChild(inpModel);
    tr.appendChild(tdModel);

    var tdThinking = document.createElement('td');
    var selThinking = document.createElement('select');
    selThinking.style.width = '100%';
    var thinkValues = ['low', 'high', 'max'];
    for (var t = 0; t < thinkValues.length; t++) {
        var opt = document.createElement('option');
        opt.value = thinkValues[t];
        opt.textContent = thinkValues[t];
        if (thinkValues[t] === orig.thinking) { opt.selected = true; }
        selThinking.appendChild(opt);
    }
    tdThinking.appendChild(selThinking);
    tr.appendChild(tdThinking);

    var tdBaseMount = document.createElement('td');
    var selBaseMount = buildBaseMountField(orig.baseMountId);
    tdBaseMount.appendChild(selBaseMount);
    tr.appendChild(tdBaseMount);

    var tdProjectMount = document.createElement('td');
    var selProjectMount = buildProjectMountField(orig.projectMount);
    tdProjectMount.appendChild(selProjectMount);
    tr.appendChild(tdProjectMount);

    var tdMount = document.createElement('td');
    var selMount = buildModeMountField(orig.mountLevel);
    tdMount.appendChild(selMount);
    tr.appendChild(tdMount);

    var tdToolPack = document.createElement('td');
    var selToolPack = buildToolPackField(orig.toolPack);
    tdToolPack.appendChild(selToolPack);
    tr.appendChild(tdToolPack);

    var tdLabel = document.createElement('td');
    tdLabel.style.color = 'var(--ch-fg-weak)';
    tdLabel.style.fontSize = '11px';
    tdLabel.style.wordBreak = 'break-all';
    tdLabel.textContent = mode.label || (orig.endpointName + '：' + orig.model + '：' + orig.thinking);
    tr.appendChild(tdLabel);

    var sendEdit = function (label) {
        submitModeEdit(mode, {
            endpointName: selEndpoint.value.trim(),
            model: inpModel.value.trim(),
            thinking: selThinking.value,
            mountLevel: parseInt(selMount.value, 10) || 0,
            baseMountId: selBaseMount.value,
            projectMount: selProjectMount.value,
            toolPack: selToolPack.value
        }, orig, label);
    };
    wireInlineEdit(selEndpoint, orig.endpointName, function () { sendEdit('端点名称'); });
    wireInlineEdit(inpModel, orig.model, function () { sendEdit('模型'); });
    selThinking.addEventListener('change', function () {
        if (selThinking.value === orig.thinking) { return; }
        sendEdit('思考');
    });
    wireInlineEdit(selMount, String(orig.mountLevel), function () { sendEdit('L3挂载'); });
    selBaseMount.addEventListener('change', function () {
        if (selBaseMount.value === orig.baseMountId) { return; }
        sendEdit('基础挂载');
    });
    selProjectMount.addEventListener('change', function () {
        if (selProjectMount.value === orig.projectMount) { return; }
        sendEdit('项目挂载');
    });
    selToolPack.addEventListener('change', function () {
        if (selToolPack.value === orig.toolPack) { return; }
        sendEdit('工具包');
    });

    var tdOp = document.createElement('td');
    var delBtn = document.createElement('button');
    delBtn.textContent = '删除';
    delBtn.className = 'btn-mini danger';
    delBtn.onclick = function () {
        if (!confirm('删除运行模式「' + (mode.label || mode.modeId) + '」？')) { return; }
        fetch('/api/v1/llm-modes/delete', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ modeId: mode.modeId })
        })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                modesMsgEl.textContent = d.ok ? '已删除' : '删除失败: ' + d.error;
                loadModes();
            })
            .catch(function (e) {
                modesMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
            });
    };
    tdOp.appendChild(delBtn);
    tr.appendChild(tdOp);

    modesTableBody.appendChild(tr);
}

// 行内提交——四字段整行送（后端按字段整体写入；默认 / 备用标记保留）
function submitModeEdit(mode, next, orig, label) {
    if (!next.endpointName) { next.endpointName = orig.endpointName; }
    if (!next.model) { next.model = orig.model; }
    if (!next.thinking) { next.thinking = orig.thinking; }
    modesMsgEl.textContent = '保存中…（' + label + '）';
    fetch('/api/v1/llm-modes/edit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            modeId: mode.modeId,
            endpointName: next.endpointName,
            model: next.model,
            thinking: next.thinking,
            mountLevel: (typeof next.mountLevel === 'number') ? next.mountLevel : (orig.mountLevel || 0),
            baseMountId: (typeof next.baseMountId === 'string') ? next.baseMountId : (orig.baseMountId || ''),
            projectMount: (typeof next.projectMount === 'string') ? next.projectMount : (orig.projectMount || 'full'),
            toolPack: (typeof next.toolPack === 'string') ? next.toolPack : (orig.toolPack || '')
        })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            modesMsgEl.textContent = d.ok ? ('已保存（' + label + '）') : '保存失败: ' + d.error;
            loadModes();
        })
        .catch(function (e) {
            modesMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 添加运行模式——底部表单（端点下拉 + 模型 + 思考 + 挂载档位）
function modeSubmit() {
    var payload = {
        endpointName: document.getElementById('modeNewEndpoint').value.trim(),
        model: document.getElementById('modeNewModel').value.trim(),
        thinking: document.getElementById('modeNewThinking').value,
        mountLevel: parseInt(document.getElementById('modeNewMountLevel').value, 10) || 0,
        baseMountId: document.getElementById('modeNewBaseMount') ? document.getElementById('modeNewBaseMount').value : '',
        projectMount: document.getElementById('modeNewProjectMount') ? document.getElementById('modeNewProjectMount').value : 'full',
        toolPack: document.getElementById('modeNewToolPack') ? document.getElementById('modeNewToolPack').value : ''
    };
    fetch('/api/v1/llm-modes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            modesMsgEl.textContent = d.ok ? '已添加运行模式' : '失败: ' + d.error;
            if (d.ok) {
                document.getElementById('modeNewModel').value = '';
                loadModes();
            }
        })
        .catch(function (e) {
            modesMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 设为默认模式——POST /api/v1/llm-modes/default
function setDefaultMode(mode) {
    fetch('/api/v1/llm-modes/default', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: mode.modeId })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            modesMsgEl.textContent = d.ok ? '默认模式已切换: ' + (mode.label || mode.modeId) : '失败: ' + d.error;
            loadModes();
        })
        .catch(function (e) {
            modesMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 设为备用 / 取消备用模式——POST /api/v1/llm-modes/backup（唯一备用；与默认互斥）
function setBackupMode(mode, clear) {
    fetch('/api/v1/llm-modes/backup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ modeId: clear ? '' : mode.modeId })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d.ok) {
                modesMsgEl.textContent = clear ? '已取消备用模式' : ('备用模式已设为: ' + (mode.label || mode.modeId));
            } else {
                modesMsgEl.textContent = '失败: ' + d.error;
            }
            loadModes();
        })
        .catch(function (e) {
            modesMsgEl.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

document.getElementById('modeAddBtn').onclick = modeSubmit;
document.getElementById('modesRefresh').onclick = function () { loadInjectProfiles(); loadModes(); };
var modeNewEndpointEl = document.getElementById('modeNewEndpoint');
if (modeNewEndpointEl) { modeNewEndpointEl.addEventListener('change', syncModeDatalists); }
loadModes();
loadInjectProfiles();

document.getElementById('apiAddBtn').onclick = apiSubmit;
document.getElementById('apisRefresh').onclick = loadApis;
loadApis();

// [段14a] LLM API 池连通性测试——「测试」按钮 → 弹窗报告（模型清单 / 站点信息 / 定价与分组）
// 按钮两态：未测=「测试」（点击跑一次）；已测=「内容报告」（点击开弹窗看上次结果，弹窗内可重新测试）
// 结果缓存在页面内存（apiProbeCache）——刷新页面即清空（重新按钮回到「测试」态）
var apiProbeCache = {};
var apiProbeBtns = {};
var apiProbeOpen = null;
var apiProbeModal = document.getElementById('apiProbeModal');
var apiProbeBody = document.getElementById('apiProbeBody');
var apiProbeMsg = document.getElementById('apiProbeMsg');

function applyProbeButtonState(api, btn) {
    var cached = apiProbeCache[api.apiConfigId];
    if (cached) {
        btn.textContent = '内容报告';
        btn.className = cached.ok ? 'btn-mini accent' : 'btn-mini';
        btn.title = '上次测试 ' + (cached.probedAt || '') + '（点击查看，可重新测试）';
    } else {
        btn.textContent = '测试';
        btn.className = 'btn-mini';
        btn.title = '测试该端点：模型清单 / 站点信息 / 定价与分组';
    }
}

// 跑一次测试——三探由后端完成（模型清单带 Key，站点信息与定价免 Key）；行内按钮态随之刷新
function runApiProbe(api) {
    var btn = apiProbeBtns[api.apiConfigId];
    if (btn) {
        btn.disabled = true;
        btn.textContent = '测试中…';
    }
    apiProbeMsg.textContent = '测试中…（' + (api.displayName || '') + '）';
    fetch('/api/v1/llm-apis/probe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiConfigId: api.apiConfigId })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (btn) { btn.disabled = false; }
            if (!d || (d.ok === false && d.error)) {
                if (btn) { applyProbeButtonState(api, btn); }
                apiProbeMsg.textContent = '测试失败: ' + ((d && d.error) || '无响应');
                return;
            }
            apiProbeCache[api.apiConfigId] = d;
            if (btn) { applyProbeButtonState(api, btn); }
            openApiProbe(api, d);
            // 测试报告已把模型清单绑定到端点别名——重载 API 池（运行模式模型下拉候选随之刷新）
            loadApis();
        })
        .catch(function (e) {
            if (btn) {
                btn.disabled = false;
                applyProbeButtonState(api, btn);
            }
            apiProbeMsg.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

// 弹窗——渲染报告（概览 + 三段）
function openApiProbe(api, report) {
    apiProbeOpen = api;
    document.getElementById('apiProbeTitle').textContent = (api.displayName || '') + ' — ' + (api.endpoint || '');
    apiProbeMsg.textContent = '探于 ' + (report.probedAt || '') + ' · 耗时 ' + (report.elapsedMs || 0) + ' ms';
    apiProbeBody.textContent = '';
    apiProbeBody.appendChild(buildProbeOverview(api, report));
    apiProbeBody.appendChild(buildProbeModelsSection(report.models));
    apiProbeBody.appendChild(buildProbeSiteSection(report.site));
    apiProbeBody.appendChild(buildProbePricingSection(report.pricing));
    apiProbeModal.style.display = 'flex';
}

// 概览段——显示名 / 端点 / 模型绑定 / Key / 结果状态
function buildProbeOverview(api, report) {
    var box = document.createElement('div');
    box.style.cssText = 'border:1px solid var(--ch-line);border-radius:6px;padding:8px;margin-bottom:8px';
    var modelsSection = report.models || {};
    var modelItems = Array.isArray(modelsSection.payload) ? modelsSection.payload : [];
    var alias = report.displayName || api.displayName || '';
    var boundText = modelItems.length > 0
        ? ('已绑定 ' + modelItems.length + ' 个模型到端点别名「' + alias + '」（运行模式模型下拉候选）')
        : '未绑定（模型探未通过）';
    var rows = [
        ['端点', report.endpoint || api.endpoint || ''],
        ['端点别名', alias],
        ['绑定模型', boundText],
        ['Key', report.hasKey ? '已配置' : '未配置（模型探可能 401）'],
        ['模型清单 URL', report.modelsUrl || ''],
        ['站点根 URL', report.siteOrigin || ''],
        ['结论', report.ok ? '模型探通过（Key 有效）' : '模型探未通过——见下方分段']
    ];
    for (var i = 0; i < rows.length; i++) {
        box.appendChild(probeKVRow(rows[i][0], rows[i][1], i === 6 ? (report.ok ? 'var(--ch-ok)' : 'var(--ch-err)') : ''));
    }
    // 快速设为运行模式——端点别名 + 报告返回的模型（下拉）+ 思考 → POST /api/v1/llm-modes
    var actRow = document.createElement('div');
    actRow.style.cssText = 'display:flex;gap:6px;align-items:center;flex-wrap:wrap;margin-top:6px';
    var actLabel = document.createElement('span');
    actLabel.style.cssText = 'color:var(--ch-fg-weak);min-width:110px';
    actLabel.textContent = '设为运行模式';
    actRow.appendChild(actLabel);
    var modelIds = [];
    for (var mi = 0; mi < modelItems.length; mi++) {
        var mid = modelItems[mi] && modelItems[mi].id;
        if (mid) { modelIds.push(mid); }
    }
    var pickModel = document.createElement('select');
    pickModel.id = 'probeModeModel';
    pickModel.className = 'input-mini';
    for (var pi = 0; pi < modelIds.length; pi++) {
        var mo = document.createElement('option');
        mo.value = modelIds[pi];
        mo.textContent = modelIds[pi];
        if (report.defaultModel && modelIds[pi] === report.defaultModel) { mo.selected = true; }
        pickModel.appendChild(mo);
    }
    actRow.appendChild(pickModel);
    var pickThink = document.createElement('select');
    pickThink.id = 'probeModeThinking';
    pickThink.className = 'input-mini';
    var thinkVals = ['low', 'high', 'max'];
    for (var ti = 0; ti < thinkVals.length; ti++) {
        var to = document.createElement('option');
        to.value = thinkVals[ti];
        to.textContent = '思考 ' + thinkVals[ti];
        if (thinkVals[ti] === 'high') { to.selected = true; }
        pickThink.appendChild(to);
    }
    actRow.appendChild(pickThink);
    var addBtn = document.createElement('button');
    addBtn.id = 'probeModeAddBtn';
    addBtn.className = 'btn-mini accent';
    addBtn.textContent = '设为运行模式';
    addBtn.disabled = modelIds.length === 0;
    addBtn.title = modelIds.length === 0 ? '模型探未通过——无模型可设' : '用该端点别名 + 所选模型 + 思考 新增一条运行模式';
    addBtn.onclick = function () { probeModeAdd(alias, pickModel.value, pickThink.value); };
    actRow.appendChild(addBtn);
    box.appendChild(actRow);
    return box;
}

// 测试报告「设为运行模式」——POST /api/v1/llm-modes（端点别名 + 模型 + 思考）
function probeModeAdd(alias, model, thinking) {
    if (!alias || !model) {
        apiProbeMsg.textContent = '设为运行模式失败：缺点名或模型';
        return;
    }
    fetch('/api/v1/llm-modes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ endpointName: alias, model: model, thinking: thinking })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            apiProbeMsg.textContent = d.ok ? ('已设为运行模式：' + alias + '：' + model + '：' + thinking) : ('设为运行模式失败: ' + d.error);
            if (d.ok && typeof loadModes === 'function') { loadModes(); }
        })
        .catch(function (e) {
            apiProbeMsg.textContent = '请求失败: ' + e.message;
        });
}

function probeKVRow(key, value, color) {
    var row = document.createElement('div');
    row.style.cssText = 'display:flex;gap:8px;line-height:1.8';
    var k = document.createElement('span');
    k.style.cssText = 'color:var(--ch-fg-weak);min-width:110px';
    k.textContent = key;
    var v = document.createElement('span');
    v.style.cssText = 'word-break:break-all;flex:1';
    if (color) { v.style.color = color; }
    v.textContent = value;
    row.appendChild(k);
    row.appendChild(v);
    return row;
}

// 分段外壳——标题 + 状态徽标 + 内容位
function probeSection(title, ok, status) {
    var sec = document.createElement('div');
    sec.style.cssText = 'border:1px solid var(--ch-line);border-radius:6px;padding:8px;margin-bottom:8px';
    var head = document.createElement('div');
    head.style.cssText = 'display:flex;align-items:center;gap:6px;margin-bottom:4px';
    var t = document.createElement('span');
    t.style.cssText = 'color:var(--ch-identity);font-weight:bold';
    t.textContent = title;
    var badge = document.createElement('span');
    badge.style.color = ok ? 'var(--ch-ok)' : 'var(--ch-err)';
    badge.textContent = ok ? '通过' : '未通过';
    head.appendChild(t);
    head.appendChild(badge);
    if (status) {
        var st = document.createElement('span');
        st.style.cssText = 'color:var(--ch-fg-weak)';
        st.textContent = status;
        head.appendChild(st);
    }
    sec.appendChild(head);
    return sec;
}

// 模型清单段——一个模型一行（id + 归属 + 支持协议）
function buildProbeModelsSection(sec) {
    var ok = sec && sec.ok;
    var box = probeSection('可用模型（/v1/models）', ok, sec && sec.httpStatus ? ('HTTP ' + sec.httpStatus) : '');
    if (!ok) {
        box.appendChild(probeErrLine(sec));
        return box;
    }
    var items = sec.payload || [];
    var summary = document.createElement('div');
    summary.style.color = 'var(--ch-fg-weak)';
    summary.textContent = '该 Key 可见 ' + items.length + ' 个模型';
    box.appendChild(summary);
    for (var i = 0; i < items.length; i++) {
        var it = items[i] || {};
        var line = document.createElement('div');
        line.style.cssText = 'line-height:1.8;word-break:break-all';
        var name = document.createElement('span');
        name.style.color = 'var(--ch-ok)';
        name.textContent = it.id || '(无名)';
        line.appendChild(name);
        var extra = [];
        if (it.ownedBy) { extra.push('归属 ' + it.ownedBy); }
        if (it.endpointTypes && it.endpointTypes.length) { extra.push('协议 ' + it.endpointTypes.join('/')); }
        if (extra.length) {
            var ex = document.createElement('span');
            ex.style.cssText = 'color:var(--ch-fg-weak);margin-left:8px';
            ex.textContent = extra.join(' · ');
            line.appendChild(ex);
        }
        box.appendChild(line);
    }
    return box;
}

// 站点信息段——new-api /api/status 字段表（公告已由后端剔除）
function buildProbeSiteSection(sec) {
    var ok = sec && sec.ok;
    var box = probeSection('站点信息（/api/status）', ok, sec && sec.httpStatus ? ('HTTP ' + sec.httpStatus) : '');
    if (!ok) {
        box.appendChild(probeErrLine(sec));
        return box;
    }
    var fields = sec.payload || {};
    var table = document.createElement('table');
    table.className = 'box-table';
    table.style.marginTop = '4px';
    var tbody = document.createElement('tbody');
    var keys = Object.keys(fields).sort();
    for (var i = 0; i < keys.length; i++) {
        var tr = document.createElement('tr');
        var tdK = document.createElement('td');
        tdK.style.cssText = 'width:30%;color:var(--ch-fg-weak);vertical-align:top';
        tdK.textContent = keys[i];
        var tdV = document.createElement('td');
        tdV.style.cssText = 'word-break:break-all';
        tdV.textContent = probeValueText(fields[keys[i]]);
        tr.appendChild(tdK);
        tr.appendChild(tdV);
        tbody.appendChild(tr);
    }
    table.appendChild(tbody);
    box.appendChild(table);
    return box;
}

// 定价与分组段——分组倍率 + 模型倍率 + 分组说明 + 供应商
function buildProbePricingSection(sec) {
    var ok = sec && sec.ok;
    var box = probeSection('定价与分组（/api/pricing）', ok, sec && sec.httpStatus ? ('HTTP ' + sec.httpStatus) : '');
    if (!ok) {
        box.appendChild(probeErrLine(sec));
        return box;
    }
    var p = sec.payload || {};
    // 分组倍率
    var groupRatio = p.groupRatio || {};
    var groupKeys = Object.keys(groupRatio);
    if (groupKeys.length > 0) {
        box.appendChild(probeSubTitle('分组倍率'));
        var gTable = probeTable(['分组', '倍率', '说明'], buildGroupRatioRows(groupKeys, groupRatio, p.usableGroup || {}));
        box.appendChild(gTable);
    }
    // 模型倍率
    var models = p.models || [];
    if (models.length > 0) {
        box.appendChild(probeSubTitle('模型倍率（' + models.length + ' 项）'));
        box.appendChild(probeTable(['模型', '倍率', '补全比', '缓存比', '单价', '可用分组'], buildPricingRows(models)));
    }
    // 供应商
    var vendors = p.vendors || [];
    if (vendors.length > 0) {
        var names = [];
        for (var v = 0; v < vendors.length; v++) {
            if (vendors[v] && vendors[v].name) { names.push(vendors[v].name); }
        }
        if (names.length > 0) {
            box.appendChild(probeSubTitle('供应商：' + names.join(' / ')));
        }
    }
    // 支持协议
    var ep = p.supportedEndpoint || {};
    var epKeys = Object.keys(ep);
    if (epKeys.length > 0) {
        var parts = [];
        for (var e = 0; e < epKeys.length; e++) {
            var one = ep[epKeys[e]] || {};
            parts.push(epKeys[e] + ' → ' + (one.path || '') + ' ' + (one.method || ''));
        }
        box.appendChild(probeSubTitle('支持协议：' + parts.join(' · ')));
    }
    return box;
}

function buildGroupRatioRows(keys, ratio, usable) {
    var rows = [];
    for (var i = 0; i < keys.length; i++) {
        rows.push([keys[i], probeValueText(ratio[keys[i]]), usable[keys[i]] || '']);
    }
    return rows;
}

function buildPricingRows(models) {
    var rows = [];
    for (var i = 0; i < models.length; i++) {
        var m = models[i] || {};
        var groups = m.enable_groups || [];
        rows.push([
            m.model_name || '',
            probeValueText(m.model_ratio),
            probeValueText(m.completion_ratio),
            probeValueText(m.cache_ratio),
            probeValueText(m.model_price),
            groups.join(' / ')
        ]);
    }
    return rows;
}

function probeSubTitle(text) {
    var el = document.createElement('div');
    el.style.cssText = 'margin-top:6px;color:var(--ch-warn)';
    el.textContent = text;
    return el;
}

function probeTable(headers, rows) {
    var table = document.createElement('table');
    table.className = 'box-table';
    table.style.marginTop = '4px';
    var thead = document.createElement('thead');
    var htr = document.createElement('tr');
    for (var h = 0; h < headers.length; h++) {
        var th = document.createElement('th');
        th.textContent = headers[h];
        htr.appendChild(th);
    }
    thead.appendChild(htr);
    table.appendChild(thead);
    var tbody = document.createElement('tbody');
    for (var r = 0; r < rows.length; r++) {
        var tr = document.createElement('tr');
        for (var c = 0; c < rows[r].length; c++) {
            var td = document.createElement('td');
            td.style.cssText = 'word-break:break-all;vertical-align:top';
            td.textContent = rows[r][c];
            tr.appendChild(td);
        }
        tbody.appendChild(tr);
    }
    table.appendChild(tbody);
    return table;
}

function probeErrLine(sec) {
    var el = document.createElement('div');
    el.style.cssText = 'color:var(--ch-err);word-break:break-all';
    el.textContent = (sec && sec.error) ? sec.error : '未取到数据';
    return el;
}

// 值文本化——标量直出；数组/对象转 JSON（截断防刷屏）
function probeValueText(value) {
    if (value === null || typeof value === 'undefined') { return ''; }
    if (typeof value === 'object') {
        var text = JSON.stringify(value);
        if (text.length > 160) { return text.substring(0, 160) + '…'; }
        return text;
    }
    return String(value);
}

document.getElementById('apiProbeClose').onclick = function () { apiProbeModal.style.display = 'none'; };
document.getElementById('apiProbeRerun').onclick = function () {
    if (!apiProbeOpen) { return; }
    runApiProbe(apiProbeOpen);
};
