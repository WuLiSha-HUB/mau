// CH4 外观层——panel-catcfg.js：每猫配置弹层 + 新猫默认模板 + 受控根编辑面（M3c/M3d/M4e）——panel.js 拆分（2026-09-08 体量治理）
// 依赖：app.js + panel.js 先加载（全局状态已就位；renderCatCard 点击时调用本文件 openCatCfg）；本文件承载 cat.cfg 配置弹层与 workspace 管理
// 段15（M3c 每猫配置）+ 段[受控根编辑面]（M3d）原样迁出，逻辑零改动

// [段15] M3c 每猫配置弹层——API 下拉/人设/工具勾选/前文 List
var catCfgModal = document.getElementById('catCfgModal');
var catCfgTarget = '';
var catCfgName = '';
var catCfgAllTools = [];
var catCfgInjectList = [];
var catCfgAllPacks = [];
// A107——工具组定义缺陷（后端 defectGroups——不可用组不进勾选面 + 弹层提示）
var catCfgDefectGroups = [];
// A275——库权限池可取性（false = 清单不可取，保存时不提交 dbLibs，避免静默清空）
var catCfgDbLibsAvailable = false;
// 工具包清单（GET /api/v1/cat-config 的 toolPacks——mau 模式 + 八家 tools schema 包）
var catCfgToolPacks = [];
// 新猫模板默认工具包（cat-default 的 defaultToolPack / toolPacks / allTools / defaultToolNames——模板面「默认工具」下拉）
var tplToolPacks = [];
var tplToolPack = 'mau';
var tplDefaultToolNames = '';
var tplAllTools = [];

function openCatCfg(catId, name) {
    catCfgTarget = catId;
    catCfgName = name || catId;
    document.getElementById('catCfgTitle').textContent = name + ' (' + catId + ')';
    document.getElementById('catCfgMsg').textContent = '';
    fetch('/api/v1/cat-config?cat=' + encodeURIComponent(catId))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('catCfgMsg').textContent = '读取失败: ' + (d.error || '');
                catCfgModal.style.display = 'flex';
                return;
            }
            catCfgAllTools = d.allTools || d.allToolNames || [];
            catCfgDefectGroups = d.defectGroups || [];
            renderToolDefectNote(catCfgDefectGroups, d.staleToolNames || []);
            renderApiOptions(d.apiOptions || [], d.apiConfigId || '');
            renderAppearanceOptions(d.appearanceOptions || [], d.appearanceId || '');
            document.getElementById('catCfgIdleOnly').checked = !!d.userInjectIdleOnly;
            renderEffortOptions(d.reasoningEffort || '', d.defaultReasoningEffort || '');
            renderThemeColorOptions(d.themeColor || 0);
            document.getElementById('catCfgName').value = d.displayName || '';
            document.getElementById('catCfgType').value = d.type || '';
            document.getElementById('catCfgPersona').value = d.persona || '';
            renderToolPackOptions(d.toolPacks || [], d.toolPack || 'mau');
            renderToolChecks(d.toolNames || '');
            renderInjectList(d.injectList || []);
            catCfgAllPacks = d.allPacks || [];
            renderPackChecks(catCfgAllPacks, d.packs || []);
            // M4e 猫级白名单——启用根勾选（workspace 强制常驻不可取消）
            renderRootChecks('catCfgRoots', d.allRoots || [], d.enabledRoots || []);
            // A275 库权限——库池 = 注册表登记的库（不可取时如实告警，不当成「无库」）
            catCfgDbLibsAvailable = d.dbLibsAvailable === true;
            renderDbLibChecks(d.allLibs || [], d.dbLibs || [], catCfgDbLibsAvailable);
            catCfgModal.style.display = 'flex';
        })
        .catch(function () {
            document.getElementById('catCfgMsg').textContent = '读取失败——宿主未运行？';
            catCfgModal.style.display = 'flex';
        });
}

// M3c API 下拉——首项「默认（跟随全局）」= 零值语义（后端 apiConfigId 清空 → 走 ResolveDefault 实时解析）
function isDefaultApiValue(value) {
    return !value || value.length === 0 || value === '00000000-0000-0000-0000-000000000000';
}

function renderApiOptions(options, current) {
    var sel = document.getElementById('catCfgApi');
    sel.textContent = '';
    var def = document.createElement('option');
    def.value = '';
    // A50——默认项带出全局默认端点名（用户可见"跟随的是谁"；未设默认时保留抽象文案）
    var defLabel = '（默认 · 跟随全局默认端点）';
    for (var k = 0; k < options.length; k++) {
        if (options[k].isDefault) { defLabel = '（默认 · 跟随全局 → ' + options[k].displayName + '）'; }
    }
    def.textContent = defLabel;
    if (isDefaultApiValue(current)) { def.selected = true; }
    sel.appendChild(def);
    for (var i = 0; i < options.length; i++) {
        var opt = document.createElement('option');
        opt.value = options[i].apiConfigId;
        var label = options[i].displayName + ' (' + options[i].apiConfigId.substring(0, 8) + '…)';
        if (options[i].isDefault) { label = label + ' · 全局默认'; }
        opt.textContent = label;
        if (options[i].apiConfigId === current) { opt.selected = true; }
        sel.appendChild(opt);
    }
}

// A244 外观下拉——首项「默认 · 跟随全局默认外观」= 零值语义（空 → 后端 ResolveDefault 实时解析）
function renderAppearanceOptions(options, current) {
    var sel = document.getElementById('catCfgAppearance');
    sel.textContent = '';
    var def = document.createElement('option');
    def.value = '';
    var defLabel = '（默认 · 跟随全局默认外观）';
    for (var k = 0; k < options.length; k++) {
        if (options[k].isDefault) { defLabel = '（默认 · 跟随全局 → ' + options[k].displayName + '）'; }
    }
    def.textContent = defLabel;
    if (isDefaultApiValue(current)) { def.selected = true; }
    sel.appendChild(def);
    for (var i = 0; i < options.length; i++) {
        var opt = document.createElement('option');
        opt.value = options[i].appearanceId;
        var label = options[i].displayName + ' (' + options[i].appearanceId.substring(0, 8) + '…)';
        if (options[i].isDefault) { label = label + ' · 全局默认'; }
        opt.textContent = label;
        if (options[i].appearanceId === current) { opt.selected = true; }
        sel.appendChild(opt);
    }
}

// A234 思考强度下拉——首项空 = 未覆盖（运行模式优先；无模式时回落 high——全局 llm.reasoning_effort 已退役）
function renderEffortOptions(current, globalValue) {
    var sel = document.getElementById('catCfgEffort');
    sel.textContent = '';
    var def = document.createElement('option');
    def.value = '';
    def.textContent = '（默认 · ' + (globalValue || 'high') + '）';
    if (!current || current.length === 0) { def.selected = true; }
    sel.appendChild(def);
    var values = ['low', 'high', 'max'];
    for (var i = 0; i < values.length; i++) {
        var opt = document.createElement('option');
        opt.value = values[i];
        opt.textContent = values[i];
        if (values[i] === current) { opt.selected = true; }
        sel.appendChild(opt);
    }
}

// 工具包下拉（2026-12-19）——mau 模式（当前默认工具）+ 八家 tools schema 包；新会话生效
function renderToolPackOptions(options, current) {
    var sel = document.getElementById('catCfgToolPack');
    if (!sel) { return; }
    sel.textContent = '';
    catCfgToolPacks = options || [];
    for (var i = 0; i < catCfgToolPacks.length; i++) {
        var item = catCfgToolPacks[i];
        var opt = document.createElement('option');
        opt.value = item.id;
        opt.textContent = (item.name || item.id) + ' · ' + (Number(item.toolCount) || 0) + ' 件';
        opt.title = item.note || '';
        if (item.id === current) { opt.selected = true; }
        sel.appendChild(opt);
    }
}

function parseToolChecked(toolNames) {
    var checked = {};
    if (toolNames && toolNames.length > 0 && toolNames !== '*') {
        var parts = toolNames.split(',');
        for (var j = 0; j < parts.length; j++) {
            var n = parts[j].trim();
            if (n.length > 0) { checked[n] = true; }
        }
    }
    return checked;
}

// A127——执行序徽标（配置面显示工具 order 层级；空值 = 不渲染，零猜测）
function toolOrderBadge(order) {
    if (!order || String(order).length === 0) { return null; }
    var el = document.createElement('span');
    el.className = 'tool-order';
    el.textContent = '⚙' + order;
    return el;
}

