// tests/unit/panel-inline-edit.test.mjs —— 配置页行内编辑（2026-10-01 行内编辑轮）
// 覆盖：API 池——可编辑列格内直改、配置 ID 只读、行内「编辑」按钮撤除
//       · 未改动 / 清空 = 不改动（不发请求，清空回落原值）· 改动提交整行载荷（掩码列未改动送空串）
//       · 新猫默认模板·默认前文 List——条目行内可改 + 路径校验 + 拖拽柄独占 draggable
// A299：QQ Bot 池随 QQ 域整段撤除——相关用例同步移除
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test, beforeAll } from 'vitest';
import { installDom, installMockEventSource, installMockFetch } from './mock-env.js';

// 加载无导出脚本到全局（vm.runInThisContext——var/function 声明挂 globalThis）
async function runGlobalScript(url) {
  const code = await readFile(url, 'utf-8');
  vm.runInThisContext(code, { filename: url.toString() });
}

// 一拍——等 mock fetch 的 promise 链走完
function tick() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

const API_ROW = {
  apiConfigId: '11111111-1111-1111-1111-111111111111',
  displayName: '主端点',
  apiType: 'deepseek',
  endpoint: 'https://a.example/v1',
  defaultModel: 'deepseek-v4-flash',
  isDefault: true,
  apiKey: 'sk-ab****yz',
  hasKey: true
};

let calls = [];

// 抓取 fetch——记录 url + body；回执固定 ok
function captureFetch() {
  calls = [];
  globalThis.fetch = async (url, opt) => {
    let body = null;
    if (opt && opt.body) { body = JSON.parse(opt.body); }
    calls.push({ url: url, body: body });
    return { json: async () => ({ ok: true }) };
  };
}

// 按端点过滤调用记录（提交成功后列表会重载，calls 里会混入列表请求）
function callsTo(url) {
  return calls.filter((c) => c.url === url);
}

beforeAll(async () => {
  const html = await readFile(new URL('../../index.html', import.meta.url), 'utf-8');
  installDom(html);
  installMockEventSource();
  installMockFetch();
  await runGlobalScript(new URL('../../js/ui-common.js', import.meta.url));
  await runGlobalScript(new URL('../../js/app.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-apis.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-catcfg.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-packs.js', import.meta.url));
  await tick();   // 首屏加载（loadApis / loadTpl）落地
});

test('编辑模式机件已撤——取消编辑按钮与行内编辑函数都不存在', () => {
  expect(document.getElementById('apiCancelEdit')).toBeNull();
  expect(typeof window.startApiEdit).toBe('undefined');
  expect(typeof window.cancelApiEdit).toBe('undefined');
});

test('API 池——可编辑列是输入框、配置 ID 是纯文本、行内无「编辑」按钮（类型 / 模型已撤）', () => {
  window.renderApis([API_ROW]);
  const tr = document.querySelector('#apisTable tbody tr');
  expect(tr.children.length).toBe(7);
  expect(tr.children[0].querySelector('input').value).toBe('主端点');
  expect(tr.children[1].querySelector('input')).toBeNull();
  expect(tr.children[1].textContent).toBe(API_ROW.apiConfigId);
  expect(tr.children[2].querySelector('input').value).toBe('https://a.example/v1');
  // 输出上限列——未设置（0）时输入框为空
  expect(tr.children[3].querySelector('input').value).toBe('');
  expect(tr.children[4].querySelector('input').value).toBe('sk-ab****yz');
  // 最右测试列——未测态是单个「测试」按钮（行内零报告内容，结果全走弹窗）
  expect(tr.children[6].querySelector('input')).toBeNull();
  expect(tr.children[6].querySelector('button').textContent).toBe('测试');
  const labels = [];
  for (const b of tr.querySelectorAll('button')) { labels.push(b.textContent); }
  expect(labels.indexOf('编辑')).toBe(-1);
  expect(labels.indexOf('删除')).toBeGreaterThanOrEqual(0);
  // 默认/备用列已移至「运行模式」区——API 池行内不应出现默认 / 备用按钮
  expect(labels.indexOf('设为默认')).toBe(-1);
  expect(labels.indexOf('设为备用')).toBe(-1);
});

const MODE_ROW = {
  modeId: '22222222-2222-2222-2222-222222222222',
  endpointName: '主端点',
  model: 'high',
  thinking: 'max',
  mountLevel: 0,
  label: '主端点：high：max',
  isDefault: true,
  isBackup: false
};

