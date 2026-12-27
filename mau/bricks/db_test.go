package bricks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cathome5/mau/db"
)

// newDBService 建临时库根的服务。
func newDBService(t *testing.T) *db.Service {
	t.Helper()
	svc, err := db.New(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatalf("建库服务失败: %v", err)
	}
	return svc
}

// TestDbNoService 服务未注入——八件全返 DB_NO_SERVICE（不静默）。
func TestDbNoService(t *testing.T) {
	cases := []struct {
		name string
		call func(*db.Service, string) (string, bool)
		args string
	}{
		{"db.put", DbPut, `{"lib":"liba","body":"正文"}`},
		{"db.search", DbSearch, `{"lib":"liba"}`},
		{"db.get", DbGet, `{"lib":"liba","id":1}`},
		{"dbAdmin.libs", DbAdminLibs, `{}`},
		{"dbAdmin.stats", DbAdminStats, `{"lib":"liba"}`},
		{"dbAdmin.update", DbAdminUpdate, `{"lib":"liba","id":1,"body":"正文"}`},
		{"dbAdmin.delete", DbAdminDelete, `{"lib":"liba","id":1}`},
		{"dbAdmin.reindex", DbAdminReindex, `{"lib":"liba"}`},
	}
	for _, item := range cases {
		got, ok := item.call(nil, item.args)
		if ok {
			t.Fatalf("%s 未注入服务时应失败: %q", item.name, got)
		}
		if got != "ERR|DB_NO_SERVICE|宿主未注入 DbService" {
			t.Fatalf("%s 未注入服务回执不符: %q", item.name, got)
		}
	}
}

// TestDbParamFace 参数面零容忍——未知参数 / 缺必填 / 枚举值。
func TestDbParamFace(t *testing.T) {
	svc := newDBService(t)
	cases := []struct {
		name string
		call func(*db.Service, string) (string, bool)
		args string
		want string
	}{
		{"db.put 未知参数", DbPut, `{"lib":"liba","title":"t","body":"b","extra":1}`, "ERR|BAD_ARGS|未知参数: extra（支持 lib title body）"},
		{"db.put 缺 body", DbPut, `{"lib":"liba","title":"t"}`, "ERR|BAD_ARGS|缺参数 body（必填：lib body）"},
		{"db.search limit 非整数", DbSearch, `{"lib":"liba","limit":"abc"}`, "ERR|BAD_ARGS|limit 非整数: abc"},
		{"db.search limit 越界", DbSearch, `{"lib":"liba","limit":201}`, "ERR|BAD_ARGS|limit 越界（1–200）: 201"},
		{"db.search offset 负数", DbSearch, `{"lib":"liba","offset":-1}`, "ERR|BAD_ARGS|offset 不能为负: -1"},
		{"db.get 缺 id", DbGet, `{"lib":"liba"}`, "ERR|BAD_ARGS|缺参数 id（必填：lib id）"},
		{"dbAdmin.delete 未知参数", DbAdminDelete, `{"lib":"liba","id":1,"title":"t"}`, "ERR|BAD_ARGS|未知参数: title（支持 lib id）"},
		{"dbAdmin.libs 未知参数", DbAdminLibs, `{"lib":"liba"}`, "ERR|BAD_ARGS|未知参数: lib（本工具无参数）"},
		{"dbAdmin.stats 缺 lib", DbAdminStats, `{}`, "ERR|BAD_ARGS|缺参数 lib（必填：lib）"},
		{"dbAdmin.update 缺 body/title", DbAdminUpdate, `{"lib":"liba","id":1}`, "ERR|BAD_ARGS|body 与 title 至少给一项"},
		{"dbAdmin.reindex 缺 lib", DbAdminReindex, `{}`, "ERR|BAD_ARGS|缺参数 lib（必填：lib）"},
	}
	for _, item := range cases {
		got, ok := item.call(svc, item.args)
		if ok {
			t.Fatalf("%s 应失败: %q", item.name, got)
		}
		if got != item.want {
			t.Fatalf("%s 回执不符:\n实得 %q\n期望 %q", item.name, got, item.want)
		}
	}
}

