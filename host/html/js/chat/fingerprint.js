// ═══════════════════════════════════════════
// chat/fingerprint.js —— 模型指纹按钮 + 面板（侧翼件 · 2026-12-26）
//
// 定位：左预留带第三枚按钮 #chatFingerprint（展开思考下、工具包上）的唯一实现处。
//       点击弹出面板 #chatFpPanel：端点 / 模型 / 档位 → 跑指纹（单 token 输出分布，arXiv:2607.10252）。
// 数据源：GET  /api/v1/fingerprint/options          选项（端点池 / 参照 / 预设）
//         POST /api/v1/fingerprint/run              开任务 {configId, model, preset, cat} → {runId, total}
//         GET  /api/v1/fingerprint/runs             已进行过的测试记录（持久化 · 全局共享 · 最新在前）
//         GET  /api/v1/fingerprint/run?id=          轮询（state / done / total / errors / result）
//         POST /api/v1/fingerprint/cancel           {id} 取消
//         POST /api/v1/fingerprint/compare          {id, ref} → meanJsd / verdict / cells
//         POST /api/v1/fingerprint/refs/save        {id, name} 把本次指纹存为参照
//         POST /api/v1/fingerprint/refs/delete      {name} 删本机参照
// 边界：只渲染与投递，不本地算分——判决 / JSD 归后端（单点真相源）。
// ═══════════════════════════════════════════

var fpState = {
    loaded: false,
    endpoints: [],
    refs: [],
    presets: [],
    runs: [],
    runsLoaded: false,
    runId: '',
    pollTimer: 0,
    running: false,
    result: null,
    resultMeta: null,
    lastCompare: null,
    lastError: ''
};

/// 本猫 catId——与 toolpack / inject-report 同源（未就绪返回空串）。
function fpCatId() {
    return (typeof appState !== 'undefined' && appState && appState.meta && appState.meta.catId)
        ? appState.meta.catId : '';
}

/// 造一个节点（class + 文本）。
function fpNode(tag, cls, text) {
    var node = document.createElement(tag);
    if (cls) { node.className = cls; }
    if (text !== undefined && text !== null) { node.textContent = String(text); }
    return node;
}

/// 进度 / 提示行文案。
function fpSetProgress(text) {
    var node = document.getElementById('fpProgress');
    if (node) { node.textContent = text || ''; }
}

/// 本地时间格式（RFC3339 → YYYY-MM-DD HH:mm）。
function fpFmtTime(iso) {
    if (!iso) { return ''; }
    var d = new Date(iso);
    if (isNaN(d.getTime())) { return String(iso); }
    function p2(n) { return (n < 10 ? '0' : '') + n; }
    return d.getFullYear() + '-' + p2(d.getMonth() + 1) + '-' + p2(d.getDate())
        + ' ' + p2(d.getHours()) + ':' + p2(d.getMinutes());
}

/// 一次测试记录的摘要行（「最后一次测试」/ 历史列表共用）。
function fpRunSummaryText(run) {
    var parts = [];
    if (run.startedAt) { parts.push(fpFmtTime(run.startedAt)); }
    if (run.model) { parts.push(run.model); }
    if (run.preset) { parts.push(run.preset); }
    parts.push((run.done || 0) + '/' + (run.total || 0) + ' 样本');
    if (run.state === 'done') {
        if (run.splitHalfJsd !== null && run.splitHalfJsd !== undefined) {
            parts.push('分半 ' + Number(run.splitHalfJsd).toFixed(3));
        }
    } else {
        parts.push(run.state === 'canceled' ? '已取消' : '失败');
    }
    if (run.elapsedMs) { parts.push((run.elapsedMs / 1000).toFixed(1) + 's'); }
    return parts.join(' · ');
}

/// 拉已进行过的测试记录——GET /api/v1/fingerprint/runs（服务端持久化 · 各窗口 / 各猫共享）。
function fpRefreshRuns() {
    fetch('/api/v1/fingerprint/runs')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) { return; }
            fpState.runs = d.runs || [];
            fpState.runsLoaded = true;
            fpRenderRuns();
        })
        .catch(function () { /* 记录读取失败不打断主面板 */ });
}

