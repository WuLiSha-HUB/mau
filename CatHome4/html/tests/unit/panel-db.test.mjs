// tests/unit/panel-db.test.mjs —— 数据库（Smriti）浏览面（A499）
// 覆盖：删库（确认串一致才发请求 / 不一致不发 / 取消不发）· 查询形态（order 参数进 URL）· score 显示
// 基座：与 panel-dblibs.test.mjs 同构（index.html DOM + 单脚本加载）
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test, beforeAll } from 'vitest';
import { installDom, installMockEventSource, installMockFetch } from './mock-env.js';

// 加载无导出脚本到全局（vm.runInThisContext——var/function 声明挂 globalThis）
async function runGlobalScript(url) {
  const code = await readFile(url, 'utf-8');
  vm.runInThisContext(code, { filename: url.toString() });
}

beforeAll(async () => {
  const html = await readFile(new URL('../../index.html', import.meta.url), 'utf-8');
  installDom(html);
  installMockEventSource();
  installMockFetch();
  await runGlobalScript(new URL('../../js/panel-db.js', import.meta.url));
});

/** 选中指定库（下拉 option 注入 + value 设定） */
function selectLib(lib) {
  const sel = document.getElementById('dbLibSelect');
  sel.innerHTML = '<option value="' + lib + '">' + lib + '</option>';
  sel.value = lib;
}

test('删库——确认串一致 → POST /api/v1/db/libs/delete 带 id + confirm', async () => {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return { json: async () => ({ ok: true, data: { libs: [] } }) };
  };
  selectLib('a502-test');
  window.prompt = () => 'a502-test';
  window.deleteDbLib();
  await new Promise((resolve) => setTimeout(resolve, 0));
  const del = calls.find((c) => c.url === '/api/v1/db/libs/delete');
  expect(del).toBeTruthy();
  expect(JSON.parse(del.init.body)).toEqual({ id: 'a502-test', confirm: 'a502-test' });
  // 删库成功后刷新库清单（loadDbLibs 回执覆盖 dbInfo——断言刷新请求已发）
  expect(calls.some((c) => c.url === '/api/v1/db/libs')).toBe(true);
});

test('删库——确认串不一致 → 不发请求 + 提示未删除', async () => {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return { json: async () => ({ ok: true }) };
  };
  selectLib('a502-test');
  window.prompt = () => 'wrong-name';
  window.deleteDbLib();
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(calls.length).toBe(0);
  expect(document.getElementById('dbInfo').textContent).toContain('确认串与库名不一致');
});

test('删库——取消确认 → 不发请求', async () => {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return { json: async () => ({ ok: true }) };
  };
  selectLib('a502-test');
  window.prompt = () => null;
  window.deleteDbLib();
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(calls.length).toBe(0);
});

test('删库——未选库 → 不发请求 + 提示', async () => {
  const calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return { json: async () => ({ ok: true }) };
  };
  const sel = document.getElementById('dbLibSelect');
  sel.innerHTML = '<option value=""></option>';
  sel.value = '';
  window.deleteDbLib();
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(calls.length).toBe(0);
  expect(document.getElementById('dbInfo').textContent).toContain('未选库');
});

test('查询形态——order 下拉值进 URL（keyword / limit / order 三参齐）', async () => {
  const urls = [];
  globalThis.fetch = async (url) => {
    urls.push(url);
    return { json: async () => ({ ok: true, data: { items: [], total: 0, matched: 0, shown: 0 } }) };
  };
  selectLib('a502-test');
  document.getElementById('dbKeyword').value = 'alpha';
  document.getElementById('dbLimit').value = '5';
  document.getElementById('dbOrder').value = 'updated';
  window.queryDbEntries();
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(urls.length).toBe(1);
  expect(urls[0]).toContain('/api/v1/db/libs/a502-test/entries');
  expect(urls[0]).toContain('keyword=alpha');
  expect(urls[0]).toContain('limit=5');
  expect(urls[0]).toContain('order=updated');
});

test('条目行——显示 score（相关度分）', () => {
  const row = window.buildDbRow({ id: 2, title: 'alpha 标题', updatedAt: '2026-12-25 18:37:29', score: 2 });
  expect(row.textContent).toContain('分 2');
});
