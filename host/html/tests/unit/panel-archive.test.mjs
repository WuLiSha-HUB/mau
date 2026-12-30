// tests/unit/panel-archive.test.mjs —— 会话归档页（2026-12-27 轮 · 轮次 2 / 3）
// 覆盖：快照列表渲染（6 列 · 调用列显示本回合请求数 · 会话 ID 并入猫格 · 整行点击查看）· 查看方式七档切换（概览 / 消息序列 / 消息序列(简易) / 消息序列(调用) / 请求体 / 视图 / 原始 JSON，纯前端不重拉不改文件）
//       · 详情头「还原会话(fork)」按钮 · SSE archive 事件自动刷新列表（防抖合并）· 复制原文（拿的是原始快照文本）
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
    { Role: 2, Content: '好的', ToolCallID: '', ToolName: '', ToolCallsJSON: '', ReasoningContent: '先看一下', ImagesJSON: '', CreatedAt: 1798344919001 },
    {
      Role: 2, Content: '', ToolCallID: '', ToolName: '',
      ToolCallsJSON: '[{"id":"call_a","type":"function","function":{"name":"info","arguments":"{}"}},{"id":"call_b","type":"function","function":{"name":"text-read","arguments":"{\\"path\\": \\"a.md\\"}"}}]',
      ReasoningContent: '看下工具', ImagesJSON: '', CreatedAt: 1798344919002
    },
    { Role: 3, Content: '{"ok":true,"tool":"info"}', ToolCallID: 'call_a', ToolName: 'info', ToolCallsJSON: '', ReasoningContent: '', ImagesJSON: '', CreatedAt: 1798344919003 },
    { Role: 3, Content: 'hello world\nline2', ToolCallID: 'call_b', ToolName: 'text-read', ToolCallsJSON: '', ReasoningContent: '', ImagesJSON: '', CreatedAt: 1798344919004 }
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
  sessionId: '639339417188948846', savedAt: 1798345242568, createdAt: 1798344918894, messages: 3, requests: 2, tools: 1, bytes: 2048
};
const ROW_B = {
  file: '639337193250002787_20261224_222845.json', cat: '639337193250002787', displayName: 'Kotonoha上工-15',
  sessionId: '639337193250358665', savedAt: 1798345000000, createdAt: 1798122525035, messages: 292, requests: 41, tools: 84, bytes: 5242880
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

async function boot(snap = SNAP, items = null) {
  listItems = items || [ROW_A, ROW_B];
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
      return { text: async () => JSON.stringify(snap) };
    }
    if (u === '/api/v1/archive/fork') {
      return { json: async () => ({ ok: true, cat: '999000111222' }) };
    }
    return { json: async () => ({ ok: true }) };
  };
  await runGlobalScript(new URL('../../js/chat/lib/md.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-archive.js', import.meta.url));
  await tick();
  await tick();
}

function detailCalls() {
  return calls.filter((c) => c.url.indexOf('/api/v1/archive/detail') === 0);
}

function clickFirstView() {
  return document.querySelector('#archiveBody tr.arc-row button');
}