// TestDbRoundTrip 读写往返——建库（服务层）/ 增 / 搜 / 读 / 改（按 ID）/ 删（按 ID）/ 明细 / 统计 / reindex。
func TestDbRoundTrip(t *testing.T) {
	svc := newDBService(t)
	db.ClearPolicy()
	defer db.ClearPolicy()
	if created := svc.Create("probe", ""); !created.OK {
		t.Fatalf("建库失败: %+v", created)
	}
	got, ok := DbPut(svc, `{"lib":"probe","title":"标题甲","body":"正文一"}`)
	if !ok || !strings.HasPrefix(got, "{\"ok\":true,\"tool\":\"db-put\",\"target\":\"probe\"}\n条目已写入: #1\n{\"id\":1,\"v\":1}") {
		t.Fatalf("写入回执不符: %q", got)
	}
	got, ok = DbSearch(svc, `{"lib":"probe","keyword":"标题","limit":10}`)
	if !ok || !strings.Contains(got, "命中 1 / 活跃 1（本页 1 · 偏移 0）") ||
		!strings.Contains(got, `"items":[{"id":1,"title":"标题甲","updatedAt":"`) || !strings.Contains(got, `"score":2`) {
		t.Fatalf("检索回执不符: %q", got)
	}
	got, ok = DbGet(svc, `{"lib":"probe","id":1}`)
	if !ok || !strings.Contains(got, `"body":"正文一"`) {
		t.Fatalf("读取回执不符: %q", got)
	}
	got, ok = DbAdminUpdate(svc, `{"lib":"probe","id":1,"body":"正文二"}`)
	if !ok || !strings.Contains(got, "条目已更新: #1 v2") {
		t.Fatalf("更新回执不符: %q", got)
	}
	got, ok = DbAdminDelete(svc, `{"lib":"probe","id":1}`)
	if !ok || !strings.Contains(got, "条目已删除（墓碑保留）: #1") {
		t.Fatalf("删除回执不符: %q", got)
	}
	if got, ok := DbGet(svc, `{"lib":"probe","id":1}`); ok || !strings.Contains(got, "ERR|DB_ENTRY_NOT_FOUND|条目未命中（id=1）") {
		t.Fatalf("墓碑应视为不存在: %q", got)
	}
	got, ok = DbAdminLibs(svc, `{}`)
	if !ok || !strings.Contains(got, `"tombstones":1`) || !strings.Contains(got, `"entries":0`) {
		t.Fatalf("库级明细不符: %q", got)
	}
	got, ok = DbAdminStats(svc, `{"lib":"probe"}`)
	if !ok || !strings.Contains(got, "统计 probe：活跃 0 / 墓碑 1 / 坏行 0 / 字节 ") {
		t.Fatalf("库统计不符: %q", got)
	}
	got, ok = DbAdminReindex(svc, `{"lib":"probe"}`)
	if ok || got != "ERR|MODEL_NOT_FOUND|嵌入服务未注入——向量化不可用" {
		t.Fatalf("未注入嵌入服务的 reindex 回执不符: %q", got)
	}
	if dropped := svc.DropLib("probe", "probe", ""); !dropped.OK {
		t.Fatalf("删库失败: %+v", dropped)
	}
	if got, ok := DbSearch(svc, `{"lib":"probe"}`); ok || !strings.Contains(got, "ERR|DB_LIB_NOT_FOUND|库未登记: probe") {
		t.Fatalf("删库后检索应报未登记: %q", got)
	}
}

// TestDbWhitelistDenied 白名单拒绝——未授权库全返 DB_LIB_DENIED。
func TestDbWhitelistDenied(t *testing.T) {
	svc := newDBService(t)
	db.ClearPolicy()
	defer db.ClearPolicy()
	if created := svc.Create("lib-a", ""); !created.OK {
		t.Fatal("建库失败")
	}
	if created := svc.Create("lib-b", ""); !created.OK {
		t.Fatal("建库失败")
	}
	db.RegisterCat("cat-x", false, []string{"lib-b"})
	cases := []struct {
		name string
		call func(*db.Service, string) (string, bool)
		args string
	}{
		{"db.put", DbPut, `{"lib":"lib-a","body":"b","catId":"cat-x"}`},
		{"db.search", DbSearch, `{"lib":"lib-a","catId":"cat-x"}`},
		{"db.get", DbGet, `{"lib":"lib-a","id":1,"catId":"cat-x"}`},
		{"dbAdmin.update", DbAdminUpdate, `{"lib":"lib-a","id":1,"body":"b","catId":"cat-x"}`},
		{"dbAdmin.delete", DbAdminDelete, `{"lib":"lib-a","id":1,"catId":"cat-x"}`},
		{"dbAdmin.stats", DbAdminStats, `{"lib":"lib-a","catId":"cat-x"}`},
	}
	for _, item := range cases {
		got, ok := item.call(svc, item.args)
		if ok || !strings.Contains(got, "ERR|DB_LIB_DENIED|库未授权（lib-a 不在猫 cat-x 的 dbLibs 白名单）") {
			t.Fatalf("%s 未授权库未拦: %q", item.name, got)
		}
	}
	// 授权库可写；catId 保留键放行
	if got, ok := DbPut(svc, `{"lib":"lib-b","title":"t","body":"b","catId":"cat-x"}`); !ok {
		t.Fatalf("授权库写入失败: %q", got)
	}
	// 库池按授权过滤——摘要自证全集
	got, ok := DbAdminLibs(svc, `{"catId":"cat-x"}`)
	if !ok || !strings.Contains(got, "库 1（授权内 1 / 共 2——1 个未授权已隐藏）") {
		t.Fatalf("库池过滤不符: %q", got)
	}
}