/// 渲染「最后一次测试」+ 已进行过的测试历史列表（点一行 → 载入该记录）。
function fpRenderRuns() {
    var box = document.getElementById('fpRuns');
    if (!box) { return; }
    box.textContent = '';
    var runs = fpState.runs || [];
    if (!runs.length) {
        box.appendChild(fpNode('div', 'ch-fp-runs-head', '已进行过的测试'));
        box.appendChild(fpNode('div', 'ch-fp-hint', '（还没有测试记录）'));
        return;
    }
    var last = runs[0];
    box.appendChild(fpNode('div', 'ch-fp-runs-head', '最后一次测试（共 ' + runs.length + ' 条记录 · 全局共享）'));
    var lastRow = fpNode('div', 'ch-fp-run-last' + (fpState.runId === last.id ? ' ch-fp-run-cur' : ''),
        fpRunSummaryText(last));
    lastRow.title = (last.endpoint ? '端点：' + last.endpoint + ' · ' : '') + 'id：' + last.id + '（点击载入该记录的逐格数据）';
    lastRow.addEventListener('click', function () { fpLoadRun(last.id); });
    box.appendChild(lastRow);
    for (var i = 0; i < runs.length; i++) {
        var run = runs[i];
        var row = fpNode('div', 'ch-fp-run-row' + (fpState.runId === run.id ? ' ch-fp-run-cur' : ''),
            (i + 1) + '. ' + fpRunSummaryText(run));
        row.title = 'id：' + run.id + (run.endpoint ? ' · 端点：' + run.endpoint : '') + '（点击载入）';
        (function (rid) {
            row.addEventListener('click', function () { fpLoadRun(rid); });
        })(run.id);
        box.appendChild(row);
    }
}

/// 载入一条历史记录（GET /api/v1/fingerprint/run?id=）→ 结果区（可对比 / 存参照 / 逐格看）。
function fpLoadRun(id) {
    if (!id) { return; }
    fpSetProgress('载入记录 ' + id + '…');
    fetch('/api/v1/fingerprint/run?id=' + encodeURIComponent(id))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) {
                fpSetProgress('载入失败：' + ((d && d.error) || ''));
                return;
            }
            if (d.state !== 'done' || !d.result) {
                fpSetProgress('该记录无指纹数据（' + (d.state || '?') + '）');
                return;
            }
            fpState.runId = d.id;
            fpState.result = d.result;
            fpState.resultMeta = d;
            fpState.lastCompare = null;
            fpSetProgress('已载入 ' + fpFmtTime(d.startedAt) + ' 的记录 · ' + (d.model || '') + ' · '
                + (d.total || 0) + ' 样本 · ' + ((d.elapsedMs || 0) / 1000).toFixed(1) + 's');
            fpRenderResult();
            fpRenderRuns();
        })
        .catch(function (e) { fpSetProgress('载入失败：' + e); });
}

/// 运行态 → 按钮可用性（跑 / 取消）。
function fpSetRunButtons() {
    var runBtn = document.getElementById('fpRun');
    if (runBtn) { runBtn.disabled = fpState.running; }
    var cancelBtn = document.getElementById('fpCancel');
    if (cancelBtn) { cancelBtn.disabled = !fpState.running; }
}

/// 端点下拉当前项。
function fpEndpointOf(configId) {
    for (var i = 0; i < fpState.endpoints.length; i++) {
        if (fpState.endpoints[i].apiConfigId === configId) { return fpState.endpoints[i]; }
    }
    return null;
}

