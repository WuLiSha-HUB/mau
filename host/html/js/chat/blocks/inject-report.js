// ═══════════════════════════════════════════
// blocks/inject-report.js —— inject_report 块（persist 类 · 前文加载报告）
//
// 契约：
//   item = { type:'inject_report', ts, msgIndex, round,
//            payload:{ files:[{file, status, chars, bytes?, message?}], total, ok, missing, failed,
//                     toolGroups:[{group, tools:[{name}]}], mount? } }
//   status = ok / missing / error 三态；mount = 当前挂载的项目名（空=未挂载）
//
// 形态（2026-11-07 重做）：
//   📚 汇总头 + 两栏并排 + 连续同父收纳 + 只显示 token(k)
//   行 = 「目录(件数) 文件名…  ×k」；同父且相邻的文件收成一行，折行续行悬挂缩进
//   项目挂载：默认只到基线（reference-purge）收尾；按钮点击时才向宿主取项目清单
//            （含每项目最后改动时间）；选中 = 宿主把项目 Job/档案追加进 injectList
//            并立即重建会话（等同新会话重注入），取消 = 移除后再重建
//   工具组：每组一行「这一组全开的话能做什么」的一句人话（能力表 `tools/groups.js`，全量面 = Bricks/TOOLS）；
//          全开直出该句；非全开在该句后追加缺项；未登记的组回落「组名 —— 工具名」并标出
//
// 产出：.chat-row.assistant.inject > .chat-plain.inject > .inject-report
// 来源：chat-view.js chatInjectReportHtml（第 268-300 行）
// 转义：统一走 mdEscapeHtml（lib/md.js 唯一转义入口）
// ═══════════════════════════════════════════

// 体量 → token（与宿主 PromptPlanBuilder.TokensPerByte 同口径：0.32 token/字节）
var IR_TOK_PER_BYTE = 0.32;

function irNorm(p) { return String(p || '').replace(/\\/g, '/').replace(/\/+$/, ''); }

function irDirOf(p) {
    var t = irNorm(p);
    var i = t.lastIndexOf('/');
    if (i >= 0) { return t.slice(0, i); }
    var c = t.indexOf(':');
    return c > 1 ? t.slice(0, c + 1) : '';
}

function irBaseOf(p) {
    var t = irNorm(p);
    var i = t.lastIndexOf('/');
    if (i >= 0) { return t.slice(i + 1); }
    var c = t.indexOf(':');
    return c > 1 ? t.slice(c + 1) : t;
}

// 逐文件结果 → 行（合并只发生在相邻且同父的文件之间，顺序即注入顺序）
function irRows(files) {
    var rows = [];
    for (var i = 0; i < files.length; i++) {
        var f = files[i];
        var name = f.file || '';
        var dir = irDirOf(name);
        var last = rows[rows.length - 1];
        if (last && last.dir === dir) {
            last.mem.push(irBaseOf(name));
            last.count = last.count + 1;
            last.bytes = last.bytes + (f.bytes || 0);
            last.chars = last.chars + (f.chars || 0);
            if (f.status !== 'ok') { last.bad = true; }
        } else {
            rows.push({
                dir: dir,
                mem: [irBaseOf(name)],
                count: 1,
                bytes: (f.bytes || 0),
                chars: (f.chars || 0),
                bad: f.status !== 'ok'
            });
        }
    }
    return rows;
}

// 行 token（bytes 优先；缺失时按字符数估算）
function irTok(row) {
    if (row.bytes > 0) { return row.bytes * IR_TOK_PER_BYTE; }
    return row.chars * IR_TOK_PER_BYTE;
}

function irRowHtml(r) {
    var cls = r.bad ? ' missing' : '';
    var tk = irTok(r) / 1000;
    return '<div class="ir-row' + cls + '"><span><span class="ir-dir">' + mdEscapeHtml(r.dir) + '</span>'
        + '<span class="ir-n">(' + r.count + '件)</span>'
        + '<span class="ir-mem">' + mdEscapeHtml(r.mem.join(' ')) + '</span></span>'
        + '<span class="ir-tk">' + tk.toFixed(1) + 'k</span></div>';
}

function irColsHtml(rows) {
    var half = Math.ceil(rows.length / 2);
    var left = [], right = [];
    for (var i = 0; i < rows.length; i++) {
        (i < half ? left : right).push(irRowHtml(rows[i]));
    }
    return '<div class="ir-cols"><div class="ir-col">' + left.join('') + '</div>'
        + '<div class="ir-col">' + right.join('') + '</div></div>';
}

// 挂载态：payload.mount 优先——后端总写该键（空串 = 明确未挂载，不再按明细反推）；
// 旧载荷缺该键时按「存在 ccbp:Project/<名> 行」推断
function irMount(rows, d) {
    if (d && Object.prototype.hasOwnProperty.call(d, 'mount')) {
        return String(d.mount || '');
    }
    for (var i = 0; i < rows.length; i++) {
        var m = rows[i].dir.match(/^ccbp:Project\/([^\/]+)/);
        if (m) { return m[1]; }
    }
    return '';
}

// 最后改动时间：24 小时内 → 「N 分钟之前」；超过 → 「MM-DD HH:mm」
function irAgo(iso) {
    var t = new Date(iso).getTime();
    if (isNaN(t)) { return ''; }
    var min = Math.floor((Date.now() - t) / 60000);
    if (min < 24 * 60) { return (min < 1 ? 0 : min) + ' 分钟之前'; }
    var d = new Date(t);
    var p = function (n) { return (n < 10 ? '0' : '') + n; };
    return p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
}

// 工具组一行文案——「这一行工具开着能做什么」：全开直出能力串，非全开先说能做什么再报缺什么
// 数据：payload.toolGroups[{group, tools:[{name,desc}]}]（已启用面）× TOOL_GROUP_DECL（全量面）
// 未登记的组回落旧形态（组名 —— 工具名）并标出，不静默丢
function irToolLineHtml(g) {
    var group = g.group || '内置';
    var tools = g.tools || [];
    var enabled = [];
    for (var i = 0; i < tools.length; i++) { enabled.push(tools[i].name); }
    // 工具包模式（2026-12-19）——包内工具归入「工具包 <名>」一组：包级一句人话 + 逐工具中文说明
    // （TOOL_PACK_DECL，groups.js）；未登记的包回落旧形态（工具名直列）
    if (group.indexOf('工具包 ') === 0) {
        var packDecl = (typeof toolPackDeclOf === 'function') ? toolPackDeclOf(group.slice(4)) : null;
        if (!packDecl) {
            return '<div class="ir-tool-row"><span class="ir-tool-group">' + mdEscapeHtml(group) + '</span> —— '
                + enabled.length + ' 件：' + mdEscapeHtml(enabled.join('、')) + '</div>';
        }
        var packRows = '';
        for (var t = 0; t < enabled.length; t++) {
            var nm = enabled[t];
            var zh = (packDecl.tools && packDecl.tools[nm]) ? packDecl.tools[nm] : '';
            packRows += '<div class="ir-pack-tool"><span class="ir-pack-tool-name">' + mdEscapeHtml(nm) + '</span>'
                + (zh ? '<span class="ir-pack-tool-desc">' + mdEscapeHtml(zh) + '</span>' : '') + '</div>';
        }
        return '<div class="ir-tool-row ir-pack-row"><span class="ir-tool-group">' + mdEscapeHtml(group) + '</span> —— '
            + mdEscapeHtml(packDecl.desc || '') + '<span class="ir-tool-count">（' + enabled.length + ' 件）</span>'
            + '<div class="ir-pack-tools">' + packRows + '</div></div>';
    }
    var decl = (typeof toolGroupDeclOf === 'function') ? toolGroupDeclOf(group) : null;
    if (!decl) {
        return '<div class="ir-tool-row"><span class="ir-tool-group">' + mdEscapeHtml(group)
            + '</span> —— ' + mdEscapeHtml(enabled.join('、'))
            + ' <span class="ir-tool-miss">（能力表未登记——按工具名直出）</span></div>';
    }
    var all = [];
    var key = '';
    for (key in decl.tools) {
        if (Object.prototype.hasOwnProperty.call(decl.tools, key)) { all.push(key); }
    }
    var miss = [];
    for (var a = 0; a < all.length; a++) {
        if (enabled.indexOf(all[a]) < 0) { miss.push(decl.tools[all[a]]); }
    }
    var extra = [];
    for (var e = 0; e < enabled.length; e++) {
        if (all.indexOf(enabled[e]) < 0) { extra.push(enabled[e]); }
    }
    // desc 按该组「全开」写一句能做什么；非全开只在后面追加缺项，不按条目重述能力
    var head = '<span class="ir-tool-group">' + mdEscapeHtml(decl.name || group) + '</span> —— ';
    var desc = decl.desc || '';
    if (miss.length === 0 && extra.length === 0) {
        return '<div class="ir-tool-row">' + head + mdEscapeHtml(desc) + '</div>';
    }
    var shown = miss.slice(0, 4);
    var missText = shown.join(' · ') + (miss.length > shown.length ? ' 等 ' + miss.length + ' 项' : '');
    var line = '<div class="ir-tool-row">' + head + mdEscapeHtml(desc) + '；';
    if (miss.length > 0) {
        line = line + '<span class="ir-tool-miss">缺 ' + miss.length + ' 项：' + mdEscapeHtml(missText) + '</span>'
            + '<span class="ir-tool-count">（' + (all.length - miss.length) + '/' + all.length + '）</span>';
    }
    if (extra.length > 0) {
        line = line + '<span class="ir-tool-miss">另有未登记：' + mdEscapeHtml(extra.join('、')) + '</span>';
    }
    return line + '</div>';
}