test('快照列表——6 列（调用列在 消息 与 大小 之间）· 会话 ID 并入猫格 · 统计行 · 查看方式在刷新按钮左边 · SSE archive 订阅', async () => {
  await boot();
  const rows = document.querySelectorAll('#archiveBody tr.arc-row');
  expect(rows.length).toBe(2);
  expect(rows[0].textContent).toContain('Mau上工-6');
  expect(rows[0].textContent).toContain('63933941…8846');
  expect(rows[1].textContent).toContain('Kotonoha上工-15');
  // 列：快照时刻 / 猫·显示名·会话ID / 消息 / 调用 / 大小 / 操作
  const heads = Array.from(document.querySelectorAll('#archiveTable thead th')).map((th) => th.textContent);
  expect(heads).toEqual(['快照时刻', '猫 / 显示名 / 会话 ID', '消息', '调用', '大小', '操作']);
  expect(rows[0].children.length).toBe(6);
  // 调用列 = 该快照本回合向 LLM 的调用次数（同消息序列(调用) 头行）
  expect(rows[0].children[3].className).toContain('arc-td-calls');
  expect(rows[0].children[3].textContent).toBe('2');
  expect(rows[1].children[3].textContent).toBe('41');
  expect(rows[0].children[2].textContent).toBe('3');
  expect(document.querySelector('#archiveBody .arc-td-sid')).toBeNull();
  expect(document.getElementById('archiveMsg').textContent).toContain('共 2 份快照');
  const sel = document.getElementById('archiveViewMode');
  expect(document.getElementById('archiveRefresh').previousElementSibling).toBe(sel);
  expect(esInstances.length).toBe(1);
  expect(esInstances[0].url).toBe('/api/v1/stream?topics=archive');
  // 未选快照时，详情区是空态 + 详情头两按钮禁用
  expect(document.getElementById('archiveDetail').textContent).toContain('从左侧列表点');
  expect(document.getElementById('archiveCopyRaw').disabled).toBe(true);
  expect(document.getElementById('archiveForkRaw').disabled).toBe(true);
});

test('整行点击（非按钮）= 查看该快照；查看 / fork 按钮各自独立不冒泡', async () => {
  await boot();
  const rows = document.querySelectorAll('#archiveBody tr.arc-row');
  rows[1].dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(detailCalls().length).toBe(1);
  expect(detailCalls()[0].url).toContain(encodeURIComponent(ROW_B.file));
  expect(rows[1].classList.contains('is-active')).toBe(true);
  expect(document.getElementById('archiveDetailTitle').textContent).toContain(ROW_B.file);
  // 点「查看」按钮也只拉一次详情（stopPropagation 生效，不叠行点击）
  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(detailCalls().length).toBe(2);
  expect(rows[0].classList.contains('is-active')).toBe(true);
});