/// 渲染端点 / 预设下拉（参照下拉在结果区按需重建）。
function fpRenderOptions() {
    var epSel = document.getElementById('fpEndpoint');
    if (epSel) {
        epSel.textContent = '';
        for (var i = 0; i < fpState.endpoints.length; i++) {
            var ep = fpState.endpoints[i];
            var opt = document.createElement('option');
            opt.value = ep.apiConfigId;
            var label = (ep.displayName || ep.apiConfigId);
            if (ep.isDefault) { label += ' · 默认'; }
            if (ep.defaultModel) { label += ' · ' + ep.defaultModel; }
            opt.textContent = label;
            epSel.appendChild(opt);
        }
        if (!fpState.endpoints.length) {
            var empty = document.createElement('option');
            empty.value = '';
            empty.textContent = '（端点池为空——先在管理面板配置）';
            epSel.appendChild(empty);
        }
    }
    var presetSel = document.getElementById('fpPreset');
    if (presetSel) {
        presetSel.textContent = '';
        for (var j = 0; j < fpState.presets.length; j++) {
            var ps = fpState.presets[j];
            var pOpt = document.createElement('option');
            pOpt.value = ps.id;
            pOpt.textContent = (ps.name || ps.id) + '（' + ps.cells + ' 格 × ' + ps.samplesPerCell + ' = ' + ps.total + ' 次）';
            presetSel.appendChild(pOpt);
        }
    }
    // 默认选中 isDefault 端点（清单按身份排序，首项不是默认项）
    var defaultEp = null;
    for (var k = 0; k < fpState.endpoints.length; k++) {
        if (fpState.endpoints[k].isDefault) { defaultEp = fpState.endpoints[k]; break; }
    }
    if (!defaultEp && fpState.endpoints.length) { defaultEp = fpState.endpoints[0]; }
    if (epSel && defaultEp) { epSel.value = defaultEp.apiConfigId; }
    var modelInput = document.getElementById('fpModel');
    if (modelInput && !modelInput.value && defaultEp && defaultEp.defaultModel) {
        modelInput.value = defaultEp.defaultModel;
    }
}

/// 读选项——GET /api/v1/fingerprint/options。
function fpRefreshOptions() {
    fetch('/api/v1/fingerprint/options')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) {
                if (typeof warn === 'function') { warn('模型指纹选项读取失败', (d && d.error) || ''); }
                return;
            }
            fpState.endpoints = d.endpoints || [];
            fpState.refs = d.refs || [];
            fpState.presets = d.presets || [];
            fpState.loaded = true;
            fpRenderOptions();
        })
        .catch(function (e) {
            if (typeof warn === 'function') { warn('模型指纹选项读取失败', e); }
        });
}

/// 面板定位——贴指纹按钮右侧（与视图模式 / 工具包面板同口径）。
function fingerprintPanelPlace() {
    var panel = document.getElementById('chatFpPanel');
    var head = document.getElementById('chatFingerprint');
    if (!panel || !head) { return; }
    var r = head.getBoundingClientRect();
    panel.style.left = Math.round(r.right + 6) + 'px';
    panel.style.top = Math.round(r.top) + 'px';
}

/// 面板显隐。
function fingerprintPanelShow() {
    var panel = document.getElementById('chatFpPanel');
    var head = document.getElementById('chatFingerprint');
    if (!panel || !head) { return; }
    fingerprintPanelPlace();
    panel.style.display = 'block';
    head.classList.add('on');
    if (!fpState.loaded) { fpRefreshOptions(); }
    fpRefreshRuns();
}

function fingerprintPanelHide() {
    var panel = document.getElementById('chatFpPanel');
    if (panel) { panel.style.display = 'none'; }
    var head = document.getElementById('chatFingerprint');
    if (head) { head.classList.remove('on'); }
}

function fingerprintPanelToggle() {
    var panel = document.getElementById('chatFpPanel');
    if (panel && panel.style.display !== 'none') {
        fingerprintPanelHide();
        return;
    }
    fingerprintPanelShow();
}

/// 跑指纹——POST /api/v1/fingerprint/run → 开始轮询。
function fingerprintRun() {
    if (fpState.running) { return; }
    var epSel = document.getElementById('fpEndpoint');
    var configId = epSel ? epSel.value : '';
    var modelInput = document.getElementById('fpModel');
    var model = modelInput ? modelInput.value.trim() : '';
    var presetSel = document.getElementById('fpPreset');
    var preset = presetSel ? presetSel.value : 'quick';
    if (!configId) {
        fpSetProgress('没有可用端点——先在管理面板配置 LLM API');
        return;
    }
    fpState.running = true;
    fpState.result = null;
    fpState.resultMeta = null;
    fpState.lastCompare = null;
    fpSetRunButtons();
    fpSetProgress('提交中…');
    var resultBox = document.getElementById('fpResult');
    if (resultBox) { resultBox.textContent = ''; }
    fetch('/api/v1/fingerprint/run', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ configId: configId, model: model, preset: preset, cat: fpCatId() })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d || !d.ok) {
            fpState.running = false;
            fpState.lastError = (d && d.error) || '未知错误';
            fpSetRunButtons();
            fpSetProgress('失败：' + fpState.lastError);
            return;
        }
        fpState.runId = d.runId;
        fpState.resultMeta = { model: d.model || model, preset: d.preset || preset };
        fpSetProgress('采样 0 / ' + (d.total || '?') + '…');
        fpPollStart();
    }).catch(function (e) {
        fpState.running = false;
        fpSetRunButtons();
        fpSetProgress('失败：' + e);
    });
}

