// ═══════════════════════════════════════════
// tests/unit/chat-images.test.mjs —— 对话图片包裹回归网（2026-10-06 位置放宽）
//
// 覆盖：
//   ① 解析口 `imgSplit`——包裹可在消息**任意位置**（行粒度）；命中返回 { items, before, after }
//   ② 渲染面——text 泡（前段 MD + 图片组 + 后段 MD，顺序即原文顺序）· user 泡同源
//   ③ 严格门保留——内部杂行 / 缺段尾 / 零条目不成立；前一处残缺继续向后找合法包裹
//   ④ 零回归——无包裹走原路径
//
// 边界：不测取图端点（宿主契约）；本网守「解析判据 + 渲染顺序」。
// ═══════════════════════════════════════════

import { beforeAll, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

const MID = 'A200 完成。\n\n[image-open]\n图片276-1：ccbp:x.png\n[image-end]\n\n以下是说明。';
const HEAD = '[image-open]\n图片92-1：ccbp:a.png\n图片92-2：ccbp:b.png\n[image-end]\n\n正文一\n正文二';

describe('图片包裹解析（imgSplit）', () => {
    it('包裹在中间——before / after 各自取出', () => {
        const r = window.imgSplit(MID);
        expect(r.items.length).toBe(1);
        expect(r.items[0].ref).toBe('276-1');
        expect(r.items[0].path).toBe('ccbp:x.png');
        expect(r.before).toBe('A200 完成。');
        expect(r.after).toBe('以下是说明。');
    });

    it('包裹在开头——before 为空，after 为正文', () => {
        const r = window.imgSplit(HEAD);
        expect(r.items.length).toBe(2);
        expect(r.before).toBe('');
        expect(r.after).toBe('正文一\n正文二');
    });

    it('无包裹——原样返回（before = 原文，items 空）', () => {
        const r = window.imgSplit('普通文本\n第二行');
        expect(r.items.length).toBe(0);
        expect(r.before).toBe('普通文本\n第二行');
        expect(r.after).toBe('');
    });

    it('严格门——内部杂行 / 零条目不成立', () => {
        expect(window.imgSplit('[image-open]\n说明行\n图片1-1：ccbp:a.png\n[image-end]').items.length).toBe(0);
        expect(window.imgSplit('[image-open]\n\n图片1-1：ccbp:a.png\n[image-end]').items.length).toBe(0);
        expect(window.imgSplit('[image-open]\n[image-end]\n正文').items.length).toBe(0);
    });

    it('前一处残缺——继续向后找合法包裹', () => {
        const text = '[image-open]\n图片1-1：ccbp:a.png\n没有段尾\n\n[image-open]\n图片2-1：ccbp:b.png\n[image-end]\n尾部';
        const r = window.imgSplit(text);
        expect(r.items.length).toBe(1);
        expect(r.items[0].ref).toBe('2-1');
        expect(r.before).toContain('没有段尾');
        expect(r.after).toBe('尾部');
    });

    it('代码围栏内的包裹——照样出图，紧邻围栏行一并吞掉', () => {
        const text = '前文\n\n```\n[image-open]\n图片1-1：ccbp:a.png\n[image-end]\n```\n\n后文';
        const r = window.imgSplit(text);
        expect(r.items.length).toBe(1);
        expect(r.items[0].ref).toBe('1-1');
        expect(r.before).toBe('前文');
        expect(r.after).toBe('后文');
    });

    it('围栏外的包裹——前后段各自内容原样保留', () => {
        const text = '```\ncode\n```\n\n[image-open]\n图片3-1：ccbp:c.png\n[image-end]\n尾部';
        const r = window.imgSplit(text);
        expect(r.items.length).toBe(1);
        expect(r.items[0].ref).toBe('3-1');
        expect(r.before).toContain('code');
        expect(r.after).toBe('尾部');
    });

    it('包裹后紧跟代码块（包裹在围栏外）——真代码块的围栏行不被吞', () => {
        const text = '[image-open]\n图片2-1：ccbp:b.png\n[image-end]\n\n```js\nvar a = 1;\n```';
        const r = window.imgSplit(text);
        expect(r.items.length).toBe(1);
        expect(r.before).toBe('');
        expect(r.after).toBe('```js\nvar a = 1;\n```');
    });
});

describe('图片包裹渲染', () => {
    it('text 泡——中间包裹 → 前段 MD + 图片组 + 后段 MD（顺序即原文）', () => {
        const row = window.buildTextBlock({ text: MID });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs .chat-img').length).toBe(1);
        const blocks = bubble.querySelectorAll('.md-block');
        expect(blocks.length).toBe(2);
        expect(blocks[0].textContent).toContain('A200 完成。');
        expect(blocks[1].textContent).toContain('以下是说明。');
    });

    it('text 泡——开头包裹 → 仅图片组 + 单个 MD 块', () => {
        const row = window.buildTextBlock({ text: HEAD });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs .chat-img').length).toBe(2);
        const blocks = bubble.querySelectorAll('.md-block');
        expect(blocks.length).toBe(1);
        expect(blocks[0].textContent).toContain('正文一');
    });

    it('图片 URL——受控根寻址走取图端点单一出口', () => {
        const row = window.buildTextBlock({ text: MID });
        const img = row.querySelector('.chat-imgs img');
        expect(img.getAttribute('src')).toBe('/api/v1/cache-image/ccbp:x.png');
    });

    it('user 泡——同源三段式（前段 + 图片组 + 后段）', () => {
        const row = window.buildUserBlock({ text: MID });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs .chat-img').length).toBe(1);
        const texts = bubble.querySelectorAll('.chat-user-text');
        expect(texts.length).toBe(2);
        expect(texts[0].textContent).toContain('A200 完成。');
        expect(texts[1].textContent).toContain('以下是说明。');
    });

    it('text 泡——围栏内包裹照样出图，不留空代码块、不吞后段正文', () => {
        const text = '```\n[image-open]\n图片1-1：ccbp:a.png\n[image-end]\n```\n\n**正文**';
        const row = window.buildTextBlock({ text: text });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs .chat-img').length).toBe(1);
        expect(bubble.querySelectorAll('pre').length).toBe(0);
        expect(bubble.querySelectorAll('.md-block').length).toBe(1);
        expect(bubble.querySelector('strong').textContent).toBe('正文');
    });

    it('零回归——无包裹走原路径（单 MD 块 / user 纯文本）', () => {
        const row = window.buildTextBlock({ text: '普通回复' });
        const bubble = row.querySelector('.chat-bubble');
        expect(bubble.querySelectorAll('.chat-imgs').length).toBe(0);
        expect(bubble.querySelectorAll('.md-block').length).toBe(1);
        const urow = window.buildUserBlock({ text: '普通提问' });
        expect(urow.textContent).toContain('普通提问');
    });
});

describe('图片浮动预览（点击缩略图 → 页内浮层，不再开新标签）', () => {
    // 派发一个「普通左键」点击——jsdom 的 click() 不带 button 语义，显式造 MouseEvent 更贴近真实
    function clickThumb(row, opts) {
        const a = row.querySelector('.chat-imgs a');
        const ev = new document.defaultView.MouseEvent('click', {
            bubbles: true,
            cancelable: true,
            button: 0,
            ctrlKey: !!(opts && opts.ctrlKey)
        });
        a.dispatchEvent(ev);
        return ev;
    }

    it('普通左键——弹出浮层并载入原图；target=_blank 退役', () => {
        const row = window.buildTextBlock({ text: MID });
        document.body.appendChild(row);
        expect(row.querySelector('.chat-imgs a').getAttribute('target')).toBe(null);
        const ev = clickThumb(row);
        expect(ev.defaultPrevented).toBe(true);
        const box = document.querySelector('.chat-imgbox');
        expect(box).not.toBe(null);
        expect(box.hidden).toBe(false);
        expect(box.querySelector('.chat-imgbox-img').getAttribute('src')).toBe('/api/v1/cache-image/ccbp:x.png');
        expect(box.querySelector('.chat-imgbox-name').textContent).toBe('图片276-1');
        expect(document.body.classList.contains('chat-imgbox-open')).toBe(true);
        window.imgPreviewClose();
        expect(box.hidden).toBe(true);
        expect(document.body.classList.contains('chat-imgbox-open')).toBe(false);
        document.body.removeChild(row);
    });

    it('点遮罩空白关闭 / 点大图不关 / Esc 关闭 / 点 × 关闭', () => {
        const row = window.buildTextBlock({ text: MID });
        document.body.appendChild(row);
        clickThumb(row);
        const box = document.querySelector('.chat-imgbox');
        expect(box.hidden).toBe(false);
        // 点大图——不关（便于细看）
        box.querySelector('.chat-imgbox-img').dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true }));
        expect(box.hidden).toBe(false);
        // 点遮罩空白（target === box）——关
        box.dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true }));
        expect(box.hidden).toBe(true);
        // 再开 → Esc 关
        clickThumb(row);
        expect(box.hidden).toBe(false);
        document.dispatchEvent(new document.defaultView.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
        expect(box.hidden).toBe(true);
        // 再开 → 点 × 关
        clickThumb(row);
        expect(box.hidden).toBe(false);
        box.querySelector('.chat-imgbox-close').dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true }));
        expect(box.hidden).toBe(true);
        document.body.removeChild(row);
    });

    it('修饰键点击——不接管（保留浏览器新标签 / 下载语义）', () => {
        window.imgPreviewClose();
        const row = window.buildTextBlock({ text: MID });
        document.body.appendChild(row);
        const a = row.querySelector('.chat-imgs a');
        // jsdom 无导航实现——挂一个后置监听取消默认导航（本用例只判「浮层不打开」）
        const blockNav = function (e) { e.preventDefault(); };
        a.addEventListener('click', blockNav);
        a.dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ctrlKey: true }));
        a.removeEventListener('click', blockNav);
        const box = document.querySelector('.chat-imgbox');
        expect(box === null || box.hidden).toBe(true);
        document.body.removeChild(row);
    });

    it('工具输入图片组同源——imageGroupFromPaths 也走浮层', () => {
        window.imgPreviewClose();
        const wrap = window.imageGroupFromPaths(['ccbp:tool.png']);
        document.body.appendChild(wrap);
        const a = wrap.querySelector('a');
        expect(a.getAttribute('target')).toBe(null);
        a.dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
        const box = document.querySelector('.chat-imgbox');
        expect(box.hidden).toBe(false);
        expect(box.querySelector('.chat-imgbox-img').getAttribute('src')).toBe('/api/v1/cache-image/ccbp:tool.png');
        window.imgPreviewClose();
        document.body.removeChild(wrap);
    });

    it('取图失败——浮层底条出声；换图清除提示', () => {
        window.imgPreviewClose();
        const wrap = window.imageGroupFromPaths(['ccbp:nope.png']);
        document.body.appendChild(wrap);
        wrap.querySelector('a').dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
        const box = document.querySelector('.chat-imgbox');
        const err = box.querySelector('.chat-imgbox-err');
        expect(err.textContent).toBe('');
        box.querySelector('.chat-imgbox-img').dispatchEvent(new Event('error'));
        expect(err.textContent).toContain('取图失败');
        // 换图（点另一张）→ 上一张的错误提示清除
        const wrap2 = window.imageGroupFromPaths(['ccbp:x.png']);
        document.body.appendChild(wrap2);
        wrap2.querySelector('a').dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
        expect(err.textContent).toBe('');
        window.imgPreviewClose();
        document.body.removeChild(wrap2);
        document.body.removeChild(wrap);
    });
});