test('运行模式——默认/备用列：默认行紫星 + 已是默认；非默认行灰星 + 设为默认 + 取消备用', () => {
  window.renderModes([MODE_ROW]);
  const tr = document.querySelector('#modesTable tbody tr');
  expect(tr.children.length).toBe(10);
  const tdOn = tr.children[0];
  expect(tdOn.querySelector('span').className).toBe('api-star-on');
  expect(tdOn.querySelector('span').textContent).toBe('★');
  expect(tdOn.textContent).toContain('已是默认');
  expect(tdOn.querySelector('button')).toBeNull();
  expect(tr.children[1].querySelector('select').value).toBe('主端点');
  expect(tr.children[2].querySelector('input').value).toBe('high');
  expect(tr.children[3].querySelector('select').value).toBe('max');
  expect(tr.children[4].querySelector('select').value).toBe('');
  expect(tr.children[5].querySelector('select').value).toBe('full');
  expect(tr.children[6].querySelector('select').value).toBe('0');
  expect(tr.children[7].querySelector('select').value).toBe('');
  expect(tr.children[8].textContent).toBe('主端点：high：max');

  window.renderModes([Object.assign({}, MODE_ROW, { isDefault: false, isBackup: true })]);
  const tdOff = document.querySelector('#modesTable tbody tr').children[0];
  expect(tdOff.querySelector('span').className).toBe('api-star-off');
  const btns = [];
  for (const b of tdOff.querySelectorAll('button')) { btns.push(b.textContent); }
  expect(btns).toEqual(['设为默认', '取消备用']);
  expect(tdOff.textContent).not.toContain('已是默认');
});

test('运行模式——行内编辑提交整行载荷 + 设为默认 / 设备用 / 添加', async () => {
  captureFetch();
  window.renderModes([MODE_ROW]);
  const tr = document.querySelector('#modesTable tbody tr');
  const modelInput = tr.children[2].querySelector('input');
  modelInput.value = 'low-model';
  modelInput.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-modes/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body).toEqual({
    modeId: MODE_ROW.modeId,
    endpointName: '主端点',
    model: 'low-model',
    thinking: 'max',
    mountLevel: 0,
    baseMountId: '',
    projectMount: 'full',
    toolPack: ''
  });

  // 设为默认（非默认行首按钮）
  captureFetch();
  window.renderModes([Object.assign({}, MODE_ROW, { isDefault: false })]);
  const rowBtn = document.querySelector('#modesTable tbody tr').children[0].querySelector('button');
  rowBtn.onclick();
  await tick();
  expect(callsTo('/api/v1/llm-modes/default').length).toBe(1);

  // 设为备用
  captureFetch();
  window.renderModes([Object.assign({}, MODE_ROW, { isDefault: false })]);
  const rowBtns = document.querySelectorAll('#modesTable tbody tr')[0].children[0].querySelectorAll('button');
  rowBtns[1].onclick();
  await tick();
  expect(callsTo('/api/v1/llm-modes/backup').length).toBe(1);
  expect(callsTo('/api/v1/llm-modes/backup')[0].body).toEqual({ modeId: MODE_ROW.modeId });

  // 添加模式
  captureFetch();
  document.getElementById('modeNewEndpoint').value = '主端点';
  document.getElementById('modeNewModel').value = 'mid';
  document.getElementById('modeNewThinking').value = 'low';
  document.getElementById('modeAddBtn').onclick();
  await tick();
  const adds = callsTo('/api/v1/llm-modes');
  expect(adds.length).toBeGreaterThanOrEqual(1);
  expect(adds[0].body).toEqual({ endpointName: '主端点', model: 'mid', thinking: 'low', mountLevel: 0, baseMountId: '', projectMount: 'full', toolPack: '' });
});

test('运行模式——端点别名是下拉（选项=池端点）+ 挂载档位改动提交 mountLevel', async () => {
  captureFetch();
  window.renderApis([API_ROW]);
  window.renderModes([MODE_ROW]);
  const tr = document.querySelector('#modesTable tbody tr');
  const endSel = tr.children[1].querySelector('select');
  expect(endSel).not.toBeNull();
  expect(Array.from(endSel.options).map((o) => o.value)).toEqual(['主端点']);
  // 添加表单端点下拉：首项空（不选——复制默认模式）
  const newEndSel = document.getElementById('modeNewEndpoint');
  expect(Array.from(newEndSel.options).map((o) => o.value)).toEqual(['', '主端点']);
  expect(newEndSel.options[0].textContent).toContain('复制默认模式');
  newEndSel.value = '';
  const mountSel = tr.children[6].querySelector('select');
  expect(mountSel).not.toBeNull();
  expect(mountSel.value).toBe('0');
  // L3挂载四档新名（0 无：不携带 / 1 普通：仅readme / 2 专家：L3主目录 / 3 精通：L3全目录+skill）
  expect(Array.from(mountSel.options).map((o) => o.textContent)).toEqual(['无：不携带', '普通：仅readme', '专家：L3主目录', '精通：L3全目录+skill']);
  mountSel.value = '2';
  mountSel.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-modes/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.mountLevel).toBe(2);
});