/// 轮询——每 700ms 一次，到终态停表。
function fpPollStart() {
    fpPollStop();
    fpState.pollTimer = setInterval(fpPoll, 700);
    fpPoll();
}

function fpPollStop() {
    if (fpState.pollTimer) {
        clearInterval(fpState.pollTimer);
        fpState.pollTimer = 0;
    }
}

function fpPoll() {
    if (!fpState.runId) { fpPollStop(); return; }
    fetch('/api/v1/fingerprint/run?id=' + encodeURIComponent(fpState.runId))
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) {
                fpPollStop();
                fpState.running = false;
                fpSetRunButtons();
                fpSetProgress('轮询失败：' + ((d && d.error) || ''));
                return;
            }
            if (d.state === 'running') {
                fpSetProgress('采样 ' + d.done + ' / ' + d.total
                    + (d.errors ? '（错误 ' + d.errors + '）' : '')
                    + ' · ' + ((d.elapsedMs || 0) / 1000).toFixed(1) + 's');
                return;
            }
            fpPollStop();
            fpState.running = false;
            fpSetRunButtons();
            if (d.state === 'done') {
                fpState.result = d.result || null;
                fpState.resultMeta = d;
                fpSetProgress('完成 ' + d.total + ' / ' + d.total
                    + (d.errors ? '（错误 ' + d.errors + '）' : '')
                    + ' · ' + ((d.elapsedMs || 0) / 1000).toFixed(1) + 's' + (d.adapter ? ' · ' + d.adapter : ''));
                fpRenderResult();
                fpRefreshRuns();
            } else {
                fpSetProgress((d.state === 'canceled' ? '已取消' : '失败') + (d.error ? '：' + d.error : ''));
            }
        })
        .catch(function (e) {
            fpPollStop();
            fpState.running = false;
            fpSetRunButtons();
            fpSetProgress('轮询失败：' + e);
        });
}

/// 取消任务。
function fingerprintCancel() {
    if (!fpState.runId || !fpState.running) { return; }
    fetch('/api/v1/fingerprint/cancel', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: fpState.runId })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d || !d.ok) { fpSetProgress('取消失败：' + ((d && d.error) || '')); }
    }).catch(function (e) { fpSetProgress('取消失败：' + e); });
}

/// 把本次指纹存为参照。
function fingerprintSaveRef() {
    if (!fpState.runId || !fpState.result) { return; }
    var input = document.getElementById('fpRefName');
    var name = input ? input.value.trim() : '';
    fetch('/api/v1/fingerprint/refs/save', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: fpState.runId, name: name })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d || !d.ok) {
            fpSetRefHint('保存失败：' + ((d && d.error) || ''), true);
            return;
        }
        fpSetRefHint('已保存参照「' + d.name + '」', false);
        fpRefreshOptionsAfterSave(d.name);
    }).catch(function (e) { fpSetRefHint('保存失败：' + e, true); });
}

/// 保存后刷新参照清单（并保留结果区）。
function fpRefreshOptionsAfterSave(selectedName) {
    fetch('/api/v1/fingerprint/options')
        .then(function (r) { return r.json(); })
        .then(function (d) {
            if (!d || !d.ok) { return; }
            fpState.refs = d.refs || [];
            fpRenderRefs(selectedName);
        })
        .catch(function () { /* 选项刷新失败不打断主结果 */ });
}

