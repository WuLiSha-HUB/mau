package bricks

// VISION 积木——VisionCat 工具执行面（图片插入主干 · 看图）。
//
// 语义：image.inject 只做参数校验 + 登记回执；图片由宿主批后段合并注入一条 user 消息
// （host/session FlushImageInjections），本积木不触前文。
// 看图 = 主模型自带视觉（原图进前文直接看）——不再走独立视觉模型通道。
// 域门禁（timeback 域类型白名单）归宿主派发面判定，积木不重复判定。

// 工具名常量（A214 头的 tool 字段）。
const toolImageInject = "image-inject"

// imageInjectBudgetNotice 登记回执的预算提示（G23）——「已登记」不等于图到了。
//
// 被摘的图只在请求体里留「图片已省略」占位，工具面原本无声；这段提示与宿主
// 摘图时的 systemauto 一起，把「回执 OK ≠ 图送达」变成可见事实。
const imageInjectBudgetNotice = "\n[预算] 回执 OK ≠ 图一定送达——同批 5 张以上或单张 >1 MB 时，请求体预算会摘掉最早的图（同一消息保留最新）；" +
	"被摘时宿主另发一条可见提示，请求体内留「图片已省略」占位"

// ImageGate 是图片通道可用性判定——宿主 LLM 面的图片通道降级态（nil = 不判定）。
//
// 语义：主模型请求体里的图像内容块发不出去时（本地网关请求体上限 / 对端断连），
// image-inject 直接拒绝并提示绕行——不让「已登记」的假回执把模型拖进重试死路。
type ImageGate interface {
	// ImageChannelDown 返回（降级原因, 是否降级中）
	ImageChannelDown() (string, bool)
}

// ImageInject 执行 image.inject 工具——图片插入主干（登记回执；宿主批后段执行实际注入）。
//
// 自动回避：图片通道降级期直接拒绝（ERR|VISION_UNAVAILABLE + 绕行提示），不发登记回执
// ——否则批后段会把图注入前文，下一轮请求又撞同一堵墙（判例 2026-11-14 图片请求超网关上限）。
func ImageInject(gate ImageGate, argsJSON string) (string, bool) {
	if badArgs := Validate(argsJSON, "path", "path", "", ""); badArgs != "" {
		return badArgs, false
	}
	path := Get(argsJSON, "path")
	if path == "" {
		return "ERR|BAD_ARGS|缺少参数 path", false
	}
	if gate != nil {
		if reason, down := gate.ImageChannelDown(); down {
			return "ERR|VISION_UNAVAILABLE|当前图片通道不可用（" + truncateReason(reason) +
				"）——请绕行：本轮不要再用 image-inject，改用文字线索或让用户确认；恢复后自动可用", false
		}
	}
	head := MetaHeadFields(toolImageInject, true, path, -1, nil)
	return head + "\n" + path + " | 已登记（宿主批后段注入）" + imageInjectBudgetNotice, true
}

// truncateReason 错误原因截断——按 rune 截 120 字（守卫回执不因长错误膨胀）。
func truncateReason(text string) string {
	const limit = 120
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