// 通用分组勾选渲染——优先按工具池 group 字段分组（allTools: [{name,group}]——design-ch4-tools-pool §六）；
// 兼容纯名数组（allToolNames: string[]）回退 - 前缀分组（text-*/mau-* 视为一组；无前缀归 other）；组头开关一键全组
function renderGroupedChecks(boxId, allTools, checked, privilegedMode) {
    var box = document.getElementById(boxId);
    box.textContent = '';
    // 特权面四态（2026-09-29；2026-10-01 增 'hide'）——'on'=默认猫面（已选 + 禁用）；'off'=其他猫面（未选 + 禁用）；'hide'=新猫模板面（整组不渲染）
    if (privilegedMode !== 'on' && privilegedMode !== 'hide') { privilegedMode = 'off'; }
    var groups = {};
    var order = [];
    // A107——不可用工具组直接不加载（后端池派生已不含；此处为契约显式化，防两面漂移）
    var blocked = {};
    for (var b = 0; b < catCfgDefectGroups.length; b++) {
        blocked[catCfgDefectGroups[b].group] = true;
    }
    for (var k = 0; k < allTools.length; k++) {
        var item = allTools[k];
        var toolName = typeof item === 'string' ? item : (item && item.name) || '';
        if (toolName.length === 0) { continue; }
        var isPriv = typeof item === 'object' && item.privileged === true;
        var group;
        if (typeof item === 'object' && item.group) {
            group = item.group;               // 工具池组别（TextCat/PsCat/...）——统一接口
        } else {
            var dash = toolName.indexOf('-');
            group = dash > 0 ? toolName.substring(0, dash) : 'other';  // 回退前缀
        }
        if (blocked[group] === true) { continue; }
        if (isPriv && privilegedMode === 'hide') { continue; }   // 模板面——特权工具不入组（整组皆特权即整组不出，组头一并隐藏）
        if (!groups[group]) { groups[group] = []; order.push(group); }
        groups[group].push({ name: toolName, privileged: isPriv, order: (typeof item === 'object' && item.order !== undefined && item.order !== null) ? String(item.order) : '' });
    }
    for (var g = 0; g < order.length; g++) {
        (function (groupName, tools) {
            var head = document.createElement('label');
            head.style.cssText = 'display:flex;align-items:center;gap:4px;width:100%;background:var(--ch-bg-elevated);border:1px solid var(--ch-line-strong);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-warn);cursor:pointer;font-weight:bold';
            var hcb = document.createElement('input');
            hcb.type = 'checkbox';
            head.appendChild(hcb);
            head.appendChild(document.createTextNode(groupName + '-*（' + tools.length + '）'));
            box.appendChild(head);
            var groupBox = document.createElement('div');
            groupBox.style.cssText = 'display:flex;flex-wrap:wrap;gap:6px;margin:4px 0 8px 12px;width:100%';
            var cbs = [];
            for (var t = 0; t < tools.length; t++) {
                (function (tool) {
                    var label = document.createElement('label');
                    label.style.cssText = 'display:flex;align-items:center;gap:4px;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg);cursor:pointer';
                    var cb = document.createElement('input');
                    cb.type = 'checkbox';
                    cb.className = 'tool-cb';
                    cb.setAttribute('data-tool', tool.name);
                    cb.checked = checked[tool.name] === true;
                    if (tool.privileged) {
                        // 特权面——可见不可配：主干会话面显示已选、其余面显示未选，一律禁用（不入名单）
                        cb.disabled = true;
                        cb.checked = (privilegedMode === 'on');
                        label.style.borderColor = 'var(--ch-warn)';
                        label.style.opacity = '0.7';
                        label.title = privilegedMode === 'on'
                            ? '特权面——主干会话永久激活，不受名单约束'
                            : '特权面——仅主干会话可用，不入名单';
                        label.appendChild(cb);
                        label.appendChild(document.createTextNode(tool.name + ' · 特权面'));
                        var ordPriv = toolOrderBadge(tool.order);
                        if (ordPriv) { label.appendChild(ordPriv); }
                        groupBox.appendChild(label);
                        return;
                    }
                    cbs.push(cb);
                    label.appendChild(cb);
                    label.appendChild(document.createTextNode(tool.name));
                    var ordEl = toolOrderBadge(tool.order);
                    if (ordEl) { label.appendChild(ordEl); }
                    groupBox.appendChild(label);
                })(tools[t]);
            }
            box.appendChild(groupBox);
            // 组开关——全选/全不选；组内变化回写半选态
            function syncHead() {
                if (cbs.length === 0) {
                    // 全特权组——组头开关无可用项可切
                    hcb.disabled = true;
                    hcb.checked = false;
                    hcb.indeterminate = false;
                    hcb.title = '该组全部为特权工具——不入名单';
                    return;
                }
                var on = 0;
                for (var i = 0; i < cbs.length; i++) { if (cbs[i].checked) { on = on + 1; } }
                hcb.checked = (on === cbs.length);
                hcb.indeterminate = (on > 0 && on < cbs.length);
            }
            hcb.addEventListener('change', function () {
                for (var i = 0; i < cbs.length; i++) { cbs[i].checked = hcb.checked; }
            });
            for (var i2 = 0; i2 < cbs.length; i2++) {
                cbs[i2].addEventListener('change', syncHead);
            }
            syncHead();
        })(order[g], groups[order[g]]);
    }
}

// 通用勾选收集——data-tool 属性直读（不依赖渲染顺序）；禁用项（特权面锁定项）不计入提交
function collectChecked(boxId) {
    var names = [];
    var boxes = document.querySelectorAll('#' + boxId + ' input[type=checkbox].tool-cb');
    for (var i = 0; i < boxes.length; i++) {
        if (boxes[i].disabled) { continue; }
        if (boxes[i].checked) { names.push(boxes[i].getAttribute('data-tool')); }
    }
    return names;
}

// A107——不可用组 / 失效工具名可见化（不可用组不渲染勾选面，此处只解释"为什么少了"）
function renderToolDefectNote(defects, stale) {
    var msg = document.getElementById('catCfgMsg');
    var parts = [];
    for (var i = 0; i < defects.length; i++) {
        parts.push(defects[i].group + '（' + defects[i].stage + '：' + (defects[i].reason || '') + '）');
    }
    var text = '';
    if (parts.length > 0) {
        text = '⚠ 工具组不可用，其工具未加载: ' + parts.join(' / ');
    }
    if (stale.length > 0) {
        if (text.length > 0) { text = text + ' ｜ '; }
        text = text + '清单含已失效工具名（保存时会被剔除）: ' + stale.join(', ');
    }
    msg.textContent = text;
}

// 每猫工具勾选——默认猫（majordomo）面：特权项已选 + 禁用；其他猫面：未选 + 禁用（后端白名单兜底剔除）
function renderToolChecks(toolNames) {
    renderGroupedChecks('catCfgTools', catCfgAllTools, parseToolChecked(toolNames), catCfgTarget === 'majordomo' ? 'on' : 'off');
}

// 拖拽排序（最简原生实现——容器级事件委托；行设 draggable=true 即可拖；onReorder(from, to) 自行搬移数组并重渲染）
function enableDragSort(boxId, onReorder) {
    var box = document.getElementById(boxId);
    var from = -1;
    function findRow(node) {
        while (node && node.parentNode !== box) { node = node.parentNode; }
        return node ? node : null;
    }
    box.addEventListener('dragstart', function (e) {
        var row = findRow(e.target);
        if (!row) { return; }
        from = Array.prototype.indexOf.call(box.children, row);
        if (e.dataTransfer) { e.dataTransfer.effectAllowed = 'move'; }
    });
    box.addEventListener('dragover', function (e) {
        if (from >= 0) { e.preventDefault(); }
    });
    box.addEventListener('drop', function (e) {
        var row = findRow(e.target);
        if (from < 0 || !row) { return; }
        e.preventDefault();
        var to = Array.prototype.indexOf.call(box.children, row);
        var moveFrom = from;
        from = -1;
        if (to >= 0 && to !== moveFrom) { onReorder(moveFrom, to); }
    });
    box.addEventListener('dragend', function () { from = -1; });
}

function renderInjectList(list) {
    catCfgInjectList = list.slice();
    var box = document.getElementById('catCfgInject');
    box.textContent = '';
    for (var i = 0; i < catCfgInjectList.length; i++) {
        (function (idx) {
            var row = document.createElement('div');
            row.style.cssText = 'display:flex;gap:6px;align-items:center;margin-top:3px';
            row.draggable = true;
            row.title = '拖动调整顺序（保存后生效）';
            var handle = document.createElement('span');
            handle.textContent = '≡';
            handle.style.cssText = 'color:var(--ch-fg-weak);font-size:var(--ch-fs-tag);cursor:move';
            row.appendChild(handle);
            var txt = document.createElement('span');
            txt.textContent = catCfgInjectList[idx];
            txt.style.cssText = 'flex:1;color:var(--ch-ok-weak);font-size:var(--ch-fs-tag);word-break:break-all';
            row.appendChild(txt);
            var rm = document.createElement('button');
            rm.textContent = '移除';
            rm.className = 'btn-mini tight danger';
            rm.onclick = function () {
                catCfgInjectList.splice(idx, 1);
                renderInjectList(catCfgInjectList);
            };
            row.appendChild(rm);
            box.appendChild(row);
        })(i);
    }
}

// 前文 List 拖拽接线（每猫配置面）——拖动即改数组顺序，保存按钮落盘
enableDragSort('catCfgInject', function (from, to) {
    var moved = catCfgInjectList.splice(from, 1)[0];
    catCfgInjectList.splice(to, 0, moved);
    renderInjectList(catCfgInjectList);
});

// A320 主题色下拉——色板取 ui-common.js 的 CAT_THEME_COLORS（与群聊气泡 / 成员球同一份定义）；选项前色点 + 旁侧色块预览
function renderThemeColorOptions(current) {
    var sel = document.getElementById('catCfgTheme');
    var swatch = document.getElementById('catCfgThemeSwatch');
    var idx = parseInt(current, 10);
    if (isNaN(idx) || idx < 0 || idx >= CAT_THEME_COLORS.length) {
        idx = 0;
    }
    sel.innerHTML = '';
    for (var i = 0; i < CAT_THEME_COLORS.length; i = i + 1) {
        var c = CAT_THEME_COLORS[i];
        var opt = document.createElement('option');
        opt.value = String(c.idx);
        opt.textContent = '● ' + c.name;
        opt.style.color = c.value;
        sel.appendChild(opt);
    }
    sel.value = String(idx);
    if (swatch) {
        swatch.style.background = catThemeColorValue(idx);
    }
    sel.onchange = function () {
        if (swatch) {
            swatch.style.background = catThemeColorValue(sel.value);
        }
    };
}

// 自动独立提示文案——follow 维度键（tools / inject / roots）→ 中文清单
function autoUnfollowText(keys) {
    var names = [];
    for (var i = 0; i < keys.length; i++) {
        if (keys[i] === 'tools') { names.push('工具清单'); }
        else if (keys[i] === 'inject') { names.push('前文注入'); }
        else if (keys[i] === 'roots') { names.push('受控根'); }
        else { names.push(keys[i]); }
    }
    return '已自动切独立（' + names.join(' / ') + ' 不再随模板覆盖）';
}