/// 参照提示行。
function fpSetRefHint(text, isErr) {
    var node = document.getElementById('fpRefHint');
    if (!node) { return; }
    node.textContent = text || '';
    node.className = isErr ? 'ch-fp-hint ch-fp-err' : 'ch-fp-hint';
}

/// 参照下拉 + 对比 / 删除按钮。
function fpRenderRefs(preselect) {
    var refSel = document.getElementById('fpRefSel');
    if (refSel) {
        refSel.textContent = '';
        var none = document.createElement('option');
        none.value = '';
        none.textContent = '（选一个参照…）';
        refSel.appendChild(none);
        for (var i = 0; i < fpState.refs.length; i++) {
            var ref = fpState.refs[i];
            var opt = document.createElement('option');
            opt.value = ref.name;
            var prefix = ref.source === 'bundled' ? '内置 · ' : '本机 · ';
            opt.textContent = prefix + ref.name + '（' + ref.cellCount + ' 格）';
            refSel.appendChild(opt);
        }
        if (preselect) { refSel.value = preselect; }
    }
}

/// 对比——POST /api/v1/fingerprint/compare。
function fingerprintCompare() {
    var refSel = document.getElementById('fpRefSel');
    var ref = refSel ? refSel.value : '';
    if (!ref) { fpSetRefHint('先选一个参照', true); return; }
    if (!fpState.runId || !fpState.result) { return; }
    fpSetRefHint('对比中…', false);
    fetch('/api/v1/fingerprint/compare', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: fpState.runId, ref: ref })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d || !d.ok) {
            fpSetRefHint('对比失败：' + ((d && d.error) || ''), true);
            return;
        }
        fpSetRefHint('', false);
        fpRenderCompare(d);
    }).catch(function (e) { fpSetRefHint('对比失败：' + e, true); });
}

/// 删除所选参照（本机保存的才能删；内置由后端具名拒绝）。
function fingerprintDeleteRef() {
    var refSel = document.getElementById('fpRefSel');
    var ref = refSel ? refSel.value : '';
    if (!ref) { fpSetRefHint('先选一个参照', true); return; }
    fetch('/api/v1/fingerprint/refs/delete', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: ref })
    }).then(function (r) { return r.json(); }).then(function (d) {
        if (!d || !d.ok) {
            fpSetRefHint('删除失败：' + ((d && d.error) || ''), true);
            return;
        }
        fpSetRefHint('已删除参照「' + ref + '」', false);
        fpRefreshOptionsAfterSave('');
    }).catch(function (e) { fpSetRefHint('删除失败：' + e, true); });
}

/// 判词中文 / 颜色类。
function fpVerdictText(verdict) {
    if (verdict === 'match') { return 'MATCH · 指纹一致'; }
    if (verdict === 'uncertain') { return 'UNCERTAIN · 临界'; }
    if (verdict === 'mismatch') { return 'MISMATCH · 指纹不同'; }
    if (verdict === 'insufficient') { return 'INSUFFICIENT · 可比格不足'; }
    return verdict || '—';
}

/// 渲染对比结果。
function fpRenderCompare(d) {
    var out = document.getElementById('fpCmpOut');
    if (!out) { return; }
    out.textContent = '';
    var head = fpNode('div', 'ch-fp-cmp-head');
    var verdict = fpNode('span', 'ch-fp-verdict ch-fp-verdict-' + (d.verdict || 'unknown'), fpVerdictText(d.verdict));
    head.appendChild(verdict);
    var mean = (d.meanJsd === null || d.meanJsd === undefined) ? '—' : Number(d.meanJsd).toFixed(3);
    head.appendChild(fpNode('span', 'ch-fp-mean', 'mean JSD ' + mean + ' · ' + (d.comparableCells || 0) + ' 格可比'));
    out.appendChild(head);
    out.appendChild(fpNode('div', 'ch-fp-hint',
        '阈值：match ≤ ' + d.thresholds.match + ' · uncertain ≤ ' + d.thresholds.mismatch
        + ' · 基线：同模型 ' + d.baselines.sameModelSelf
        + ' / 跨供应商 ' + d.baselines.sameModelCrossProvider
        + ' / 不同模型 ' + d.baselines.differentModel));
    var cells = d.cells || [];
    for (var i = 0; i < cells.length; i++) {
        var c = cells[i];
        var row = fpNode('div', 'ch-fp-cmp-row');
        row.appendChild(fpNode('span', 'ch-fp-cmp-cell', c.cellId));
        row.appendChild(fpNode('span', 'ch-fp-cmp-jsd', Number(c.jsd).toFixed(3)));
        row.appendChild(fpNode('span', 'ch-fp-cmp-n', c.validA + ' vs ' + c.validB));
        out.appendChild(row);
    }
    if (!cells.length) {
        out.appendChild(fpNode('div', 'ch-fp-hint', '无可比格——该参照与本次指纹没有共同的有效格（≥10 有效样本）。'));
    }
}

