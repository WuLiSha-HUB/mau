// ═══════════════════════════════════════════
// tests/unit/chat-tools.test.mjs —— 工具卡声明层 + 骨架层回归网（A200）
//
// 覆盖：
//   ① 声明面 ↔ 落位面不漂移——`TOOL_DECL`（各件自注册）与 `TOOL_SKELETONS`（落位表）键集必须一致，
//      且同为运行态工具池 94 件（基准 = 宿主 `ToolOrderTable` 全量登记表）
//   ② 骨架分派——登记工具走对应骨架；未登记工具走形态探测回落（禁止空白）
//   ③ 专属骨架——`info`（分类摊平）/ `catinfo`（每猫一行）
//   ④ 折叠行四级——前缀（图标 / 批次 / 失败）· 声明层 headline · 骨架兜底 · 规模后缀
//   ⑤ 声明层覆盖生效——输入段自然语言意图行 / 输出段自然语言化
//
// 边界：不测运行态观感（配色 / 间距）——那是真机验收面；本网守「声明与骨架的实现面不漂移」。
// ═══════════════════════════════════════════

import { beforeAll, describe, expect, it } from 'vitest';
import { bootChatPage } from './chat-env.mjs';

beforeAll(async () => {
    await bootChatPage();
});

// 工具池基准——125 件（按工具组；新增工具须同批登记落位表 + 落件 + 本表）
const POOL = [
    // TextCat 7
    'text-read', 'text-read_lines', 'text-read_between', 'text-write', 'text-append', 'text-replace', 'text-grep',
    // FileCat 6
    'file-tree', 'file-find', 'file-move', 'file-delete', 'file-copy', 'file-version',
    // CsCat 13
    'cs-check', 'cs-build', 'cs-list', 'cs-read', 'cs-find_ref', 'cs-find',
    'cs-patch', 'cs-member', 'cs-comment', 'cs-dead', 'cs-comment_check', 'cs-format', 'cs-test',
    // MauCat 4
    'mau-verify', 'mau-gen', 'mau-proj', 'mau-setup',
    // ConfigCat 6
    'config-list', 'config-get', 'config-set', 'config-reset', 'config-cat-get', 'config-cat-set',
    // BrowserCat 6
    'browser-open', 'browser-read', 'browser-eval', 'browser-shot', 'browser-tabs', 'browser-headful',
    // PsCat 2 · ShCat 1（A359——Linux 专用，Windows 侧按平台过滤不入池）· TempToolCat 2
    'powershell', 'powershell7', 'sh-exec', 'temp-info', 'temp-exec',
    // Majordomo 5
    'restart-full', 'restart-incr', 'restart-host', 'majordomo-cmd', 'majordomo-catinfo',
    // WebCat 4 · VisionCat 3
    'web-search', 'web-ds-search', 'web-fetch', 'web-fetch-jobs', 'image-analyze', 'image-inject', 'image-insert',
    // PyCat 12（A438 执行面四件 pyrun 前缀族 + A443 书写工具面八件）
    'py-run', 'py-run-async', 'py-run-list', 'py-run-get',
    'py-info', 'py-check', 'py-list', 'py-read', 'py-find-ref', 'py-patch', 'py-docstring', 'py-lint',
    // DbCat 3（A274 · v2 A500）
    'db-put', 'db-search', 'db-get',
    // DbAdmin 5（库级管理——明细 / 统计 / 改 / 删 / 向量表重建）
    'dbAdmin-libs', 'dbAdmin-stats', 'dbAdmin-update', 'dbAdmin-delete', 'dbAdmin-reindex',
    // TsCat 9（A294 五件 + A332 工程质量面四件）
    'ts-check', 'ts-list', 'ts-read', 'ts-find-ref', 'ts-patch',
    'ts-info', 'ts-lint', 'ts-test', 'ts-format',
    // GroupCat 9（A306 / A309 / A322 / A396——群聊 / 派单回执 / 会话重建 / 组内配置面 / 清空消息）
    'group-info', 'group-inbox', 'group-post', 'group-delegate', 'group-newsession',
    'group-catinfo', 'group-catcfg-get', 'group-catcfg-set', 'group-clear',
    // QqBotCat 4（A392——QQ 机器人通道：发言 / 通道自述 / 机器人详情 / 群目录）
    'qqbot-send', 'qqbot-info', 'qqbot-botinfo', 'qqbot-groups',
    // WwCat 3（A422——狼人杀：牌面 / 我是谁 / 动作提交）
    'ww-state', 'ww-whoami', 'ww-act',
    // GoCat 10（Go 语言工具面——判定面四件 + 读写面六件）
    'go-build', 'go-test', 'go-vet', 'go-fmt',
    'go-info', 'go-list', 'go-read', 'go-find-ref', 'go-patch', 'go-check',
    // 内置 11
    'info', 'Note', 'time', 'random', 'pack', 'host-reload', 'host-flows', 'sleep', 'timer', 'timeback-start', 'timeback-back'
].sort();

/** 工具卡载荷——参数 JSON + 结果原文 */
function card(name, args, result, extra) {
    const p = { name: name, arguments: JSON.stringify(args || {}) };
    if (result !== undefined) {
        p.result = result;
    }
    if (extra) {
        Object.assign(p, extra);
    }
    return p;
}

/** 折叠行元素 */
function summaryOf(payload) {
    const node = window.buildToolBlock(payload, 'toolcard');
    return node.querySelector('summary.tn');
}

describe('声明层——覆盖与注册', () => {
    it('落位表 = 工具池 125 件', () => {
        expect(Object.keys(window.TOOL_SKELETONS).sort()).toEqual(POOL);
        expect(POOL.length).toBe(125);
    });

    it('声明件与落位表键集一致（有落位必有件，防「有壳无肉」）', () => {
        expect(Object.keys(window.TOOL_DECL).sort()).toEqual(POOL);
    });

    it('每件声明非空对象，且字段类型合法', () => {
        for (const name of POOL) {
            const d = window.toolDeclOf(name);
            expect(typeof d, name + ' 声明').toBe('object');
            for (const key of ['inputLines', 'outputLines', 'badge', 'headline', 'inputImages', 'outputImages']) {
                if (d[key] !== undefined) {
                    expect(typeof d[key], name + ' 声明.' + key).toBe('function');
                }
            }
        }
    });
});

describe('骨架分派与回落', () => {
    it('登记工具按落位表走骨架（永不返回 null）', () => {
        for (const name of POOL) {
            const body = window.toolBody(card(name, {}, '原文'));
            expect(body, name + ' toolBody').toBeTruthy();
            expect(Array.isArray(body.segs), name + ' segs').toBe(true);
        }
    });

    it('未登记工具走形态探测——JSON 可解析 → json 骨架；否则 text 骨架', () => {
        const jsonBody = window.toolBody(card('unknown-tool', {}, '{"a":1}'));
        expect(jsonBody.segs.length).toBeGreaterThan(0);
        const textBody = window.toolBody(card('unknown-tool', {}, '纯文本结果'));
        expect(textBody.segs.length).toBeGreaterThan(0);
    });

    it('空工具名 → null（唯一不渲染的例外）', () => {
        expect(window.toolBody(card('', {}, 'x'))).toBeNull();
    });

    it('骨架图标 / 中文名——未登记回落空串（调用方用 ❓ 显式暴露）', () => {
        expect(window.iconOf('cs-check')).toBe('🩺');
        expect(window.iconOf('unknown-tool')).toBe('');
        expect(window.SKEL_LABELS['info']).toBe('环境信息');
        expect(window.toolIconOf('text-replace')).toBe('🔄');
        expect(window.toolIconOf('unknown-tool')).toBe('❓');
    });
});