describe('图片查看器（A459）——全页收集 · ← → 切换 · 定位', () => {
    it('全页收集——计数跨气泡；← → 切换首尾循环', () => {
        const row1 = window.buildTextBlock({ text: HEAD });   // 2 张
        const row2 = window.buildTextBlock({ text: MID });    // 1 张
        document.body.appendChild(row1);
        document.body.appendChild(row2);
        const a = row1.querySelector('.chat-imgs a');
        a.dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
        const box = document.querySelector('.chat-imgbox');
        expect(box.hidden).toBe(false);
        expect(box.querySelector('.chat-imgbox-count').textContent).toBe('1 / 3');
        expect(box.querySelector('.chat-imgbox-img').getAttribute('src')).toBe('/api/v1/cache-image/ccbp:a.png');
        document.dispatchEvent(new document.defaultView.KeyboardEvent('keydown', { key: 'ArrowRight' }));
        expect(box.querySelector('.chat-imgbox-count').textContent).toBe('2 / 3');
        expect(box.querySelector('.chat-imgbox-img').getAttribute('src')).toBe('/api/v1/cache-image/ccbp:b.png');
        window.imgPreviewStep(1);
        expect(box.querySelector('.chat-imgbox-count').textContent).toBe('3 / 3');
        expect(box.querySelector('.chat-imgbox-img').getAttribute('src')).toBe('/api/v1/cache-image/ccbp:x.png');
        window.imgPreviewStep(1);   // 首尾循环
        expect(box.querySelector('.chat-imgbox-count').textContent).toBe('1 / 3');
        window.imgPreviewStep(-1);
        expect(box.querySelector('.chat-imgbox-count').textContent).toBe('3 / 3');
        window.imgPreviewClose();
        document.body.removeChild(row1);
        document.body.removeChild(row2);
    });

    it('定位——data-path 携带原件；path 缺失时按钮禁显', () => {
        const row = window.buildTextBlock({ text: MID });
        document.body.appendChild(row);
        const fig = row.querySelector('.chat-imgs .chat-img');
        expect(fig.getAttribute('data-path')).toBe('ccbp:x.png');
        fig.querySelector('a').dispatchEvent(new document.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
        const box = document.querySelector('.chat-imgbox');
        const reveal = box.querySelector('.chat-imgbox-reveal');
        expect(reveal.hasAttribute('disabled')).toBe(false);
        expect(reveal.getAttribute('data-path')).toBe('ccbp:x.png');
        // 无 data-path 的图片节点 → 定位按钮禁显
        const wrap = document.createElement('div');
        wrap.className = 'chat-imgs';
        const fig2 = document.createElement('figure');
        fig2.className = 'chat-img';
        const im = document.createElement('img');
        im.setAttribute('src', '/api/v1/cache-image/ccbp:y.png');
        fig2.appendChild(im);
        wrap.appendChild(fig2);
        document.body.appendChild(wrap);
        window.imgPreviewOpenFrom(fig2);
        expect(reveal.hasAttribute('disabled')).toBe(true);
        document.body.removeChild(wrap);
        window.imgPreviewClose();
        document.body.removeChild(row);
    });
});
