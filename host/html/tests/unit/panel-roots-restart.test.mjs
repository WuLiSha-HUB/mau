// tests/unit/panel-roots-restart.test.mjs —— 根池区「重启宿主」按钮 + 「应用给猫」退役守卫（2026-11-13）
// 「应用给猫」已退役：受控根默认值改由「新猫默认模板 → 默认受控根」承担（全库只留一个应用出口）
// 覆盖：退役守卫（按钮 / 弹层都不在）· 取消不发请求 · 确认后 POST /api/v1/host-restart（mode=host）
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test, beforeAll } from 'vitest';
import { installDom, installMockEventSource, installMockFetch } from './mock-env.js';

// 加载无导出脚本到全局（vm.runInThisContext——var/function 声明挂全局）
async function runGlobalScript(url) {
  const code = await readFile(url, 'utf-8');
  vm.runInThisContext(code, { filename: url.toString() });
}

// 串行 promise 链刷新
async function flush(n) {
  let p = Promise.resolve();
  for (let i = 0; i < n; i++) { p = p.then(() => new Promise((resolve) => setTimeout(resolve, 0))); }
  return p;
}

let calls = [];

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
  await flush(2);
});

test('根池区——「应用给猫」入口已退役（默认受控根改由新猫默认模板承担）', () => {
  expect(document.getElementById('rootsApplyCats')).toBeNull();
  expect(document.getElementById('rootsApplyModal')).toBeNull();
  // 保存 / 重启两个按钮仍在同一行
  const save = document.getElementById('rootsSave');
  const restart = document.getElementById('rootsRestart');
  expect(save).not.toBeNull();
  expect(restart).not.toBeNull();
  expect(save.parentElement).toBe(restart.parentElement);
});

test('重启按钮——确认后 POST /api/v1/host-restart（mode=host），取消则不发', async () => {
  const realConfirm = window.confirm;
  try {
    // 取消——不发请求
    window.confirm = () => false;
    calls = [];
    globalThis.fetch = async (url, opt) => { calls.push({ url: url, body: opt && opt.body ? JSON.parse(opt.body) : null }); return { json: async () => ({ ok: true }) }; };
    document.getElementById('rootsRestart').click();
    await flush(4);
    expect(calls.length).toBe(0);

    // 确认——发 mode=host 的登记请求
    window.confirm = () => true;
    calls = [];
    document.getElementById('rootsRestart').click();
    await flush(4);
    expect(calls.length).toBe(1);
    expect(calls[0].url).toBe('/api/v1/host-restart');
    expect(calls[0].body.mode).toBe('host');
    expect(document.getElementById('rootsMsg').textContent).toContain('已登记重启');
  } finally {
    window.confirm = realConfirm;
  }
});