test('查看详情——切换七种查看方式纯前端重绘：不重新拉取、不发写请求', async () => {
  await boot();
  const viewBtn = clickFirstView();
  expect(viewBtn.textContent).toBe('查看');
  viewBtn.dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(calls.length).toBe(2);   // 1 次列表 + 1 次详情
  expect(detailCalls().length).toBe(1);
  const detail = document.getElementById('archiveDetail');
  const sel = document.getElementById('archiveViewMode');
  expect(Array.from(sel.options).map((o) => o.value)).toEqual(['overview', 'messages', 'simple', 'calls', 'body', 'view', 'raw']);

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

  // 消息序列(简易)——只展示输入与回复；观感对齐猫会话页「只看回复」（user 右气泡 / assistant 左气泡 + md）
  sel.value = 'simple';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('只看输入与回复');
  expect(detail.textContent).toContain('输入 1 条 · 回复 1 条');
  expect(detail.textContent).toContain('上工 Mau');
  expect(detail.textContent).toContain('好的');
  expect(detail.textContent).not.toContain('先看一下');    // 思考不展示
  expect(detail.textContent).not.toContain('看下工具');    // 只有 toolcalls 的 assistant 不展示
  expect(detail.textContent).not.toContain('hello world');  // 工具回执不展示
  expect(detail.querySelectorAll('.arc-chat-row.user').length).toBe(1);
  expect(detail.querySelectorAll('.arc-chat-row.assistant').length).toBe(1);
  expect(detail.querySelector('.arc-chat-row.user .arc-chat-bubble').textContent).toBe('上工 Mau');
  expect(detail.querySelector('.arc-chat-row.assistant .md-block')).not.toBeNull();
  expect(detail.querySelector('.arc-chat-row.assistant .chat-row')).toBeNull();

  // 消息序列(调用)——一次调用 = 一次发往上游的请求（assistant 消息 + 其后 tool 回执）；# 号 = 全快照请求序
  sel.value = 'calls';
  sel.dispatchEvent(new Event('change'));
  expect(detail.textContent).toContain('全快照 2 次请求（向 LLM 的调用）');
  expect(detail.textContent).toContain('本回合（最近一次输入起 #2）2 次（#1–#2）');
  expect(detail.textContent).toContain('本回合工具调用 2 次');
  expect(detail.textContent).toContain('更新前文：assistant +1（思考 4 字 · 文本 2 字 · 工具调用 0 个）');
  expect(detail.textContent).toContain('更新前文：assistant +1（思考 4 字 · 文本 0 字 · 工具调用 2 个） · 工具回执 +2 条');
  expect(detail.textContent).toContain('info');
  expect(detail.textContent).toContain('text-read');
  expect(detail.textContent).toContain('path=a.md');
  expect(detail.textContent).toContain('回执 25 B');
  expect(detail.textContent).toContain('hello world');
  expect(detail.querySelectorAll('.arc-call').length).toBe(2);
  expect(detail.querySelectorAll('.arc-call.is-round').length).toBe(2);
  expect(detail.querySelectorAll('details.arc-call[open]').length).toBe(2);
  expect(Array.from(detail.querySelectorAll('.arc-call-seq')).map((n) => n.textContent)).toEqual(['#1', '#2']);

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

test('详情头「还原会话(fork)」按钮 → POST /api/v1/archive/fork（与行内 fork 同实现）→ 列表刷新', async () => {
  await boot();
  expect(document.getElementById('archiveForkRaw').disabled).toBe(true);
  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  const forkBtn = document.getElementById('archiveForkRaw');
  expect(forkBtn.disabled).toBe(false);
  expect(forkBtn.textContent).toBe('还原会话(fork)');
  globalThis.prompt = () => 'fork测试';
  forkBtn.dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  const posts = calls.filter((c) => c.method === 'POST');
  expect(posts.length).toBe(1);
  expect(posts[0].url).toBe('/api/v1/archive/fork');
  expect(posts[0].body).toEqual({ file: ROW_A.file, name: 'fork测试' });
  expect(document.getElementById('archiveMsg').textContent).toContain('已 fork：999000111222');
  expect(calls.filter((c) => c.url === '/api/v1/archive/list').length).toBe(2);
});

test('SSE archive 事件——自动刷新列表（连发多次防抖合并为一次）', async () => {
  await boot();
  expect(calls.filter((c) => c.url === '/api/v1/archive/list').length).toBe(1);
  const node = {
    file: '639338860535649507_20261227_122028.json', cat: '639338860535649507', displayName: 'KkFetch上工-4',
    sessionId: '639339420285040806', savedAt: 1798345342000, createdAt: 1798345228504, messages: 5, requests: 1, tools: 84, bytes: 1258401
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
  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  expect(document.getElementById('archiveCopyRaw').disabled).toBe(false);
  document.getElementById('archiveCopyRaw').dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  expect(globalThis.__clipboardWrites.length).toBe(1);
  expect(globalThis.__clipboardWrites[0]).toBe(JSON.stringify(SNAP));
});

test('消息序列(调用)——请求编号按全快照编（#1 = 会话首请求）· 旧请求折叠 · 本回合展开带分隔线', async () => {
  const snap2 = {
    ...SNAP,
    messages: [
      { Role: 0, Content: 'sys' },
      { Role: 1, Content: '旧输入' },
      { Role: 2, Content: '旧回复1' },
      { Role: 3, Content: 'tool1', ToolCallID: 'c1', ToolName: 'info' },
      { Role: 2, Content: '旧回复2' },
      { Role: 1, Content: '新输入' },
      { Role: 2, Content: '新回复' }
    ],
    files: { ...SNAP.files, viewJsonl: '{"Timestamp":1,"RenderType":"user","Payload":"{}","MsgIndex":5,"Round":0,"t":"b"}\n' }
  };
  await boot(snap2);
  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  const sel = document.getElementById('archiveViewMode');
  sel.value = 'calls';
  sel.dispatchEvent(new Event('change'));
  const detail = document.getElementById('archiveDetail');
  expect(detail.textContent).toContain('全快照 3 次请求（向 LLM 的调用）');
  expect(detail.textContent).toContain('本回合（最近一次输入起 #6）1 次（#3）');
  expect(Array.from(detail.querySelectorAll('.arc-call-seq')).map((n) => n.textContent)).toEqual(['#1', '#2', '#3']);
  const blocks = detail.querySelectorAll('.arc-call');
  expect(blocks.length).toBe(3);
  expect(blocks[0].tagName).toBe('DETAILS');
  expect(blocks[0].hasAttribute('open')).toBe(false);
  expect(blocks[1].hasAttribute('open')).toBe(false);
  expect(blocks[2].hasAttribute('open')).toBe(true);
  expect(blocks[2].classList.contains('is-round')).toBe(true);
  expect(blocks[2].querySelector('.arc-chip-round')).not.toBeNull();
  expect(detail.textContent).toContain('本回合开始 · 最近一次输入 #6 · 本回合 1 次（#3）');
  expect(detail.textContent).toContain('新输入');
});

test('列表 roundStart<0 显示「—」· 消息序列(调用)头行给「本回合 —」而不是把全快照当本回合', async () => {
  // 后端 archiveRoundStart 返回 -1 = 该快照识别不到本回合（只有 system / 视图与 messages 不同代）
  const onlySystem = {
    ...SNAP,
    messages: [{ Role: 0, Content: 'system prompt' }],
    files: { ...SNAP.files, viewJsonl: '' }
  };
  await boot(onlySystem, [{ ...ROW_A, messages: 1, requests: 0, roundStart: -1 }]);
  const row = document.querySelector('#archiveBody tr.arc-row');
  expect(row.children[3].textContent).toBe('—');
  expect(row.children[3].title).toContain('识别不到本回合');

  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  const sel = document.getElementById('archiveViewMode');
  sel.value = 'calls';
  sel.dispatchEvent(new Event('change'));
  const detail = document.getElementById('archiveDetail');
  expect(detail.textContent).toContain('本回合 —');
  expect(detail.textContent).not.toContain('最近一次输入起 #');
  expect(detail.textContent).toContain('本快照没有向上游发出的请求');
});

test('视图块与消息不同代（Timestamp 与 CreatedAt 不同拍）→ 不采信视图索引，回落末条 user', async () => {
  // 视图块声称本回合起于 MsgIndex=1（旧输入），但其 Timestamp 与那一条的 CreatedAt 差 10 秒 →
  // 该块属另一世代；正确起点应是末条 user（idx3）
  const snap = {
    ...SNAP,
    messages: [
      { Role: 0, Content: 'sys', CreatedAt: 1000 },
      { Role: 1, Content: '旧输入', CreatedAt: 2000 },
      { Role: 2, Content: '旧回复', CreatedAt: 3000 },
      { Role: 1, Content: '新输入', CreatedAt: 60000 },
      { Role: 2, Content: '新回复', CreatedAt: 70000 }
    ],
    files: {
      ...SNAP.files,
      viewJsonl: '{"Timestamp":12000,"RenderType":"user","Payload":"{}","MsgIndex":1,"Round":0,"t":"b"}\n'
    }
  };
  await boot(snap);
  clickFirstView().dispatchEvent(new Event('click', { bubbles: true }));
  await tick();
  await tick();
  const sel = document.getElementById('archiveViewMode');
  sel.value = 'calls';
  sel.dispatchEvent(new Event('change'));
  const detail = document.getElementById('archiveDetail');
  expect(detail.textContent).toContain('本回合（最近一次输入起 #4）1 次（#2）');
  expect(detail.textContent).toContain('新输入');
});
