// tests/unit/panel-archive.test.mjs —— 会话归档页（2026-12-27 轮）
// 覆盖：快照列表渲染 · 查看方式切换（概览 / 消息序列 / 请求体 / 视图 / 原始 JSON，纯前端不重拉不改文件）
//       · SSE archive 事件自动刷新列表（防抖合并）· 复制原文（拿的是原始快照文本）
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test } from 'vitest';
import { installDom, installMockFetch, installMockClipboard } from './mock-env.js';

async function runGlobalScript(url) {
  const code = await readFile(url, 'utf-8');
  vm.runInThisContext(code, { filename: url.toString() });
}

function tick() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

const SNAP = {
  v: 1,
  savedAt: 1798345242568,
  cat: '639338960408893981',
  displayName: 'Mau上工-6',
  sessionId: '639339417188948846',
  createdAt: 1798344918894,
  cacheUserId: 'proj-Mau',
  clientId: 'cat-home5/0.36.9',
  selfTag: {
    CatID: 'majordomo', CatName: 'Mau上工-6', SessionID: '639339417188948846',
    Project: 'Mau', MountMode: 'expert', Jobs: 'Mau', ClientID: 'cat-home5/0.36.9'
  },
  apiRoleBackup: false,
  modelOverride: '',
  runModeOverride: '',
  params: { Model: 'high', MaxTokens: 392000, Thinking: true, ReasoningEffort: 'max' },
  userId: 'proj-Mau',
  body: JSON.stringify({
    model: 'high', stream: true, max_tokens: 392000, thinking: { type: 'enabled' },
    messages: [{ role: 'system', content: 'sys' }, { role: 'user', content: '你好' }], tools: []
  }),
  messages: [
    { Role: 0, Content: 'system prompt', ToolCallID: '', ToolName: '', ToolCallsJSON: '', ReasoningContent: '', ImagesJSON: '', CreatedAt: 1798344918999 },
    { Role: 1, Content: '上工 Mau', ToolCallID: '', ToolName: '', ToolCallsJSON: '', ReasoningContent: '', ImagesJSON: '', CreatedAt: 1798344919000 },
    { Role: 2, Content: '好的', ToolCallID: '', ToolName: '', ToolCallsJSON: '', ReasoningContent: '先看一下', ImagesJSON: '', CreatedAt: 1798344919001 }
  ],
  tools: [{ Name: 'info', Description: 'x', ParametersJSON: '{}' }],
  files: {
    catCfg: 'a=1\nb=2',
    sessionMeta: '{}',
    viewJsonl: '{"Timestamp":1798344919000,"RenderType":"user","Payload":"{\\"text\\":\\"上工 Mau\\"}","MsgIndex":1,"Round":0,"t":"b"}\n',
    pending: '',
    pendingRound: ''
  }
};

const ROW_A = {
  file: '639338960408893981_20261227_114257.json', cat: '639338960408893981', displayName: 'Mau上工-6',
  sessionId: '639339417188948846', savedAt: 1798345242568, createdAt: 1798344918894, messages: 3, tools: 1, bytes: 2048
};
const ROW_B = {
  file: '639337193250002787_20261224_222845.json', cat: '639337193250002787', displayName: 'Kotonoha上工-15',
  sessionId: '639337193250358665', savedAt: 1798345000000, createdAt: 1798122525035, messages: 292, tools: 84, bytes: 5242880
};

let listItems = [];
let calls = [];
let esInstances = [];

function installCaptureEventSource() {
  esInstances = [];
  globalThis.EventSource = class {
    constructor(url) { this.url = url; this._listeners = {}; esInstances.push(this); }
    addEventListener(type, fn) { (this._listeners[type] = this._listeners[type] || []).push(fn); }
    close() {}
    fire(type, data) {
      const list = this._listeners[type] || [];
      for (const fn of list) { fn({ data: JSON.stringify(data) }); }
    }
  };
}

async function boot() {
  listItems = [ROW_A, ROW_B];
  calls = [];
  const html = await readFile(new URL('../../index.html', import.meta.url), 'utf-8');
  installDom(html);
  installMockFetch();
  installCaptureEventSource();
  installMockClipboard();
  globalThis.fetch = async (url, opt) => {
    const u = String(url);
    calls.push({ url: u, method: (opt && opt.method) || 'GET', body: opt && opt.body ? JSON.parse(opt.body) : null });
    if (u === '/api/v1/archive/list') {
      return { json: async () => ({ ok: true, items: listItems, count: listItems.length }) };
    }
    if (u.indexOf('/api/v1/archive/detail?file=') === 0) {
      return { text: async () => JSON.stringify(SNAP) };
    }
    return { json: async () => ({ ok: true }) };
  };
  await runGlobalScript(new URL('../../js/panel-archive.js', import.meta.url));
  await tick();
  await tick();
}

function detailCalls() {
  return calls.filter((c) => c.url.indexOf('/api/v1/archive/detail') === 0);
}

