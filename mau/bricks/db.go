package bricks

// 条目库积木——DB v2（对齐 C# 2.0.416 Bricks/DB BRIK-DB-002..011）：
// DbCat 三件（db.put / db.search / db.get）与 DbAdmin 五件（dbAdmin.libs / dbAdmin.stats /
// dbAdmin.update / dbAdmin.delete / dbAdmin.reindex）。
//
// 参数面零容忍 → 服务注入检查（未注入报 ERR|DB_NO_SERVICE）→ 服务层调用 →
// 回执文本由 Result.ToolText 单点产出（头 + 摘要 + 载荷）。授权判定在服务层（唯一判定点）——
// 积木只透传 catId（宿主保留键，参数面放行）。

import (
	"encoding/json"
	"strconv"
	"strings"

	"cathome5/mau/db"
)

// DbPut 执行 db.put——新增条目（lib / title / body；标题可空）。
func DbPut(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib title body", "lib body", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	title := Get(argsJSON, "title")
	body := Get(argsJSON, "body")
	if lib == ParseFail || title == ParseFail || body == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败（超长正文请精简后重试）", false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Put(lib, title, body, Get(argsJSON, "catId"))
	return call.ToolText("db-put", lib), call.OK
}

// DbSearch 执行 db.search——检索条目（lib / keyword / limit / offset / order）。
func DbSearch(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib keyword limit offset order", "lib", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	keyword := Get(argsJSON, "keyword")
	limitText := Get(argsJSON, "limit")
	offsetText := Get(argsJSON, "offset")
	order := Get(argsJSON, "order")
	if lib == ParseFail || keyword == ParseFail || limitText == ParseFail || offsetText == ParseFail || order == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败", false
	}
	limit := 0
	if limitText != "" {
		parsed, ok := parseIntStrict(limitText)
		if !ok {
			return "ERR|BAD_ARGS|limit 非整数: " + limitText, false
		}
		// [参数面] 越界即拒——非法值与「未传」必须可分（缺省只在 limitText 为空时生效）
		if parsed < 1 || parsed > 200 {
			return "ERR|BAD_ARGS|limit 越界（1–200）: " + limitText, false
		}
		limit = parsed
	}
	offset := 0
	if offsetText != "" {
		parsed, ok := parseIntStrict(offsetText)
		if !ok {
			return "ERR|BAD_ARGS|offset 非整数: " + offsetText, false
		}
		if parsed < 0 {
			return "ERR|BAD_ARGS|offset 不能为负: " + offsetText, false
		}
		offset = parsed
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Search(lib, keyword, limit, offset, order, Get(argsJSON, "catId"))
	return call.ToolText("db-search", lib), call.OK
}

// DbGet 执行 db.get——按 ID 取单条全文（lib / id）。
func DbGet(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib id", "lib id", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	idText := Get(argsJSON, "id")
	if lib == ParseFail || idText == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败", false
	}
	id, ok := parseIntStrict(idText)
	if !ok || id <= 0 {
		return "ERR|BAD_ARGS|id 须为正整数: " + idText, false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Get(lib, id, Get(argsJSON, "catId"))
	return call.ToolText("db-get", lib), call.OK
}

// DbAdminLibs 执行 dbAdmin.libs——库级明细（无参数）。
func DbAdminLibs(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "", "", "", ""); bad != "" {
		return bad, false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.ListLibsDetail(Get(argsJSON, "catId"))
	return call.ToolText("dbAdmin-libs", ""), call.OK
}

// DbAdminStats 执行 dbAdmin.stats——单库统计（lib）。
func DbAdminStats(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib", "lib", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	if lib == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败", false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Stats(lib, Get(argsJSON, "catId"))
	return call.ToolText("dbAdmin-stats", lib), call.OK
}

// DbAdminUpdate 执行 dbAdmin.update——按 ID 改条目（lib / id；body 与 title 至少一项）。
func DbAdminUpdate(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib id body title", "lib id", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	idText := Get(argsJSON, "id")
	body := Get(argsJSON, "body")
	title := Get(argsJSON, "title")
	if lib == ParseFail || idText == ParseFail || body == ParseFail || title == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败（超长正文请精简后重试）", false
	}
	id, ok := parseIntStrict(idText)
	if !ok || id <= 0 {
		return "ERR|BAD_ARGS|id 须为正整数: " + idText, false
	}
	hasBody := hasArg(argsJSON, "body")
	hasTitle := hasArg(argsJSON, "title")
	if !hasBody && !hasTitle {
		return "ERR|BAD_ARGS|body 与 title 至少给一项", false
	}
	var bodyArg, titleArg *string
	if hasBody {
		bodyArg = &body
	}
	if hasTitle {
		titleArg = &title
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Update(lib, id, bodyArg, titleArg, Get(argsJSON, "catId"))
	return call.ToolText("dbAdmin-update", lib), call.OK
}

// DbAdminDelete 执行 dbAdmin.delete——按 ID 删除条目（lib / id）。
func DbAdminDelete(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib id", "lib id", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	idText := Get(argsJSON, "id")
	if lib == ParseFail || idText == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败", false
	}
	id, ok := parseIntStrict(idText)
	if !ok || id <= 0 {
		return "ERR|BAD_ARGS|id 须为正整数: " + idText, false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Delete(lib, id, Get(argsJSON, "catId"))
	return call.ToolText("dbAdmin-delete", lib), call.OK
}

// DbAdminReindex 执行 dbAdmin.reindex——重建向量表（lib）。
func DbAdminReindex(svc *db.Service, argsJSON string) (string, bool) {
	if bad := Validate(argsJSON, "lib", "lib", "", ""); bad != "" {
		return bad, false
	}
	lib := Get(argsJSON, "lib")
	if lib == ParseFail {
		return "ERR|BAD_ARGS|工具参数 JSON 解析失败", false
	}
	if svc == nil {
		return "ERR|DB_NO_SERVICE|宿主未注入 DbService", false
	}
	call := svc.Reindex(lib, Get(argsJSON, "catId"))
	return call.ToolText("dbAdmin-reindex", lib), call.OK
}

// hasArg 参数 JSON 中是否存在该键（含空串值；与取值「不存在返回空串」相区分）。
func hasArg(argsJSON, key string) bool {
	if argsJSON == "" {
		return false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(argsJSON), &raw); err != nil {
		return false
	}
	_, exists := raw[key]
	return exists
}

// parseIntStrict 整数解析——对齐 .NET int.TryParse（首尾空白容忍 + 正负号 + 溢出拒绝）。
func parseIntStrict(text string) (int, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return value, true
}