function saveCatCfg() {
    var themeRaw = parseInt(document.getElementById('catCfgTheme').value, 10);
    var themeColor = isNaN(themeRaw) || themeRaw < 0 ? 0 : themeRaw;
    var toolNames = collectChecked('catCfgTools');
    // 一件都不勾 = 显式零工具（后端 toolsEmpty：授权面 / 声明面 / LLM 请求 tools 全空，注入报告不出工具段）。
    // 勾选面未渲染（池不可取 / 非工具编辑路径）时不产生空提交意图——交给后端字段级合并（未提交即保留）。
    var payload = {
        cat: catCfgTarget,
        displayName: document.getElementById('catCfgName').value,
        apiConfigId: document.getElementById('catCfgApi').value,
        type: document.getElementById('catCfgType').value,
        persona: document.getElementById('catCfgPersona').value,
        toolNames: toolNames.join(','),
        toolPack: document.getElementById('catCfgToolPack').value,
        injectList: catCfgInjectList,
        packs: collectPackChecks(),
        userInjectIdleOnly: document.getElementById('catCfgIdleOnly').checked,
        appearanceId: document.getElementById('catCfgAppearance').value,
        reasoningEffort: document.getElementById('catCfgEffort').value,
        themeColor: themeColor,
        enabledRoots: collectRootChecks('catCfgRoots')
    };
    // A275——库清单不可取时不提交 dbLibs（字段级合并：缺省保留磁盘现值，避免静默清空）
    if (catCfgDbLibsAvailable) {
        payload.dbLibs = collectDbLibChecks();
    }
    fetch('/api/v1/cat-config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d.ok) {
                // A132 / A261 剔除出声——池外工具名与池外根 id 显式告知（不静默；明细同时进宿主日志）
                var warns = [];
                var removedTools = d.removedToolNames;
                if (removedTools && removedTools.length > 0) {
                    warns.push('已剔除池外工具名 ' + removedTools.length + ' 个：' + removedTools.join('、'));
                }
                var removedRoots = d.removedEnabledRoots;
                if (removedRoots && removedRoots.length > 0) {
                    warns.push('已剔除池外根 id ' + removedRoots.length + ' 个：' + removedRoots.join('、'));
                }
                if (d.rootsPoolUnavailable) {
                    warns.push('全局根池不可用——白名单已按空处理（仅常驻根可用）');
                }
                if (warns.length > 0) {
                    document.getElementById('catCfgMsg').textContent = '已保存——⚠️ ' + warns.join('；') + '（请重开配置确认名单）';
                } else if (d.autoUnfollowed && d.autoUnfollowed.length > 0) {
                    document.getElementById('catCfgMsg').textContent = '已保存——' + autoUnfollowText(d.autoUnfollowed)
                        + (d.toolNames === '' ? '；本猫无任何可配置工具' : '')
                        + '；API 即时生效，其余前文项新会话生效';
                } else {
                    document.getElementById('catCfgMsg').textContent = '已保存——API 即时生效；人设/工具/前文 List/显示名 新会话生效';
                }
            } else {
                document.getElementById('catCfgMsg').textContent = '保存失败: ' + d.error;
            }
        });
}

document.getElementById('catCfgSave').onclick = saveCatCfg;
document.getElementById('catCfgCancel').onclick = function () { catCfgModal.style.display = 'none'; };
document.getElementById('catCfgClose').onclick = function () { catCfgModal.style.display = 'none'; };
// 前文注入入口——手动路径输入已撤（2026-10-01 易用性轮）：候选取自「新猫默认模板」的默认前文池
// 本面只保留清单展示 + 拖拽排序；增删走弹层（openCatInject——与多猫行「前文注入」按钮同一面）
document.getElementById('catCfgInjectPick').onclick = function () {
    openCatInject(catCfgTarget, catCfgName, function (list) { renderInjectList(list); });
};
// 默认猫配置入口——统一由多猫页 Majordomo 行「配置」按钮承担（openCatCfg 见 panel.js renderCatCard；F2.1 对话页签已移除，页面无独立 chatCfg 元素）

// M4e 猫级白名单——启用根勾选（allRoots 全局池；enabledRoots 当前猫已启用；workspace 强制常驻不可取消）
// tipText：未配置提示文案（猫配置面 / 新猫模板面各自措辞；缺省=猫配置面口径）
function renderRootChecks(boxId, allRoots, enabledRoots, tipText) {
    var box = document.getElementById(boxId);
    box.textContent = '';
    if (!allRoots || allRoots.length === 0) {
        box.textContent = '（全局根池为空）';
        if (typeof box.__syncSelect === 'function') { box.__syncSelect(); }
        return;
    }
    // 未配置（空/null）= 空白名单——仅常驻 workspace 可用（如实渲染，不默认勾选）
    // 大小写归一——比对键一律小写（池内 id 已统一小写；历史值容错）
    var enabled = {};
    if (enabledRoots && enabledRoots.length > 0) {
        for (var i = 0; i < enabledRoots.length; i++) {
            if (enabledRoots[i] && enabledRoots[i].length > 0) { enabled[enabledRoots[i].toLowerCase()] = true; }
        }
    }
    var hasEnabled = enabledRoots && enabledRoots.length > 0;
    if (!hasEnabled) {
        var tip = document.createElement('div');
        tip.style.cssText = 'width:100%;font-size:var(--ch-fs-tag);color:var(--ch-err);margin-bottom:4px';
        tip.textContent = tipText || '⚠ 未配置根白名单——本猫仅常驻 workspace 可用（保存一次即固化为显式清单）';
        box.appendChild(tip);
    }
    for (var j = 0; j < allRoots.length; j++) {
        (function (root) {
            var rid = (root.id || '').toLowerCase();
            var isFixed = root.fixedRoot === true;
            var isWs = rid === 'workspace' || rid === 'runtime';
            var label = document.createElement('label');
            label.style.cssText = 'display:flex;align-items:center;gap:4px;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg);cursor:pointer';
            var cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.className = 'root-cb';
            cb.setAttribute('data-root', root.id);
            // workspace 强制必选且不可取消；其余按显式清单勾选（未配置 = 不勾——如实反映生效范围）
            cb.checked = isWs || (hasEnabled && enabled[rid] === true);
            if (isWs) {
                cb.checked = true;
                cb.disabled = true;
                label.style.color = 'var(--ch-warn)';
                label.title = '系统根——必选不可取消';
            } else if (isFixed) {
                // 固定命名根（mau / mauout / data / db）——呈现区分，不加权限
                label.style.borderColor = 'var(--ch-warn)';
                label.title = '系统根（固定命名）——' + (root.note || '');
            }
            label.appendChild(cb);
            var txt = document.createElement('span');
            var nameLabel = root.id;
            if (isWs) { nameLabel = root.id + '（系统根·必选）'; }
            else if (isFixed) { nameLabel = root.id + '（系统根）'; }
            txt.textContent = nameLabel + ' — ' + root.path + (root.writable ? '' : ' [只读]');
            txt.style.wordBreak = 'break-all';
            label.appendChild(txt);
            box.appendChild(label);
        })(allRoots[j]);
    }
    if (typeof box.__syncSelect === 'function') { box.__syncSelect(); }
}

function collectRootChecks(boxId) {
    var ids = [];
    var boxes = document.querySelectorAll('#' + boxId + ' input[type=checkbox].root-cb');
    for (var i = 0; i < boxes.length; i++) {
        if (boxes[i].checked) { ids.push(boxes[i].getAttribute('data-root')); }
    }
    return ids;
}

// A275 库权限勾选面——dbLibs（本猫可用库白名单；池 = 注册表登记的库）
// available=false：数据库服务未绑定 / 宿主版本过旧——如实告警，不把「不可取」渲染成「无库」
function renderDbLibChecks(allLibs, dbLibs, available) {
    var box = document.getElementById('catCfgDbLibs');
    box.textContent = '';
    if (!available) {
        var tip = document.createElement('div');
        tip.style.cssText = 'width:100%;font-size:var(--ch-fs-tag);color:var(--ch-err)';
        tip.textContent = '⚠ 库清单不可取——数据库服务未绑定或宿主版本过旧；保存不改动 dbLibs';
        box.appendChild(tip);
        return;
    }
    var checked = {};
    var configured = [];
    if (dbLibs && dbLibs.length > 0) {
        for (var i = 0; i < dbLibs.length; i = i + 1) {
            if (dbLibs[i] && dbLibs[i].length > 0) {
                checked[dbLibs[i]] = true;
                configured.push(dbLibs[i]);
            }
        }
    }
    var pool = allLibs || [];
    if (pool.length === 0 && configured.length === 0) {
        box.textContent = '（尚无库——控制台「数据」页签可新建）';
        return;
    }
    var inPool = {};
    for (var j = 0; j < pool.length; j = j + 1) {
        var id = pool[j].id || '';
        if (id.length === 0) { continue; }
        inPool[id] = true;
        box.appendChild(makeDbLibChip(id, pool[j].entries, pool[j].broken === true, checked[id] === true, false));
    }
    // 已配置但池内不存在——如实列出（不静默丢弃；取消勾选即清）
    for (var k = 0; k < configured.length; k = k + 1) {
        if (inPool[configured[k]] === true) { continue; }
        box.appendChild(makeDbLibChip(configured[k], -1, false, true, true));
    }
}

function makeDbLibChip(id, entries, broken, isChecked, stale) {
    var label = document.createElement('label');
    label.style.cssText = 'display:flex;align-items:center;gap:4px;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg);cursor:pointer';
    var cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.className = 'db-lib-cb';
    cb.setAttribute('data-lib', id);
    cb.checked = isChecked;
    label.appendChild(cb);
    var txt = document.createElement('span');
    var text = id;
    if (entries >= 0) { text = text + ' · ' + entries + ' 条'; }
    if (stale) {
        text = text + '（未登记）';
        label.style.color = 'var(--ch-warn)';
        label.title = '注册表无此库——勾选保留，取消勾选即清';
    }
    if (broken) {
        text = text + ' ⚠ 坏库';
        label.style.color = 'var(--ch-err)';
    }
    txt.textContent = text;
    label.appendChild(txt);
    return label;
}

function collectDbLibChecks() {
    var ids = [];
    var boxes = document.querySelectorAll('#catCfgDbLibs input[type=checkbox].db-lib-cb');
    for (var i = 0; i < boxes.length; i = i + 1) {
        if (boxes[i].checked) { ids.push(boxes[i].getAttribute('data-lib')); }
    }
    return ids;
}