/// 挂载档位读数——优先 mountLevel（0/1/2/3），缺键回落 mountExpert（旧注入报告兼容：true→专家 2 / false→普通 1）。
function irLevelFromPayload(d) {
    if (d && typeof d.mountLevel === 'number' && d.mountLevel >= 0 && d.mountLevel <= 3) {
        return d.mountLevel;
    }
    return (d && d.mountExpert === false) ? 1 : 2;
}

/// 档位额外语料 k 值（与宿主 mountLevelText 同口径：3.07 KB/k token）：
/// 专家 = L3/<mount>/ 下除 readme 的件；精通 = 专家 + skill package 本目录除 _index.md 的件。
function irExtraK(mount, files, level) {
    if (!mount || !files || !files.length) { return null; }
    var l3Prefix = 'ccbp:L3/' + mount + '/';
    var skillPrefix = 'ccbp:templates/skill package/';
    var acc = 0;
    for (var i = 0; i < files.length; i++) {
        var fn = files[i].file || '';
        var bytes = files[i].bytes || 0;
        if (fn.indexOf(l3Prefix) === 0) {
            if (/\/readme\.md$/i.test(fn)) { continue; }
            acc = acc + bytes;
        } else if (level === 3 && fn.indexOf(skillPrefix) === 0) {
            if (/_index\.md$/i.test(fn)) { continue; }
            var skillRest = fn.slice(skillPrefix.length);
            if (skillRest.indexOf('/') >= 0) { continue; } // skill package 仅本目录，不递归子目录
            acc = acc + bytes;
        }
    }
    return acc > 0 ? Math.round(acc / 1024 / 3.07 * 10) / 10 : 0;
}

/// L3挂载档位下拉（2026-12-28 改「项目挂载」同款下拉）——四档：0 无 / 1 普通 / 2 专家 / 3 精通。
/// 已挂项目（mount 非空）时档位选项带该档额外语料大小（同 irExtraK 口径）；未挂项目只显示档名文字。
function irLevelPickerHtml(level, mount, files) {
    var cur = (typeof level === 'number' && level >= 0 && level <= 3) ? level : 2;
    var values = [0, 1, 2, 3];
    var out = '<select class="ir-pack-sel" data-ir-level="1"'
        + ' title="L3挂载（运行模式内 · 模式级）——点击切换档位（无 / 普通 / 专家 / 精通）：无=不携带 L3；普通=L3 仅 readme；专家=L3 主目录；精通=专家 + skill package 整目录（放开仅 _index）+ L3 递归全部文件；切换后新会话生效">';
    for (var i = 0; i < values.length; i++) {
        var lv = values[i];
        var label = irLevelShortLabel(lv);
        if (mount && lv >= 2) {
            label += ' ' + irProjectSizeLabel(irExtraK(mount, files, lv));
        }
        out += '<option value="' + lv + '"' + (lv === cur ? ' selected' : '') + '>'
            + mdEscapeHtml(label) + '</option>';
    }
    return out + '</select>';
}

// (irExpertBtnHtml 已退役——L3挂载改下拉 irLevelPickerHtml，2026-12-28)

// ── 自动识别开关（2026-11-09）──────────────────────────────
// 语义：开 = 消息里出现「上工/开工 X」自动挂载（兼容器解析，含别名）+ 空闲自动取消；
//       关 = 只认手动挂载。状态存该猫 cat.cfg.mountAuto，宿主端点 /api/v1/inject/auto。
var irAutoState = null;   // null=未知（宿主未回）· true/false=实况

function irAutoBtnHtml() {
    var on = irAutoState === true;
    var label = irAutoState === null ? '🤖 自动识别 …' : (on ? '🤖 自动识别：开' : '🤖 自动识别：关');
    return '<button class="ir-btn ir-auto' + (on ? ' on' : '') + '" data-ir-auto="1"'
        + ' title="自动识别：开 = 消息里出现「上工/开工 X」自动挂载（认别名与路径），并空闲自动取消；关 = 只认手动挂载">'
        + label + '</button>';
}

function irAutoPaintAll() {
    var all = document.querySelectorAll('[data-ir-auto]');
    for (var i = 0; i < all.length; i++) {
        var b = all[i];
        var on = irAutoState === true;
        b.classList.toggle('on', on);
        b.textContent = irAutoState === null
            ? '🤖 自动识别 …'
            : (on ? '🤖 自动识别：开' : '🤖 自动识别：关');
    }
}

function irAutoCatId() {
    return (typeof appState !== 'undefined' && appState && appState.meta && appState.meta.catId)
        ? appState.meta.catId : '';
}

/// 取实况——宿主不可达保持未知态（不显示假值）；3 秒内复用上次结果（历史块渲染会重复调）
var irAutoFetchedAt = 0;
function irAutoRefresh() {
    var now = Date.now();
    if (now - irAutoFetchedAt < 3000) { irAutoPaintAll(); return; }
    irAutoFetchedAt = now;
    fetch('/api/v1/inject/auto?cat=' + encodeURIComponent(irAutoCatId()))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (d && d.ok) { irAutoState = d.on !== false; irAutoPaintAll(); }
        })
        .catch(function () { /* 兜底：宿主不可达——保持未知态 */ });
}

/// 切换——先按当前态取反，宿主回执为准
function irAutoToggle() {
    var next = !(irAutoState === true);
    fetch('/api/v1/inject/auto', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ cat: irAutoCatId(), on: next })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (d && d.ok) { irAutoState = d.on !== false; irAutoPaintAll(); }
    }).catch(function () { /* 兜底：宿主不可达——保持原态 */ });
}

// ── 工具包选择器（2026-12-19 · 2026-12-27 迁运行模式内）────────────────────
// 注入报告「运行模式内」区：模式级 toolPack（跟随本猫 "" / mau 模式 / 八家 tools schema 包）。
// 数据源：toolpack.js 的 toolPackState.packs（页载已拉）/ 兜底静态名表；写面 /api/v1/llm-modes/edit（模式级生效，新会话）。
var IR_PACK_NAMES = {
    'mau': 'Mau CLI',
    'claude-code': 'Claude Code CLI',
    'codex-cli': 'Codex CLI',
    'dsh': 'deepseek-harness',
    'workbuddy-cli': 'WorkBuddy CLI',
    'workbuddy-desktop': 'WorkBuddy 桌面端',
    'codex-app': 'Codex app',
    'claude-desktop': 'Claude Desktop',
    'antigravity': 'Antigravity'
};

