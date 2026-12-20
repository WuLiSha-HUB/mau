// ═══════════════════════════════════════════
// tests/unit/chat-files.test.mjs —— 对话文件附件（包裹解析 + 文件条渲染 + 与图片共存）
//
// 覆盖：
//   ① 解析口 `fileSplit`——与 imgSplit 同构（严格门 / 围栏吞并 / 前后段）
//   ② 路径 → URL 单一出口 `fileUrl`——四态（http(s) / 受控根 / 绝对路径 / 裸名）
//   ③ 渲染面——user 泡 / text 泡：文件组按原文顺序插入；图片 + 文件共存时图片组先于文件组
//   ④ 零回归——无包裹走原路径
//
// 边界：不测文件上传 / 取文件端点（宿主契约）；本网守「解析判据 + 渲染顺序」。
// ═══════════════════════════════════════════

import { beforeAll, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

const FILE_TEXT = 'A200 完成。\n\n[file-open]\n文件276-1：D:/a.zip\n文件276-2：D:/b.md\n[file-end]\n\n以下是说明。';
const BOTH = '[image-open]\n图片5-1：D:/p.png\n[image-end]\n\n[file-open]\n文件5-1：D:/a.zip\n[file-end]\n\n正文';

describe('文件包裹解析（fileSplit）', () => {
    it('包裹在中间——before / after 各自取出', () => {
        const r = window.fileSplit(FILE_TEXT);
        expect(r.items.length).toBe(2);
        expect(r.items[0].ref).toBe('276-1');
        expect(r.items[0].path).toBe('D:/a.zip');
        expect(r.before).toBe('A200 完成。');
        expect(r.after).toBe('以下是说明。');
    });

    it('无包裹——原样返回（before = 原文，items 空）', () => {
        const r = window.fileSplit('普通文本');
        expect(r.items.length).toBe(0);
        expect(r.before).toBe('普通文本');
    });

    it('严格门——内部杂行 / 零条目 / 缺段尾不成立', () => {
        expect(window.fileSplit('[file-open]\n说明行\n文件1-1：D:/a.zip\n[file-end]').items.length).toBe(0);
        expect(window.fileSplit('[file-open]\n\n文件1-1：D:/a.zip\n[file-end]').items.length).toBe(0);
        expect(window.fileSplit('[file-open]\n[file-end]').items.length).toBe(0);
        expect(window.fileSplit('[file-open]\n文件1-1：D:/a.zip').items.length).toBe(0);
    });

    it('围栏内包裹——照样命中且吞掉紧邻围栏行', () => {
        const text = '前文\n\n```\n[file-open]\n文件1-1：D:/a.zip\n[file-end]\n```\n\n后文';
        const r = window.fileSplit(text);
        expect(r.items.length).toBe(1);
        expect(r.before).toBe('前文');
        expect(r.after).toBe('后文');
    });
});

describe('文件 URL（fileUrl）', () => {
    it('绝对路径整串进端点', () => {
        expect(window.fileUrl('D:\\a\\b.zip')).toBe('/api/v1/cache-file/D:/a/b.zip');
    });

    it('受控根寻址整串进端点', () => {
        expect(window.fileUrl('ccbp:x/a.md')).toBe('/api/v1/cache-file/ccbp:x/a.md');
    });

    it('裸名走编码', () => {
        expect(window.fileUrl('a b.zip')).toBe('/api/v1/cache-file/a%20b.zip');
    });

    it('http(s) 直通', () => {
        expect(window.fileUrl('https://x/y.zip')).toBe('https://x/y.zip');
    });
});

describe('文件包裹渲染', () => {
    it('user 泡——前段文本 + 文件组 + 后段文本', () => {
        const row = window.buildUserBlock({ text: FILE_TEXT });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-files .chat-file').length).toBe(2);
        const texts = bubble.querySelectorAll('.chat-user-text');
        expect(texts.length).toBe(2);
        expect(texts[0].textContent).toContain('A200 完成。');
        expect(texts[1].textContent).toContain('以下是说明。');
        const link = bubble.querySelector('.chat-file a');
        expect(link.getAttribute('href')).toBe('/api/v1/cache-file/D:/a.zip');
        expect(link.textContent).toContain('📄 a.zip');
    });

    it('text 泡——文件组 + 前后各成 MD 块', () => {
        const row = window.buildTextBlock({ text: FILE_TEXT });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-files .chat-file').length).toBe(2);
        expect(bubble.querySelectorAll('.md-block').length).toBe(2);
    });

    it('图片 + 文件共存——图片组在前、文件组在后、正文最后', () => {
        const row = window.buildUserBlock({ text: BOTH });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs .chat-img').length).toBe(1);
        expect(bubble.querySelectorAll('.chat-files .chat-file').length).toBe(1);
        const order = Array.prototype.map.call(bubble.children, function (n) {
            return n.className;
        });
        expect(order[0]).toBe('chat-imgs');
        expect(order[1]).toBe('chat-files');
        expect(order[2]).toBe('chat-user-text');
    });

    it('零回归——无包裹走原路径（user 纯文本）', () => {
        const row = window.buildUserBlock({ text: '普通提问' });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-files').length).toBe(0);
        expect(bubble.textContent).toBe('普通提问');
    });
});