// 新猫默认模板编辑面（M3d 体验轮——cat-default.cfg 全局配置：baseRole + 新猫三字段默认值）
var tplInjectList = [];
// 默认前文「停用清单」——路径留在 List 里可再勾回，但不参与注入 / 新猫继承 / 跟随广播
var tplInjectDisabled = [];

// 前文方案池（基础挂载）——新猫默认模板区：Mau默认 = cat-default 的默认加载包 + 默认前文 List；
// 自建方案落 data:config/inject-profiles.json（新建按钮 → 自填加载包与前文 List）；
// 运行模式「基础挂载」下拉从本池选方案。
var tplProfileList = [];
var tplProfileId = 'mau-default';
var tplAllPacks = [];

function tplCurrentProfile() {
    for (var i = 0; i < tplProfileList.length; i++) {
        if (tplProfileList[i].id === tplProfileId) { return tplProfileList[i]; }
    }
    return null;
}

function renderTplProfileSel() {
    var sel = document.getElementById('tplProfileSel');
    if (!sel) { return; }
    sel.textContent = '';
    for (var i = 0; i < tplProfileList.length; i++) {
        var p = tplProfileList[i];
        var opt = document.createElement('option');
        opt.value = p.id;
        opt.textContent = p.name || p.id;
        if (p.id === tplProfileId) { opt.selected = true; }
        sel.appendChild(opt);
    }
    var delBtn = document.getElementById('tplProfileDel');
    if (delBtn) {
        var builtin = (tplProfileId === 'mau-default');
        delBtn.disabled = builtin;
        delBtn.title = builtin ? '内置方案 Mau默认 不可删除（其内容 = 新猫默认模板）' : '删除当前前文方案';
    }
}

// 把当前方案内容装入编辑面（加载包勾选 + 前文 List / 停用清单）
function applyTplProfileToEditors() {
    var p = tplCurrentProfile();
    if (!p) { return; }
    tplInjectList = (p.injectList || []).slice();
    tplInjectDisabled = (p.injectDisabled || []).slice();
    renderTplInject();
    renderTplPacks(tplAllPacks, p.packs || []);
}

function loadTplProfiles() {
    return fetch('/api/v1/inject-profiles')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            tplProfileList = (d && Array.isArray(d.items)) ? d.items : [];
            var found = false;
            for (var i = 0; i < tplProfileList.length; i++) {
                if (tplProfileList[i].id === tplProfileId) { found = true; }
            }
            if (!found) { tplProfileId = 'mau-default'; }
            renderTplProfileSel();
            // 同批同步给运行模式面「基础挂载」下拉（panel-apis 的 injectProfiles）——
            // 本函数是方案池唯一变更后的刷新入口（新建 / 删除 / 保存 / 刷新），漏了它下拉就停在页面加载时的旧池
            if (typeof setInjectProfiles === 'function') { setInjectProfiles(tplProfileList); }
        })
        .catch(function () { tplProfileList = []; });
}

// 自建前文方案保存——POST /api/v1/inject-profiles（只写方案池，不动 cat-default）
function saveTplProfile() {
    var p = tplCurrentProfile();
    var msg = document.getElementById('tplMsg');
    if (!p) { tplAutoBusy = false; msg.textContent = '前文方案不存在：' + tplProfileId; return; }
    fetch('/api/v1/inject-profiles', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            id: p.id,
            name: p.name,
            packs: collectTplPacks(),
            injectList: tplInjectList.slice(),
            injectDisabled: tplInjectDisabled.slice()
        })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            tplAutoBusy = false;
            if (d.ok) {
                msg.textContent = '已保存 ' + tplStamp() + '（前文方案 ' + p.name + '）';
                loadTplProfiles();
            } else {
                msg.textContent = '保存失败: ' + d.error;
            }
            if (tplAutoPending) { tplAutoPending = false; tplScheduleSave(); }
        })
        .catch(function (e) {
            tplAutoBusy = false;
            msg.textContent = '保存请求失败: ' + e;
            if (tplAutoPending) { tplAutoPending = false; tplScheduleSave(); }
        });
}

// 模板自动保存——任何改动 600ms 内落盘（不再有「保存并应用」按钮）；跟随默认的猫由后端 catcfg.tplbroadcast 同步
var tplAutoTimer = null;
var tplAutoBusy = false;
var tplAutoPending = false;

function tplScheduleSave() {
    if (tplAutoTimer) { clearTimeout(tplAutoTimer); }
    tplAutoTimer = setTimeout(function () {
        tplAutoTimer = null;
        saveTpl();
    }, 600);
}

// 保存时刻戳——回执用（HH:mm:ss），让「刚才那次改动真的落了盘」可见
function tplStamp() {
    var d = new Date();
    function two(n) { return n < 10 ? '0' + n : '' + n; }
    return two(d.getHours()) + ':' + two(d.getMinutes()) + ':' + two(d.getSeconds());
}

// 注入路径前端校验——只接受完整路径：盘符/UNC//斜杠开头 或 id: 命名空间（与后端 IsValidInjectPath 同规）
function isValidInjectPath(p) {
    if (!p || p.length === 0) { return false; }
    if (/^[a-zA-Z]:[\\/]/.test(p) || /^[\\/]{2}/.test(p) || /^\//.test(p)) { return true; }
    var m = /^([A-Za-z0-9_]+):(.+)$/.exec(p);
    return m !== null && m[2].length > 0;
}

// 新猫默认模板——默认前文 List（条目行内编辑：未改动 / 清空 = 不改动，改完自动落盘）
// 每条带启用勾——取消勾选 = 保留路径但不注入（落 defaultInjectDisabled，可再勾回）
function renderTplInject() {
    var box = document.getElementById('tplInject');
    box.textContent = '';
    for (var i = 0; i < tplInjectList.length; i++) {
        (function (idx) {
            var row = document.createElement('div');
            row.style.cssText = 'display:flex;gap:6px;align-items:center;margin-top:3px';
            row.title = '拖动 ≡ 调整顺序（自动保存）';
            var use = document.createElement('input');
            use.type = 'checkbox';
            use.className = 'tpl-inject-cb';
            use.checked = tplInjectDisabled.indexOf(tplInjectList[idx]) < 0;
            use.title = use.checked ? '已启用——取消勾选则保留路径但不注入' : '已停用——勾上恢复注入';
            use.style.cssText = 'cursor:pointer;flex:none';
            use.onchange = function () {
                var path = tplInjectList[idx];
                var pos = tplInjectDisabled.indexOf(path);
                if (use.checked) {
                    if (pos >= 0) { tplInjectDisabled.splice(pos, 1); }
                    use.title = '已启用——取消勾选则保留路径但不注入';
                } else if (pos < 0) {
                    tplInjectDisabled.push(path);
                    use.title = '已停用——勾上恢复注入';
                }
                tplScheduleSave();
            };
            row.appendChild(use);
            var handle = document.createElement('span');
            handle.textContent = '≡';
            handle.style.cssText = 'color:var(--ch-fg-weak);font-size:var(--ch-fs-tag);cursor:move';
            // 拖拽柄独占 draggable——行级 draggable 会吃掉输入框内的拖选
            handle.draggable = true;
            row.appendChild(handle);
            var inp = document.createElement('input');
            inp.className = 'input-mini';
            inp.style.cssText = 'flex:1;min-width:0;color:var(--ch-ok-weak)';
            inp.value = tplInjectList[idx];
            inp.placeholder = '完整路径（如 ccbp:L1/Tree.md）';
            wireInlineEdit(inp, tplInjectList[idx], function (v) {
                if (!isValidInjectPath(v)) {
                    document.getElementById('tplMsg').textContent = '路径拒绝——只接受完整路径（绝对路径或 id: 命名空间）: ' + v;
                    inp.value = tplInjectList[idx];
                    return;
                }
                var oldPath = tplInjectList[idx];
                var pos = tplInjectDisabled.indexOf(oldPath);
                if (pos >= 0) { tplInjectDisabled[pos] = v; }
                tplInjectList[idx] = v;
                renderTplInject();
                tplScheduleSave();
            });
            row.appendChild(inp);
            var rm = document.createElement('button');
            rm.textContent = '移除';
            rm.className = 'btn-mini tight danger';
            rm.onclick = function () {
                var gone = tplInjectList[idx];
                var pos = tplInjectDisabled.indexOf(gone);
                if (pos >= 0) { tplInjectDisabled.splice(pos, 1); }
                tplInjectList.splice(idx, 1);
                renderTplInject();
                tplScheduleSave();
            };
            row.appendChild(rm);
            box.appendChild(row);
        })(i);
    }
}

// 前文 List 拖拽接线（新猫默认模板面）
enableDragSort('tplInject', function (from, to) {
    var moved = tplInjectList.splice(from, 1)[0];
    tplInjectList.splice(to, 0, moved);
    renderTplInject();
    tplScheduleSave();
});

// 模板工具包下拉 + 工具区（2026-12-19）——默认工具包：mau 模式（当前默认工具面）/ 厂商包（包内 tools 逐件列出）
function renderTplToolPack() {
    var sel = document.getElementById('tplToolPack');
    if (!sel) { return; }
    sel.textContent = '';
    var list = tplToolPacks.length > 0 ? tplToolPacks : [{ id: 'mau', name: 'Mau CLI', toolCount: 0, note: '' }];
    var matched = false;
    for (var i = 0; i < list.length; i++) {
        var item = list[i];
        var opt = document.createElement('option');
        opt.value = item.id;
        opt.textContent = item.name || item.id;
        opt.title = item.note || '';
        if (item.id === tplToolPack) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched) {
        // 未知存量值——回落 mau 模式（不静默停在不存在的包上）
        tplToolPack = 'mau';
        if (sel.options.length > 0) { sel.options[0].selected = true; }
    }
    renderTplToolsArea();
}

// 模板「具体工具」区——mau 模式走 checkbox 清单；厂商包走包内 tools（逐件对应包声明）
function renderTplToolsArea() {
    var box = document.getElementById('tplTools');
    var note = document.getElementById('tplToolsNote');
    if (!box) { return; }
    if (tplToolPack !== 'mau') {
        var item = null;
        for (var i = 0; i < tplToolPacks.length; i++) {
            if (tplToolPacks[i].id === tplToolPack) { item = tplToolPacks[i]; break; }
        }
        var names = (item && item.tools) || [];
        var decl = (typeof toolPackDeclOf === 'function') ? toolPackDeclOf(tplToolPack) : null;
        var declTools = (decl && decl.tools) || {};
        box.textContent = '';
        for (var k = 0; k < names.length; k++) {
            var chip = document.createElement('span');
            chip.style.cssText = 'display:inline-block;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg)';
            var nm = document.createElement('span');
            nm.style.cssText = 'font-family:Consolas,Menlo,monospace';
            nm.textContent = names[k];
            chip.appendChild(nm);
            var descText = declTools[names[k]] || '';
            if (descText) {
                var de = document.createElement('span');
                de.style.cssText = 'margin-left:6px;color:var(--ch-fg-dim,#8b949e)';
                de.textContent = descText;
                chip.appendChild(de);
            }
            chip.title = names[k] + (descText ? ' —— ' + descText : '');
            box.appendChild(chip);
        }
        if (names.length === 0) {
            box.textContent = '（该包无工具声明）';
        }
        if (note) {
            note.textContent = item
                ? ('工具包 ' + item.name + '：' + names.length + ' 件 tools 声明（不含 system / 计费头 / 身份头）' + (item.note ? ' —— ' + item.note : ''))
                : ('工具包 ' + tplToolPack + '：未找到包声明');
        }
        return;
    }
    renderGroupedChecks('tplTools', tplAllTools, parseToolChecked(tplDefaultToolNames), 'hide');
    if (note) {
        note.textContent = 'Mau CLI = 当前默认工具面（按上方勾选的 defaultToolNames 清单；空 = 全量保底）';
    }
}

function loadTpl() {
    fetch('/api/v1/cat-default')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('tplMsg').textContent = '读取失败: ' + (d.error || '');
                return;
            }
            document.getElementById('tplBaseRole').value = d.baseRole || '';
            document.getElementById('tplPersona').value = d.defaultPersona || '';
            document.getElementById('tplIdleOnly').checked = !!d.defaultUserInjectIdleOnly;
            catCfgDefectGroups = d.defectGroups || [];
            // 模板工具包下拉 + 工具区（mau 模式 = checkbox 清单；厂商包 = 包内 tools 逐件列出）
            tplToolPacks = d.toolPacks || [];
            tplToolPack = d.defaultToolPack || 'mau';
            tplDefaultToolNames = d.defaultToolNames || '';
            tplAllTools = d.allTools || d.allToolNames || [];
            renderTplToolPack();
            tplAllPacks = d.allPacks || [];
            if (tplProfileId === 'mau-default') {
                tplInjectList = (d.defaultInjectList || []).slice();
                tplInjectDisabled = (d.defaultInjectDisabled || []).slice();
                renderTplInject();
                renderTplPacks(tplAllPacks, d.defaultPacks || []);
            } else {
                applyTplProfileToEditors();
            }
            renderRootChecks('tplRoots', d.allRoots || [], d.defaultEnabledRoots || [], '⚠ 未配置——新猫仅常驻 workspace 可用（勾选后新猫创建时继承）');
        })
        .catch(function () {
            document.getElementById('tplMsg').textContent = '读取失败——宿主未运行？';
        });
}

