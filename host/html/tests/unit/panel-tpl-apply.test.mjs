// tests/unit/panel-tpl-apply.test.mjs —— 新猫默认模板（四区块 + 改动即存 + 跟随默认）（2026-10-01；2026-10-08 增受控根；2026-11-13 左栏重排 / 自动保存 / 前文启用勾）
// 覆盖：区块结构（左栏自上而下 默认受控根 / 默认加载包和前文 / 默认人设；右列 默认工具）· 自动保存提示条在区标题下、区块上（「保存并应用」按钮已退役）· 底部横条=刷新+回执 · 子类可收起
//       · 区块级全选勾选框（默认受控根 / 默认加载包）：全选 / 全不选 / 半选态 / 不触发折叠
//       · 默认前文每条启用勾（取消勾选进 defaultInjectDisabled，路径不丢）· 自动保存载荷含 defaultInjectDisabled
//       · 跟随默认开关 POST 载荷（cat + 单个开关字段）
//       · 模板面特权组整组隐藏（每猫面保持可见不可配）
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test, beforeAll } from 'vitest';
import { installDom, installMockEventSource, installMockFetch } from './mock-env.js';

// 加载无导出脚本到全局（vm.runInThisContext——var/function 声明挂 globalThis）
async function runGlobalScript(url) {
  const code = await readFile(url, 'utf-8');
  vm.runInThisContext(code, { filename: url.toString() });
}

