package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cathome5/mau/bricks"
)

// werewolfService 狼人杀本体对接——WwCat 三件积木的宿主执行面（对齐 C# Mau.Providers.WerewolfService；A421 删 003 events）。
//
// 🔴 零配置项：地址内定（本机 8765），凭证 = 调用者猫 key（catId 宿主注入）打 X-Werewolf-Key 头，
// 由本体自行匹配座位——CH4 侧不存座位表、不存本体 Key；猫永远不知道被打出去的是什么。
// 🔴 零业务判断：动作合法性一律由本体裁决（错误码直通不吞）。
type werewolfService struct {
	// client 共享 HTTP 客户端（15s 超时——本体为本地进程，秒级足够）
	client *http.Client
	// endpoint 本体地址（一次性专用工具，零配置项：本机固定端口 8765）
	endpoint string
}

// newWerewolfService 构造狼人杀对接服务。
func newWerewolfService() *werewolfService {
	return &werewolfService{
		client:   &http.Client{Timeout: 15 * time.Second},
		endpoint: "http://127.0.0.1:8765",
	}
}

// werewolfActEnums act 动作枚举（与本体 ActionType 同名同形）。
var werewolfActEnums = map[string]bool{
	"speak": true, "vote": true, "abstain": true, "lastWords": true, "wolfChat": true, "wolfKill": true,
	"seerCheck": true, "witchSave": true, "witchPoison": true, "witchNone": true, "guard": true, "shoot": true,
}

// State 当前牌面——GET /api/v1/state，由本体按凭证匹配座位后裁剪。
func (s *werewolfService) State(argsJSON string) string {
	catID, errText := werewolfReadArgs(argsJSON)
	if errText != "" {
		return errText
	}
	return s.get("/api/v1/state", catID)
}

// WhoAmI 我是谁——GET /api/v1/whoami。
func (s *werewolfService) WhoAmI(argsJSON string) string {
	catID, errText := werewolfReadArgs(argsJSON)
	if errText != "" {
		return errText
	}
	return s.get("/api/v1/whoami", catID)
}

// Events 增量事件——GET /api/v1/events?after=N（after 非负整数；缺省 0 从头）。
func (s *werewolfService) Events(argsJSON string) string {
	after := int64(0)
	catID := ""
	if argsJSON != "" {
		var anyValue map[string]json.RawMessage
		if err := json.Unmarshal([]byte(argsJSON), &anyValue); err != nil {
			return "ERR|BAD_ARGS|参数 JSON 解析失败: " + err.Error()
		}
		for key, raw := range anyValue {
			switch key {
			case "catId":
				if err := json.Unmarshal(raw, &catID); err != nil {
					return "ERR|BAD_ARGS|catId 需为字符串"
				}
			case "after":
				var value int64
				if err := json.Unmarshal(raw, &value); err != nil {
					return "ERR|BAD_ARGS|after 须为非负整数"
				}
				after = value
			default:
				return "ERR|BAD_ARGS|未知参数: " + key + "（支持 catId / after）"
			}
		}
	}
	catID = strings.TrimSpace(catID)
	if catID == "" {
		return "ERR|WW_NO_CALLER|调用者身份缺失（宿主未注入 catId）"
	}
	if after < 0 {
		after = 0
	}
	return s.get("/api/v1/events?after="+strconv.FormatInt(after, 10), catID)
}

// Act 提交动作——POST /api/v1/action（action 必填且在 12 枚举内；target/text 可空=不带该字段）。
func (s *werewolfService) Act(argsJSON string) string {
	action := ""
	target := ""
	text := ""
	catID := ""
	if argsJSON != "" {
		var anyValue map[string]json.RawMessage
		if err := json.Unmarshal([]byte(argsJSON), &anyValue); err != nil {
			return "ERR|BAD_ARGS|参数 JSON 解析失败: " + err.Error()
		}
		for key, raw := range anyValue {
			switch key {
			case "catId":
				if err := json.Unmarshal(raw, &catID); err != nil {
					return "ERR|BAD_ARGS|catId 需为字符串"
				}
			case "action":
				if err := json.Unmarshal(raw, &action); err != nil {
					return "ERR|BAD_ARGS|action 需为字符串"
				}
			case "target":
				if err := json.Unmarshal(raw, &target); err != nil {
					return "ERR|BAD_ARGS|target 需为字符串"
				}
			case "text":
				if err := json.Unmarshal(raw, &text); err != nil {
					return "ERR|BAD_ARGS|text 需为字符串"
				}
			default:
				return "ERR|BAD_ARGS|未知参数: " + key + "（支持 catId / action / target / text）"
			}
		}
	}
	action = strings.TrimSpace(action)
	if action == "" {
		return "ERR|WW_BAD_ARGS|action 为空"
	}
	if !werewolfActEnums[action] {
		return "ERR|BAD_ARGS|action 枚举非法（speak|vote|abstain|lastWords|wolfChat|wolfKill|seerCheck|witchSave|witchPoison|witchNone|guard|shoot）: " + action
	}
	catID = strings.TrimSpace(catID)
	if catID == "" {
		return "ERR|WW_NO_CALLER|调用者身份缺失（宿主未注入 catId）"
	}
	var body strings.Builder
	body.WriteString(`{"action":`)
	body.WriteString(bricks.JSONRelaxedString(action))
	if target = strings.TrimSpace(target); target != "" {
		body.WriteString(`,"target":`)
		body.WriteString(bricks.JSONRelaxedString(target))
	}
	if text != "" {
		body.WriteString(`,"text":`)
		body.WriteString(bricks.JSONRelaxedString(text))
	}
	body.WriteString("}")
	return s.post("/api/v1/action", catID, body.String())
}