/// 工具包名——toolPackState.packs 优先（含名称）；未载入时落静态名表
function irPackName(id) {
    var key = id || 'mau';
    if (typeof toolPackState !== 'undefined' && toolPackState && toolPackState.packs) {
        for (var i = 0; i < toolPackState.packs.length; i++) {
            if (toolPackState.packs[i].id === key) { return toolPackState.packs[i].name || key; }
        }
    }
    return IR_PACK_NAMES[key] || key;
}

function irPackPickerHtml(packId) {
    var id = (typeof packId === 'string') ? packId : '';
    var label = id ? irPackName(id) : '跟随本猫';
    return '<select class="ir-pack-sel" data-ir-pack="1" title="工具包（运行模式内 · 模式级）——点击下拉选择（跟随本猫 / Mau CLI / 各家 tools schema 包）；切换后新会话生效">'
        + '<option value="' + mdEscapeHtml(id) + '" selected>' + mdEscapeHtml(label) + '</option></select>'
        + '<span class="ir-pack-hint" data-ir-pack-hint="1"></span>';
}

function irRenderPackOptions(sel, packs) {
    if (!sel || !packs) { return; }
    var cur = sel.value;
    sel.textContent = '';
    // 首项 = 跟随本猫（""，模式级空 = 不覆盖 cat.cfg.toolPack）
    var follow = document.createElement('option');
    follow.value = '';
    follow.textContent = '跟随本猫（cat.cfg）';
    follow.title = '跟随本猫 cat.cfg.toolPack（模式级 ToolPack 空串 = 不覆盖本猫设置）';
    if (cur === '') { follow.selected = true; }
    sel.appendChild(follow);
    for (var i = 0; i < packs.length; i++) {
        var opt = document.createElement('option');
        opt.value = packs[i].id;
        opt.textContent = packs[i].name || packs[i].id;
        opt.title = (packs[i].toolCount != null ? packs[i].toolCount + ' 件' : '')
            + (packs[i].note ? ' · ' + packs[i].note : '');
        if (packs[i].id === cur) { opt.selected = true; }
        sel.appendChild(opt);
    }
}

/// 填充下拉选项（toolPackState 未载入时补拉一次 GET /api/v1/toolpack——列出可用包清单；同块多个下拉共享一次在途拉取）
var irPackFillPending = false;
var irPackFillWaiters = [];

function irFillPackSelect(sel) {
    if (!sel) { return; }
    if (typeof toolPackState !== 'undefined' && toolPackState && toolPackState.packs && toolPackState.packs.length) {
        irRenderPackOptions(sel, toolPackState.packs);
        return;
    }
    irPackFillWaiters.push(sel);
    if (irPackFillPending) { return; }
    irPackFillPending = true;
    var cat = (typeof appState !== 'undefined' && appState && appState.meta && appState.meta.catId) ? appState.meta.catId : '';
    fetch('/api/v1/toolpack?cat=' + encodeURIComponent(cat))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            irPackFillPending = false;
            var waiters = irPackFillWaiters;
            irPackFillWaiters = [];
            if (!d || !d.ok) { return; }
            if (typeof toolPackState !== 'undefined' && toolPackState) {
                toolPackState.packs = d.packs || [];
                toolPackState.current = d.toolPack || toolPackState.current;
                toolPackState.loaded = true;
            }
            for (var i = 0; i < waiters.length; i++) {
                irRenderPackOptions(waiters[i], d.packs || []);
            }
        })
        .catch(function () {
            irPackFillPending = false;
            irPackFillWaiters = [];
            /* 兜底：保持单项 select（当前值可读） */
        });
}

/// 绑定工具包下拉（可多处：只看回复一行 / 已启用工具头）——change → POST /api/v1/toolpack（新会话生效）
function irBindPack(bubble) {
    var sels = bubble.querySelectorAll('[data-ir-pack]');
    for (var i = 0; i < sels.length; i++) {
        irBindPackSelect(bubble, sels[i]);
    }
}

/// 单个工具包下拉——填充选项 + change 提交（模式级 toolPack：/api/v1/llm-modes/edit）
function irBindPackSelect(bubble, sel) {
    if (!sel) { return; }
    irFillPackSelect(sel);
    sel.addEventListener('change', function () {
        var id = sel.value;
        var hint = (sel.parentNode && sel.parentNode.querySelector)
            ? sel.parentNode.querySelector('[data-ir-pack-hint]') : null;
        irModeToolPackSubmit(id).then(function (d) {
            if (!d || !d.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((d && (d.error || d.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

/// 模式级字段提交——取当前生效运行模式（/api/v1/api-role）→ patch 覆盖字段 → 整行送 /api/v1/llm-modes/edit
/// 成功后把本猫转「本猫用此方案」：POST /api/v1/api-mode/cat {modeId}（本猫独立选定该模式）→
/// 右上角运行模式框切换为独立态（apiRoleRefresh）。
/// patch 例：{ toolPack: 'mau' } / { baseMountId: 'mau-default' } / { projectMount: 'full' } / { mountLevel: 2 }
function irModeEditSubmit(patch) {
    return fetch('/api/v1/api-role')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.active || !d.modeId) {
                return { ok: false, error: '无生效运行模式（配置页 → 运行模式 添加）' };
            }
            var m = null;
            var modes = d.modes || [];
            for (var i = 0; i < modes.length; i++) {
                if (modes[i] && modes[i].modeId === d.modeId) { m = modes[i]; break; }
            }
            if (!m) {
                m = {
                    endpointName: d.endpointName, model: d.model, thinking: d.thinking,
                    mountLevel: d.mountLevel, baseMountId: d.baseMountId,
                    projectMount: d.projectMount, toolPack: d.toolPack
                };
            }
            var payload = {
                modeId: d.modeId,
                endpointName: m.endpointName || '',
                model: m.model || '',
                thinking: m.thinking || 'high',
                mountLevel: (typeof m.mountLevel === 'number') ? m.mountLevel : 0,
                baseMountId: m.baseMountId || '',
                projectMount: m.projectMount || 'full',
                toolPack: (typeof m.toolPack === 'string') ? m.toolPack : ''
            };
            for (var k in patch) {
                if (Object.prototype.hasOwnProperty.call(patch, k)) { payload[k] = patch[k]; }
            }
            return fetch('/api/v1/llm-modes/edit', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload)
            }).then(function (r) { return r.json(); }).then(function (res) {
                if (!res || !res.ok) { return res; }
                // 运行模式内的改动一律适用于「本猫用此方案」——本猫独立选定该模式（右上角运行模式框转独立）
                return fetch('/api/v1/api-mode/cat', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ modeId: d.modeId, model: '', thinking: '' })
                }).then(function (r2) { return r2.json(); }).then(function (r2res) {
                    if (typeof apiRoleRefresh === 'function') { apiRoleRefresh(); }
                    if (r2res && r2res.ok === false) {
                        return { ok: true, warn: '本猫用此方案切换失败：' + (r2res.error || '未知') };
                    }
                    return res;
                });
            });
        });
}

/// 模式级工具包提交——委托 irModeEditSubmit（toolPack 覆盖）
function irModeToolPackSubmit(packId) {
    return irModeEditSubmit({ toolPack: (typeof packId === 'string') ? packId : '' });
}

// ── 运行模式内选择器（基础挂载 / 项目挂载 · 2026-12-28）──────────────
// 紫区（运行模式内）的模式级选项：基础挂载（前文方案池）/ 项目挂载（四档 scope）——
// 与工具包同一条写面（irModeEditSubmit → /api/v1/llm-modes/edit），切换后新会话生效。

/// 前文方案池缓存（GET /api/v1/inject-profiles 的 items）——null=未取；同块多个下拉共享一次在途拉取
var irProfilesCache = null;
var irProfilesPending = false;
var irProfilesWaiters = [];

/// 基础挂载下拉——初始只带当前项；填充后重建全量（方案在前带大小，「未设——用猫自身前文」置底）
function irBaseMountPickerHtml(baseId, baseName) {
    var id = (typeof baseId === 'string') ? baseId : '';
    var label = baseName || id || '未设';
    return '<select class="ir-pack-sel" data-ir-basemount="1"'
        + ' title="基础挂载（运行模式内 · 模式级）——点击切换前文方案（未设 = 用猫自身前文）；切换后新会话生效">'
        + '<option value="' + mdEscapeHtml(id) + '" selected>' + mdEscapeHtml(label) + '</option></select>';
}

/// 字节 → k token（3.07 KB/k，与 irExtraK / 宿主 mountLevelText 同口径）
function irBytesK(bytes) {
    return Math.round(bytes / 1024 / 3.07 * 10) / 10;
}

/// 前文方案选项文案——名称 + 语料大小（sizeBytes：宿主 /api/v1/inject-profiles 估算）
function irProfileOptionLabel(item) {
    var name = item.name || item.id || '';
    if (typeof item.sizeBytes === 'number' && item.sizeBytes > 0) {
        return name + ' +' + irBytesK(item.sizeBytes).toFixed(1) + 'k';
    }
    return name;
}

/// 重建基础挂载下拉选项——方案池在前（带大小），「（未设——用猫自身前文）」置底；
/// 当前值不在池中并入并标「不在方案池」
function irRenderProfileOptions(sel, items) {
    if (!sel) { return; }
    var cur = sel.value;
    sel.textContent = '';
    var matched = (cur === '');
    for (var i = 0; i < items.length; i++) {
        var opt = document.createElement('option');
        opt.value = items[i].id;
        opt.textContent = irProfileOptionLabel(items[i]);
        if (items[i].id === cur) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched && cur !== '') {
        var extra = document.createElement('option');
        extra.value = cur;
        extra.textContent = cur + '（不在方案池）';
        extra.selected = true;
        sel.appendChild(extra);
    }
    var noneOpt = document.createElement('option');
    noneOpt.value = '';
    noneOpt.textContent = '（未设——用猫自身前文）';
    if (cur === '') { noneOpt.selected = true; }
    sel.appendChild(noneOpt);
}

/// 填充基础挂载下拉（第一次拉池；失败保持当前单项可读，不静默清空）
function irFillBaseMountSelect(sel) {
    if (!sel) { return; }
    if (irProfilesCache) { irRenderProfileOptions(sel, irProfilesCache); return; }
    irProfilesWaiters.push(sel);
    if (irProfilesPending) { return; }
    irProfilesPending = true;
    fetch('/api/v1/inject-profiles')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            irProfilesPending = false;
            var waiters = irProfilesWaiters;
            irProfilesWaiters = [];
            if (!d || d.ok === false || !Array.isArray(d.items)) { return; }
            irProfilesCache = d.items;
            for (var i = 0; i < waiters.length; i++) { irRenderProfileOptions(waiters[i], d.items); }
        })
        .catch(function () {
            irProfilesPending = false;
            irProfilesWaiters = [];
            /* 兜底：保持当前单项可读 */
        });
}