test('运行模式——基础挂载列（前文方案下拉）+ 改动提交 baseMountId', async () => {
  captureFetch();
  window.injectProfiles = [
    { id: 'mau-default', name: 'Mau默认', builtin: true },
    { id: 'p-2', name: '写作方案' }
  ];
  window.renderModes([Object.assign({}, MODE_ROW, { baseMountId: 'mau-default' })]);
  const tr = document.querySelector('#modesTable tbody tr');
  const baseSel = tr.children[4].querySelector('select');
  expect(baseSel).not.toBeNull();
  expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['', 'mau-default', 'p-2']);
  expect(Array.from(baseSel.options).map((o) => o.textContent)).toEqual(['（未设——用猫自身前文）', 'Mau默认', '写作方案']);
  expect(baseSel.value).toBe('mau-default');
  baseSel.value = 'p-2';
  baseSel.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-modes/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.baseMountId).toBe('p-2');
  expect(edits[0].body.mountLevel).toBe(0);
  window.injectProfiles = [];
  window.renderModes([MODE_ROW]);
});

test('配置页新建 / 删除前文方案 → 运行模式表「基础挂载」下拉即时更新（不整页刷新）', async () => {
  // 方案池（服务端状态的可变副本——POST 新建 / delete 后按新池返回）
  let items = [{ id: 'mau-default', name: 'Mau默认', builtin: true }];
  globalThis.fetch = async (url, opt) => {
    if (url === '/api/v1/inject-profiles' && opt && opt.method === 'POST') {
      const body = JSON.parse(opt.body);
      const id = 'p-new';
      items = items.concat([{ id: id, name: body.name, packs: [], injectList: [], injectDisabled: [] }]);
      return { json: async () => ({ ok: true, id: id }) };
    }
    if (url === '/api/v1/inject-profiles/delete' && opt && opt.method === 'POST') {
      const body = JSON.parse(opt.body);
      items = items.filter((p) => p.id !== body.id);
      return { json: async () => ({ ok: true }) };
    }
    if (url === '/api/v1/inject-profiles') {
      return { json: async () => ({ ok: true, items: items.slice() }) };
    }
    return { json: async () => ({ ok: true }) };
  };

  // 首屏态：运行模式表一行（基础挂载 = mau-default）；方案池只含 Mau默认
  await window.loadInjectProfiles();
  window.renderModes([Object.assign({}, MODE_ROW, { baseMountId: 'mau-default' })]);
  let baseSel = document.querySelector('#modesTable tbody tr').children[4].querySelector('select');
  expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['', 'mau-default']);

  // 新建前文方案（prompt 给名 → POST ok → loadTplProfiles 同步方案池 → 下拉即时含新方案）
  const origPrompt = globalThis.prompt;
  globalThis.prompt = () => '轻量';
  document.getElementById('tplProfileNew').onclick();
  await tick();
  globalThis.prompt = origPrompt;
  baseSel = document.querySelector('#modesTable tbody tr').children[4].querySelector('select');
  expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['', 'mau-default', 'p-new']);
  expect(Array.from(baseSel.options).map((o) => o.textContent)).toContain('轻量');
  // 添加表单的基础挂载下拉同步
  expect(Array.from(document.getElementById('modeNewBaseMount').options).map((o) => o.value)).toEqual(['', 'mau-default', 'p-new']);

  // 删除前文方案 → 下拉即时消失
  const origConfirm = globalThis.confirm;
  globalThis.confirm = () => true;
  document.getElementById('tplProfileDel').onclick();
  await tick();
  globalThis.confirm = origConfirm;
  baseSel = document.querySelector('#modesTable tbody tr').children[4].querySelector('select');
  expect(Array.from(baseSel.options).map((o) => o.value)).toEqual(['', 'mau-default']);

  // 复原全局态（避免污染后续用例）
  window.injectProfiles = [];
  window.renderModes([MODE_ROW]);
});