// 模板表单取值——保存与套用共用同一出口（单点真相源）
function tplFormValues() {
    return {
        baseRole: document.getElementById('tplBaseRole').value,
        defaultPersona: document.getElementById('tplPersona').value,
        defaultToolNames: tplToolPack === 'mau' ? collectChecked('tplTools').join(',') : tplDefaultToolNames,
        defaultToolPack: tplToolPack,
        defaultInjectList: tplInjectList.slice(),
        defaultInjectDisabled: tplInjectDisabled.slice(),
        defaultPacks: collectTplPacks(),
        defaultEnabledRoots: collectRootChecks('tplRoots'),
        defaultUserInjectIdleOnly: document.getElementById('tplIdleOnly').checked,
    };
}

// 自动保存出口——单点：所有改动经 tplScheduleSave 汇聚到这里（并发保护：在途时只记待补一次）
function saveTpl() {
    if (tplAutoBusy) { tplAutoPending = true; return; }
    tplAutoBusy = true;
    var msg = document.getElementById('tplMsg');
    msg.textContent = '保存中…';
    if (tplProfileId !== 'mau-default') { saveTplProfile(); return; }
    var payload = tplFormValues();
    fetch('/api/v1/cat-default', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            tplAutoBusy = false;
            if (d.ok) {
                // A132 剔除出声——被剔池外工具名 / 根 id 显式告知（不静默；明细同时进宿主日志）
                var removed = d.removedToolNames;
                var removedRoots = d.removedRoots;
                if (removed && removed.length > 0) {
                    msg.textContent = '已保存 ' + tplStamp() + '——⚠️ 已剔除池外工具名 ' + removed.length + ' 个：' + removed.join('、');
                } else if (removedRoots && removedRoots.length > 0) {
                    msg.textContent = '已保存 ' + tplStamp() + '——⚠️ 已剔除池外根 id ' + removedRoots.length + ' 个：' + removedRoots.join('、');
                } else if (d.templateUnchanged) {
                    msg.textContent = '已保存 ' + tplStamp() + '——内容未变（未触发跟随广播）';
                } else {
                    msg.textContent = '已保存 ' + tplStamp() + '——跟随默认的猫已同步（生效仍为新会话）';
                }
            } else {
                msg.textContent = '保存失败: ' + d.error;
            }
            if (tplAutoPending) { tplAutoPending = false; tplScheduleSave(); }
        })
        .catch(function (e) {
            tplAutoBusy = false;
            document.getElementById('tplMsg').textContent = '保存请求失败: ' + e;
            if (tplAutoPending) { tplAutoPending = false; tplScheduleSave(); }
        });
}

// 模板面自动保存接线——控件变更 600ms 内落盘（聚合到 saveTpl 单点）
// 「保存并应用」按钮退役后，这里是唯一的保存触发面（勾选 / 输入 / 拖拽 / 增删都走 tplScheduleSave）
document.getElementById('tplBaseRole').addEventListener('input', tplScheduleSave);
document.getElementById('tplPersona').addEventListener('input', tplScheduleSave);
document.getElementById('tplIdleOnly').addEventListener('change', tplScheduleSave);
document.getElementById('tplTools').addEventListener('change', function (e) {
    if (e.target && e.target.type === 'checkbox') {
        if (tplToolPack === 'mau') { tplDefaultToolNames = collectChecked('tplTools').join(','); }
        tplScheduleSave();
    }
});
var tplToolPackSel = document.getElementById('tplToolPack');
if (tplToolPackSel) {
    tplToolPackSel.addEventListener('change', function () {
        tplToolPack = this.value || 'mau';
        renderTplToolsArea();
        tplScheduleSave();
    });
}
document.getElementById('tplPacks').addEventListener('change', function (e) {
    if (e.target && e.target.type === 'checkbox') { tplScheduleSave(); }
});
document.getElementById('tplRoots').addEventListener('change', function (e) {
    if (e.target && e.target.type === 'checkbox') { tplScheduleSave(); }
});

// ── 区块级全选（新猫默认模板——默认受控根 / 默认加载包）──
// 标题行最左侧勾选框：全选 / 全不选 + 半选态；块内条目变化回写。
// 勾选面是批量 createElement 渲染的（不改事件），所以渲染函数末尾回调 box.__syncSelect 重算组头态。
function wireBlockSelect(allId, boxId, cbClass) {
    var all = document.getElementById(allId);
    var box = document.getElementById(boxId);
    if (!all || !box) { return; }
    var baseTitle = all.title;
    function items() {
        var out = [];
        var boxes = box.querySelectorAll('input[type=checkbox].' + cbClass);
        for (var i = 0; i < boxes.length; i++) {
            if (!boxes[i].disabled) { out.push(boxes[i]); }
        }
        return out;
    }
    function sync() {
        var list = items();
        if (list.length === 0) {
            all.checked = false;
            all.indeterminate = false;
            all.disabled = true;
            all.title = '池为空——无可选项';
            return;
        }
        all.disabled = false;
        all.title = baseTitle;
        var on = 0;
        for (var i = 0; i < list.length; i++) { if (list[i].checked) { on = on + 1; } }
        all.checked = (on === list.length);
        all.indeterminate = (on > 0 && on < list.length);
    }
    // 标题行点击 = 收起 / 展开——勾选框不参与折叠
    all.addEventListener('click', function (e) { e.stopPropagation(); });
    all.addEventListener('change', function () {
        var list = items();
        for (var i = 0; i < list.length; i++) { list[i].checked = all.checked; }
        sync();
    });
    box.addEventListener('change', function (e) {
        if (e.target && e.target.type === 'checkbox') { sync(); }
    });
    box.__syncSelect = sync;
    sync();
}

wireBlockSelect('tplRootsAll', 'tplRoots', 'root-cb');
wireBlockSelect('tplPacksAll', 'tplPacks', 'tpl-pack-cb');