/// 项目挂载范围下拉——五档：none / readme / project / l2job / full（空 = 完整缺省）。
/// 2026-12-31 微调：运行模式内窗口选项只显示档名（短名）+ 该档语料大小（+X.Xk）；未挂项目只显示档名。
/// （长文案版在配置页 / 会话页小窗——irProjectMountLabel）
function irProjectMountPickerHtml(cur, mount, files) {
    var value = (typeof cur === 'string' && cur.length > 0) ? cur : 'full';
    var values = ['none', 'readme', 'project', 'l2job', 'full'];
    var out = '<select class="ir-pack-sel" data-ir-projmount="1"'
        + ' title="项目挂载（运行模式内 · 模式级）——点击切换项目档案 / Job 三件 / readme 的挂载范围；切换后新会话生效">';
    for (var i = 0; i < values.length; i++) {
        var label = irProjectMountShortLabel(values[i]);
        if (mount && values[i] !== 'none') {
            label += ' ' + irProjectSizeLabel(irProjectExtraK(mount, files, values[i]));
        }
        out += '<option value="' + values[i] + '"' + (values[i] === value ? ' selected' : '') + '>'
            + mdEscapeHtml(label) + '</option>';
    }
    return out + '</select>';
}

/// 项目挂载档位短名（运行模式内下拉选项——只显档名 + 大小）
function irProjectMountShortLabel(value) {
    if (value === 'none') { return '无'; }
    if (value === 'readme') { return 'readme'; }
    if (value === 'project') { return 'project'; }
    if (value === 'l2job') { return 'L2Job'; }
    return '完整';
}

/// 项目档案文件判定——ccbp:Project/<项目>/<四件名> 或 workspace 独立立项四件（workspace:<项目>/<四件名>）
/// （只认四件——readme.md 归 readme 档，不算在 project 档大小里）
function irIsProjectDocFile(fn, mount) {
    var prefix = 'ccbp:Project/' + mount + '/';
    if (fn.indexOf(prefix) === 0) {
        var rest = fn.slice(prefix.length);
        return /^(design-status|glossary|project|todo)\.md$/i.test(rest);
    }
    var ws = 'workspace:' + mount + '/';
    if (fn.indexOf(ws) === 0) {
        var rest2 = fn.slice(ws.length);
        if (rest2.indexOf('/') >= 0) { return false; }
        return /^(design-status|glossary|project|todo)\.md$/i.test(rest2);
    }
    return false;
}

/// 项目 readme 文件判定——ccbp:Project/<项目>/readme.md · ccbp:L2/Job/<项目>/readme.md · workspace 独立立项 workspace:<项目>/readme.md
function irIsProjectReadmeFile(fn, mount) {
    if (fn === 'ccbp:Project/' + mount + '/readme.md') { return true; }
    if (fn === 'ccbp:L2/Job/' + mount + '/readme.md') { return true; }
    return fn === 'workspace:' + mount + '/readme.md';
}

/// 项目挂载贡献的语料 k 值（与 irExtraK 同口径：3.07 KB/k token）——
/// 按档位统计：readme = 项目 readme 单件；project = 项目档案四件；l2job = Job 三件；full = 两者；none = 0。未挂项目返回 null。
function irProjectExtraK(mount, files, projectMount) {
    if (!mount || !files || !files.length) { return null; }
    var mode = projectMount || 'full';
    if (mode === 'none') { return 0; }
    var wantReadme = (mode === 'readme');
    var wantProject = (mode === 'project' || mode === 'full');
    var wantJob = (mode === 'l2job' || mode === 'full');
    var acc = 0;
    for (var i = 0; i < files.length; i++) {
        var fn = files[i].file || '';
        var bytes = files[i].bytes || 0;
        if (wantJob && fn.indexOf('ccbp:L2/Job/' + mount + '/') === 0) {
            if (/\/readme\.md$/i.test(fn)) { continue; } // Job readme 归 readme 档，不算 Job 三件
            acc = acc + bytes; continue;
        }
        if (wantReadme && irIsProjectReadmeFile(fn, mount)) { acc = acc + bytes; continue; }
        if (wantProject && irIsProjectDocFile(fn, mount)) { acc = acc + bytes; }
    }
    return acc > 0 ? Math.round(acc / 1024 / 3.07 * 10) / 10 : 0;
}

/// 项目挂载大小文案——k=null = 未挂项目不显示；0 = +0k；正数 = +X.Xk
function irProjectSizeLabel(k) {
    if (k === null) { return ''; }
    return k > 0 ? ('+' + k.toFixed(1) + 'k') : '+0k';
}