test('运行模式——端点有测试绑定模型时模型列是下拉（快速选）；无绑定回落文本输入', () => {
  // API 池带绑定模型 → 模式行模型列 = 下拉（选项 = 绑定模型）
  window.renderApis([Object.assign({}, API_ROW, { models: ['m-a', 'm-b'] })]);
  window.renderModes([Object.assign({}, MODE_ROW, { model: 'm-a' })]);
  let tr = document.querySelector('#modesTable tbody tr');
  let sel = tr.children[2].querySelector('select');
  expect(sel).not.toBeNull();
  expect(Array.from(sel.options).map((o) => o.value)).toEqual(['m-a', 'm-b']);
  expect(sel.value).toBe('m-a');
  // 无绑定（空清单）→ 回落文本输入
  window.renderApis([Object.assign({}, API_ROW, { models: [] })]);
  tr = document.querySelector('#modesTable tbody tr');
  expect(tr.children[2].querySelector('select')).toBeNull();
  expect(tr.children[2].querySelector('input').value).toBe('m-a');
  // 复原（避免影响后续用例的 API 池列表）
  window.renderApis([API_ROW]);
});

test('API 池——空名新建 placeholder = 灰字默认名称（占用时递增）', () => {
  window.renderApis([]);
  expect(document.getElementById('apiNewName').placeholder).toBe('默认端点');
  window.renderApis([{ apiConfigId: 'x', displayName: '默认端点', endpoint: 'https://x.example/v1', apiKey: '', hasKey: false }]);
  expect(document.getElementById('apiNewName').placeholder).toBe('默认端点(1)');
  window.renderApis([API_ROW]);
});

test('API 池——未改动 / 清空都不发请求（清空回落原值）；改动提交整行（类型 / 模型不送）', async () => {
  captureFetch();
  window.renderApis([API_ROW]);
  const tr = document.querySelector('#apisTable tbody tr');
  const nameInput = tr.children[0].querySelector('input');
  const keyInput = tr.children[4].querySelector('input');

  nameInput.dispatchEvent(new Event('change'));
  await tick();
  expect(callsTo('/api/v1/llm-apis/edit').length).toBe(0);

  nameInput.value = '   ';
  nameInput.dispatchEvent(new Event('change'));
  expect(nameInput.value).toBe('主端点');
  await tick();
  expect(callsTo('/api/v1/llm-apis/edit').length).toBe(0);

  keyInput.value = '';
  keyInput.dispatchEvent(new Event('change'));
  expect(keyInput.value).toBe('sk-ab****yz');
  await tick();
  expect(callsTo('/api/v1/llm-apis/edit').length).toBe(0);

  nameInput.value = '备用端点';
  nameInput.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-apis/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body).toEqual({
    apiConfigId: API_ROW.apiConfigId,
    displayName: '备用端点',
    endpoint: 'https://a.example/v1',
    maxOutputToken: '',
    apiKey: ''
  });
});

test('API 池——Key 列真改动才送新值', async () => {
  captureFetch();
  window.renderApis([API_ROW]);
  const tr = document.querySelector('#apisTable tbody tr');
  const keyInput = tr.children[4].querySelector('input');
  keyInput.value = 'sk-brand-new-key';
  keyInput.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-apis/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.apiKey).toBe('sk-brand-new-key');
});

