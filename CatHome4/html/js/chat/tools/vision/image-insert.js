// ═══════════════════════════════════════════
// chat/tools/vision/image-insert.js —— image-insert / 图片插入主干（VisionCat · A432）
// 声明：专属图标 🖼️ + 输入图片预览（被插入的图直接看得见）+ 折叠行自然语言；段结构归骨架 `text`。
// 与 image-inject 同形（同一注入链、同一渲染面）——差异只在可用域：image-inject 域内 / image-insert 域外。
// ═══════════════════════════════════════════

toolDecl('image-insert', {
    icon: '🖼️',
    inputImages: function (a) {
        if (!a || !a.path) {
            return [];
        }
        return [a.path];
    },
    inputLines: function (a) {
        return ['插入主干 ' + ovText(a.path)];
    },
    headline: function (a, r) {
        return '已插入主干 · ' + ovShort(a.path);
    }
});