/// 绑定基础挂载下拉（运行模式内 · 模式级）——change → llm-modes/edit {baseMountId}
function irBindBaseMount(bubble) {
    var sel = bubble.querySelector('[data-ir-basemount]');
    if (!sel) { return; }
    irFillBaseMountSelect(sel);
    sel.addEventListener('change', function () {
        var id = sel.value;
        var hint = (sel.parentNode && sel.parentNode.querySelector)
            ? sel.parentNode.querySelector('[data-ir-mode-hint]') : null;
        irModeEditSubmit({ baseMountId: id }).then(function (d) {
            if (!d || !d.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((d && (d.error || d.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

/// 绑定项目挂载下拉（运行模式内 · 模式级）——change → llm-modes/edit {projectMount}
function irBindProjectMount(bubble) {
    var sel = bubble.querySelector('[data-ir-projmount]');
    if (!sel) { return; }
    sel.addEventListener('change', function () {
        var val = sel.value;
        var hint = (sel.parentNode && sel.parentNode.querySelector)
            ? sel.parentNode.querySelector('[data-ir-mode-hint]') : null;
        irModeEditSubmit({ projectMount: val }).then(function (res) {
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((res && (res.error || res.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

/// 绑定 L3挂载档位下拉（运行模式内 · 模式级）——change → llm-modes/edit {mountLevel}
function irBindLevelSelect(bubble) {
    var sel = bubble.querySelector('[data-ir-level]');
    if (!sel) { return; }
    sel.addEventListener('change', function () {
        var lv = parseInt(sel.value, 10) || 0;
        var hint = (sel.parentNode && sel.parentNode.querySelector)
            ? sel.parentNode.querySelector('[data-ir-mode-hint]') : null;
        irModeEditSubmit({ mountLevel: lv }).then(function (res) {
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((res && (res.error || res.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

/// 思考强度读数——payload.thinking 优先；缺键从 modeLabel（端点：模型：思考）末段解析；都没有 → 缺省 high
function irThinkingResolve(thinking, modeLabel) {
    var t = (typeof thinking === 'string') ? thinking.trim().toLowerCase() : '';
    if (t === 'low' || t === 'high' || t === 'max') { return t; }
    if (typeof modeLabel === 'string') {
        var parts = modeLabel.split('：');
        if (parts.length >= 3) {
            var last = parts[parts.length - 1].trim().toLowerCase();
            if (last === 'low' || last === 'high' || last === 'max') { return last; }
        }
    }
    return 'high';
}

/// 思考强度下拉（运行模式内 · 模式级）——三档：low / high / max（改当前生效运行模式的 thinking）
function irThinkingPickerHtml(thinking, modeLabel) {
    var cur = irThinkingResolve(thinking, modeLabel);
    var values = ['low', 'high', 'max'];
    var out = '<select class="ir-pack-sel" data-ir-thinking="1"'
        + ' title="思考强度（运行模式内 · 模式级）——low / high / max；切换后新会话生效">';
    for (var i = 0; i < values.length; i++) {
        out += '<option value="' + values[i] + '"' + (values[i] === cur ? ' selected' : '') + '>'
            + values[i] + '</option>';
    }
    return out + '</select>';
}

/// 绑定思考强度下拉（运行模式内 · 模式级）——change → llm-modes/edit {thinking}
function irBindThinking(bubble) {
    var sel = bubble.querySelector('[data-ir-thinking]');
    if (!sel) { return; }
    sel.addEventListener('change', function () {
        var val = sel.value;
        var hint = (sel.parentNode && sel.parentNode.querySelector)
            ? sel.parentNode.querySelector('[data-ir-mode-hint]') : null;
        irModeEditSubmit({ thinking: val }).then(function (res) {
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((res && (res.error || res.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

// ── 运行模式内区头第一排：运行模式（端点）/ 当前模型（2026-12-28）──────────
// 替代原「运行模式 Rushiera:WBX：high：max」纯文本：两个下拉（端点 / 模型）——改的是生效运行模式
// （同思考一条写面 irModeEditSubmit → llm-modes/edit 整行 + api-mode/cat），**立即生效**（请求面直读）。
// 选项来源：apiRoleState.endpoints（apiRoleRender 每次刷新后 irRoleSelectsSync 补全）。

/// 模式标签拆段——"端点：模型：思考"（缺段返回 ''）
function irModeLabelPart(modeLabel, idx) {
    if (typeof modeLabel !== 'string') { return ''; }
    var parts = modeLabel.split('：');
    return parts.length > idx ? parts[idx].trim() : '';
}

/// 端点下拉（区头第一排 · 「运行模式」）——初始只带当前项；选项由 irRoleSelectsSync 补全
function irEndpointPickerHtml(endpointName, modeLabel) {
    var cur = (typeof endpointName === 'string' && endpointName) ? endpointName : irModeLabelPart(modeLabel, 0);
    return '<select class="ir-pack-sel" data-ir-endpoint="1"'
        + ' title="运行模式（端点）——点击切换端点；立即生效">'
        + '<option value="' + mdEscapeHtml(cur) + '" selected>' + mdEscapeHtml(cur || '—') + '</option></select>';
}

/// 模型下拉（区头第一排 · 「当前模型」）——初始只带当前项；选项 = 当前端点的绑定模型清单
function irModelPickerHtml(model, modeLabel) {
    var cur = (typeof model === 'string' && model) ? model : irModeLabelPart(modeLabel, 1);
    return '<select class="ir-pack-sel" data-ir-model="1"'
        + ' title="当前模型——点击切换模型；立即生效">'
        + '<option value="' + mdEscapeHtml(cur) + '" selected>' + mdEscapeHtml(cur || '—') + '</option></select>';
}

/// 端点下拉选项补全（apiRoleState.endpoints 载入后）——当前值不在池中并入标「不在端点池」
function irRenderEndpointOptions(sel) {
    if (!sel) { return; }
    var list = (typeof apiRoleState !== 'undefined' && apiRoleState && Array.isArray(apiRoleState.endpoints)) ? apiRoleState.endpoints : [];
    var names = [];
    for (var i = 0; i < list.length; i++) {
        if (list[i] && typeof list[i].endpointName === 'string' && list[i].endpointName) { names.push(list[i].endpointName); }
    }
    if (names.length === 0) { return; }
    var cur = sel.value;
    sel.textContent = '';
    var matched = false;
    for (var k = 0; k < names.length; k++) {
        var opt = document.createElement('option');
        opt.value = names[k];
        opt.textContent = names[k];
        if (names[k] === cur) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched && cur) {
        var extra = document.createElement('option');
        extra.value = cur;
        extra.textContent = cur + '（不在端点池）';
        extra.selected = true;
        sel.appendChild(extra);
    }
}

/// 模型下拉选项补全——取同区头端点下拉当前值的绑定模型清单（apiRoleEndpointModels）
/// keepValue（可选）= 重建后要选中的值（缺省 = 沿用 sel.value）
function irRenderModelOptions(sel, keepValue) {
    if (!sel) { return; }
    var head = (typeof sel.closest === 'function') ? sel.closest('.ir-zone-head') : null;
    var epSel = head ? head.querySelector('[data-ir-endpoint]') : null;
    var ep = epSel ? epSel.value : '';
    var models = (typeof apiRoleEndpointModels === 'function') ? apiRoleEndpointModels(ep) : [];
    if (!models || models.length === 0) { return; }
    var cur = (typeof keepValue === 'string') ? keepValue : sel.value;
    sel.textContent = '';
    var matched = false;
    for (var i = 0; i < models.length; i++) {
        var opt = document.createElement('option');
        opt.value = models[i];
        opt.textContent = models[i];
        if (models[i] === cur) { opt.selected = true; matched = true; }
        sel.appendChild(opt);
    }
    if (!matched && cur) {
        var extra = document.createElement('option');
        extra.value = cur;
        extra.textContent = cur;
        extra.selected = true;
        sel.appendChild(extra);
    }
}

/// 端点 / 模型下拉同步（apiRoleState 载入后补全选项）——apiRoleRender 每次刷新后也调（document 级）
function irRoleSelectsSync(root) {
    var scope = root || document;
    var eps = scope.querySelectorAll('[data-ir-endpoint]');
    for (var i = 0; i < eps.length; i++) { irRenderEndpointOptions(eps[i]); }
    var ms = scope.querySelectorAll('[data-ir-model]');
    for (var j = 0; j < ms.length; j++) { irRenderModelOptions(ms[j]); }
}

/// 绑定端点下拉——change → llm-modes/edit {endpointName, model}
/// （换端点时模型随新端点绑定清单：当前模型不在新端点 → 取首个）
function irBindEndpointSelect(bubble) {
    var sel = bubble.querySelector('[data-ir-endpoint]');
    if (!sel) { return; }
    sel.addEventListener('change', function () {
        var val = sel.value;
        var hint = bubble.querySelector('[data-ir-restore-hint]');
        var modelSel = bubble.querySelector('[data-ir-model]');
        var curModel = modelSel ? modelSel.value : '';
        var models = (typeof apiRoleEndpointModels === 'function') ? apiRoleEndpointModels(val) : [];
        var nextModel = curModel;
        if (models && models.length > 0 && models.indexOf(curModel) < 0) { nextModel = models[0]; }
        irModeEditSubmit({ endpointName: val, model: nextModel }).then(function (res) {
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((res && (res.error || res.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
            if (modelSel) { irRenderModelOptions(modelSel, nextModel); irSelectForce(modelSel, nextModel, nextModel); }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

/// 绑定模型下拉——change → llm-modes/edit {model}
function irBindModelSelect(bubble) {
    var sel = bubble.querySelector('[data-ir-model]');
    if (!sel) { return; }
    sel.addEventListener('change', function () {
        var val = sel.value;
        var hint = bubble.querySelector('[data-ir-restore-hint]');
        irModeEditSubmit({ model: val }).then(function (res) {
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '切换失败：' + ((res && (res.error || res.reason)) || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
        }).catch(function (e) {
            if (hint) { hint.textContent = '切换失败：' + e; }
        });
    });
}

// ── 还原默认（运行模式内区头最右 · 2026-12-28）────────────────────────
// 本猫有修改（独立态 independent = 本猫选定 / 调整 或 会话级选定）才显示；
// 点击 = 清本猫独立 + 会话级选定（api-mode/cat 三字段全空）→ 生效模式回默认 / 备用角色解析
// （跟随）→ 紫区控件重画为还原后的生效值。

/// 还原默认按钮可见性同步——本猫有修改（独立态）才显示；apirole.js 每次刷新后也调（document 级）
function irRestoreDefaultSync(root) {
    var scope = root || document;
    var show = (typeof apiRoleState !== 'undefined' && apiRoleState && apiRoleState.independent === true);
    var btns = scope.querySelectorAll('[data-ir-restore-default]');
    for (var i = 0; i < btns.length; i++) {
        btns[i].style.display = show ? '' : 'none';
    }
}

/// 下拉置值——目标值不在选项集里时补一项（还原默认后目标值可能不在旧快照的选项集里）
function irSelectForce(sel, value, label) {
    if (!sel) { return; }
    var want = (typeof value === 'string') ? value : String(value);
    var found = false;
    for (var i = 0; i < sel.options.length; i++) {
        if (sel.options[i].value === want) { found = true; break; }
    }
    if (!found) {
        var opt = document.createElement('option');
        opt.value = want;
        opt.textContent = label || want;
        sel.appendChild(opt);
    }
    sel.value = want;
}

/// 基础挂载方案显示名——方案池缓存优先；未设回落「（未设——用猫自身前文）」
function irBaseMountLabel(id) {
    if (!id) { return '（未设——用猫自身前文）'; }
    var list = irProfilesCache || [];
    for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].id === id) { return irProfileOptionLabel(list[i]); }
    }
    return id;
}

/// 还原默认后的紫区重画——运行模式（端点 / 模型）+ 五个下拉回到还原后的生效值（apiRoleState = /api/v1/api-role 读数）
function irRestoreDefaultPaint(bubble) {
    if (!bubble || typeof apiRoleState === 'undefined' || !apiRoleState || !apiRoleState.active) { return; }
    var epSel = bubble.querySelector('.ir-zone-head [data-ir-endpoint]');
    if (epSel) { irSelectForce(epSel, apiRoleState.endpointName || '', apiRoleState.endpointName || ''); }
    var mSel = bubble.querySelector('.ir-zone-head [data-ir-model]');
    if (mSel) {
        irRenderModelOptions(mSel, apiRoleState.model || '');
        irSelectForce(mSel, apiRoleState.model || '', apiRoleState.model || '');
    }
    var thinkSel = bubble.querySelector('[data-ir-thinking]');
    if (thinkSel) { thinkSel.value = irThinkingResolve(apiRoleState.thinking, apiRoleState.modeLabel); }
    var baseSel = bubble.querySelector('[data-ir-basemount]');
    if (baseSel) {
        var baseId = apiRoleState.baseMountId || '';
        irSelectForce(baseSel, baseId, irBaseMountLabel(baseId));
    }
    var projSel = bubble.querySelector('[data-ir-projmount]');
    if (projSel) { projSel.value = apiRoleState.projectMount || 'full'; }
    var lvSel = bubble.querySelector('[data-ir-level]');
    if (lvSel) { lvSel.value = String(apiRoleState.mountLevel || 0); }
    var packSel = bubble.querySelector('[data-ir-pack]');
    if (packSel) {
        var packId = apiRoleState.toolPack || '';
        irSelectForce(packSel, packId, packId ? irPackName(packId) : '跟随本猫');
    }
}

/// 还原默认——清本猫独立修改 + 会话级选定（api-mode/cat 三字段全空 = 回到跟随）
/// 成功后 apiRoleRefresh（右上角运行模式框回跟随 + 按钮隐去）→ 紫区重画为还原后的生效值
function irRestoreDefault(bubble) {
    var btn = bubble ? bubble.querySelector('[data-ir-restore-default]') : null;
    var hint = bubble ? bubble.querySelector('[data-ir-restore-hint]') : null;
    if (btn) { btn.disabled = true; }
    var chain = Promise.resolve();
    if (typeof apiRoleState !== 'undefined' && apiRoleState && apiRoleState.override !== '') {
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
            if (btn) { btn.disabled = false; }
            if (res && res.ok === false) {
                if (hint) { hint.textContent = '还原失败：' + (res.error || '未知错误'); }
                return;
            }
            if (hint) { hint.textContent = ''; }
            var refresh = (typeof apiRoleRefresh === 'function') ? apiRoleRefresh() : null;
            return Promise.resolve(refresh).then(function () {
                irRestoreDefaultPaint(bubble);
                irRestoreDefaultSync();
            });
        })
        .catch(function (e) {
            if (btn) { btn.disabled = false; }
            if (hint) { hint.textContent = '还原失败：' + e; }
        });
}

/// 绑定还原默认按钮（运行模式内区头最右）——点击 → irRestoreDefault
function irBindRestoreDefault(bubble) {
    var btn = bubble.querySelector('[data-ir-restore-default]');
    if (!btn) { return; }
    btn.addEventListener('click', function () { irRestoreDefault(bubble); });
}

// ── 「已修改，新会话生效」+「立刻生效」（运行模式内 · 2026-12-28）──────────
// 前文挂载类四字段（基础挂载 / 项目挂载 / L3挂载 / 工具包）改了但当前会话还是旧注入 →
// api-role 的 injectDirty = true → 区头显示提示 + 立刻生效按钮（还原默认左边）。
// 点立刻生效 → POST /api/v1/session/reapply → 宿主按生效模式重算注入面并整处替换
// （system 提示词 / 工具声明 / 注入报告，不清前文；视图全量帧随后重放新报告）。

/// 可见性同步——injectDirty（api-role 读数）为真才显示提示 + 立刻生效按钮
function irDirtySync(root) {
    var scope = root || document;
    var show = (typeof apiRoleState !== 'undefined' && apiRoleState && apiRoleState.injectDirty === true);
    var notes = scope.querySelectorAll('[data-ir-dirty-note]');
    for (var i = 0; i < notes.length; i++) {
        notes[i].style.display = show ? '' : 'none';
        if (notes[i].parentNode && notes[i].parentNode.classList) {
            notes[i].parentNode.classList.toggle('ir-dirty-on', show);
        }
    }
    var btns = scope.querySelectorAll('[data-ir-apply-now]');
    for (var j = 0; j < btns.length; j++) { btns[j].style.display = show ? '' : 'none'; }
}

/// 立刻生效——POST /api/v1/session/reapply（原会话就地换注入面，不新建会话）
function irApplyNow(bubble) {
    var btn = bubble ? bubble.querySelector('[data-ir-apply-now]') : null;
    var hint = bubble ? bubble.querySelector('[data-ir-restore-hint]') : null;
    if (btn) { btn.disabled = true; }
    fetch('/api/v1/session/reapply', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}'
    }).then(function (r) { return r.json(); }).then(function (res) {
        if (btn) { btn.disabled = false; }
        if (!res || res.ok !== true) {
            if (hint) { hint.textContent = '立刻生效失败：' + ((res && res.error) || '未知错误'); }
            return;
        }
        if (hint) { hint.textContent = ''; }
        if (typeof apiRoleRefresh === 'function') { apiRoleRefresh(); }
    }).catch(function (e) {
        if (btn) { btn.disabled = false; }
        if (hint) { hint.textContent = '立刻生效失败：' + e; }
    });
}

/// 绑定立刻生效按钮（运行模式内区头 · 还原默认左边）——点击 → irApplyNow
function irBindApplyNow(bubble) {
    var btn = bubble.querySelector('[data-ir-apply-now]');
    if (!btn) { return; }
    btn.addEventListener('click', function () { irApplyNow(bubble); });
}

/// L3挂载档位短文案（下拉选项文字；未挂载项目时只显示此文字不带大小）
function irLevelShortLabel(level) {
    if (level === 0) { return '无：不携带'; }
    if (level === 1) { return '普通：仅readme'; }
    if (level === 2) { return '专家：L3主目录'; }
    return '精通：L3全目录+skill';
}

/// 注入报告块（2026-12-27 重排 · 2026-12-28 运行模式上移区头）——两区：运行模式内（模式级选项）/ 运行模式外（猫 · 会话级选项）。
/// 全部视图与只看回复视图（core）同一结构——core 只隐藏文件明细（.ir-cols）与工具组（.ir-tools）。
/// 运行模式内：区头 = 运行模式标签（副题「当前生效运行模式」右边）；行内 = 思考（下拉 low/high/max）/ 基础挂载（下拉 · 选项带方案大小）/ 项目挂载（下拉 · 已挂项目时选项带档位大小）/ L3挂载（下拉 · 已挂项目时选项带档位大小）/ 工具包（下拉）。
/// 运行模式外：挂载项目按钮 + 自动识别 + 已挂载提示。
function injectReportHtml(p) {
    var d = p || {};
    var files = d.files || [];
    var ok = d.ok || 0;
    var missing = d.missing || 0;
    var failed = d.failed || 0;
    var rows = irRows(files);
    var mount = irMount(rows, d);
    // 挂载档位——优先 mountLevel（1/2/3），缺键回落 mountExpert（旧注入报告兼容）；缺省专家
    var level = irLevelFromPayload(d);
    // 自动识别态——payload 优先（重建重放即得真值，不必等异步刷新）；缺键保持上一次已知态
    if (typeof d.mountAuto === 'boolean') { irAutoState = d.mountAuto; }
    var tokK = 0;
    for (var i = 0; i < rows.length; i++) { tokK = tokK + irTok(rows[i]); }
    tokK = Math.round(tokK / 1000);
    var hasToolPack = (typeof d.toolPack === 'string');

    var html = '<div class="inject-report">'
        + '<div class="ir-head">📚 前文加载：' + rows.length + ' 行 / ' + files.length + ' 件 · ' + ok + ' 成功'
        + (missing > 0 ? ' · 缺失 ' + missing : '')
        + (failed > 0 ? ' · 失败 ' + failed : '')
        + ' · ≈' + tokK + 'k token</div>';

    // ── 运行模式内（模式级选项）——本次注入时的生效运行模式快照 ──
    html += '<div class="ir-zone ir-zone-mode">'
        + '<div class="ir-zone-head"><span class="ir-zone-title">运行模式内</span>'
        + '<span class="ir-zone-sub">模式级选项（改的是当前生效运行模式）</span>'
        + '<span class="ir-mode-item ir-mi-mode"><span class="ir-mode-key">运行模式</span>'
        + irEndpointPickerHtml(d.endpointName, d.modeLabel) + '</span>'
        + '<span class="ir-mode-item ir-mi-model"><span class="ir-mode-key">当前模型</span>'
        + irModelPickerHtml(d.model, d.modeLabel) + '</span>'
        + '<span class="ir-pack-hint ir-restore-hint" data-ir-restore-hint="1"></span>'
        + '<span class="ir-dirty-note" data-ir-dirty-note="1" style="display:none">已修改，新会话生效</span>'
        + '<button class="ir-apply-btn" data-ir-apply-now="1" style="display:none"'
        + ' title="立刻生效——按当前生效运行模式重算注入面，整处替换本会话的 system 提示词 / 工具声明 / 注入报告（不清前文；会破前缀缓存）">立刻生效</button>'
        + '<button class="ir-restore-btn" data-ir-restore-default="1" style="display:none"'
        + ' title="还原默认设置并切回跟随——清本猫独立修改（本猫选定 / 调整）与会话级选定，生效运行模式按默认 / 备用角色重新解析">还原默认</button>'
        + '</div>'
        + '<div class="ir-zone-body">'
        + '<span class="ir-mode-item ir-mi-think"><span class="ir-mode-key">思考</span>'
        + irThinkingPickerHtml(d.thinking, d.modeLabel)
        + '<span class="ir-pack-hint" data-ir-mode-hint="1"></span></span>'
        + '<span class="ir-mode-item ir-mi-base"><span class="ir-mode-key">基础挂载</span>'
        + irBaseMountPickerHtml(d.baseMountId, d.baseMountName)
        + '<span class="ir-pack-hint" data-ir-mode-hint="1"></span></span>'
        + '<span class="ir-mode-item ir-mi-proj"><span class="ir-mode-key">项目挂载</span>'
        + irProjectMountPickerHtml(d.projectMount, mount, files)
        + '<span class="ir-pack-hint" data-ir-mode-hint="1"></span></span>'
        + '<span class="ir-mode-item ir-mi-level"><span class="ir-mode-key">L3挂载</span>'
        + irLevelPickerHtml(level, mount, files)
        + '<span class="ir-pack-hint" data-ir-mode-hint="1"></span></span>'
        + '<span class="ir-mode-item ir-mi-pack ir-toolpack-line"><span class="ir-mode-key">工具包</span>'
        + (hasToolPack ? irPackPickerHtml(d.toolPack) : '<span class="ir-mode-val">—</span>')
        + '</span>'
        + '</div></div>';

    // ── 运行模式外（猫 / 会话级选项）──
    html += '<div class="ir-zone ir-zone-out">'
        + '<div class="ir-zone-head"><span class="ir-zone-title">运行模式外</span>'
        + '<span class="ir-zone-sub">猫 / 会话级选项（挂载项目 · 自动识别）</span></div>'
        + '<div class="ir-actions">'
        + '<button class="ir-btn' + (mount ? ' on' : '') + '" data-ir-mount="1">'
        + (mount ? '✕ 取消 ' + mdEscapeHtml(mount) + ' 挂载' : '＋ 选择项目') + '</button>'
        + irAutoBtnHtml()
        + '<span class="ir-hint">' + (mount
            ? ('已挂载 ' + mdEscapeHtml(mount) + (d.mountDesc ? ' —— ' + mdEscapeHtml(d.mountDesc) : ''))
            : '未挂载项目——只带基线') + '</span>'
        + '</div>'
        + '<div class="ir-picker" style="display:none"></div>'
        + '</div>';

    if (rows.length > 0) { html += irColsHtml(rows); }

    // 注入工具组——独立分区（每组一行：这一行工具开着能做什么；非全开先报能做、再说缺什么）
    // 2026-12-19：零工具的工具包（claude-desktop = 无工具模式）也要出工具头——否则选到 0 工具包后
    // 整段消失，没法在下拉里切回别的模式。判据 = 报告带 toolPack 字段（新报告恒带；旧报告零工具保持旧行为）
    var groups = d.toolGroups || [];
    if (groups.length > 0 || hasToolPack) {
        var toolCount = 0;
        for (var g = 0; g < groups.length; g++) { toolCount = toolCount + (groups[g].tools || []).length; }
        html += '<div class="ir-tools"><div class="ir-tools-head"><span>🛠️ 已启用 ' + toolCount + ' 个工具</span></div>';
        for (var g2 = 0; g2 < groups.length; g2++) { html += irToolLineHtml(groups[g2]); }
        if (groups.length === 0) {
            html += '<div class="ir-tool-row ir-tool-empty">（这个工具包不带工具——无工具模式，点上方下拉可切回其他模式）</div>';
        }
        html += '</div>';
    }
    html += '</div>';
    return html;
}

// ── 挂载操作条出口单点（2026-11-08 · 2026-11-09 收窄）──────────
// 页面会话交接（input.js 判据）要能调「取消挂载」——动作归本块闭包，故由最近一次渲染的块登记出口。
var irMountActions = { cancel: null };

/// 取消挂载——自动化入口（页面会话交接：上次页面已关闭 → 清遗留挂载）；
/// 无登记块 = 页面上没有挂载操作条，返回 false 由调用方出声
function irMountCancel() {
    if (typeof irMountActions.cancel !== 'function') {
        return false;
    }
    irMountActions.cancel();
    return true;
}

// 项目挂载交互——点击时才向宿主取清单（宿主侧执行 project-mtime.ps1）
function irBindMount(bubble, mountNow) {
    var btn = bubble.querySelector('[data-ir-mount]');
    if (!btn) { return; }
    var picker = bubble.querySelector('.ir-picker');
    var hint = bubble.querySelector('.ir-hint');
    var autoBtn = bubble.querySelector('[data-ir-auto]');

    // 自动识别开关——按钮常驻操作条（未挂载也显示）；状态向宿主取，点击切换
    if (autoBtn) {
        autoBtn.onclick = function () { irAutoToggle(); };
        irAutoRefresh();
    }

    function catId() {
        return (typeof appState !== 'undefined' && appState && appState.meta && appState.meta.catId)
            ? appState.meta.catId : '';
    }

    // 挂载态单点——按钮文案随项目名走（挂载 = 「✕ 取消 X 挂载」/ 未挂载 = 「＋ 选择项目」）
    function syncState(project) {
        mountNow = project || '';
        if (mountNow) {
            btn.classList.add('on');
            btn.innerHTML = '✕ 取消 ' + mdEscapeHtml(mountNow) + ' 挂载';
        } else {
            btn.classList.remove('on');
            btn.textContent = '＋ 选择项目';
        }
    }

    function post(project) {
        // 挂载语义在宿主侧：会话未开对话 → 立即重建生效；已有对话 → 只落盘，下个新会话生效（不弹确认）
        // 档位（L3挂载）走运行模式内下拉（llm-modes/edit mountLevel）——挂载动作不带 level（不改写模式档位）
        var payload = { cat: catId(), project: project || '' };
        btn.disabled = true;
        fetch('/api/v1/inject/project', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(payload)
        }).then(function (r) { return r.json(); }).then(function (res) {
            btn.disabled = false;
            if (!res || !res.ok) {
                if (hint) { hint.textContent = '挂载失败：' + ((res && res.reason) || '未知'); }
                return;
            }
            // 落盘即认——按钮态与输入框预填跟手（重建重放时以宿主注入报告为准重绘，两者一致）
            syncState(project);
            if (typeof mountPrefillApply === 'function') {
                mountPrefillApply(project || '', true);
            }
            // 挂载态落盘后不再有计时——挂载跟页面会话同寿（input.js 页面交接判据）
            if (hint) { hint.textContent = res.msg || '已受理——会话重建中'; }
        }).catch(function (e) {
            btn.disabled = false;
            if (hint) { hint.textContent = '挂载失败：' + e; }
        });
    }

    function renderPicker(list) {
        var html = '';
        for (var i = 0; i < list.length; i++) {
            html += '<div class="ir-pick" data-proj="' + mdEscapeHtml(list[i].name) + '">'
                + '<span class="pn">' + mdEscapeHtml(list[i].name) + '</span>'
                + '<span class="pt">' + mdEscapeHtml(irAgo(list[i].lastWrite)) + '</span></div>';
        }
        picker.innerHTML = html;
        var items = picker.querySelectorAll('.ir-pick');
        for (var k = 0; k < items.length; k++) {
            items[k].onclick = function () {
                post(this.getAttribute('data-proj'));
                picker.style.display = 'none';
            };
        }
        picker.style.display = 'grid';
    }

    btn.onclick = function () {
        if (mountNow) { post(''); return; }
        if (picker.style.display === 'grid') { picker.style.display = 'none'; return; }
        btn.disabled = true;
        fetch('/api/v1/inject/projects')
            .then(function (r) { return r.json(); })
            .then(function (res) {
                btn.disabled = false;
                if (!res || !res.ok) {
                    if (hint) { hint.textContent = '取项目清单失败：' + ((res && res.reason) || '未知'); }
                    return;
                }
                renderPicker(res.projects || []);
            })
            .catch(function (e) {
                btn.disabled = false;
                if (hint) { hint.textContent = '取项目清单失败：' + e; }
            });
    };

    // 出口登记——本块是页面上最近渲染的挂载操作条（渲染序 = 历史顺序，故最新的在最后）
    // 取消动作复用按钮同一条通道（post('')）：落盘 → 宿主移除项目 → 重建会话
    irMountActions.cancel = function () {
        if (mountNow) { post(''); }
    };
}

function buildInjectReportBlock(payload) {
    // 注入报告块——前文加载明细（独立持久化字段，重建不清）
    var row = blockRow('inject_report');
    var bubble = el('div', bodyClass('inject_report'));
    bubble.innerHTML = injectReportHtml(payload);
    var d = payload || {};
    var mount = irMount(irRows(d.files || []), d);
    irBindMount(bubble, mount);
    // 模式级下拉（运行模式内）——思考 / 工具包 / 基础挂载 / 项目挂载 / L3挂载
    irBindPack(bubble);
    irBindThinking(bubble);
    irBindBaseMount(bubble);
    irBindProjectMount(bubble);
    irBindLevelSelect(bubble);
    // 区头第一排：运行模式（端点）/ 当前模型 下拉（选项由 apiRoleState.endpoints 补全）
    irBindEndpointSelect(bubble);
    irBindModelSelect(bubble);
    irRoleSelectsSync(bubble);
    // 还原默认（运行模式内区头最右）——本猫有修改（独立态）才显示；点击清本猫独立 + 切回跟随
    irRestoreDefaultSync(bubble);
    irBindRestoreDefault(bubble);
    // 「已修改，新会话生效」+「立刻生效」（还原默认左边）——注入面落后于生效模式（injectDirty）才显示
    irDirtySync(bubble);
    irBindApplyNow(bubble);
    // 挂载预填——会话首开 / 新会话重建 / 重连重放同路（同会话已填过则不重复回填）
    if (typeof mountPrefillApply === 'function') {
        mountPrefillApply(mount);
    }
    // 页面会话交接——上次页面是否已关闭（关闭则清遗留挂载；刷新 / 页内重建不动）
    if (typeof mountPageHandoff === 'function') {
        mountPageHandoff(mount);
    }
    row.appendChild(bubble);
    return row;
}
