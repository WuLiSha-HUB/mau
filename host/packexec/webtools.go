package packexec

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// htmlTagRe 去 HTML 标签（粗剥——保留正文文本）。
var htmlTagRe = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)

// webFetchText 原生抓取一个 URL——返回状态 / 类型 / 正文（HTML 粗剥标签）。
func webFetchText(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return errText("BAD_ARGS", "缺少参数 url")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return errText("BAD_ARGS", "url 必须是 http(s) 地址: "+u)
	}
	client := &http.Client{Timeout: 25 * time.Second}
	req, reqErr := http.NewRequest("GET", u, nil)
	if reqErr != nil {
		return errText("BAD_ARGS", reqErr.Error())
	}
	req.Header.Set("User-Agent", "Mau-toolpack/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return errText("FETCH", err.Error())
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if readErr != nil {
		return errText("FETCH", readErr.Error())
	}
	ctype := resp.Header.Get("Content-Type")
	text := string(body)
	if strings.Contains(strings.ToLower(ctype), "html") {
		text = htmlTagRe.ReplaceAllString(text, " ")
		text = collapseSpaces(text)
	}
	text = capText(text, 20000)
	return "url: " + u + "\nstatus: " + itoa(resp.StatusCode) + " | content-type: " + ctype +
		" | bytes: " + itoa(len(body)) + "\n\n" + text
}

// collapseSpaces 压缩连续空白（HTML 剥标签后的整理）。
func collapseSpaces(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}