test('快照列表——渲染两行 + 统计行 + 查看方式在刷新按钮左边 + SSE archive 订阅', async () => {
  await boot();
  const rows = document.querySelectorAll('#archiveBody tr.arc-row');
  expect(rows.length).toBe(2);
  expect(rows[0].textContent).toContain('Mau上工-6');
  expect(rows[0].textContent).toContain('63933941…8846');
  expect(rows[1].textContent).toContain('Kotonoha上工-15');
  expect(document.getElementById('archiveMsg').textContent).toContain('共 2 份快照');
  const sel = document.getElementById('archiveViewMode');
  expect(document.getElementById('archiveRefresh').previousElementSibling).toBe(sel);
  expect(esInstances.length).toBe(1);
  expect(esInstances[0].url).toBe('/api/v1/stream?topics=archive');
  // 未选快照时，详情区是空态 + 复制按钮禁用
  expect(document.getElementById('archiveDetail').textContent).toContain('从左侧列表点');
  expect(document.getElementById('archiveCopyRaw').disabled).toBe(true);
});

test('查看详情——切换五种查看方式纯前端重绘：不重新拉取、不发写请求', async () => {
  await boot();
  const viewBtn = document.querySelector('#archiveBody tr.arc-row button');
  expect(viewBtn.textContent).toBe('查看');
  viewBtn.dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(calls.length).toBe(2);   // 1 次列表 + 1 次详情
  expect(detailCalls().length).toBe(1);
  const detail = document.getElementById('archiveDetail');
  const sel = document.getElementById('archiveViewMode');

  // 概览（默认）
  expect(sel.value).toBe('overview');
  expect(detail.textContent).toContain('会话');
  expect(detail.textContent).toContain('Mau上工-6');
  expect(detail.textContent).toContain('639339417188948846');
  expect(detail.textContent).toContain('reasoningEffort');
  expect(detail.textContent).toContain('自报身份');
  expect(detail.textContent).toContain('请求体');
  expect(document.getElementById('archiveDetailTitle').textContent).toContain('Mau上工-6');

  // 消息序列
  sel.value = 'messages';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('前文消息');
  expect(detail.textContent).toContain('上工 Mau');
  expect(detail.textContent).toContain('assistant');
  expect(detail.textContent).toContain('先看一下');

  // 请求体（body 原文字符串 → 格式化）
  sel.value = 'body';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('下一次发往 LLM 的完整请求体');
  expect(detail.textContent).toContain('"max_tokens": 392000');
  expect(detail.textContent).toContain('"stream": true');
  expect(detail.textContent).toContain('thinking {"type":"enabled"}');
  expect(detail.textContent).not.toContain('[object Object]');

  // 视图（view.jsonl 解析成行）
  sel.value = 'view';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('视图块');
  expect(detail.textContent).toContain('user');
  expect(detail.textContent).toContain('上工 Mau');

  // 原始 JSON
  sel.value = 'raw';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('原始快照 JSON');
  expect(detail.textContent).toContain('"sessionId": "639339417188948846"');

  // 全程没有新增请求（切模式只是前端渲染）
  expect(calls.length).toBe(2);
  expect(detailCalls().length).toBe(1);
  expect(calls.filter((c) => c.method !== 'GET').length).toBe(0);
});

test('SSE archive 事件——自动刷新列表（连发多次防抖合并为一次）', async () => {
  await boot();
  expect(calls.filter((c) => c.url === '/api/v1/archive/list').length).toBe(1);
  const node = {
    file: '639338860535649507_20261227_122028.json', cat: '639338860535649507', displayName: 'KkFetch上工-4',
    sessionId: '639339420285040806', savedAt: 1798345342000, createdAt: 1798345228504, messages: 5, tools: 84, bytes: 1258401
  };
  listItems = listItems.concat([node]);
  esInstances[0].fire('archive', { file: node.file, cat: node.cat, savedAt: node.savedAt });
  esInstances[0].fire('archive', { file: node.file, cat: node.cat, savedAt: node.savedAt });
  await new Promise((resolve) => setTimeout(resolve, 700));
  expect(calls.filter((c) => c.url === '/api/v1/archive/list').length).toBe(2);
  expect(document.querySelectorAll('#archiveBody tr.arc-row').length).toBe(3);
  expect(document.getElementById('archiveMsg').textContent).toContain('新快照已更新');
});

test('复制原文——复制的是接口返回的原始快照 JSON 文本', async () => {
  await boot();
  expect(document.getElementById('archiveCopyRaw').disabled).toBe(true);
  document.querySelector('#archiveBody tr.arc-row button').dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(document.getElementById('archiveCopyRaw').disabled).toBe(false);
  document.getElementById('archiveCopyRaw').dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  expect(globalThis.__clipboardWrites.length).toBe(1);
  expect(globalThis.__clipboardWrites[0]).toBe(JSON.stringify(SNAP));
});