describe('专属骨架——info / catinfo（逐字段摊平）', () => {
    it('info——分类 JSON 块 → 键值行（猫 / 版本 / LLM / 可见根 …）', () => {
        const result = JSON.stringify({
            cat: '639258885922650133',
            version: { version: '1.7.55', build: '2026-10-06 17:53:55' },
            time: { now: '2026-10-06 18:27:22' },
            llm: { protocol: 'deepseek', host: 'api.deepseek.com', model: 'deepseek-flash', source: '猫绑定' },
            endpoint: { chat: 'http://127.0.0.1:8082', panel: 'http://127.0.0.1:8080' },
            roots: [{ id: 'mau', writable: true, note: '', path: 'C:/gitee/mau' }],
            tokens: { context: 41925 },
            packs: [{ key: 'overwork', desc: '收工加载包' }]
        });
        const node = window.buildToolBlock(card('info', {}, result), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('猫');
        expect(text).toContain('版本');
        expect(text).toContain('1.7.55');
        expect(text).toContain('LLM');
        expect(text).toContain('可见根');
        expect(text).toContain('mau(rw)');
        expect(text).toContain('加载包');
    });

    it('info——os / db / 漂移 / 缺陷 / timeback 全段渲染 + 未注册段 JSON 兜底（A391）', () => {
        const result = JSON.stringify({
            cat: '123',
            version: { version: '2.0.314', build: '2026-11-17 15:47:45' },
            time: { now: '2026-11-17 16:10:00' },
            os: { description: 'Microsoft Windows 10.0.26300', arch: 'X64', dotnet: '10.0.12' },
            llm: { protocol: 'opencode', host: 'opencode.ai', model: 'deepseek-v4.1-flash', source: '跟随默认' },
            endpoint: { chat: 'http://127.0.0.1:8082', panel: 'http://127.0.0.1:8080' },
            roots: [{ id: 'mau', writable: true, note: '', path: 'C:/gitee/mau' }],
            tokens: { context: 12345, lastContextChangeAt: 1794902069425 },
            packs: [{ key: 'mau', desc: 'Mau Job 三件' }],
            db: { ok: true, summary: '库 2（授权内 2 / 共 4）', libs: [{ name: 'ccbp' }, { name: 'learn' }], rootVisible: true },
            tools_drift: { added: [{ name: 'ts-check' }], removed: ['group-info'] },
            tools_defect: [{ group: 'XCat', stage: 'define', reason: 'tools 积木缺失' }],
            timeback: { active: { id: '7', purpose: '取证', seconds: 53 }, recent: [{ t: 'timeback' }], archive: { ok: true } },
            future_block: { hello: 'world' }
        });
        const text = window.buildToolBlock(card('info', {}, result), 'toolcard').textContent;
        expect(text).toContain('系统');
        expect(text).toContain('Microsoft Windows 10.0.26300');
        expect(text).toContain('数据库');
        expect(text).toContain('ccbp');
        expect(text).toContain('工具漂移');
        expect(text).toContain('ts-check');
        expect(text).toContain('工具缺陷');
        expect(text).toContain('timeback');
        expect(text).toContain('活跃 #7');
        expect(text).toContain('归档 可用');
        // 变动时刻走格式化（HH:mm:ss），不直出原始毫秒
        expect(text).toContain('变动 ');
        expect(text).not.toContain('1794902069425');
        // 未注册段——JSON 原文直显，不静默隐藏
        expect(text).toContain('未注册 · future_block');
        expect(text).toContain('world');
    });

    it('info——groups 段渲染：角色中文 / 项目 / 运行态；空数组出「（无）」（A401）', () => {
        const withGroups = JSON.stringify({
            cat: '639249925591864296',
            version: { version: '2.0.328', build: '2026-11-19 18:00:00' },
            groups: [
                { group: 'DMMaster', roles: ['member', 'admin'], project: 'DMM', enabled: true, running: true },
                { group: 'LoopCheck', roles: ['subscriber'], project: '', enabled: true, running: false },
                { group: 'Retired', roles: ['member'], project: '', enabled: false, running: false }
            ]
        });
        const text = window.buildToolBlock(card('info', {}, withGroups), 'toolcard').textContent;
        expect(text).toContain('DMMaster(成员·管理员)[DMM] 运行中');
        expect(text).toContain('LoopCheck(订阅) 未运行');
        expect(text).toContain('Retired(成员) 已停用');
        // groups 属已注册段——不再走「未注册」兜底
        expect(text).not.toContain('未注册 · groups');

        const emptyText = window.buildToolBlock(card('info', {}, JSON.stringify({ cat: 'x', groups: [] })), 'toolcard').textContent;
        expect(emptyText).toContain('（无）');
    });

    it('catinfo——整块 JSON → 每猫一行（运行态 / 相位 / 前文 / 活跃）', () => {
        const result = JSON.stringify({
            count: 2,
            cats: [
                { name: '大管家', id: 'abc', port: 8082, running: true, phase: 'Idle', runState: 'idle', context: 1200, contextCount: 30, lastActiveAt: Date.now() - 5000, round: 3, msgCount: 12, noteActive: true, special: true },
                { name: '猫二', running: false }
            ]
        });
        const node = window.buildToolBlock(card('majordomo-catinfo', {}, result), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('大管家');
        expect(text).toContain('★');
        expect(text).toContain('运行中 :8082');
        expect(text).toContain('前文 1200 tokens');
        expect(text).toContain('Note 激活');
        expect(text).toContain('静默');
    });
});

describe('折叠行', () => {
    it('前缀——单发图标 / 并发批次 [icon n/m] / 失败 ⚠️', () => {
        expect(window.toolPrefix({ name: 'cs-check', toolTotal: 1, toolIndex: 1 }, false)).toBe('🩺 ');
        expect(window.toolPrefix({ name: 'cs-check', toolTotal: 3, toolIndex: 2 }, false)).toBe('[🩺 2/3] ');
        expect(window.toolPrefix({ name: 'cs-check', toolTotal: 3, toolIndex: 1 }, true)).toBe('[⚠️ 1/3] ');
        expect(window.toolPrefix({ name: 'cs-check' }, true)).toBe('⚠️ ');
    });

    it('执行序徽标——载荷带 order 才渲染（缺字段零猜测）', () => {
        const withOrder = summaryOf(card('time', {}, '2026-10-06 18:00:00', { order: '-1' }));
        expect(withOrder.querySelector('.chat-order')).toBeTruthy();
        expect(withOrder.querySelector('.chat-order').textContent).toBe('⚙-1');
        const without = summaryOf(card('time', {}, '2026-10-06 18:00:00'));
        expect(without.querySelector('.chat-order')).toBeNull();
    });

    it('原始工具名——载荷 name 直显（紧跟执行序徽标）', () => {
        const s = summaryOf(card('text-read_lines', { path: 'x' }, 'ok'));
        const name = s.querySelector('.chat-toolname');
        expect(name).toBeTruthy();
        expect(name.textContent).toBe('text-read_lines');
    });

    it('工具用时——durMs > 0 显示（走 fmtMs）；缺字段 / -1 不写', () => {
        const withDur = summaryOf(card('cs-build', { path: 'x' }, 'ok', { durMs: 1200 }));
        expect(withDur.querySelector('.chat-dur')).toBeTruthy();
        expect(withDur.querySelector('.chat-dur').textContent).toBe(' · 1.2s');
        expect(summaryOf(card('cs-build', { path: 'x' }, 'ok', { durMs: -1 })).querySelector('.chat-dur')).toBeNull();
        expect(summaryOf(card('cs-build', { path: 'x' }, 'ok')).querySelector('.chat-dur')).toBeNull();
    });

    it('声明层 headline——读结构化头产出自然语言（cs-build）', () => {
        const head = '{"ok":true,"tool":"cs-build","target":"CatHome4.Core","exit":0,"errors":0,"warnings":0,"ms":2100,"scope":"single"}';
        const s = summaryOf(card('cs-build', { path: 'mau:CatHome4/CatHome4.Core/CatHome4.Core.csproj' }, head + '\nBuild succeeded.'));
        const text = s.textContent;
        expect(text).toContain('编译 CatHome4.Core.csproj · 成功 0 错 0 警 · 2.1s');
    });

    it('PS 双线——变体标签（PS 5.1 / PS 7）', () => {
        const s = summaryOf(card('powershell7', { command: 'git status' }, 'ok'));
        const tag = s.querySelector('.ps-tag');
        expect(tag).toBeTruthy();
        expect(tag.textContent).toBe('PS 7');
        expect(tag.classList.contains('ps7')).toBe(true);
    });

    it('骨架兜底——无 headline 声明的工具走「骨架中文名 · 工具名」', () => {
        expect(window.toolFallbackHeadline({ name: 'text-read' })).toBe('读取文件 · text-read');
        expect(window.toolFallbackHeadline({ name: 'unknown-tool' })).toBe('unknown-tool');
    });

    it('规模后缀——小结果不标；大结果 / 截断才标', () => {
        expect(window.toolResultSuffix({ chars: 120, truncated: false })).toBe('');
        expect(window.toolResultSuffix({ chars: 4096, truncated: false })).toBe(' · 4.10K 字符');
        expect(window.toolResultSuffix({ chars: 9000, truncated: true, timeout: true })).toContain('已达上限');
    });

    it('参数解析失败——不抛；未登记工具回落通用键值表并显式「（无参数）」', () => {
        const node = window.buildToolBlock({ name: 'unknown-tool', arguments: 'not-json', result: 'x' }, 'toolcard');
        expect(node.textContent).toContain('（无参数）');
    });

    it('参数解析失败但有声明——走声明层意图行，缺值显式「(未指定)」', () => {
        const node = window.buildToolBlock({ name: 'cs-check', arguments: 'not-json', result: 'x' }, 'toolcard');
        expect(node.textContent).toContain('(未指定)');
    });
});

describe('声明层覆盖——段内容生效', () => {
    it('输入段——自然语言意图行替代裸参数键值表', () => {
        const head = '{"ok":true,"tool":"text-read_lines","start":1,"end":20}';
        const node = window.buildToolBlock(card('text-read_lines', { path: 'ccbp:L1/Tree.md', start: 1, end: 20 }, head + '\n1: a'), 'toolcard');
        expect(node.textContent).toContain('按行读取 ccbp:L1/Tree.md · L1~20');
    });

    it('输出段——cs-member 批量落盘逐条列行号区间', () => {
        const head = '{"ok":true,"tool":"cs-member","op":"insert","target":"Foo","file":"Foo.cs","items":2,"entries":[{"start":10,"end":14,"kind":"Method"},{"start":16,"end":20,"kind":"Property"}]}';
        const node = window.buildToolBlock(card('cs-member', { op: 'insert', class: 'Foo', codes: ['a', 'b'] }, head), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('#1 L10-14 · Method');
        expect(text).toContain('#2 L16-20 · Property');
    });

    it('失败态——ERR 前缀 → 折叠行 ⚠️ + 块体 err 类', () => {
        const node = window.buildToolBlock(card('cs-build', { path: 'x.csproj' }, 'ERR|BUILD_TIMEOUT|dotnet build 超时'), 'toolcard');
        expect(node.querySelector('.chat-tool').classList.contains('err')).toBe(true);
        expect(node.textContent).toContain('⚠️');
    });

    it('输入图片段——声明 inputImages 的工具渲染缩略图组（路径交 images 单一出口）', () => {
        const node = window.buildToolBlock(card('image-analyze', { path: 'mau:shot.png', question: '看什么' }, '描述文本'), 'toolcard');
        expect(node.textContent).toContain('识别图片 mau:shot.png');
        expect(node.textContent).toContain('提示词 看什么');
    });

    it('输出图片段——声明 outputImages 的工具有缩略图组（如 browser-shot 截图）', () => {
        const res = 'file=C:/Users/x/Data/browser/c1/out/1-shot.png | full=false | px=800x600';
        const node = window.buildToolBlock(card('browser-shot', { full: false }, res), 'toolcard');
        const group = node.querySelector('.chat-imgs');
        expect(group).toBeTruthy();
        expect(group.querySelector('img')).toBeTruthy();
    });
});

describe('流式工具计时（A263）', () => {
    it('在途卡（结果未定稿）显示自增用时——锚随首现时刻记忆', () => {
        const p = { name: 'text-read', arguments: '{"path":"ccbp:L1/Tree.md"}', toolIndex: 1, toolTotal: 2 };
        const node = window.buildToolBlock(p, 'toolcard');
        const live = node.querySelector('.chat-dur-live');
        expect(live).not.toBeNull();
        expect(live.getAttribute('data-since')).toMatch(/^\d+$/);
        expect(live.textContent).toMatch(/^ · \d+\.\ds$/);
    });

    it('同一在途卡重复渲染——锚不变（live 帧每帧重建，读数不归零）', () => {
        const p = { name: 'cs-build', arguments: '{"path":"x.csproj"}', toolIndex: 2, toolTotal: 3 };
        const a = window.buildToolBlock(p, 'toolcard').querySelector('.chat-dur-live').getAttribute('data-since');
        const b = window.buildToolBlock(p, 'toolcard').querySelector('.chat-dur-live').getAttribute('data-since');
        expect(b).toBe(a);
    });

    it('定稿卡无 durMs 不显示用时；有 durMs 走既有口径', () => {
        const done = window.buildToolBlock(card('text-read', { path: 'x' }, 'OK|done'), 'toolcard');
        expect(done.querySelector('.chat-dur-live')).toBeNull();
        expect(done.querySelector('.chat-dur')).toBeNull();
        const timed = window.buildToolBlock(card('text-read', { path: 'x' }, 'OK|done', { durMs: 1200 }), 'toolcard');
        expect(timed.querySelector('.chat-dur')).not.toBeNull();
        expect(timed.querySelector('.chat-dur-live')).toBeNull();
    });
});

describe('组内配置面（A322）', () => {
    it('group-catinfo——折叠行读运行态，正文摊平条目键值', () => {
        const head = '{"ok":true,"tool":"group-catinfo","cat":"cat2","running":true,"port":8083}';
        const entry = '{"id":"cat2","name":"猫二","running":true,"port":8083,"context":1234,"round":2}';
        const res = head + '\n运行态：猫二（cat2）| 运行中 | 端口 8083\n' + entry;
        const node = window.buildToolBlock(card('group-catinfo', { group: 'g1', cat: 'cat2' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('查看运行态 cat2 @ g1');
        expect(text).toContain('运行态 cat2 · 运行中 :8083');
        expect(text).toContain('运行态：猫二（cat2）');
        expect(text).toContain('context = 1234');
    });

    it('group-catcfg-get——折叠行数字段，正文逐字段行（跳过摘要行）', () => {
        const head = '{"ok":true,"tool":"group-catcfg-get","target":"g1"}';
        const body = 'cat.cfg | cat2\n  id=cat2\n  displayName=猫二\n  themeColor=3';
        const node = window.buildToolBlock(card('group-catcfg-get', { group: 'g1', cat: 'cat2' }, head + '\n' + body), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('读取配置 cat2 @ g1');
        expect(text).toContain('配置 cat2 · 3 字段');
        expect(text).toContain('displayName=猫二');
    });

    it('group-catcfg-set——输入意图行带值预览，折叠行标已写入', () => {
        const head = '{"ok":true,"tool":"group-catcfg-set","cat":"cat2","field":"themeColor"}';
        const res = head + '\n配置已写入：cat2 / themeColor\ncat.cfg.set | cat2 | themeColor=3 已更新';
        const node = window.buildToolBlock(card('group-catcfg-set', { group: 'g1', cat: 'cat2', field: 'themeColor', value: '3' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('写入配置 cat2 · themeColor = 3');
        expect(text).toContain('配置 cat2 · themeColor 已写入');
    });
});

describe('组消息清空（A396）', () => {
    it('group-clear——折叠行读清空条数，正文给归档文件名与游标说明', () => {
        const head = '{"ok":true,"tool":"group-clear","target":"g1","items":3,"archived":"messages.20261117_174500.jsonl.bak","clearedCount":3,"clearedSeq":7}';
        const body = 'g1 | 已清空 3 条 · 归档 messages.20261117_174500.jsonl.bak'
            + '\n旧流 3 条（最新 #7）已归档：messages.20261117_174500.jsonl.bak'
            + '\n新流从 #1 起；订阅游标已归零（归档文件保留在同组目录）';
        const node = window.buildToolBlock(card('group-clear', { group: 'g1' }, head + '\n' + body), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('清空 g1 消息流');
        expect(text).toContain('3 条');
        expect(text).toContain('messages.20261117_174500.jsonl.bak');
        expect(text).toContain('订阅游标已归零');
    });

    it('group-clear——失败态走错误渲染，不拼成功文案', () => {
        const res = 'ERR|GROUP_NOT_ADMIN|调用者不是本组管理员: cat9';
        const node = window.buildToolBlock(card('group-clear', { group: 'g1' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('GROUP_NOT_ADMIN');
    });
});

describe('DbCat——库名与条目摘要（A274 · v2 A500）', () => {
    /** 成功回执三段：结构化头 + 摘要行 + JSON 载荷 */
    function dbResult(tool, lib, summary, payload) {
        return '{"ok":true,"tool":"' + tool + '","target":"' + lib + '"}\n' + summary + '\n' + payload;
    }

    it('db-search——三数进折叠行，条目逐条列出（ID / 标题 / 分数 / 更新时间）', () => {
        const res = dbResult('db-search', 'smriti', '命中 2 / 活跃 5（本页 2 · 偏移 0）',
            '{"total":5,"matched":2,"shown":2,"offset":0,"hasMore":false,"nextOffset":2,"items":[{"id":7,"title":"甲","updatedAt":"2026-10-20 22:10:00","score":2},{"id":3,"title":"乙","updatedAt":"2026-10-19 09:00:00","score":1}]}');
        const node = window.buildToolBlock(card('db-search', { lib: 'smriti', keyword: '甲' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('检索 smriti · 「甲」');
        expect(text).toContain('检索库 smriti · 关键词组 甲');
        expect(text).toContain('命中 2 / 活跃 5');
        expect(text).toContain('#7 · 甲 · 分 2 · 2026-10-20 22:10:00');
        expect(text).toContain('#3 · 乙 · 分 1');
    });

    it('db-search——无命中显式占位，截断时标「仅列前 N 条」', () => {
        const empty = dbResult('db-search', 'smriti', '命中 0 / 活跃 5', '{"total":5,"matched":0,"shown":0,"items":[]}');
        expect(window.buildToolBlock(card('db-search', { lib: 'smriti' }, empty), 'toolcard').textContent).toContain('（无命中条目）');
        const cut = dbResult('db-search', 'smriti', '命中 9 / 活跃 20',
            '{"total":20,"matched":9,"shown":1,"items":[{"id":1,"title":"甲","updatedAt":"2026-10-20 22:10:00","score":1}]}');
        expect(window.buildToolBlock(card('db-search', { lib: 'smriti' }, cut), 'toolcard').textContent).toContain('仅列前 1 条（命中 9）');
    });

    it('db-get——版本时间行 + 正文段（按 ID）', () => {
        const res = dbResult('db-get', 'smriti', '条目 #7',
            '{"id":7,"title":"甲","body":"单行正文","v":2,"createdAt":"2026-10-18 10:00:00","updatedAt":"2026-10-20 22:10:00"}');
        const node = window.buildToolBlock(card('db-get', { lib: 'smriti', id: 7 }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('读取 smriti · ID 7 · #7 v2');
        expect(text).toContain('#7 · v2');
        expect(text).toContain('更新 2026-10-20 22:10:00');
        expect(text).toContain('正文 · 1 行');
        expect(text).toContain('单行正文');
    });

    it('db-put——摘要带库名与条目 ID；title 可空显式「（无标题）」', () => {
        const put = window.buildToolBlock(card('db-put', { lib: 'smriti', title: '甲', body: 'x' },
            dbResult('db-put', 'smriti', '条目已写入: #7', '{"id":7,"v":1}')), 'toolcard');
        expect(put.textContent).toContain('库 smriti · 条目 #7（v1）已写入');
        const noTitle = window.buildToolBlock(card('db-put', { lib: 'smriti', body: 'x' },
            dbResult('db-put', 'smriti', '条目已写入: #8', '{"id":8,"v":1}')), 'toolcard');
        expect(noTitle.textContent).toContain('写入 smriti · （无标题）');
    });

    it('失败态——回落骨架原文，机器码可见', () => {
        const node = window.buildToolBlock(card('db-put', { lib: 'smriti', title: '甲', body: 'x' },
            'ERR|DB_BODY_TOO_LONG|正文超长: 50001'), 'toolcard');
        expect(node.textContent).toContain('DB_BODY_TOO_LONG');
        expect(node.querySelector('.chat-tool').classList.contains('err')).toBe(true);
    });
});

describe('DbAdmin——库级管理渲染', () => {
    /** 管理面回执三段（无 target 时省略该键） */
    function adminResult(tool, target, summary, payload) {
        var head = '{"ok":true,"tool":"' + tool + '"' + (target ? ',"target":"' + target + '"' : '') + '}';
        return head + '\n' + summary + (payload ? '\n' + payload : '');
    }

    it('dbAdmin-libs——逐库一行（条目 / 墓碑 / 坏行 / 字节 / 创建 + 损坏标记）', () => {
        const res = adminResult('dbAdmin-libs', '', '库 2（授权内 2 / 共 3——1 个未授权已隐藏）',
            '{"libs":[{"id":"smriti","createdAt":"2026-10-21 13:10:33","entries":105,"tombstones":20,"badLines":0,"bytes":179699,"broken":false},'
            + '{"id":"probe","createdAt":"2026-10-20 10:00:00","entries":0,"tombstones":0,"badLines":2,"bytes":900,"broken":true}]}');
        const node = window.buildToolBlock(card('dbAdmin-libs', {}, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('库明细 · 2 个库');
        expect(text).toContain('列举库明细（按猫授权过滤）');
        expect(text).toContain('smriti · 条目 105 · 墓碑 20 · 坏行 0 · 175.5 KB');
        expect(text).toContain('创建 2026-10-21 13:10:33');
        expect(text).toContain('probe · 条目 0');
        expect(text).toContain('900 B');
        expect(text).toContain('⚠️ 损坏');
    });

    it('dbAdmin-libs——授权内无库时显式占位', () => {
        const res = adminResult('dbAdmin-libs', '', '库 0（授权内 0 / 共 3——3 个未授权已隐藏）', '{"libs":[]}');
        expect(window.buildToolBlock(card('dbAdmin-libs', {}, res), 'toolcard').textContent).toContain('（授权内无库）');
    });

    it('dbAdmin-stats——活跃 / 墓碑 / 坏行 / 字节一行', () => {
        const res = adminResult('dbAdmin-stats', 'a502-test', '统计 a502-test：活跃 2 / 墓碑 1 / 坏行 0 / 字节 986',
            '{"lib":"a502-test","entries":2,"tombstones":1,"badLines":0,"bytes":986}');
        const node = window.buildToolBlock(card('dbAdmin-stats', { lib: 'a502-test' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('统计 a502-test · 活跃 2 / 墓碑 1');
        expect(text).toContain('活跃 2 · 墓碑 1 · 坏行 0 · 986 B');
    });

    it('dbAdmin-update——按 ID 改条目，版本号可见', () => {
        const res = adminResult('dbAdmin-update', 'smriti', '条目已更新: #7 v2', '{"id":7,"v":2}');
        const node = window.buildToolBlock(card('dbAdmin-update', { lib: 'smriti', id: 7, body: 'y' }, res), 'toolcard');
        expect(node.textContent).toContain('更新 smriti · #7 · v2');
        expect(node.textContent).toContain('条目 #7 已更新至 v2');
    });

    it('dbAdmin-delete——按 ID 删除（墓碑保留）', () => {
        const res = adminResult('dbAdmin-delete', 'smriti', '条目已删除（墓碑保留）: #7', '{"id":7}');
        const node = window.buildToolBlock(card('dbAdmin-delete', { lib: 'smriti', id: 7 }, res), 'toolcard');
        expect(node.textContent).toContain('删除 smriti · #7');
        expect(node.textContent).toContain('条目 #7 已删除（墓碑保留，可审计）');
    });

    it('dbAdmin-reindex——条目数 / 模型 / 维度 / 耗时一行', () => {
        const res = adminResult('dbAdmin-reindex', 'smriti', '向量表已重建 smriti：条目 3 · 模型 bge-small-zh-v1.5 · 512 维 · 120ms',
            '{"lib":"smriti","entries":3,"model":"bge-small-zh-v1.5","dim":512,"ms":120}');
        const node = window.buildToolBlock(card('dbAdmin-reindex', { lib: 'smriti' }, res), 'toolcard');
        expect(node.textContent).toContain('重建向量表 smriti · 条目 3 · 512 维');
        expect(node.textContent).toContain('库 smriti · 条目 3 · 模型 bge-small-zh-v1.5 · 512 维 · 120ms');
    });

    it('失败态——授权面拒绝落 err 块且机器码可见（不空白）', () => {
        const node = window.buildToolBlock(card('dbAdmin-stats', { lib: 'x1' },
            'ERR|DB_LIB_DENIED|库未授权（x1 不在猫的 dbLibs 白名单）'), 'toolcard');
        expect(node.textContent).toContain('DB_LIB_DENIED');
        expect(node.querySelector('.chat-tool').classList.contains('err')).toBe(true);
    });
});

describe('TsCat——TS 编码工具面渲染（A294）', () => {
    /** TS 工具回执——单段 JSON（无结构化头） */
    function tsResult(o) {
        return JSON.stringify(o);
    }

    it('ts-check——折叠行读 counts，正例显式「无类型错误」', () => {
        const res = tsResult({
            ok: true, mode: 'project', tsconfig: 'tsconfig.json', files: 3,
            errors: [], warnings: [], counts: { errors: 0, warnings: 0 }
        });
        const node = window.buildToolBlock(card('ts-check', { path: 'mau:tools/ts/fixtures/tsconfig.json' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('TS 类型检查 mau:tools/ts/fixtures/tsconfig.json');
        expect(text).toContain('TS 检查 tsconfig.json · 0 错 0 警 · 3 文件');
        expect(text).toContain('（无类型错误）');
    });

    it('ts-check——负例逐条诊断（文件:行:列 TS码 消息），单文件降级标注', () => {
        const res = tsResult({
            ok: true, mode: 'single', files: 1,
            errors: [{ file: 'src/broken.ts', line: 15, col: 14, code: 2322, message: "Type 'string' is not assignable to type 'number'." }],
            warnings: [], counts: { errors: 1, warnings: 0 }
        });
        const node = window.buildToolBlock(card('ts-check', { path: 'mau:tools/ts/fixtures-err/src/broken.ts' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('1 错 0 警 · 1 文件 · 单文件');
        expect(text).toContain('src/broken.ts:15:14 TS2322');
        expect(text).toContain("Type 'string' is not assignable to type 'number'.");
    });

    it('ts-list——模块判定与逐条声明（种类 / 名称 / 签名 / 行号）', () => {
        const res = tsResult({
            ok: true, file: 'C:/x/model.ts', isModule: true, kind: 'all', total: 2,
            items: [
                { kind: 'class', name: 'EntityStore', signature: 'export class EntityStore', line: 25 },
                { kind: 'method', name: 'add', signature: 'public add(entity: Entity): void', line: 34 }
            ]
        });
        const node = window.buildToolBlock(card('ts-list', { file: 'mau:tools/ts/fixtures/src/model.ts' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('结构 model.ts · 2 项 · 模块');
        expect(text).toContain('[class] EntityStore — export class EntityStore (L25)');
        expect(text).toContain('[method] add — public add(entity: Entity): void (L34)');
    });

    it('ts-read——源码段带行号列，折叠行标区间', () => {
        const res = tsResult({
            ok: true, file: 'C:/x/model.ts', symbol: 'add', kind: 'method',
            text: '30:     /**\n31:      * 加入实体\n34:     public add(entity: Entity): void',
            range: { start: 30, end: 37 }
        });
        const node = window.buildToolBlock(card('ts-read', { file: 'mau:tools/ts/fixtures/src/model.ts', symbol: 'add' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('读取 model.ts · add · method · L30-37');
        expect(text).toContain('public add(entity: Entity): void');
    });

    it('ts-find-ref——三列命中（路径 / 行号 / 种类），无引用显式占位', () => {
        const res = tsResult({
            ok: true, file: 'C:/x/model.ts', symbol: 'makeEntity', total: 2,
            refs: [
                { file: 'src/model.ts', line: 61, col: 17, kind: 'decl' },
                { file: 'src/consumer.ts', line: 12, col: 27, kind: 'ref' }
            ]
        });
        const node = window.buildToolBlock(card('ts-find-ref', { file: 'mau:tools/ts/fixtures/src/model.ts', symbol: 'makeEntity' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('引用 makeEntity · 2 处');
        expect(text).toContain('src/model.ts:61:17: decl');
        expect(text).toContain('src/consumer.ts:12:27: ref');

        const empty = window.buildToolBlock(card('ts-find-ref', { symbol: 'nobody' }, tsResult({ ok: true, total: 0, refs: [] })), 'toolcard');
        expect(empty.textContent).toContain('（无引用）');
    });

    it('ts-patch——diff 逐行 + 诊断行；无变更显式占位', () => {
        const res = tsResult({
            ok: true, file: 'C:/x/model.ts', mode: 'replace', changedLines: 1,
            diff: ["-     return { id: id, name: 'entity-' + id };", "+     return { id: id, name: 'probe-' + id };"],
            diagnostics: [], errorCount: 0
        });
        const node = window.buildToolBlock(card('ts-patch', { file: 'mau:tools/ts/fixtures/src/model.ts', old: "x", new: "y" }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('改写 model.ts · 替换 · 1 行变更');
        expect(text).toContain("-     return { id: id, name: 'entity-' + id };");
        expect(text).toContain("+     return { id: id, name: 'probe-' + id };");

        const noChange = window.buildToolBlock(card('ts-patch', { file: 'x.ts', symbol: 's' },
            tsResult({ ok: true, mode: 'symbol', changedLines: 0, diff: [], diagnostics: [], errorCount: 0 })), 'toolcard');
        expect(noChange.textContent).toContain('（无变更）');
    });

    it('服务失败——ok:false 显式出声（不静默成空白）', () => {
        const node = window.buildToolBlock(card('ts-check', { path: 'x' },
            tsResult({ ok: false, error: 'BAD_OP', message: '未知操作：ts.check' })), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('服务失败');
        expect(text).toContain('BAD_OP');
    });

    it('ts-info——折叠行读 strict 与规模，输出展开严格族 / 范围 / 未设置项', () => {
        const res = tsResult({
            ok: true, tsconfig: 'C:/x/tsconfig.json', extendsChain: ['C:/x/tsconfig.json'],
            strict: true, strictExplicit: true,
            strictFamily: { noImplicitAny: true, strictNullChecks: true, noImplicitThis: false },
            unset: ['exclude'], target: 'ES2020', module: 'CommonJS', moduleResolution: 'Node10',
            lib: [], types: [], include: ['src/**/*.ts'], exclude: [], baseUrl: '', paths: {},
            files: 3, nodeModulesInScope: 0, skipLibCheck: false, esModuleInterop: false
        });
        const node = window.buildToolBlock(card('ts-info', { path: 'mau:tools/ts/fixtures/tsconfig.json' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('口径 tsconfig.json · strict · 3 文件');
        expect(text).toContain('true（显式）');
        expect(text).toContain('noImplicitThis');
        expect(text).toContain('exclude (未设置)');
    });

    it('ts-lint——合计行 + 逐条命中（文件:行 [规则] 说明 ｜ 摘录）', () => {
        const res = tsResult({
            ok: true, mode: 'project', tsconfig: 'C:/x/tsconfig.json', files: 10,
            rules: ['any', 'empty-catch'], counts: { any: 1, 'empty-catch': 1 }, total: 2,
            items: [{ file: 'src/a.ts', line: 12, rule: 'any', note: '显式 any', excerpt: 'const v: any = 1;' }]
        });
        const node = window.buildToolBlock(card('ts-lint', { path: 'mau:tools/ts/fixtures/tsconfig.json' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('松散扫描 tsconfig.json · 2 条 · 10 文件');
        expect(text).toContain('合计 2 条');
        expect(text).toContain('src/a.ts:12 [any]');
        expect(text).toContain('const v: any = 1;');
    });

    it('ts-test——通过率；失败态出用例明细（ok:false 无 error 仍渲正常段）', () => {
        const green = tsResult({ ok: true, runner: 'vitest', files: 14, cases: 245, passed: 245, failed: 0, skipped: 0, failures: [], elapsedMs: 3461 });
        const okNode = window.buildToolBlock(card('ts-test', { path: 'mau:CatHome4/html/tests' }, green), 'toolcard');
        expect(okNode.textContent).toContain('245/245 通过');
        expect(okNode.textContent).toContain('（无失败用例）');

        const red = tsResult({ ok: false, runner: 'vitest', files: 15, cases: 246, passed: 245, failed: 1, skipped: 0, failures: ['FAIL  unit/x.test.mjs > probe > 必然失败 :: AssertionError: expected 1 to be 2'], elapsedMs: 4244 });
        const redNode = window.buildToolBlock(card('ts-test', { path: 'mau:CatHome4/html/tests' }, red), 'toolcard');
        expect(redNode.textContent).toContain('1 失败');
        expect(redNode.textContent).toContain('必然失败');
        expect(redNode.textContent).toContain('AssertionError');
    });

    it('ts-format——差异规模 + 逐文件；零差异显式占位', () => {
        const res = tsResult({ ok: true, mode: 'check', files: 10, changedFiles: 1, changedLines: 2, indent: 'space 4', items: [{ file: 'src/a.ts', changedLines: 2, written: false }] });
        const node = window.buildToolBlock(card('ts-format', { path: 'mau:tools/ts/fixtures/tsconfig.json' }, res), 'toolcard');
        expect(node.textContent).toContain('1 文件差异');
        expect(node.textContent).toContain('src/a.ts · 2 行差异');
        expect(node.textContent).toContain('space 4');

        const zero = window.buildToolBlock(card('ts-format', { path: 'x/tsconfig.json' },
            tsResult({ ok: true, mode: 'check', files: 10, changedFiles: 0, changedLines: 0, indent: '（未发现 .editorconfig——缩进不动）', items: [] })), 'toolcard');
        expect(zero.textContent).toContain('（零差异——无需规整）');
    });
});

describe('GroupCat——群聊 / 派单工具（A306）', () => {
    it('group-info——成员逐行（显示名 / key / 角色）', () => {
        const res = '{"ok":true,"tool":"group-info","target":"猫窝施工大队","items":2,"project":"CatHome4","enabled":true,"msgCount":6,"lastSeq":6,"lastAt":0}'
            + '\n猫窝施工大队 | 2 名成员 · 消息 6 条 · 最新 #6'
            + '\n· 猫窝程序员（k1） — 管理员 / 订阅'
            + '\n· GroupTest（k2）';
        const node = window.buildToolBlock(card('group-info', { group: '猫窝施工大队' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('2 名成员');
        expect(text).toContain('猫窝程序员（k1） — 管理员 / 订阅');
        expect(text).toContain('GroupTest（k2）');
    });

    it('group-inbox——逐条列（#seq / 类型 / 发方 → 收方 / 摘要）', () => {
        const res = '{"ok":true,"tool":"group-inbox","target":"猫窝施工大队","items":2,"lastSeq":6}'
            + '\n猫窝施工大队 | 2 条 · 最新 #6'
            + '\n#5 [派单] 猫窝程序员 → GroupTest · 任务：只回一句话 第二行'
            + '\n#6 [回执] GroupTest · A306 回执 OK（关联 5）';
        const node = window.buildToolBlock(card('group-inbox', { group: '猫窝施工大队', after: 4 }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('2 条');
        expect(text).toContain('#5 [派单] 猫窝程序员 → GroupTest');
        expect(text).toContain('#6 [回执] GroupTest');
    });

    it('group-delegate——落位序号与正文摘要进折叠行，两行交付说明（派活并唤醒）', () => {
        const res = '{"ok":true,"tool":"group-delegate","target":"猫窝施工大队","seq":7,"to":"k2"}'
            + '\n猫窝施工大队 | 已派单 → GroupTest · #7';
        const node = window.buildToolBlock(card('group-delegate', { group: '猫窝施工大队', to: 'k2', text: '干活' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('派活 → k2 ·「干活」 · #7 已唤醒');
        expect(text).toContain('已入组 #7');
        expect(text).toContain('已唤醒 k2');
    });

    it('group-delegate——派单正文逐行进输入段，折叠行给一句摘要（A423）', () => {
        const body = '任务：修 A423 前端渲染\n交付判据：正文可见\n相关文件：group-delegate.js';
        const node = window.buildToolBlock(card('group-delegate', { group: '猫窝施工大队', to: 'k2', text: body },
            '{"ok":true,"tool":"group-delegate","target":"猫窝施工大队","seq":9,"to":"k2"}\n猫窝施工大队 | 已派单'), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('正文 │ 任务：修 A423 前端渲染');
        expect(text).toContain('正文 │ 交付判据：正文可见');
        expect(text).toContain('正文 │ 相关文件：group-delegate.js');
        expect(text).toContain('正文 ' + body.length + ' 字符');
        expect(text).toContain('「任务：修 A423 前端渲染 交付判据：正文可见');
        expect(text).toContain('#9 已唤醒');
    });

    it('group-delegate——长正文摘要截断加省略号，全文仍在输入段', () => {
        const body = '一'.repeat(60);
        const node = window.buildToolBlock(card('group-delegate', { group: '猫窝施工大队', to: 'k2', text: body },
            '{"ok":true,"tool":"group-delegate","target":"猫窝施工大队","seq":10,"to":"k2"}\n猫窝施工大队 | 已派单'), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('「' + '一'.repeat(40) + '…」');
        expect(text).toContain('正文 │ ' + body);
    });

    it('group-post——发言只记流水（不唤醒任何人）；失败态机器码可见', () => {
        const ok = window.buildToolBlock(card('group-post', { group: '猫窝施工大队', text: '讨论' },
            '{"ok":true,"tool":"group-post","target":"猫窝施工大队","seq":8}\n猫窝施工大队 | 已记 #8'), 'toolcard');
        expect(ok.textContent).toContain('#8');
        expect(ok.textContent).toContain('不唤醒任何人');

        const err = window.buildToolBlock(card('group-delegate', { group: '猫窝施工大队', to: 'x', text: 'y' },
            'ERR|GROUP_NOT_MEMBER|调用者不是本组成员: k9'), 'toolcard');
        expect(err.textContent).toContain('GROUP_NOT_MEMBER');
    });
});

describe('QqBotCat——QQ 机器人通道四件（A392）', () => {
    it('qqbot-send——目标群进意图行，折叠行读投递结果，正文逐行', () => {
        const res = '猫窝 · CCAEC46C | 主动消息已投递\n机器人: CatHome · 群内主动发言权限: 允许';
        const node = window.buildToolBlock(card('qqbot-send', { text: '今天继续推进 A392', group: '猫窝', bot: 'CatHome' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('机器人 CatHome');
        expect(text).toContain('群 猫窝');
        expect(text).toContain('正文 今天继续推进 A392');
        expect(text).toContain('QQ 发言 猫窝 · 已投递');
        expect(text).toContain('主动消息已投递');
        expect(text).toContain('机器人: CatHome');
    });

    it('qqbot-send——缺 bot 时意图行显式标注必填（A415 去默认机器人）', () => {
        const node = window.buildToolBlock(card('qqbot-send', { text: 'hi', group: '猫窝' }, 'ERR|BAD_ARGS|缺参数 bot（必填：text bot）'), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('机器人 （缺失——必填）');
        expect(text).toContain('缺参数 bot');
    });

    it('qqbot-send——失败态机器码可见（不静默成空白）', () => {
        const res = 'ERR|QQBOT_NOT_BOUND|调用者猫无 QQ 绑定（cat1）——先在控制台「猫配置」里绑定机器人\n目标: 猫窝';
        const node = window.buildToolBlock(card('qqbot-send', { text: 'hi', group: '猫窝' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('QQ 发言 猫窝 · 失败');
        expect(text).toContain('QQBOT_NOT_BOUND');
    });

    it('qqbot-info——折叠行读绑定机器人，正文保留通道与开关行', () => {
        const res = 'QQBot 通道 · 猫: cat1\n· 绑定 4f2a · 收信 开 · 发言 开 · 渠道 （不限制——目录内全部群）\n· CatHome（默认）· production · 已连接 · 群: 猫窝';
        const node = window.buildToolBlock(card('qqbot-info', {}, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('QQBot 通道 · 绑定 4f2a');
        expect(text).toContain('收信 开');
        expect(text).toContain('已连接');
    });

    it('qqbot-botinfo——首行汇总进折叠行，逐群列条目', () => {
        const res = 'QQBot | CatHome · AppID 1020xxxx · 群 2 个\n· 猫窝 · CCAEC46C · 角色: member · 收信: 全部 · 主动发言: 允许 · 最近: 2026-11-17\n· 测试群 · 11AA22BB · ⚠️ 未确认（刷新失败于 2026-11-16，可能已退群或接口无权限；可用 action=remove 清理） · 最近: —\n发言白名单: 未限制（目录内全部可发）';
        const node = window.buildToolBlock(card('qqbot-botinfo', { bot: '' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('机器人详情 默认机器人 · 群 2 个');
        expect(text).toContain('猫窝 · CCAEC46C');
        expect(text).toContain('未确认');
        expect(text).toContain('发言白名单');
    });

    it('qqbot-groups——alias 动作单行结果，折叠行标动作', () => {
        const res = '别名已设置: 猫窝 → 窝';
        const node = window.buildToolBlock(card('qqbot-groups', { action: 'alias', group: '猫窝', alias: '窝' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('动作 alias');
        expect(text).toContain('群 猫窝');
        expect(text).toContain('别名 窝');
        expect(text).toContain('群目录 alias');
        expect(text).toContain('别名已设置');
    });

    it('qqbot-groups——refresh 汇总进折叠行，逐群结果与成功行保留', () => {
        const res = '刷新官方状态 · CatHome · 群 2 个\n· 猫窝 · CCAEC46C → 已刷新\n· 测试群 · 11AA22BB → 未确认（官方接口不可用——可能已退群或接口无权限；可用 action=remove 清理）\n成功 1 / 2';
        const node = window.buildToolBlock(card('qqbot-groups', { action: 'refresh' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('群目录 refresh · 成功 1 / 2');
        expect(text).toContain('已刷新');
        expect(text).toContain('未确认');
    });
});

describe('WwCat——狼人杀三件（A422）', () => {
    /** 牌面视图样本——GameStateView（本体按视角裁剪） */
    const STATE = {
        gameId: 'g7', phase: 'daySpeech', turn: 2, speechRound: 1, speechRounds: 3,
        me: { displayName: '又又', role: 'werewolf', isAlive: true },
        alivePlayers: [{ displayName: '又又' }, { displayName: 'KS' }, { displayName: '雾理莎' }],
        legalActions: [
            { action: 'speak', textMaxLength: 200 },
            { action: 'vote', targetNames: ['KS', '雾理莎'] }
        ],
        privateKnowledge: {
            teammateNames: ['KS'],
            seerResults: [{ targetName: '雾理莎', isWerewolf: false }]
        }
    };

    it('ww-state——阶段 / 我是谁 / 存活 / 可做 / 私有逐段摊平，折叠行读阶段与人', () => {
        const node = window.buildToolBlock(card('ww-state', {}, JSON.stringify(STATE)), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('牌面 · 白天发言 · 第 2 轮 · 又又');
        expect(text).toContain('存活 3 人');
        expect(text).toContain('又又 · 狼人 · 存活');
        expect(text).toContain('又又 / KS / 雾理莎');
        expect(text).toContain('发言（speak）');
        expect(text).toContain('正文 ≤200 字');
        expect(text).toContain('投票（vote） → KS / 雾理莎');
        expect(text).toContain('狼队友 KS');
        expect(text).toContain('雾理莎=好人');
    });

    it('ww-state——legalActions 为空时显式「只能等」，不静默留白', () => {
        const state = { gameId: 'g7', phase: 'night', turn: 2, me: { displayName: '又又', role: 'witch', isAlive: true }, alivePlayers: [{ displayName: '又又' }], legalActions: [] };
        const node = window.buildToolBlock(card('ww-state', {}, JSON.stringify(state)), 'toolcard');
        expect(node.textContent).toContain('只能等');
    });

    it('ww-state——失败态机器码可见（不走摊平，不吞错误）', () => {
        const node = window.buildToolBlock(card('ww-state', {}, 'ERR|WW_UNREACHABLE|HttpRequestException: 连接被拒绝'), 'toolcard');
        expect(node.textContent).toContain('WW_UNREACHABLE');
        expect(node.textContent).toContain('连接被拒绝');
    });

    it('ww-whoami——单行（局号 / 座位 / 角色 / 生死），折叠行读座位', () => {
        const res = '{"gameId":"g7","displayName":"雾理莎","role":"seer","isAlive":false}';
        const node = window.buildToolBlock(card('ww-whoami', {}, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('我是 雾理莎 · 预言家');
        expect(text).toContain('局号    g7');
        expect(text).toContain('角色 预言家');
        expect(text).toContain('出局');
    });

    it('ww-act——受理序号进折叠行，回执带下一手摘要', () => {
        const res = JSON.stringify({
            accepted: true, seq: 12,
            state: { phase: 'dayVote', turn: 2, legalActions: [{ action: 'vote', targetNames: ['KS'] }, { action: 'abstain' }] }
        });
        const node = window.buildToolBlock(card('ww-act', { action: 'speak', text: '我觉得 KS 有问题' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('发言（speak）');
        expect(text).toContain('已受理 #12');
        expect(text).toContain('正文 10 字符');
        expect(text).toContain('牌面    投票 · 第 2 轮');
        expect(text).toContain('可做 投票（vote） / 弃票（abstain）');
    });

    it('ww-act——目标座位名进折叠行；失败态机器码与被拒原因可见', () => {
        const ok = window.buildToolBlock(card('ww-act', { action: 'vote', target: 'KS' },
            '{"accepted":true,"seq":13}'), 'toolcard');
        expect(ok.textContent).toContain('投票（vote） → KS');

        const err = window.buildToolBlock(card('ww-act', { action: 'vote', target: '不存在' },
            'ERR|WW_TARGET_INVALID|目标座位不存在: 不存在\n当前牌面：{"phase":"dayVote"}'), 'toolcard');
        expect(err.textContent).toContain('WW_TARGET_INVALID');
        expect(err.textContent).toContain('目标座位不存在');
    });
});

describe('PyCat——py 四件回执解析（A439 渲染补全）', () => {
    it('py-run——同步回执：权威行数 / 脚本路径 / stdout+stderr 分段', () => {
        const res = JSON.stringify({
            exit: 0, timeout: false,
            stdout: 'line 1\nline 2', stderr: 'warn x',
            stdoutLines: 2, stderrLines: 1,
            outTruncated: false, errTruncated: false, drained: true,
            elapsedMs: 75, script: 'C:\\mau\\tools\\pyprobe\\probe.py'
        });
        const node = window.buildToolBlock(card('py-run', { script: 'mau:tools/pyprobe/probe.py', args: '--mode big' }, res), 'toolcard');
        const text = node.textContent;
        expect(text).toContain('运行 py 脚本 mau:tools/pyprobe/probe.py --mode big');
        expect(text).toContain('超时 30s（默认）');
        expect(text).toContain('耗时 0.1s · stdout 2 行 / stderr 1 行');
        expect(text).toContain('脚本 C:\\mau\\tools\\pyprobe\\probe.py');
        expect(text).toContain('line 1');
        expect(text).toContain('stderr │ warn x');
    });

    it('py-run——超时 / 截断 / 排空不完整显式标注；空输出占位', () => {
        const res = JSON.stringify({
            exit: -1, timeout: true, stdout: '', stderr: '',
            stdoutLines: 0, stderrLines: 0,
            outTruncated: true, errTruncated: false, drained: false,
            elapsedMs: 1036, script: 'C:\\x.py'
        });
        const text = window.buildToolBlock(card('py-run', { script: 'x.py', timeout_ms: 1000 }, res), 'toolcard').textContent;
        expect(text).toContain('超时 1s');
        expect(text).toContain('超时终止');
        expect(text).toContain('输出截断');
        expect(text).toContain('排空不完整');
        expect(text).toContain('（无输出）');
    });

    it('py-run-async——任务号 / pid / 固定超时 / 状态 / 脚本路径', () => {
        const res = JSON.stringify({
            id: 'py-6', pid: 33604, script: 'C:\\mau\\tools\\pyprobe\\probe.py',
            state: 'running', startedAt: 25927375, timeoutMs: 120000
        });
        const text = window.buildToolBlock(card('py-run-async', { script: 'mau:tools/pyprobe/probe.py' }, res), 'toolcard').textContent;
        expect(text).toContain('异步运行 py 脚本 mau:tools/pyprobe/probe.py');
        expect(text).toContain('已提交 py-6');
        expect(text).toContain('任务 py-6 已提交 · pid 33604 · 超时 120s · 状态 running');
        expect(text).toContain('用 py-list 查看运行时长与状态');
    });

    it('py-list——运行中带参数与已运行时长；已完成带 exit/耗时/行数/截断；上限行', () => {
        const res = JSON.stringify({
            running: [{ id: 'py-2', script: 'C:\\mau\\probe.py', args: '--mode sleep --ms 20000', pid: 8120, elapsedMs: 6406 }],
            finished: [
                { id: 'py-1', script: 'C:\\mau\\probe.py', exit: 0, timeout: false, elapsedMs: 5047, stdoutLines: 1, stderrLines: 0, truncated: false },
                { id: 'py-3', script: 'C:\\mau\\probe.py', exit: 2, timeout: false, elapsedMs: 47, stdoutLines: 0, stderrLines: 1, truncated: true }
            ],
            runningLimit: 24, finishedCapacity: 48
        });
        const text = window.buildToolBlock(card('py-run-list', {}, res), 'toolcard').textContent;
        expect(text).toContain('运行中 1 / 已完成 2');
        expect(text).toContain('▶ py-2 · probe.py · 已运行 6.4s · pid 8120 · --mode sleep --ms 20000');
        expect(text).toContain('■ py-1 · probe.py · exit 0 · 耗时 5.0s · 输出 1/0 行');
        expect(text).toContain('■ py-3 · probe.py · exit 2 · 耗时 0.0s · 输出 0/1 行 · ⚠️ 截断');
        expect(text).toContain('上限 运行 24 / 保留 48');
    });

    it('py-list——空清单显式占位（不出上限行）', () => {
        const text = window.buildToolBlock(card('py-run-list', {}, JSON.stringify({ running: [], finished: [], runningLimit: 24, finishedCapacity: 48 })), 'toolcard').textContent;
        expect(text).toContain('（当前无 py 任务）');
        expect(text).not.toContain('上限 运行');
    });

    it('py-get——运行中状态 + note；已完成全量（权威行数 / exit / 脚本）', () => {
        const running = window.buildToolBlock(card('py-run-get', { id: 'py-2' }, JSON.stringify({
            id: 'py-2', state: 'running', pid: 8120, script: 'C:\\mau\\probe.py',
            elapsedMs: 6734, note: '任务仍在运行——完成后再拉取'
        })), 'toolcard');
        const rtext = running.textContent;
        expect(rtext).toContain('py 回执 py-2 · 运行中');
        expect(rtext).toContain('任务 py-2 仍在运行 · 已运行 6.7s · pid 8120');
        expect(rtext).toContain('任务仍在运行——完成后再拉取');

        const done = window.buildToolBlock(card('py-run-get', { id: 'py-6' }, JSON.stringify({
            id: 'py-6', state: 'finished', script: 'C:\\mau\\probe.py',
            exit: 0, timeout: false, elapsedMs: 62,
            stdout: 'a439-async-ok', stderr: '',
            stdoutLines: 1, stderrLines: 0,
            outTruncated: false, errTruncated: false, drained: true
        })), 'toolcard');
        const dtext = done.textContent;
        expect(dtext).toContain('py 回执 py-6 · exit 0');
        expect(dtext).toContain('任务 py-6 完成 · exit 0 · 耗时 0.1s · stdout 1 行 / stderr 0 行');
        expect(dtext).toContain('a439-async-ok');
    });

    it('失败态——ERR 前缀走错误渲染，机器码可见（四件同族）', () => {
        const err = window.buildToolBlock(card('py-run-get', { id: 'py-999' }, 'ERR|PY_JOB_NOT_FOUND|任务不存在或已被拉取：py-999'), 'toolcard');
        expect(err.textContent).toContain('PY_JOB_NOT_FOUND');
        expect(err.querySelector('.chat-tool').classList.contains('err')).toBe(true);
    });
});

describe('PyCat——py 书写八件渲染（A450：回执摊平 + 图标随 cs/ts 惯例）', () => {
    it('图标口径——执行面四件蟒蛇 / 书写八件吃骨架图标（与 cs/ts 同款）', () => {
        const exec = ['py-run', 'py-run-async', 'py-run-list', 'py-run-get'];
        for (const n of exec) {
            const d = window.toolDeclOf(n);
            expect(d && d.icon, n).toBe('🐍');
        }
        const write = ['py-info', 'py-check', 'py-list', 'py-read', 'py-find-ref', 'py-patch', 'py-docstring', 'py-lint'];
        for (const n of write) {
            const d = window.toolDeclOf(n);
            expect(d && d.icon, n).toBeUndefined();
            expect(window.toolIconOf(n), n).toBe(window.iconOf(n));
            expect(window.toolIconOf(n), n).not.toBe('🐍');
        }
        expect(window.toolIconOf('py-check')).toBe('🩺');
        expect(window.toolIconOf('py-lint')).toBe('🩺');
        expect(window.toolIconOf('py-docstring')).toBe('🩺');
        expect(window.toolIconOf('py-list')).toBe('📂');
        expect(window.toolIconOf('py-read')).toBe('🔢');
        expect(window.toolIconOf('py-find-ref')).toBe('🔍');
        expect(window.toolIconOf('py-patch')).toBe('📝');
        expect(window.toolIconOf('py-info')).toBe('🧩');
        expect(window.toolIconOf('cs-check')).toBe(window.toolIconOf('py-check'));
        expect(window.toolIconOf('ts-list')).toBe(window.toolIconOf('py-list'));
        expect(window.toolIconOf('ts-lint')).toBe(window.toolIconOf('py-lint'));
    });

    it('py-check——计数行 + 逐条诊断（file:line:col [code] message）', () => {
        const res = JSON.stringify({
            ok: true, files: 1, errors: 1,
            diagnostics: [{ file: 'probe.py', line: 12, col: 5, code: 'PY_SYNTAX', message: 'invalid syntax' }]
        });
        const text = window.buildToolBlock(card('py-check', { path: 'mau:tools/x.py' }, res), 'toolcard').textContent;
        expect(text).toContain('py 语法诊断 · mau:tools/x.py');
        expect(text).toContain('诊断 1 文件 · 1 处语法错');
        expect(text).toContain('probe.py:12:5 [PY_SYNTAX] invalid syntax');
    });

    it('py-check——零错显式占位', () => {
        const res = JSON.stringify({ ok: true, files: 1, errors: 0, diagnostics: [] });
        const text = window.buildToolBlock(card('py-check', { path: 'x.py' }, res), 'toolcard').textContent;
        expect(text).toContain('（无语法错）');
    });

    it('py-lint——合计行 + 逐条命中 + 截断显式', () => {
        const res = JSON.stringify({
            ok: true, total: 2, truncated: true,
            items: [
                { file: 'a.py', line: 3, col: 1, code: 'F401', message: 'imported but unused' },
                { file: 'a.py', line: 9, col: 5, code: 'E711', message: 'comparison to None' }
            ]
        });
        const text = window.buildToolBlock(card('py-lint', { path: 'mau:tools' }, res), 'toolcard').textContent;
        expect(text).toContain('合计 2 处问题');
        expect(text).toContain('a.py:3:1 [F401] imported but unused');
        expect(text).toContain('a.py:9:5 [E711] comparison to None');
        expect(text).toContain('已截断');
    });

    it('py-docstring——缺口逐条（kind name + missing 列表）', () => {
        const res = JSON.stringify({
            ok: false, files: 1, total: 1,
            items: [{ file: 'probe.py', line: 27, kind: 'function', name: 'main', missing: ['Returns'] }]
        });
        const text = window.buildToolBlock(card('py-docstring', { path: 'mau:tools/pyprobe/probe.py' }, res), 'toolcard').textContent;
        expect(text).toContain('扫描 1 文件 · 1 处 docstring 缺口');
        expect(text).toContain('probe.py:27 [function main] 缺 Returns');
    });

    it('py-list——符号逐条带行号区间与签名', () => {
        const res = JSON.stringify({
            ok: true, count: 1,
            items: [{ kind: 'function', name: 'main', signature: 'def main()', line: 27, endLine: 59 }]
        });
        const text = window.buildToolBlock(card('py-list', { path: 'mau:tools/pyprobe/probe.py' }, res), 'toolcard').textContent;
        expect(text).toContain('1 项符号');
        expect(text).toContain('L27–59 [function] def main()');
    });

    it('py-read——概览：行数 / docstring / imports / 符号（end_line 兼容）', () => {
        const res = JSON.stringify({
            ok: true, file: 'C:/x/probe.py', module: true, lines: 63, count: 1,
            docstring: 'pyprobe —— 跑测脚本',
            imports: ['   16: import argparse'],
            symbols: [{ kind: 'function', name: 'main', signature: 'def main()', line: 27, end_line: 59 }]
        });
        const text = window.buildToolBlock(card('py-read', { file: 'mau:tools/pyprobe/probe.py' }, res), 'toolcard').textContent;
        expect(text).toContain('文件 probe.py · 63 行');
        expect(text).toContain('L27–59 [function] def main()');
    });

    it('py-read——符号模式：source 原样逐行（行号标注保留）', () => {
        const res = JSON.stringify({
            ok: true, file: 'C:/x/probe.py', symbol: 'main', startLine: 27, endLine: 28,
            lines: 2, source: '   27: def main():\n   28:     pass'
        });
        const text = window.buildToolBlock(card('py-read', { file: 'mau:tools/pyprobe/probe.py', symbol: 'main' }, res), 'toolcard').textContent;
        expect(text).toContain('def main():');
        expect(text).toContain('27');
    });

    it('py-find-ref——合计行 + 逐条位置与 kind', () => {
        const res = JSON.stringify({
            ok: true, symbol: 'main', scanned: 1, total: 2,
            items: [{ file: 'probe.py', line: 27, kind: 'decl' }, { file: 'probe.py', line: 63, kind: 'ref' }]
        });
        const text = window.buildToolBlock(card('py-find-ref', { path: 'mau:tools/pyprobe', symbol: 'main' }, res), 'toolcard').textContent;
        expect(text).toContain('2 处引用 · 扫描 1 文件');
        expect(text).toContain('probe.py:27 [decl]');
        expect(text).toContain('probe.py:63 [ref]');
    });

    it('py-info——解释器 / 依赖 / 目标 / ruff 口径摊平', () => {
        const res = JSON.stringify({
            ok: true, python: '3.12.10', executable: 'C:\\py\\python.exe', protocol: 'a442',
            deps: { libcst: '1.9.0', ruff: '0.17.7' }, depsMissing: [],
            target: { base: 'C:/x/tools', count: 3, files: ['a.py'] },
            ruff: { select: 'E,W,F', ignore: 'E501', targetVersion: 'py312' }
        });
        const text = window.buildToolBlock(card('py-info', { path: 'mau:tools' }, res), 'toolcard').textContent;
        expect(text).toContain('Python 3.12.10 · 协议 a442');
        expect(text).toContain('依赖 libcst 1.9.0 / ruff 0.17.7');
        expect(text).toContain('目标 C:/x/tools · 3 文件');
        expect(text).toContain('ruff E,W,F · 忽略 E501 · 目标 py312');
    });

    it('失败态——ok:false 走错误码与消息一行（书写面同族）', () => {
        const res = JSON.stringify({ ok: false, error: 'PY_SYMBOL_NOT_FOUND', message: '符号不存在: foo' });
        const text = window.buildToolBlock(card('py-patch', { file: 'x.py', symbol: 'foo' }, res), 'toolcard').textContent;
        expect(text).toContain('PY_SYMBOL_NOT_FOUND');
        expect(text).toContain('符号不存在: foo');
    });
});