/// 渲染本次指纹结果（分布 + 自洽 + 参照对比入口 + 存为参照）。
function fpRenderResult() {
    var box = document.getElementById('fpResult');
    if (!box) { return; }
    box.textContent = '';
    var result = fpState.result;
    if (!result) { return; }
    var meta = fpState.resultMeta || {};

    var summary = fpNode('div', 'ch-fp-summary');
    summary.appendChild(fpNode('div', 'ch-fp-sum-line',
        (meta.model || result.model || '') + ' · ' + (meta.endpoint || '')
        + ' · ' + (result.samplesPerCell || meta.samplesPerCell || '?') + ' 样本/格'));
    var cells = result.cells || {};
    var cellIds = Object.keys(cells);
    var validTotal = 0;
    var errorTotal = 0;
    for (var i = 0; i < cellIds.length; i++) {
        validTotal += Number(cells[cellIds[i]].validCount) || 0;
        errorTotal += Number(cells[cellIds[i]].errorCount) || 0;
    }
    summary.appendChild(fpNode('div', 'ch-fp-hint',
        '格 ' + cellIds.length + ' · 有效样本 ' + validTotal + (errorTotal ? ' · 错误 ' + errorTotal : '')));
    if (result.splitHalfJsd !== null && result.splitHalfJsd !== undefined) {
        var self = Number(result.splitHalfJsd);
        summary.appendChild(fpNode('div', 'ch-fp-hint',
            '分半自洽 JSD ' + self.toFixed(3) + (self > 0.25 ? ' ⚠ 偏高（后端可能不稳定）' : '（同模型基线 ≈ 0.14）')));
    } else {
        summary.appendChild(fpNode('div', 'ch-fp-hint', '分半自洽：样本不足（每格需 ≥5 有效/半）'));
    }
    box.appendChild(summary);

    // 参照对比区
    var cmpBox = fpNode('div', 'ch-fp-section');
    cmpBox.appendChild(fpNode('div', 'ch-fp-sec-head', '参照对比'));
    var cmpRow = fpNode('div', 'ch-fp-compare-row');
    var refSel = document.createElement('select');
    refSel.id = 'fpRefSel';
    refSel.className = 'ch-fp-input';
    cmpRow.appendChild(refSel);
    var cmpBtn = fpNode('button', 'ch-fp-btn', '对比');
    cmpBtn.id = 'fpCompareBtn';
    cmpBtn.addEventListener('click', fingerprintCompare);
    cmpRow.appendChild(cmpBtn);
    var delBtn = fpNode('button', 'ch-fp-btn', '删参照');
    delBtn.id = 'fpDeleteRefBtn';
    delBtn.addEventListener('click', fingerprintDeleteRef);
    cmpRow.appendChild(delBtn);
    cmpBox.appendChild(cmpRow);
    var refHint = fpNode('div', 'ch-fp-hint', '');
    refHint.id = 'fpRefHint';
    cmpBox.appendChild(refHint);
    var cmpOut = fpNode('div', 'ch-fp-cmp-out', '');
    cmpOut.id = 'fpCmpOut';
    cmpBox.appendChild(cmpOut);
    box.appendChild(cmpBox);
    fpRenderRefs('');

    // 存为参照
    var saveBox = fpNode('div', 'ch-fp-section');
    saveBox.appendChild(fpNode('div', 'ch-fp-sec-head', '存为参照（同协议 · 可直接对比）'));
    var saveRow = fpNode('div', 'ch-fp-compare-row');
    var nameInput = document.createElement('input');
    nameInput.id = 'fpRefName';
    nameInput.className = 'ch-fp-input';
    nameInput.placeholder = '参照名（默认 = 模型名）';
    nameInput.value = meta.model || result.model || '';
    saveRow.appendChild(nameInput);
    var saveBtn = fpNode('button', 'ch-fp-btn', '存为参照');
    saveBtn.id = 'fpSaveRefBtn';
    saveBtn.addEventListener('click', fingerprintSaveRef);
    saveRow.appendChild(saveBtn);
    saveBox.appendChild(saveRow);
    box.appendChild(saveBox);

    // 逐格分布
    var distBox = fpNode('div', 'ch-fp-section');
    distBox.appendChild(fpNode('div', 'ch-fp-sec-head', '逐格分布（按有效样本序）'));
    var ordered = cellIds.slice().sort(function (a, b) {
        return (cells[b].validCount || 0) - (cells[a].validCount || 0);
    });
    for (var j = 0; j < ordered.length; j++) {
        var cid = ordered[j];
        var cell = cells[cid];
        var row = fpNode('div', 'ch-fp-dist-row');
        row.appendChild(fpNode('span', 'ch-fp-dist-cell', cid));
        row.appendChild(fpNode('span', 'ch-fp-dist-n', (cell.validCount || 0) + ' 有效'
            + (cell.invalidCount ? ' / ' + cell.invalidCount + ' 无效' : '')
            + (cell.refusalCount ? ' / ' + cell.refusalCount + ' 拒答' : '')
            + (cell.errorCount ? ' / ' + cell.errorCount + ' 错误' : '')));
        // top 答案（最多 5 个）
        var counts = cell.counts || {};
        var pairs = [];
        for (var key in counts) {
            if (Object.prototype.hasOwnProperty.call(counts, key)) { pairs.push([key, counts[key]]); }
        }
        pairs.sort(function (a, b) { return b[1] - a[1]; });
        var top = [];
        for (var k = 0; k < pairs.length && k < 5; k++) {
            top.push(pairs[k][0] + ' ×' + pairs[k][1]);
        }
        row.appendChild(fpNode('span', 'ch-fp-dist-top', top.join('  ') || '—'));
        distBox.appendChild(row);
    }
    box.appendChild(distBox);
}

