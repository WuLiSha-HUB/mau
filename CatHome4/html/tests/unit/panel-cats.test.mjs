// tests/unit/panel-cats.test.mjs —— 多猫卡片错误态渲染（A414 2026-12-07）
// 覆盖：errState → is-err 类（红覆盖运行中绿）· 空闲态名显示 err · 运行中态名优先 · 恢复后类与态名回退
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
  await runGlobalScript(new URL('../../js/ui-common.js', import.meta.url));
  await runGlobalScript(new URL('../../js/app.js', import.meta.url));
  await runGlobalScript(new URL('../../js/panel.js', import.meta.url));
});

/** 猫卡数据面（/api/v1/cats 条目——A414 起含 errState / errSince） */
function cat(over) {
  const base = {
    id: 'c1', name: '甲猫', port: 8081, special: false, running: true,
    runState: 'idle', errState: false, errSince: 0,
    lastActiveAt: 0, msgCount: 3, context: 100, contextCount: 3,
    contextChars: 10, pending: 0, noteActive: false, round: 0, phase: 'Idle',
    requests: 1, sessionPrompt: 1, sessionCompletion: 0, sessionCacheHit: 0,
    sessionMiss: 0, sessionRate: 0, runMs: {}
  };
  const out = {};
  for (const k in base) { out[k] = base[k]; }
  for (const k in (over || {})) { out[k] = over[k]; }
  return out;
}

test('A414 错误态——is-err 类 + 空闲态名 err，恢复后清除', () => {
  const entry = window.createCatCard(cat({}));
  window.updateCatCard(entry, cat({}));
  expect(entry.el.className).toContain('is-running');
  expect(entry.el.className).not.toContain('is-err');
  expect(entry.refs.rs.textContent).toBe('idle');

  window.updateCatCard(entry, cat({ errState: true, errSince: 1794914288289 }));
  expect(entry.el.className).toContain('is-err');
  expect(entry.el.className).toContain('is-running');
  expect(entry.refs.rs.textContent).toBe('err');
  expect(entry.refs.rs.className).toContain('err');

  window.updateCatCard(entry, cat({ errState: false }));
  expect(entry.el.className).not.toContain('is-err');
  expect(entry.refs.rs.textContent).toBe('idle');
});

test('A414 运行中且错误在挂——态名显示实际运行态（恢复过程可见）', () => {
  const entry = window.createCatCard(cat({}));
  window.updateCatCard(entry, cat({ errState: true, runState: 'link' }));
  expect(entry.el.className).toContain('is-err');
  expect(entry.refs.rs.textContent).toBe('link');
});

test('A414 停机猫——不显示态名（is-err 仅随会话 errState 出现，停机无会话）', () => {
  const entry = window.createCatCard(cat({}));
  window.updateCatCard(entry, cat({ running: false }));
  expect(entry.el.className).not.toContain('is-running');
  expect(entry.el.className).not.toContain('is-err');
  expect(entry.refs.rs.style.display).toBe('none');
});