// TestDbServiceErrorCodes 错误码面——未登记库 / 未命中 / 标题超长 / 正文空 / 服务层建库删库错误码。
func TestDbServiceErrorCodes(t *testing.T) {
	svc := newDBService(t)
	db.ClearPolicy()
	defer db.ClearPolicy()
	if created := svc.Create("codes", ""); !created.OK {
		t.Fatal("建库失败")
	}
	cases := []struct {
		name string
		call func(*db.Service, string) (string, bool)
		args string
		want string
	}{
		{"未登记库", DbSearch, `{"lib":"nope"}`, "ERR|DB_LIB_NOT_FOUND|库未登记: nope"},
		{"改不存在条目", DbAdminUpdate, `{"lib":"codes","id":99,"body":"b"}`, "ERR|DB_ENTRY_NOT_FOUND|条目未命中（id=99）"},
		{"读不存在条目", DbGet, `{"lib":"codes","id":1}`, "ERR|DB_ENTRY_NOT_FOUND|条目未命中（id=1）"},
		{"标题超长", DbPut, `{"lib":"codes","title":"` + strings.Repeat("标", 51) + `","body":"b"}`, "ERR|DB_TITLE_TOO_LONG|标题超长（上限 50 字符，实际 51）"},
		{"正文空白", DbPut, `{"lib":"codes","body":"   "}`, "ERR|BAD_ARGS|正文不能为空"},
	}
	for _, item := range cases {
		got, ok := item.call(svc, item.args)
		if ok {
			t.Fatalf("%s 应失败: %q", item.name, got)
		}
		if got != item.want {
			t.Fatalf("%s 回执不符:\n实得 %q\n期望 %q", item.name, got, item.want)
		}
	}
	// 服务层建库 / 删库错误码（工具面已不提供 create/drop）
	if dup := svc.Create("codes", ""); dup.OK || dup.Code != "DB_LIB_EXISTS" {
		t.Fatalf("重复建库未拦: %+v", dup)
	}
	if bad := svc.Create("A", ""); bad.OK || bad.Code != "BAD_ARGS" {
		t.Fatalf("非法库名未拦: %+v", bad)
	}
	if drop := svc.DropLib("codes", "other", ""); drop.OK || drop.Code != "BAD_ARGS" {
		t.Fatalf("confirm 不符未拦: %+v", drop)
	}
}

// openAppend 打开文件追加写。
func openAppend(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
}

// TestDbBadLineHead 坏行——检索头带 badLines 字段（>0 才出现）。
func TestDbBadLineHead(t *testing.T) {
	svc := newDBService(t)
	db.ClearPolicy()
	defer db.ClearPolicy()
	if created := svc.Create("bad", ""); !created.OK {
		t.Fatal("建库失败")
	}
	// 人工塞坏行：直接拿服务根路径拼文件
	path := filepath.Join(svc.Root(), "bad", "entries.jsonl")
	file, err := openAppend(path)
	if err != nil {
		t.Fatalf("打开条目文件失败: %v", err)
	}
	if _, err := file.WriteString("这不是 JSON\n"); err != nil {
		t.Fatalf("写坏行失败: %v", err)
	}
	_ = file.Close()
	got, ok := DbSearch(svc, `{"lib":"bad"}`)
	if !ok || !strings.HasPrefix(got, `{"ok":true,"tool":"db-search","target":"bad","badLines":1}`+"\n命中 0 / 活跃 0（本页 0 · 偏移 0）") {
		t.Fatalf("坏行头不符: %q", got)
	}
}
