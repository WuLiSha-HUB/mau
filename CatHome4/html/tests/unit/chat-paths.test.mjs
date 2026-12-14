// ═══════════════════════════════════════════
// tests/unit/chat-paths.test.mjs —— A453 路径链接渲染回归网
//
// 覆盖：links 命中出 md-path（data-resolved = 绝对路径）· http(s) 出 md-url（新标签）
//       · 代码围栏与行内代码内不识别 · 无 links 零回归 · URL 内部不切路径 · 同片段多次全上链
// 边界：不测端点与点击分派（服务端契约 + paths.js 交互）；本网守「渲染判据」。
// ═══════════════════════════════════════════

import { beforeAll, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

const KEY = 'mau:CatHome4/html/css/chat.css';
const LINKS = { 'mau:CatHome4/html/css/chat.css': { resolved: 'C:\\repo\\chat.css', kind: 'file' } };

describe('A453 路径标注渲染（md.js 链接层）', () => {
    it('links 命中——出 md-path 且 data-resolved 为绝对路径', () => {
        const html = window.mdToHtml('改的是 ' + KEY + ' 这个文件', LINKS);
        expect(html).toContain('class="md-path"');
        expect(html).toContain('data-resolved="C:\\repo\\chat.css"');
    });

    it('http(s) 链接——出 md-url 且新标签打开', () => {
        const html = window.mdToHtml('参考 https://example.com/a?b=1 这段', null);
        expect(html).toContain('class="md-url"');
        expect(html).toContain('target="_blank"');
    });

    it('代码块内不识别——围栏内路径保持纯文本', () => {
        const html = window.mdToHtml('```\n' + KEY + '\n```', LINKS);
        expect(html).not.toContain('md-path');
    });

    it('行内代码内不识别——反引号内不出链接', () => {
        const html = window.mdToHtml('看 `' + KEY + '` 这里', LINKS);
        expect(html).not.toContain('md-path');
    });

    it('无 links——零回归（无链接标签）', () => {
        const html = window.mdToHtml('普通文本 mau:x/a.css');
        expect(html).not.toContain('<a ');
        expect(html).toContain('普通文本');
    });

    it('URL 优先——URL 内的路径片段不切成路径链接', () => {
        const html = window.mdToHtml('见 https://example.com/' + KEY, LINKS);
        expect(html).toContain('md-url');
        expect(html).not.toContain('md-path');
    });

    it('同片段多次出现——全部上链', () => {
        const html = window.mdToHtml(KEY + ' 与 ' + KEY, LINKS);
        const n = (html.match(/class="md-path"/g) || []).length;
        expect(n).toBe(2);
    });
});

describe('块渲染链透传（buildTextBlock）', () => {
    it('payload.links 透传到 md 层——text 块出现 md-path', () => {
        const payload = { text: '看 ' + KEY + ' 这里', links: LINKS };
        const row = window.buildTextBlock(payload, { type: 'text', ts: 1, msgIndex: 0, round: 0, payload: payload });
        const hit = row.querySelectorAll('a.md-path');
        expect(hit.length).toBe(1);
        expect(hit[0].getAttribute('data-resolved')).toBe('C:\\repo\\chat.css');
    });
});

describe('路径节点结构（复制按钮 + 链接）', () => {
    it('可达路径出一个复制按钮与一个链接——两者都带 resolved', () => {
        const html = window.mdToHtml('看 ' + KEY + ' 这里', LINKS);
        expect(html).toContain('class="md-path-copy"');
        const btn = (html.match(/class="md-path-copy"/g) || []).length;
        const link = (html.match(/class="md-path"/g) || []).length;
        expect(btn).toBe(1);
        expect(link).toBe(1);
        expect(html).toContain('data-resolved="C:\\repo\\chat.css"');
    });
});

describe('引号包裹的路径（A453 追问）', () => {
    it('ASCII 双引号包裹——仍出路径节点', () => {
        const html = window.mdToHtml('文件 "' + KEY + '" 在这里', LINKS);
        expect(html).toContain('class="md-path"');
    });

    it('中文引号包裹——“…”——是否出路径节点', () => {
        const html = window.mdToHtml('文件“' + KEY + '”在这里', LINKS);
        expect(html).toContain('class="md-path"');
    });

    it('单引号包裹——仍出路径节点', () => {
        const html = window.mdToHtml("文件 '" + KEY + "' 在这里", LINKS);
        expect(html).toContain('class="md-path"');
    });
});

describe('Markdown 链接语法（[文本](目标)）', () => {
    it('可达本地路径——出路径节点，label 作为显示文本', () => {
        const html = window.mdToHtml('[chat.css](mau:CatHome4/html/css/chat.css)', LINKS);
        expect(html).toContain('class="md-path"');
        expect(html).toContain('>chat.css</a>');
        expect(html).toContain('data-resolved="C:\\repo\\chat.css"');
    });

    it('http(s) 链接——出外链，label 作为显示文本', () => {
        const html = window.mdToHtml('[文档](https://example.com/a)', null);
        expect(html).toContain('class="md-url"');
        expect(html).toContain('href="https://example.com/a"');
        expect(html).toContain('>文档</a>');
    });

    it('不可达本地路径——不出链接（按原文）', () => {
        const html = window.mdToHtml('[缺失](mau:nope/x.md)', LINKS);
        expect(html).not.toContain('md-path');
        expect(html).toContain('[缺失]');
    });

    it('非链接形态的方括号——原样输出（[systemauto] 不受影响）', () => {
        const html = window.mdToHtml('[systemauto] 正文', LINKS);
        expect(html).toContain('[systemauto]');
        expect(html).not.toContain('md-path');
    });

    it('目标用尖括号包裹——同样解析', () => {
        const html = window.mdToHtml('[a](<mau:CatHome4/html/css/chat.css>)', LINKS);
        expect(html).toContain('class="md-path"');
    });

    it('代码块内的链接语法——不解析（代码区）', () => {
        const html = window.mdToHtml('```\n[chat.css](mau:CatHome4/html/css/chat.css)\n```', LINKS);
        expect(html).not.toContain('md-path');
    });
});