document.getElementById('tplRefresh').onclick = function () { loadTpl(); loadTplProfiles(); };
document.getElementById('tplInjectAddBtn').onclick = function () {
    var input = document.getElementById('tplInjectAdd');
    var val = input.value.trim();
    if (val.length === 0) { return; }
    if (!isValidInjectPath(val)) {
        document.getElementById('tplMsg').textContent = '路径拒绝——只接受完整路径（绝对路径或 id: 命名空间）: ' + val;
        return;
    }
    tplInjectList.push(val);
    input.value = '';
    renderTplInject();
    tplScheduleSave();
};
// 前文方案切换 / 新建 / 删除——Mau默认 = cat-default（重新读 cat-default 填编辑面）；自建方案 = 方案池
var tplProfileSelEl = document.getElementById('tplProfileSel');
if (tplProfileSelEl) {
    tplProfileSelEl.addEventListener('change', function () {
        tplProfileId = this.value || 'mau-default';
        renderTplProfileSel();
        if (tplProfileId === 'mau-default') {
            loadTpl();
        } else {
            applyTplProfileToEditors();
        }
    });
}
var tplProfileNewBtn = document.getElementById('tplProfileNew');
if (tplProfileNewBtn) {
    tplProfileNewBtn.onclick = function () {
        var msg = document.getElementById('tplMsg');
        var name = (typeof prompt === 'function') ? prompt('前文方案名（唯一）——新建后自填加载包与前文 List', '') : '';
        if (name === null) { return; }
        name = (name || '').trim();
        if (!name) { msg.textContent = '方案名不能为空'; return; }
        fetch('/api/v1/inject-profiles', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                name: name,
                packs: collectTplPacks(),
                injectList: tplInjectList.slice(),
                injectDisabled: tplInjectDisabled.slice()
            })
        })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                if (d.ok) {
                    tplProfileId = d.id;
                    msg.textContent = '已新建前文方案：' + name;
                    loadTplProfiles().then(function () {
                        renderTplProfileSel();
                        applyTplProfileToEditors();
                    });
                } else {
                    msg.textContent = '新建失败: ' + d.error;
                }
            })
            .catch(function (e) { msg.textContent = '新建请求失败: ' + e; });
    };
}
var tplProfileDelBtn = document.getElementById('tplProfileDel');
if (tplProfileDelBtn) {
    tplProfileDelBtn.onclick = function () {
        var msg = document.getElementById('tplMsg');
        if (tplProfileId === 'mau-default') { msg.textContent = '内置方案 Mau默认 不可删除'; return; }
        if (typeof confirm === 'function' && !confirm('删除前文方案「' + tplProfileId + '」？')) { return; }
        fetch('/api/v1/inject-profiles/delete', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ id: tplProfileId })
        })
            .then(function (r) { return r.json(); })
            .then(function (d) {
                if (d.ok) {
                    tplProfileId = 'mau-default';
                    msg.textContent = '已删除前文方案';
                    loadTplProfiles().then(function () { loadTpl(); });
                } else {
                    msg.textContent = '删除失败: ' + d.error;
                }
            })
            .catch(function (e) { msg.textContent = '删除请求失败: ' + e; });
    };
}
loadTpl();
loadTplProfiles();

// [段] 受控根编辑面（M3d 体验轮——workspace roots 管理员面；保存后立即生效（不重启）；含受控根外地址申请渠道）
var rootsList = [];

function renderRoots() {
    var body = document.querySelector('#rootsTable tbody');
    body.textContent = '';
    for (var i = 0; i < rootsList.length; i++) {
        (function (idx) {
            var tr = document.createElement('tr');
            var tdId = document.createElement('td');
            tdId.textContent = rootsList[idx].id + (rootsList[idx].fixedRoot ? ' · 系统根' : '');
            tdId.style.color = 'var(--ch-identity)';
            tr.appendChild(tdId);
            var tdPath = document.createElement('td');
            tdPath.textContent = rootsList[idx].path;
            tdPath.style.wordBreak = 'break-all';
            tr.appendChild(tdPath);
            var tdNote = document.createElement('td');
            tdNote.textContent = rootsList[idx].note || '';
            tdNote.style.color = 'var(--ch-ok-weak)';
            tr.appendChild(tdNote);
            var tdW = document.createElement('td');
            tdW.textContent = rootsList[idx].writable ? '读写' : '只读';
            tdW.style.color = rootsList[idx].writable ? 'var(--ch-ok)' : 'var(--ch-err)';
            tr.appendChild(tdW);
            var tdOp = document.createElement('td');
            var editBtn = document.createElement('button');
            editBtn.textContent = '编辑';
            editBtn.className = 'btn-mini tight info';
            var lockedRootId = (rootsList[idx].id || '').toLowerCase();
            if (lockedRootId === 'data') {
                // 路径锁定根（A273）——data = 应用数据根：路径由系统计算，后端同校验拒绝；db 自 A321 起可编辑
                editBtn.disabled = true;
                editBtn.title = '数据根固定为应用数据目录——不可修改';
            } else {
                editBtn.onclick = function () {
                    enterEditRoot(idx);
                };
            }
            tdOp.appendChild(editBtn);
            var rm = document.createElement('button');
            rm.textContent = '移除';
            rm.className = 'btn-mini tight danger';
            if (rootsList[idx].fixedRoot) {
                // 系统根——三列固定且不可移除（后端同校验兜底）
                rm.disabled = true;
                rm.title = '系统根——不可移除';
            } else {
                rm.onclick = function () {
                    // 移除确认——保存并重启后生效；未保存前可刷新页面恢复
                    if (!window.confirm('移除受控根「' + rootsList[idx].id + '」？（保存后立即生效）')) { return; }
                    rootsList.splice(idx, 1);
                    renderRoots();
                };
            }
            tdOp.appendChild(rm);
            tr.appendChild(tdOp);
            body.appendChild(tr);
        })(i);
    }
}

// 行内编辑——把指定行切换为输入框（id/path/writable 可改；确定/取消）
function enterEditRoot(idx) {
    var body = document.querySelector('#rootsTable tbody');
    body.textContent = '';
    for (var i = 0; i < rootsList.length; i++) {
        (function (rowIdx) {
            var tr = document.createElement('tr');
            if (rowIdx === idx) {
                var isFixedRow = rootsList[rowIdx].fixedRoot === true;
                var tdId = document.createElement('td');
                var idIn = document.createElement('input');
                idIn.value = rootsList[rowIdx].id;
                idIn.className = 'input-mini';
                idIn.style.width = '90%';
                if (isFixedRow) {
                    // 系统根——id / 注释 / 读写标志固定，只放开路径
                    idIn.disabled = true;
                    idIn.title = '系统根——id 不可修改';
                }
                tdId.appendChild(idIn);
                tr.appendChild(tdId);
                var tdPath = document.createElement('td');
                var pathIn = document.createElement('input');
                pathIn.value = rootsList[rowIdx].path;
                pathIn.className = 'input-mini';
                pathIn.style.width = '96%';
                var isLockedRow = isFixedRow && (rootsList[rowIdx].id || '').toLowerCase() === 'data';
                if (isLockedRow) {
                    // 路径锁定根（data）——只读展示，确定时忽略路径改动；db 自 A321 起 path 可配置
                    pathIn.disabled = true;
                    pathIn.title = '路径由系统固定——不可修改';
                }
                tdPath.appendChild(pathIn);
                tr.appendChild(tdPath);
                var tdNote = document.createElement('td');
                var noteIn = document.createElement('input');
                noteIn.value = rootsList[rowIdx].note || '';
                noteIn.maxLength = 20;
                noteIn.placeholder = '≤20 字';
                noteIn.className = 'input-mini';
                noteIn.style.width = '96%';
                if (isFixedRow) {
                    noteIn.disabled = true;
                    noteIn.title = '系统根——注释固定';
                }
                tdNote.appendChild(noteIn);
                tr.appendChild(tdNote);
                var tdW = document.createElement('td');
                var wSel = document.createElement('select');
                var optW = document.createElement('option');
                optW.value = 'true';
                optW.textContent = '读写';
                var optR = document.createElement('option');
                optR.value = 'false';
                optR.textContent = '只读';
                wSel.appendChild(optW);
                wSel.appendChild(optR);
                wSel.value = rootsList[rowIdx].writable ? 'true' : 'false';
                wSel.className = 'input-mini';
                if (isFixedRow) {
                    wSel.disabled = true;
                    wSel.title = '系统根——读写标志固定';
                }
                tdW.appendChild(wSel);
                tr.appendChild(tdW);
                var tdOp = document.createElement('td');
                var okBtn = document.createElement('button');
                okBtn.textContent = '确定';
                okBtn.className = 'btn-mini primary tight';
                okBtn.onclick = function () {
                    var nid = idIn.value.trim().toLowerCase();
                    var npath = pathIn.value.trim();
                    if (isLockedRow) {
                        // 路径锁定根——以原值落回（防程序性改动绕过只读）
                        npath = rootsList[rowIdx].path;
                    }
                    var nw = wSel.value === 'true';
                    if (nid.length === 0 || npath.length === 0) {
                        document.getElementById('rootsMsg').textContent = 'id 和路径不能为空';
                        return;
                    }
                    if (!/^[a-z0-9]+$/.test(nid)) {
                        document.getElementById('rootsMsg').textContent = 'id 非法——仅字母/数字（自动转小写）';
                        return;
                    }
                    for (var k = 0; k < rootsList.length; k++) {
                        if (k !== rowIdx && (rootsList[k].id || '').toLowerCase() === nid) {
                            document.getElementById('rootsMsg').textContent = 'id 重复: ' + nid;
                            return;
                        }
                    }
                    var nnote = noteIn.value.trim();
                    if (nnote.length > 20) {
                        document.getElementById('rootsMsg').textContent = '注释超长——最多 20 字';
                        return;
                    }
                    if (isFixedRow) {
                        // 系统根——只放开路径（id/注释/读写由系统固定，后端同校验兜底）
                        rootsList[rowIdx].path = npath;
                    } else {
                        rootsList[rowIdx] = { id: nid, path: npath, writable: nw, note: nnote, fixedRoot: false };
                    }
                    renderRoots();
                };
                tdOp.appendChild(okBtn);
                var cancelBtn = document.createElement('button');
                cancelBtn.textContent = '取消';
                cancelBtn.className = 'btn-mini tight';
                cancelBtn.onclick = function () {
                    renderRoots();
                };
                tdOp.appendChild(cancelBtn);
                tr.appendChild(tdOp);
            } else {
                var tdId2 = document.createElement('td');
                tdId2.textContent = rootsList[rowIdx].id;
                tdId2.style.color = 'var(--ch-identity)';
                tr.appendChild(tdId2);
                var tdPath2 = document.createElement('td');
                tdPath2.textContent = rootsList[rowIdx].path;
                tdPath2.style.wordBreak = 'break-all';
                tr.appendChild(tdPath2);
                var tdNote2 = document.createElement('td');
                tdNote2.textContent = rootsList[rowIdx].note || '';
                tdNote2.style.color = 'var(--ch-ok-weak)';
                tr.appendChild(tdNote2);
                var tdW2 = document.createElement('td');
                tdW2.textContent = rootsList[rowIdx].writable ? '读写' : '只读';
                tdW2.style.color = rootsList[rowIdx].writable ? 'var(--ch-ok)' : 'var(--ch-err)';
                tr.appendChild(tdW2);
                var tdOp2 = document.createElement('td');
                tdOp2.textContent = '';
                tr.appendChild(tdOp2);
            }
            body.appendChild(tr);
        })(i);
    }
}