function tick() {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

let calls = [];

beforeAll(async () => {
  const html = await readFile(new URL('../../index.html', import.meta.url), 'utf-8');
  installDom(html);
  installMockEventSource();
  installMockFetch();
  // 样式入 DOM——收起态隐藏判据走真实级联（生产由 <link> 加载，测试环境需显式注入）
  const css = await readFile(new URL('../../css/style.css', import.meta.url), 'utf-8');
  const styleEl = document.createElement('style');
  styleEl.textContent = css;
  document.head.appendChild(styleEl);
  await runGlobalScript(new URL('../../js/ui-common.js', import.meta.url));
  await runGlobalScript(new URL('../../js/app.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-apis.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-catcfg.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel-packs.js', import.meta.url));
  await tick();
});

test('新猫模板——左栏自上而下 受控根 / 加载包和前文 / 人设；右列工具；保存横条在网格之外', () => {
  const cols = document.querySelector('.tpl-cols');
  expect(cols).not.toBeNull();
  const subs = [];
  for (const el of cols.children) {
    if (el.classList.contains('cfg-sec')) { subs.push(el); }
  }
  expect(subs.length).toBe(4);
  const titles = [];
  const keys = [];
  for (const s of subs) {
    titles.push(s.querySelector('.cfg-sec-title').textContent.trim());
    keys.push(s.getAttribute('data-cfg'));
  }
  expect(titles).toEqual(['默认受控根', '默认加载包和前文', '默认人设', '默认工具']);
  expect(keys).toEqual(['tpl-roots', 'tpl-packs', 'tpl-persona', 'tpl-tools']);

  // 基础角色段并入默认人设（原 .tpl-base 容器退役）
  expect(subs[2].contains(document.getElementById('tplBaseRole'))).toBe(true);
  expect(subs[2].contains(document.getElementById('tplPersona'))).toBe(true);
  expect(document.querySelector('.tpl-base')).toBeNull();

  // 区块内容归属
  expect(subs[0].contains(document.getElementById('tplRoots'))).toBe(true);
  expect(subs[1].contains(document.getElementById('tplPacks'))).toBe(true);
  expect(subs[1].contains(document.getElementById('tplInject'))).toBe(true);
  expect(subs[3].contains(document.getElementById('tplTools'))).toBe(true);

  // 自动保存提示条——区标题之下、网格之上；「保存并应用」按钮已退役（2026-11-13 改动即存）
  const autoBar = document.querySelector('.tpl-autosave');
  expect(autoBar).not.toBeNull();
  expect(cols.contains(autoBar)).toBe(false);
  expect(document.getElementById('tplSave')).toBeNull();
  expect(document.querySelector('.tpl-applybar')).toBeNull();
  const sec = document.querySelector('.cfg-sec[data-cfg="tpl"]');
  const kids = Array.prototype.slice.call(sec.children);
  expect(kids.indexOf(autoBar)).toBeLessThan(kids.indexOf(cols));

  // 底部横条——只留刷新 + 回执，且在三列之外
  const bar = document.querySelector('.tpl-savebar');
  expect(bar).not.toBeNull();
  expect(cols.contains(bar)).toBe(false);
  expect(bar.contains(document.getElementById('tplRefresh'))).toBe(true);
  expect(bar.contains(document.getElementById('tplMsg'))).toBe(true);
});

test('模板面——特权组整组隐藏（组头与工具项都不出）；每猫面保持可见不可配', () => {
  const allTools = [
    { name: 'text-read', group: 'TextCat' },
    { name: 'config-get', group: 'ConfigCat', privileged: true },
    { name: 'majordomo-cmd', group: 'MajordomoCat', privileged: true }
  ];
  const box = document.getElementById('tplTools');

  // 模板面（hide）——特权组连组头一起不出，普通组照常
  window.renderGroupedChecks('tplTools', allTools, {}, 'hide');
  expect(box.textContent).toContain('text-read');
  expect(box.textContent).not.toContain('ConfigCat');
  expect(box.textContent).not.toContain('config-get');
  expect(box.textContent).not.toContain('majordomo-cmd');

  // 每猫面（off）——特权项可见不可配，保留说明性标记
  window.renderGroupedChecks('tplTools', allTools, {}, 'off');
  expect(box.textContent).toContain('ConfigCat');
  expect(box.textContent).toContain('config-get · 特权面');
});

test('新猫模板——网格版式契约（左列三行依次为 受控根 / 加载包和前文 / 人设 1fr；右列工具 2fr 跨三行）', async () => {
  // jsdom 不解析 grid 版式——判据落在样式文件契约（生产由 <link> 加载同一份）
  const css = await readFile(new URL('../../css/style.css', import.meta.url), 'utf-8');
  expect(css).toContain('grid-template-columns: minmax(0, 1fr) minmax(0, 2fr)');
  expect(css).toContain('.tpl-cols > [data-cfg="tpl-roots"] { grid-column: 1; grid-row: 1; }');
  expect(css).toContain('.tpl-cols > [data-cfg="tpl-packs"] { grid-column: 1; grid-row: 2; }');
  expect(css).toContain('.tpl-cols > [data-cfg="tpl-persona"] { grid-column: 1; grid-row: 3; }');
  expect(css).toContain('.tpl-cols > [data-cfg="tpl-tools"] { grid-column: 2; grid-row: 1 / span 3; }');
});

test('区块级全选——默认受控根 / 默认加载包：全选 / 全不选 / 半选态，且不触发折叠', () => {
  // 默认受控根——workspace 系统根 disabled，不参与全选计数
  window.renderRootChecks('tplRoots', [
    { id: 'workspace', path: 'D:\\ws', writable: true, fixedRoot: true },
    { id: 'ccbp', path: 'D:\\ccbp', writable: true },
    { id: 'mau', path: 'D:\\mau', writable: true }
  ], ['ccbp'], '');
  const rootsAll = document.getElementById('tplRootsAll');
  expect(rootsAll).not.toBeNull();
  expect(rootsAll.checked).toBe(false);
  expect(rootsAll.indeterminate).toBe(true);        // 2 个可选项勾了 1 个 → 半选

  rootsAll.click();                                  // 全选
  expect(rootsAll.checked).toBe(true);
  expect(rootsAll.indeterminate).toBe(false);
  expect(window.collectRootChecks('tplRoots')).toEqual(['workspace', 'ccbp', 'mau']);

  rootsAll.click();                                  // 全不选
  expect(rootsAll.checked).toBe(false);
  expect(window.collectRootChecks('tplRoots')).toEqual(['workspace']);

  // 单条目变化回写组头
  const rootCbs = Array.from(document.querySelectorAll('#tplRoots input.root-cb')).filter((c) => !c.disabled);
  rootCbs[0].click();
  expect(rootsAll.indeterminate).toBe(true);

  // 折叠守卫——勾选框点击不切换所属区 collapsed
  const sec = document.querySelector('.cfg-sec[data-cfg="tpl-roots"]');
  const before = sec.classList.contains('collapsed');
  rootsAll.click();
  expect(sec.classList.contains('collapsed')).toBe(before);

  // 默认加载包——池空 → 组头禁用；有项 → 全选即全挂载
  const packsAll = document.getElementById('tplPacksAll');
  window.renderTplPacks([], []);
  expect(packsAll.disabled).toBe(true);
  window.renderTplPacks([{ key: 'overwork', desc: '收工加载包' }], []);
  expect(packsAll.disabled).toBe(false);
  expect(packsAll.checked).toBe(false);
  packsAll.click();
  expect(window.collectTplPacks()).toEqual(['overwork']);
  expect(packsAll.checked).toBe(true);
});

test('三大类各自可收起——复用配置区大项机制（类 + 箭头 + 正文隐藏）', () => {
  const view = document.defaultView;
  // 父级展开——子类在可见态下验证（jsdom 对非渲染子树一律回初值，不解析作者样式）
  const parent = document.querySelector('.cfg-sec[data-cfg="tpl"]');
  if (parent.classList.contains('collapsed')) { parent.querySelector('.cfg-sec-head').click(); }
  expect(parent.classList.contains('collapsed')).toBe(false);
  const sub = document.querySelector('.tpl-cols > [data-cfg="tpl-persona"]');
  const head = sub.querySelector('.cfg-sec-head');
  const mark = sub.querySelector('.cfg-sec-mark');
  const textarea = sub.querySelector('textarea');
  const label = sub.querySelector('label');
  expect(sub.classList.contains('collapsed')).toBe(false);
  expect(view.getComputedStyle(textarea).display).not.toBe('none');
  head.click();
  expect(sub.classList.contains('collapsed')).toBe(true);
  expect(mark.textContent).toBe('▸');
  expect({ label: view.getComputedStyle(label).display, textarea: view.getComputedStyle(textarea).display })
    .toEqual({ label: 'none', textarea: 'none' });
  head.click();
  expect(sub.classList.contains('collapsed')).toBe(false);
  expect(mark.textContent).toBe('▾');
  expect(view.getComputedStyle(textarea).display).not.toBe('none');
});

test('默认前文——每条带启用勾：取消勾选进 defaultInjectDisabled，路径留在池里可再勾回', () => {
  window.tplInjectList = ['ccbp:L1/Tree.md', 'ccbp:L2/Job/CSharp'];
  window.tplInjectDisabled = [];
  window.renderTplInject();
  let cbs = document.querySelectorAll('#tplInject input.tpl-inject-cb');
  expect(cbs.length).toBe(2);
  expect(cbs[0].checked).toBe(true);
  expect(cbs[1].checked).toBe(true);

  // 取消勾选第二条——路径不丢，进停用清单
  cbs[1].click();
  expect(window.tplInjectList.length).toBe(2);
  expect(window.tplInjectDisabled).toEqual(['ccbp:L2/Job/CSharp']);
  cbs = document.querySelectorAll('#tplInject input.tpl-inject-cb');
  expect(cbs[0].checked).toBe(true);
  expect(cbs[1].checked).toBe(false);

  // 再勾回——停用清单清空
  cbs[1].click();
  expect(window.tplInjectDisabled).toEqual([]);
});

test('自动保存——改动 600ms 后 POST，载荷含 defaultInjectDisabled（无「保存并应用」按钮）', async () => {
  let captured = null;
  globalThis.fetch = async (url, opt) => {
    if (url === '/api/v1/cat-default' && opt && opt.body) { captured = JSON.parse(opt.body); }
    return { json: async () => ({ ok: true }) };
  };
  window.tplInjectList = ['ccbp:L1/Tree.md'];
  window.tplInjectDisabled = ['ccbp:L1/Tree.md'];
  window.renderGroupedChecks('tplTools', ['text-read'], { 'text-read': true }, 'off');
  window.renderTplPacks([{ key: 'overwork', desc: '收工加载包' }], []);
  window.renderRootChecks('tplRoots', [{ id: 'workspace', path: 'D:\\ws', writable: true, fixedRoot: true }], ['workspace'], '');
  window.tplScheduleSave();
  await new Promise((resolve) => setTimeout(resolve, 800));
  expect(captured).not.toBeNull();
  expect(captured.defaultInjectList).toEqual(['ccbp:L1/Tree.md']);
  expect(captured.defaultInjectDisabled).toEqual(['ccbp:L1/Tree.md']);
  expect(document.getElementById('tplMsg').textContent).toContain('已保存');
});

test('全跟随开关——POST cat-config 一次带三字段（点亮即拉模板现值由后端处理）', async () => {
  const sent = [];
  globalThis.fetch = async (url, opt) => {
    sent.push({ url: url, body: opt && opt.body ? JSON.parse(opt.body) : null });
    return { json: async () => ({ ok: true }) };
  };
  window.toggleAllFollow('cat-a', true);
  await tick();
  expect(sent.length).toBe(1);
  expect(sent[0].url).toBe('/api/v1/cat-config');
  expect(sent[0].body).toEqual({ cat: 'cat-a', followDefaultTools: true, followDefaultInject: true, followDefaultRoots: true });

  sent.length = 0;
  window.toggleAllFollow('cat-b', false);
  await tick();
  expect(sent[0].body).toEqual({ cat: 'cat-b', followDefaultTools: false, followDefaultInject: false, followDefaultRoots: false });
});