// werewolfReadArgs 零业务参数读取（State / WhoAmI）——只允许 catId；返回归一凭证。
func werewolfReadArgs(argsJSON string) (string, string) {
	catID := ""
	if argsJSON != "" {
		var anyValue map[string]json.RawMessage
		if err := json.Unmarshal([]byte(argsJSON), &anyValue); err != nil {
			return "", "ERR|BAD_ARGS|参数 JSON 解析失败: " + err.Error()
		}
		for key, raw := range anyValue {
			if key != "catId" {
				return "", "ERR|BAD_ARGS|未知参数: " + key + "（本工具零业务参数）"
			}
			if err := json.Unmarshal(raw, &catID); err != nil {
				return "", "ERR|BAD_ARGS|catId 需为字符串"
			}
		}
	}
	catID = strings.TrimSpace(catID)
	if catID == "" {
		return "", "ERR|WW_NO_CALLER|调用者身份缺失（宿主未注入 catId）"
	}
	return catID, ""
}

// get 出站 GET——凭证 = 调用者猫 key。
func (s *werewolfService) get(path, cred string) string {
	request, err := http.NewRequest(http.MethodGet, s.endpoint+path, nil)
	if err != nil {
		return "ERR|WW_UNREACHABLE|" + err.Error()
	}
	request.Header.Set("X-Werewolf-Key", cred)
	response, err := s.client.Do(request)
	if err != nil {
		return "ERR|WW_UNREACHABLE|" + err.Error()
	}
	defer response.Body.Close()
	return shapeWerewolfResponse(response)
}

// post 出站 POST——凭证 = 调用者猫 key。
func (s *werewolfService) post(path, cred, body string) string {
	request, err := http.NewRequest(http.MethodPost, s.endpoint+path, strings.NewReader(body))
	if err != nil {
		return "ERR|WW_UNREACHABLE|" + err.Error()
	}
	request.Header.Set("X-Werewolf-Key", cred)
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	response, err := s.client.Do(request)
	if err != nil {
		return "ERR|WW_UNREACHABLE|" + err.Error()
	}
	defer response.Body.Close()
	return shapeWerewolfResponse(response)
}

// shapeWerewolfResponse 回执整形——200 直通响应体（结构化 JSON）；其余状态码解析本体错误体并直通错误码（不吞）。
//
// T1：错误体带现状回显（ErrorPayload.state）——被拒后猫仍能拿到当前牌面。
// T2：200 但响应体为空属异常通道——不伪装成功。
func shapeWerewolfResponse(response *http.Response) string {
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	body := strings.TrimSpace(string(raw))
	if response.StatusCode == http.StatusOK {
		if body == "" {
			return "ERR|WW_EMPTY|本体返回空响应（HTTP 200 但响应体为空）"
		}
		return body
	}
	code := ""
	message := ""
	stateJSON := ""
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &parsed); err == nil {
		if rawCode, exists := parsed["code"]; exists {
			_ = json.Unmarshal(rawCode, &code)
		}
		if rawMessage, exists := parsed["message"]; exists {
			_ = json.Unmarshal(rawMessage, &message)
		}
		if rawState, exists := parsed["state"]; exists {
			var stateValue map[string]any
			if err := json.Unmarshal(rawState, &stateValue); err == nil && len(stateValue) > 0 {
				stateJSON = string(rawState)
			}
		}
	}
	if code == "" {
		code = "HTTP_" + strconv.Itoa(response.StatusCode)
	}
	if message == "" {
		message = body
	}
	if message == "" {
		message = "本体返回 HTTP " + strconv.Itoa(response.StatusCode)
	}
	text := "ERR|WW_" + code + "|" + message
	if stateJSON != "" {
		text += "\n当前牌面：" + stateJSON
	}
	return text
}