/// 接线——按钮点击开合 + 点外关闭 + Esc 关闭 + 与其它浮层互斥。
function fingerprintBind() {
    var head = document.getElementById('chatFingerprint');
    if (!head) { return; }
    head.addEventListener('click', function (e) {
        e.stopPropagation();
        fingerprintPanelToggle();
    });
    document.addEventListener('click', function (e) {
        var panel = document.getElementById('chatFpPanel');
        if (!panel || panel.style.display === 'none') { return; }
        var t = e && e.target;
        if (panel.contains(t) || (head && head.contains(t))) { return; }
        fingerprintPanelHide();
    });
    document.addEventListener('keydown', function (e) {
        if (e && e.key === 'Escape') {
            var panel = document.getElementById('chatFpPanel');
            if (panel && panel.style.display !== 'none') { fingerprintPanelHide(); }
        }
    });
    // 与视图模式 / 工具包面板互斥（两枚浮层不叠）
    var viewHead = document.getElementById('chatViewModes');
    if (viewHead) { viewHead.addEventListener('click', fingerprintPanelHide); }
    var packHead = document.getElementById('chatToolPack');
    if (packHead) { packHead.addEventListener('click', fingerprintPanelHide); }

    var runBtn = document.getElementById('fpRun');
    if (runBtn) { runBtn.addEventListener('click', fingerprintRun); }
    var cancelBtn = document.getElementById('fpCancel');
    if (cancelBtn) { cancelBtn.addEventListener('click', fingerprintCancel); }
    var epSel = document.getElementById('fpEndpoint');
    if (epSel) {
        epSel.addEventListener('change', function () {
            var ep = fpEndpointOf(epSel.value);
            var modelInput = document.getElementById('fpModel');
            if (ep && modelInput && ep.defaultModel) { modelInput.value = ep.defaultModel; }
        });
    }
}

fingerprintBind();
