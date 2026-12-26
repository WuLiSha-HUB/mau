// ═══════════════════════════════════════════
// tests/unit/chat-fingerprint.test.mjs —— 模型指纹按钮 + 面板（2026-12-26）
//
// 覆盖：
//   ① 按钮在（#chatFingerprint），面板默认隐藏（#chatFpPanel display:none）
//   ② 左预留带竖排顺序：展开思考 < 模型指纹 < 工具包（coreToggleLayout）
//   ③ 点按钮 → 面板显示 + 拉 /api/v1/fingerprint/options → 端点 / 档位 / 模型回填
//   ④ 再点按钮 → 面板收起
//   ⑤ 结果渲染（fpRenderResult）→ 分布 / 分半自洽 / 公开参照下拉 / 自动匹配公开数据集
//   ⑥ 对比结论渲染（fingerprintCompare）→ verdict 文案 + mean JSD
//   ⑦ 公开参照匹配（fingerprintMatch）→ 列表 + 点一行回填参照并对比
// ═══════════════════════════════════════════

import { beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { bootChatPage, flushMicro } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

function fpButton() {
    return document.getElementById('chatFingerprint');
}

function fpPanel() {
    return document.getElementById('chatFpPanel');
}

function topOf(id) {
    var node = document.getElementById(id);
    return node ? parseFloat(node.style.top) : NaN;
}

beforeEach(() => {
    window.fingerprintPanelHide();
    window.fpState.loaded = false;
    window.fpState.endpoints = [];
    window.fpState.refs = [];
    window.fpState.presets = [];
    window.fpState.runs = [];
    window.fpState.runsLoaded = false;
    window.fpState.runId = '';
    window.fpState.result = null;
    window.fpState.resultMeta = null;
    window.fpState.matches = [];
    window.fpState.matchId = '';
    window.fpState.running = false;
});

describe('模型指纹按钮与面板', () => {
    it('按钮存在且面板默认隐藏', () => {
        expect(fpButton()).toBeTruthy();
        expect(fpPanel()).toBeTruthy();
        expect(fpPanel().style.display).toBe('none');
    });

    it('左预留带竖排：展开思考 < 模型指纹 < 工具包', () => {
        window.coreToggleLayout();
        var thinkTop = topOf('chatThinkToggle');
        var fpTop = topOf('chatFingerprint');
        var packTop = topOf('chatToolPack');
        expect(Number.isFinite(thinkTop)).toBe(true);
        expect(fpTop).toBeGreaterThan(thinkTop);
        expect(packTop).toBeGreaterThan(fpTop);
    });

    it('点按钮 → 面板显示 + 选项读取 + 下拉填充', async () => {
        var calls = [];
        globalThis.fetch = async (url, opt) => {
            calls.push(String(url));
            if (String(url).indexOf('/api/v1/fingerprint/options') === 0) {
                return {
                    json: async () => ({
                        ok: true,
                        endpoints: [{
                            apiConfigId: 'cfg-1', displayName: 'mock 端点', defaultModel: 'mock-model',
                            isDefault: true, isBackup: false, hasKey: true
                        }],
                        refs: [{ name: 'openai/gpt-4o', model: 'openai/gpt-4o', source: 'bundled', cellCount: 15 }],
                        presets: [{ id: 'quick', name: '快速', cells: 4, samplesPerCell: 15, total: 60 }]
                    })
                };
            }
            return { json: async () => ({ ok: true }) };
        };
        fpButton().click();
        expect(fpPanel().style.display).toBe('block');
        await flushMicro();
        await flushMicro();
        expect(calls.some(function (u) { return u.indexOf('/api/v1/fingerprint/options') === 0; })).toBe(true);
        expect(document.getElementById('fpEndpoint').options.length).toBe(1);
        expect(document.getElementById('fpPreset').options.length).toBe(1);
        expect(document.getElementById('fpModel').value).toBe('mock-model');
    });

    it('再点按钮 → 面板收起', () => {
        fpButton().click();
        expect(fpPanel().style.display).toBe('block');
        fpButton().click();
        expect(fpPanel().style.display).toBe('none');
    });

    it('结果渲染：分布 / 自洽 / 公开参照下拉 / 自动匹配公开数据集（无存为参照）', async () => {
        window.fpState.runId = 'fp-test';
        window.fpState.result = {
            protocol: 'one-token/v1', model: 'mock-model', samplesPerCell: 15,
            splitHalfJsd: 0.05,
            cells: {
                'random-number-1-100:en': { validCount: 15, counts: { '42': 15 } },
                'random-number-1-100:zh': { validCount: 15, counts: { '42': 12, '7': 3 } },
                'random-color:en': { validCount: 14, invalidCount: 1, counts: { blue: 14 } },
                'random-animal:en': { validCount: 15, counts: { cat: 15 } }
            }
        };
        window.fpState.resultMeta = { model: 'mock-model', endpoint: 'mock 端点' };
        window.fpState.refs = [
            { name: 'openai/gpt-4o', model: 'openai/gpt-4o', source: 'bundled', cellCount: 15 }
        ];
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/fingerprint/match') === 0) {
                return {
                    json: async () => ({
                        ok: true, total: 172, candidates: 30,
                        matches: [{ ref: 'openai/gpt-4o', model: 'openai/gpt-4o', meanJsd: 0.512, verdict: 'mismatch', comparableCells: 4 }]
                    })
                };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.fpRenderResult();
        var html = document.getElementById('fpResult').textContent;
        expect(html).toContain('mock-model');
        expect(html).toContain('分半自洽 JSD 0.050');
        expect(html).toContain('random-number-1-100:en');
        expect(html).toContain('42 ×15');
        var refSel = document.getElementById('fpRefSel');
        expect(refSel.options.length).toBe(2);
        expect(refSel.options[1].textContent).toContain('公开 · openai/gpt-4o');
        expect(document.getElementById('fpSaveRefBtn')).toBeNull();
        expect(document.getElementById('fpDeleteRefBtn')).toBeNull();
        await flushMicro();
        await flushMicro();
        var matchOut = document.getElementById('fpMatchOut').textContent;
        expect(matchOut).toContain('已比对 172 个公开参照');
        expect(matchOut).toContain('openai/gpt-4o');
        expect(matchOut).toContain('0.512');
        expect(matchOut).toContain('MISMATCH');
    });

    it('对比结论渲染：verdict 文案 + mean JSD', async () => {
        window.fpState.runId = 'fp-test';
        window.fpState.result = { cells: {} };
        window.fpState.refs = [{ name: 'openai/gpt-4o', model: 'openai/gpt-4o', source: 'bundled', cellCount: 15 }];
        window.fpRenderResult();
        window.fpState.runId = 'fp-test';
        window.fpState.result = { cells: {} };
        var refSel = document.getElementById('fpRefSel');
        refSel.value = 'openai/gpt-4o';
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/fingerprint/match') === 0) {
                return { json: async () => ({ ok: true, total: 172, candidates: 1, matches: [] }) };
            }
            return {
                json: async () => ({
                    ok: true, ref: 'openai/gpt-4o', refSource: 'bundled',
                    meanJsd: 0.512, verdict: 'mismatch', comparableCells: 4,
                    cells: [{ cellId: 'random-number-1-100:en', jsd: 0.712, validA: 15, validB: 30 }],
                    thresholds: { match: 0.25, mismatch: 0.35 },
                    baselines: { sameModelSelf: 0.14, sameModelCrossProvider: 0.227, differentModel: 0.463 }
                })
            };
        };
        window.fingerprintCompare();
        await flushMicro();
        await flushMicro();
        var out = document.getElementById('fpCmpOut');
        expect(out.textContent).toContain('MISMATCH');
        expect(out.textContent).toContain('0.512');
        expect(out.textContent).toContain('random-number-1-100:en');
    });

    it('公开参照匹配：点一行 → 回填参照下拉并读逐格对比', async () => {
        window.fpState.runId = 'fp-match';
        window.fpState.result = { cells: {} };
        window.fpState.refs = [
            { name: 'openai/gpt-5.5', model: 'openai/gpt-5.5', source: 'bundled', cellCount: 15 },
            { name: 'openai/gpt-4o', model: 'openai/gpt-4o', source: 'bundled', cellCount: 15 }
        ];
        var compareCount = 0;
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/fingerprint/match') === 0) {
                return {
                    json: async () => ({
                        ok: true, total: 172, candidates: 20,
                        matches: [
                            { ref: 'openai/gpt-5.5', model: 'openai/gpt-5.5', meanJsd: 0.31, verdict: 'uncertain', comparableCells: 5 },
                            { ref: 'openai/gpt-4o', model: 'openai/gpt-4o', meanJsd: 0.52, verdict: 'mismatch', comparableCells: 4 }
                        ]
                    })
                };
            }
            compareCount++;
            return {
                json: async () => ({
                    ok: true, ref: 'openai/gpt-5.5', refSource: 'bundled',
                    meanJsd: 0.31, verdict: 'uncertain', comparableCells: 5, cells: [],
                    thresholds: { match: 0.25, mismatch: 0.35 },
                    baselines: { sameModelSelf: 0.14, sameModelCrossProvider: 0.227, differentModel: 0.463 }
                })
            };
        };
        window.fpRenderResult();
        await flushMicro();
        await flushMicro();
        var out = document.getElementById('fpMatchOut');
        expect(out.textContent).toContain('openai/gpt-5.5');
        expect(out.textContent).toContain('UNCERTAIN');
        out.querySelectorAll('.ch-fp-run-row')[0].click();
        await flushMicro();
        await flushMicro();
        expect(document.getElementById('fpRefSel').value).toBe('openai/gpt-5.5');
        expect(compareCount).toBe(1);
        expect(document.getElementById('fpCmpOut').textContent).toContain('UNCERTAIN');
        expect(document.getElementById('fpCmpOut').textContent).toContain('0.310');
    });

    it('已进行过的测试：最后一次测试行 + 历史列表 + 点击载入结果', async () => {
        var runs = [
            {
                id: 'fp-2', state: 'done', model: 'high', endpoint: 'Rushiera:WBX', preset: 'quick', done: 60, total: 60,
                elapsedMs: 28073, startedAt: '2026-12-26T16:34:07+08:00', splitHalfJsd: 0.1233, cellCount: 4
            },
            {
                id: 'fp-1', state: 'done', model: 'deepseek-v4.1-flash', endpoint: 'Rushiera:WBX', preset: 'quick',
                done: 60, total: 60, elapsedMs: 39606, startedAt: '2026-12-26T16:25:08+08:00', splitHalfJsd: 0.1456
            },
            {
                id: 'fp-0', state: 'canceled', model: 'deepseek-v4.1-flash', preset: 'quick', done: 0, total: 60,
                elapsedMs: 3400, startedAt: '2026-12-26T16:29:10+08:00'
            }
        ];
        globalThis.fetch = async (url) => {
            if (String(url).indexOf('/api/v1/fingerprint/runs') === 0) {
                return { json: async () => ({ ok: true, runs: runs }) };
            }
            if (String(url).indexOf('/api/v1/fingerprint/run?id=fp-2') === 0) {
                return {
                    json: async () => ({
                        ok: true, id: 'fp-2', state: 'done', model: 'high', endpoint: 'Rushiera:WBX', preset: 'quick',
                        done: 60, total: 60, elapsedMs: 28073, startedAt: '2026-12-26T16:34:07+08:00',
                        result: {
                            protocol: 'one-token/v1', model: 'high', samplesPerCell: 15, splitHalfJsd: 0.1233,
                            cells: { 'random-color:en': { validCount: 15, counts: { blue: 14, teal: 1 } } }
                        }
                    })
                };
            }
            return { json: async () => ({ ok: true }) };
        };
        window.fpRefreshRuns();
        await flushMicro();
        await flushMicro();
        var box = document.getElementById('fpRuns');
        expect(box.textContent).toContain('最后一次测试');
        expect(box.textContent).toContain('high');
        expect(box.textContent).toContain('分半 0.123');
        expect(box.textContent).toContain('已取消');
        expect(box.querySelectorAll('.ch-fp-run-row').length).toBe(3);
        // 点「最后一次测试」行 → 拉 run?id= → 结果区载入该记录的逐格数据
        box.querySelector('.ch-fp-run-last').click();
        await flushMicro();
        await flushMicro();
        expect(window.fpState.runId).toBe('fp-2');
        expect(document.getElementById('fpResult').textContent).toContain('high');
        expect(document.getElementById('fpResult').textContent).toContain('分半自洽 JSD 0.123');
    });
});