test('API 池——输出上限列：改值提交 maxOutputToken；清空 = 取消（提交空串，回落全局）', async () => {
  captureFetch();
  window.renderApis([Object.assign({}, API_ROW, { maxOutputToken: 4096 })]);
  const tr = document.querySelector('#apisTable tbody tr');
  const outInput = tr.children[3].querySelector('input');
  expect(outInput.value).toBe('4096');
  outInput.value = '8192';
  outInput.dispatchEvent(new Event('change'));
  await tick();
  let edits = callsTo('/api/v1/llm-apis/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.maxOutputToken).toBe('8192');
  // 清空 → 仍提交（取消端点级上限）；清空不回落原值
  window.renderApis([Object.assign({}, API_ROW, { maxOutputToken: 4096 })]);
  const tr2 = document.querySelector('#apisTable tbody tr');
  const outInput2 = tr2.children[3].querySelector('input');
  outInput2.value = '';
  outInput2.dispatchEvent(new Event('change'));
  await tick();
  edits = callsTo('/api/v1/llm-apis/edit');
  expect(edits.length).toBe(2);
  expect(edits[1].body.maxOutputToken).toBe('');
});

test('新猫默认模板·默认前文——条目行内可改；未改动 / 清空 / 非法路径都不改列表', () => {
  window.tplInjectList = ['ccbp:L1/Tree.md', 'ccbp:L1/Wisdom.md'];
  window.renderTplInject();
  const rows = document.querySelectorAll('#tplInject > div');
  expect(rows.length).toBe(2);
  // 拖拽柄独占 draggable（行级 draggable 会吃掉输入框内拖选）
  expect(rows[0].getAttribute('draggable')).toBeNull();
  expect(rows[0].querySelector('span').getAttribute('draggable')).toBe('true');

  // 行首是启用勾（2026-11-13 增），文本输入走 .input-mini
  expect(rows[0].querySelector('input.tpl-inject-cb')).not.toBeNull();
  const inp = rows[0].querySelector('input.input-mini');
  expect(inp.value).toBe('ccbp:L1/Tree.md');

  inp.dispatchEvent(new Event('change'));
  expect(window.tplInjectList[0]).toBe('ccbp:L1/Tree.md');

  inp.value = '';
  inp.dispatchEvent(new Event('change'));
  expect(inp.value).toBe('ccbp:L1/Tree.md');
  expect(window.tplInjectList[0]).toBe('ccbp:L1/Tree.md');

  inp.value = '不是完整路径';
  inp.dispatchEvent(new Event('change'));
  expect(inp.value).toBe('ccbp:L1/Tree.md');
  expect(window.tplInjectList[0]).toBe('ccbp:L1/Tree.md');
  expect(document.getElementById('tplMsg').textContent).toContain('路径拒绝');

  inp.value = 'ccbp:L2/Job/CSharp';
  inp.dispatchEvent(new Event('change'));
  expect(window.tplInjectList[0]).toBe('ccbp:L2/Job/CSharp');
  expect(window.tplInjectList.length).toBe(2);
  const again = document.querySelectorAll('#tplInject > div')[0].querySelector('input.input-mini');
  expect(again.value).toBe('ccbp:L2/Job/CSharp');
});

test('新猫默认模板·默认前文——移除按钮仍生效', () => {
  window.tplInjectList = ['ccbp:L1/Tree.md', 'ccbp:L1/Wisdom.md'];
  window.renderTplInject();
  const rm = document.querySelectorAll('#tplInject > div')[0].querySelector('button');
  rm.click();
  expect(window.tplInjectList).toEqual(['ccbp:L1/Wisdom.md']);
  expect(document.querySelectorAll('#tplInject > div').length).toBe(1);
});

test('运行模式——项目挂载列（无 / readme / project / L2Job / 完整）+ 改动提交 projectMount', async () => {
  captureFetch();
  window.renderModes([MODE_ROW]);
  const tr = document.querySelector('#modesTable tbody tr');
  const pmSel = tr.children[5].querySelector('select');
  expect(pmSel).not.toBeNull();
  expect(Array.from(pmSel.options).map((o) => o.value)).toEqual(['none', 'readme', 'project', 'l2job', 'full']);
  expect(pmSel.value).toBe('full');
  pmSel.value = 'l2job';
  pmSel.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-modes/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.projectMount).toBe('l2job');
  expect(edits[0].body.mountLevel).toBe(0);

  // 回读：模式带 projectMount 时选中该档
  window.renderModes([Object.assign({}, MODE_ROW, { projectMount: 'none' })]);
  const pmSel2 = document.querySelector('#modesTable tbody tr').children[5].querySelector('select');
  expect(pmSel2.value).toBe('none');
  // 复原
  window.renderModes([MODE_ROW]);
});

test('运行模式——工具包列（跟随本猫 / Mau CLI / 厂商包）+ 改动提交 toolPack', async () => {
  captureFetch();
  window.lastToolPacks = [{ id: '', name: '跟随本猫' }, { id: 'mau', name: 'Mau CLI' }, { id: 'dsh', name: 'deepseek-harness' }];
  window.renderModes([MODE_ROW]);
  const tr = document.querySelector('#modesTable tbody tr');
  const tpSel = tr.children[7].querySelector('select');
  expect(tpSel).not.toBeNull();
  expect(Array.from(tpSel.options).map((o) => o.value)).toEqual(['', 'mau', 'dsh']);
  expect(Array.from(tpSel.options).map((o) => o.textContent)).toEqual(['跟随本猫', 'Mau CLI', 'deepseek-harness']);
  expect(tpSel.value).toBe('');
  tpSel.value = 'dsh';
  tpSel.dispatchEvent(new Event('change'));
  await tick();
  const edits = callsTo('/api/v1/llm-modes/edit');
  expect(edits.length).toBe(1);
  expect(edits[0].body.toolPack).toBe('dsh');
  expect(edits[0].body.mountLevel).toBe(0);
  window.renderModes([Object.assign({}, MODE_ROW, { toolPack: 'dsh' })]);
  const tpSel2 = document.querySelector('#modesTable tbody tr').children[7].querySelector('select');
  expect(tpSel2.value).toBe('dsh');
  window.lastToolPacks = [];
  window.renderModes([MODE_ROW]);
});
