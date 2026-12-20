// tests/unit/config-mount-level.test.mjs —— 配置页「挂载设置」下拉（2026-11-18 挂载档位全局回落轮）
// 覆盖：① configValueLabel 的 mount.level 中文档位标签 ② 有 values 的键渲染 select + 当前选中值
//      ③ mount.level 四档选项来自后端下发 values（不靠前端硬编码表）④ 无 values 的键仍是文本框
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { expect, test, beforeAll } from 'vitest';
import { installDom, installMockEventSource, installMockFetch } from './mock-env.js';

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
});

function renderOne(item) {
  window.renderConfig([item]);
  // 配置页 2026-11-30 起在每段首插一行段标题（tr.cfg-keyrow）——取第一个数据行，不取标题行
  return document.querySelector('#configTable tbody tr:not(.cfg-keyrow)');
}

test('configValueLabel——mount.level 四档中文标签', () => {
  expect(window.configValueLabel('mount.level', '0')).toBe('跟随每猫');
  expect(window.configValueLabel('mount.level', '1')).toContain('普通');
  expect(window.configValueLabel('mount.level', '2')).toContain('专家');
  expect(window.configValueLabel('mount.level', '3')).toContain('精通');
  // 非挂载键回落原值
  expect(window.configValueLabel('llm.cache_isolation', 'cat')).toBe('cat');
});

test('mount.level——后端 values 驱动下拉 + 当前值选中', () => {
  const tr = renderOne({
    key: 'mount.level', value: '2', values: ['0', '1', '2', '3'],
    desc: '挂载设置', source: 'file', declared: true, writable: true, default: '0'
  });
  const sel = tr.querySelector('td:nth-child(2) select');
  expect(sel).not.toBeNull();
  expect(sel.options.length).toBe(4);
  expect(Array.from(sel.options).map(function (o) { return o.value; })).toEqual(['0', '1', '2', '3']);
  expect(sel.options[2].textContent).toContain('专家');
  expect(sel.value).toBe('2');
});

test('无 values 的键仍是文本框（不回归）', () => {
  const tr = renderOne({
    key: 'llm.max_tokens', value: '131072', desc: '单次输出上限',
    source: 'default', declared: true, writable: true
  });
  expect(tr.querySelector('td:nth-child(2) select')).toBeNull();
  const inp = tr.querySelector('td:nth-child(2) input');
  expect(inp).not.toBeNull();
  expect(inp.value).toBe('131072');
});