function loadRoots() {
    fetch('/api/v1/workspace')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('rootsMsg').textContent = '读取失败: ' + (d.error || '');
                return;
            }
            rootsList = (d.roots || []).slice();
            renderRoots();
        })
        .catch(function () {
            document.getElementById('rootsMsg').textContent = '读取失败——宿主未运行？';
        });
}

function saveRoots() {
    var payload = { roots: rootsList };
    fetch('/api/v1/workspace', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            document.getElementById('rootsMsg').textContent = d.ok ? '已保存——立即生效（不重启）' : '保存失败: ' + (d.error || '');
        });
}

// 受控根外地址申请——登记后立即生效并填进受控根表（申请时提示最小化申请）
function requestRoot() {
    var msg = document.getElementById('rootReqMsg');
    var path = document.getElementById('rootReqPath').value.trim();
    if (path.length === 0) {
        msg.textContent = '请填写绝对路径（受控根地址原则上最小化申请——只填必需的最小目录）';
        return;
    }
    var payload = {
        path: path,
        note: document.getElementById('rootReqNote').value.trim(),
        writable: document.getElementById('rootReqWritable').value === 'true'
    };
    msg.textContent = '提交申请…';
    fetch('/api/v1/workspace/request', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d.ok) {
                msg.textContent = d.notice || '已登记并立即生效';
                document.getElementById('rootReqPath').value = '';
                document.getElementById('rootReqNote').value = '';
                loadRoots();
            } else {
                msg.textContent = '申请失败: ' + (d.error || '');
            }
        })
        .catch(function () {
            msg.textContent = '申请请求失败——宿主未运行？';
        });
}

document.getElementById('rootAddBtn').onclick = function () {
    var id = document.getElementById('rootNewId').value.trim().toLowerCase();
    var path = document.getElementById('rootNewPath').value.trim();
    var writable = document.getElementById('rootNewWritable').value === 'true';
    if (id.length === 0 || path.length === 0) {
        document.getElementById('rootsMsg').textContent = 'id 和路径不能为空';
        return;
    }
    if (!/^[a-z0-9]+$/.test(id)) {
        document.getElementById('rootsMsg').textContent = 'id 非法——仅字母/数字（自动转小写）';
        return;
    }
    // PS 保留驱动器名镜像——权威在后端 AdminService.IsReservedPsDriveName（此处只为即时反馈）
    var PS_RESERVED = ['alias', 'cert', 'env', 'function', 'hkcu', 'hklm', 'variable', 'wsman', 'temp'];
    if (/^[a-z]$/.test(id) || PS_RESERVED.indexOf(id) >= 0) {
        document.getElementById('rootsMsg').textContent = 'id 与 PowerShell 内置驱动器同名（ps 根寻址会失效）: ' + id;
        return;
    }
    for (var i = 0; i < rootsList.length; i++) {
        if ((rootsList[i].id || '').toLowerCase() === id) {
            document.getElementById('rootsMsg').textContent = 'id 重复: ' + id;
            return;
        }
    }
    var note = document.getElementById('rootNewNote').value.trim();
    if (note.length > 20) {
        document.getElementById('rootsMsg').textContent = '注释超长——最多 20 字';
        return;
    }
    rootsList.push({ id: id, path: path, writable: writable, note: note, fixedRoot: false });
    document.getElementById('rootNewId').value = '';
    document.getElementById('rootNewPath').value = '';
    document.getElementById('rootNewNote').value = '';
    renderRoots();
};
// 宿主重启——配置类改动（受控根保存后）由面板直接发起：只登记请求，接力由宿主主循环在全局 Idle 后执行
function restartHost() {
    var msg = document.getElementById('rootsMsg');
    if (!window.confirm('重启宿主？会在全局空闲后执行（有猫在跑或工具在途时最多等 30 秒，超时自动撤销）。重启期间页面会短暂断开，恢复后自动重连。')) {
        return;
    }
    msg.textContent = '提交重启请求…';
    fetch('/api/v1/host-restart', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode: 'host', push: '管理面板：配置页请求重启' })
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            msg.textContent = d.ok
                ? '已登记重启（' + d.mode + '）——' + (d.note || '')
                : '重启请求失败: ' + (d.error || '');
        })
        .catch(function () {
            msg.textContent = '重启请求已发出——宿主可能正在停机';
        });
}

document.getElementById('rootsRestart').onclick = restartHost;

document.getElementById('rootsSave').onclick = saveRoots;
document.getElementById('rootReqBtn').onclick = requestRoot;
loadRoots();

// [R4 加载包] 猫级挂载勾选——池全量 allPacks；packs 当前已挂载；pack 工具按此授权
function renderPackChecks(allPacks, packs) {
    var box = document.getElementById('catCfgPacks');
    box.textContent = '';
    if (!allPacks || allPacks.length === 0) {
        var empty = document.createElement('span');
        empty.style.cssText = 'font-size:var(--ch-fs-tag);color:var(--ch-fg-weak)';
        empty.textContent = '（池为空——在配置页「加载包池」新建）';
        box.appendChild(empty);
        return;
    }
    var mounted = {};
    if (packs && packs.length > 0) {
        for (var i = 0; i < packs.length; i++) { mounted[packs[i]] = true; }
    }
    for (var j = 0; j < allPacks.length; j++) {
        (function (pack) {
            var label = document.createElement('label');
            label.style.cssText = 'display:flex;align-items:center;gap:4px;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg);cursor:pointer';
            var cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.className = 'pack-cb';
            cb.setAttribute('data-pack', pack.key);
            cb.checked = mounted[pack.key] === true;
            label.appendChild(cb);
            var txt = document.createElement('span');
            var desc = pack.desc && pack.desc.length > 0 ? '（' + pack.desc + '）' : '';
            txt.textContent = pack.key + desc;
            if (pack.pathCount) { txt.title = pack.pathCount + ' 个路径项'; }
            label.appendChild(txt);
            box.appendChild(label);
        })(allPacks[j]);
    }
}

function collectPackChecks() {
    var keys = [];
    var boxes = document.querySelectorAll('#catCfgPacks input[type=checkbox].pack-cb');
    for (var i = 0; i < boxes.length; i++) {
        if (boxes[i].checked) { keys.push(boxes[i].getAttribute('data-pack')); }
    }
    return keys;
}

// 包池管理入口在配置页「加载包池」区（本弹层只做猫级挂载勾选——池 CRUD 见 panel-packs.js）

// [R4 加载包] 新猫默认模板——默认挂载包勾选（池全量 allPacks；defaultPacks 当前默认值；新猫创建时继承）
function renderTplPacks(allPacks, defaultPacks) {
    var box = document.getElementById('tplPacks');
    box.textContent = '';
    if (!allPacks || allPacks.length === 0) {
        var empty = document.createElement('span');
        empty.style.cssText = 'font-size:var(--ch-fs-tag);color:var(--ch-fg-weak)';
        empty.textContent = '（池为空——在「加载包池」区新建）';
        box.appendChild(empty);
        if (typeof box.__syncSelect === 'function') { box.__syncSelect(); }
        return;
    }
    var mounted = {};
    if (defaultPacks && defaultPacks.length > 0) {
        for (var i = 0; i < defaultPacks.length; i++) { mounted[defaultPacks[i]] = true; }
    }
    for (var j = 0; j < allPacks.length; j++) {
        (function (pack) {
            var label = document.createElement('label');
            label.style.cssText = 'display:flex;align-items:center;gap:4px;background:var(--ch-bg-chip);border:1px solid var(--ch-line);border-radius:4px;padding:3px 8px;font-size:var(--ch-fs-tag);color:var(--ch-fg);cursor:pointer';
            var cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.className = 'tpl-pack-cb';
            cb.setAttribute('data-pack', pack.key);
            cb.checked = mounted[pack.key] === true;
            label.appendChild(cb);
            var txt = document.createElement('span');
            var desc = pack.desc && pack.desc.length > 0 ? '（' + pack.desc + '）' : '';
            txt.textContent = pack.key + desc;
            label.appendChild(txt);
            box.appendChild(label);
        })(allPacks[j]);
    }
    if (typeof box.__syncSelect === 'function') { box.__syncSelect(); }
}

function collectTplPacks() {
    var keys = [];
    var boxes = document.querySelectorAll('#tplPacks input[type=checkbox].tpl-pack-cb');
    for (var i = 0; i < boxes.length; i++) {
        if (boxes[i].checked) { keys.push(boxes[i].getAttribute('data-pack')); }
    }
    return keys;
}

// [段15c] 主面板专用弹层——工具清单（含人设）/ 目录白名单（2026-10-01 主面板轮）
// 定位：主面板行内入口——打开时拉该猫配置（与完整配置弹层同源）；保存走 POST /api/v1/cat-config 部分字段写（缺省字段保留旧值）
var catToolsModalEl = document.getElementById('catToolsModal');
var catRootsModalEl = document.getElementById('catRootsModal');
var catQuickTarget = '';

// 工具清单弹层——工具勾选（分组）+ 人设（同块，与完整配置弹层一致）
function openCatTools(catId, name) {
    catQuickTarget = catId;
    document.getElementById('catToolsTitle').textContent = name;
    document.getElementById('catToolsMsg').textContent = '';
    fetch('/api/v1/cat-config?cat=' + encodeURIComponent(catId))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('catToolsMsg').textContent = '读取失败: ' + (d.error || '');
                catToolsModalEl.style.display = 'flex';
                return;
            }
            catCfgAllTools = d.allTools || d.allToolNames || [];
            catCfgDefectGroups = d.defectGroups || [];
            renderGroupedChecks('catToolsChecks', catCfgAllTools, parseToolChecked(d.toolNames || ''), catId === 'majordomo' ? 'on' : 'off');
            document.getElementById('catToolsPersona').value = d.persona || '';
            catToolsModalEl.style.display = 'flex';
        })
        .catch(function () {
            document.getElementById('catToolsMsg').textContent = '读取失败——宿主未运行？';
            catToolsModalEl.style.display = 'flex';
        });
}

function saveCatTools() {
    var toolNames = collectChecked('catToolsChecks');
    // 一件都不勾 = 显式零工具（同 saveCatCfg 语义：后端 toolsEmpty 标记，不回落全量）
    var payload = {
        cat: catQuickTarget,
        toolNames: toolNames.join(','),
        persona: document.getElementById('catToolsPersona').value
    };
    postCatConfig(payload, 'catToolsMsg');
}

// 目录白名单弹层——根勾选（workspace 系统根必选不可取消）
function openCatRoots(catId, name) {
    catQuickTarget = catId;
    document.getElementById('catRootsTitle').textContent = name;
    document.getElementById('catRootsMsg').textContent = '';
    fetch('/api/v1/cat-config?cat=' + encodeURIComponent(catId))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('catRootsMsg').textContent = '读取失败: ' + (d.error || '');
                catRootsModalEl.style.display = 'flex';
                return;
            }
            renderRootChecks('catRootsChecks', d.allRoots || [], d.enabledRoots || []);
            catRootsModalEl.style.display = 'flex';
        })
        .catch(function () {
            document.getElementById('catRootsMsg').textContent = '读取失败——宿主未运行？';
            catRootsModalEl.style.display = 'flex';
        });
}

function saveCatRoots() {
    var payload = {
        cat: catQuickTarget,
        enabledRoots: collectRootChecks('catRootsChecks')
    };
    postCatConfig(payload, 'catRootsMsg');
}

// 部分字段写入——POST /api/v1/cat-config（字段级合并写：出现即覆盖 / 缺省即保留；回执 = 落盘结果）
// onOk：可选成功回调（调用面同步自己的待保存清单——如前文注入弹层回填猫配置弹层的清单）
function postCatConfig(payload, msgId, onOk) {
    var msg = document.getElementById(msgId);
    msg.textContent = '保存中…';
    fetch('/api/v1/cat-config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
    })
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                msg.textContent = '保存失败: ' + (d.error || '');
                return;
            }
            if (d.autoUnfollowed && d.autoUnfollowed.length > 0) {
                msg.textContent = '已保存——' + autoUnfollowText(d.autoUnfollowed) + '；新会话生效';
            } else if (d.toolNames === '') {
                msg.textContent = '已保存——本猫无任何可配置工具（工具面为空，注入报告不出工具段）';
            } else {
                msg.textContent = '已保存——新会话生效';
            }
            if (onOk) { onOk(); }
            // 端点同步落盘——回执到达即真相，直接刷新多猫列表（不再赌 400ms 延迟）
            if (typeof loadCats === 'function') { loadCats(); }
        })
        .catch(function (e) {
            msg.textContent = '请求失败: ' + e.message + '（宿主未运行或端点不存在？）';
        });
}

document.getElementById('catToolsSave').onclick = saveCatTools;
document.getElementById('catToolsCancel').onclick = function () { catToolsModalEl.style.display = 'none'; };
document.getElementById('catToolsClose').onclick = function () { catToolsModalEl.style.display = 'none'; };
document.getElementById('catRootsSave').onclick = saveCatRoots;
document.getElementById('catRootsCancel').onclick = function () { catRootsModalEl.style.display = 'none'; };
document.getElementById('catRootsClose').onclick = function () { catRootsModalEl.style.display = 'none'; };

// [段16] 前文注入弹层（2026-10-01 易用性轮）——候选 = 新猫默认模板的默认前文池（配置页 → 新猫默认模板 → 默认前文）
// 入口两处：多猫行「前文注入」按钮 / 猫配置弹层「选择前文」按钮——共用同一面
// 语义：池内条目勾选（按池内顺序注入）+ 池外条目单列保留（可逐个移除——不静默丢）；保存走字段级合并写
var catInjectModalEl = document.getElementById('catInjectModal');
var catInjectTarget = '';
var catInjectPool = [];
var catInjectChecked = {};
var catInjectExtra = [];
var catInjectOnSaved = null;

function openCatInject(catId, name, onSaved) {
    catInjectTarget = catId;
    catInjectOnSaved = onSaved || null;
    catInjectPool = [];
    catInjectChecked = {};
    catInjectExtra = [];
    document.getElementById('catInjectTitle').textContent = name || catId;
    document.getElementById('catInjectMsg').textContent = '';
    var cur = null;
    var pending = 2;
    function step() {
        pending = pending - 1;
        if (pending > 0) { return; }
        classifyCatInject(cur);
        renderCatInject();
        catInjectModalEl.style.display = 'flex';
    }
    // 池 = 新猫默认模板的默认前文「启用集」（读取失败 = 空池 + 出声，不静默降级）
    // 模板里取消勾选的条目（defaultInjectDisabled）不进候选——它们只保留在模板池里，可再勾回
    fetch('/api/v1/cat-default')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            var pool = (d && d.defaultInjectList) ? d.defaultInjectList.slice() : [];
            var off = (d && d.defaultInjectDisabled) ? d.defaultInjectDisabled : [];
            catInjectPool = [];
            for (var i = 0; i < pool.length; i++) {
                if (off.indexOf(pool[i]) < 0) { catInjectPool.push(pool[i]); }
            }
            step();
        })
        .catch(function () { step(); });
    // 现值 = 该猫 injectList（读取失败出声，不把失败当空清单）
    fetch('/api/v1/cat-config?cat=' + encodeURIComponent(catId))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d.ok) {
                document.getElementById('catInjectMsg').textContent = '读取失败: ' + (d.error || '');
                step();
                return;
            }
            cur = d.injectList || [];
            step();
        })
        .catch(function () {
            document.getElementById('catInjectMsg').textContent = '读取失败——宿主未运行？';
            step();
        });
}

// 现值分类——池内条目进勾选态（勾上）/ 池外条目进保留区（不静默丢）
function classifyCatInject(cur) {
    catInjectChecked = {};
    catInjectExtra = [];
    var poolSet = {};
    for (var i = 0; i < catInjectPool.length; i++) { poolSet[catInjectPool[i]] = true; }
    var list = cur || [];
    for (var j = 0; j < list.length; j++) {
        if (poolSet[list[j]] === true) { catInjectChecked[list[j]] = true; }
        else { catInjectExtra.push(list[j]); }
    }
}

function renderCatInject() {
    var box = document.getElementById('catInjectPool');
    box.textContent = '';
    if (catInjectPool.length === 0) {
        var empty = document.createElement('div');
        empty.style.cssText = 'color:var(--ch-fg-faint);font-size:var(--ch-fs-tag)';
        empty.textContent = '（默认前文池为空——先到「配置页 → 新猫默认模板 → 默认前文」添加条目）';
        box.appendChild(empty);
    }
    for (var i = 0; i < catInjectPool.length; i++) {
        (function (path) {
            var row = document.createElement('label');
            row.style.cssText = 'display:flex;align-items:center;gap:6px;margin-top:3px;font-size:var(--ch-fs-tag);color:var(--ch-ok-weak);cursor:pointer';
            var cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.checked = catInjectChecked[path] === true;
            cb.onchange = function () { catInjectChecked[path] = cb.checked; };
            row.appendChild(cb);
            var txt = document.createElement('span');
            txt.textContent = path;
            txt.style.cssText = 'word-break:break-all';
            row.appendChild(txt);
            box.appendChild(row);
        })(catInjectPool[i]);
    }
    var wrap = document.getElementById('catInjectExtraWrap');
    var exBox = document.getElementById('catInjectExtra');
    exBox.textContent = '';
    wrap.style.display = catInjectExtra.length > 0 ? 'block' : 'none';
    for (var j = 0; j < catInjectExtra.length; j++) {
        (function (idx) {
            var row = document.createElement('div');
            row.style.cssText = 'display:flex;gap:6px;align-items:center;margin-top:3px';
            var txt = document.createElement('span');
            txt.textContent = catInjectExtra[idx];
            txt.style.cssText = 'flex:1;color:var(--ch-warn);font-size:var(--ch-fs-tag);word-break:break-all';
            row.appendChild(txt);
            var rm = document.createElement('button');
            rm.textContent = '移除';
            rm.className = 'btn-mini tight danger';
            rm.onclick = function () { catInjectExtra.splice(idx, 1); renderCatInject(); };
            row.appendChild(rm);
            exBox.appendChild(row);
        })(j);
    }
}

// 保存载荷——池内勾选项（池序）+ 池外保留项（原序）
function catInjectPayloadList() {
    var list = [];
    for (var i = 0; i < catInjectPool.length; i++) {
        if (catInjectChecked[catInjectPool[i]] === true) { list.push(catInjectPool[i]); }
    }
    for (var j = 0; j < catInjectExtra.length; j++) { list.push(catInjectExtra[j]); }
    return list;
}

function saveCatInject() {
    var list = catInjectPayloadList();
    postCatConfig({ cat: catInjectTarget, injectList: list }, 'catInjectMsg', function () {
        if (catInjectOnSaved) { catInjectOnSaved(list); }
    });
}

document.getElementById('catInjectSave').onclick = saveCatInject;
document.getElementById('catInjectCancel').onclick = function () { catInjectModalEl.style.display = 'none'; };
document.getElementById('catInjectClose').onclick = function () { catInjectModalEl.style.display = 'none'; };
