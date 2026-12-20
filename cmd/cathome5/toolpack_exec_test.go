package main

import (
	"strings"
	"testing"

	"cathome5/host/config"
)

// TestMakePackToolExec 工具包原生执行器装配——mau 模式 nil；厂商包非 nil 且按包执行。
func TestMakePackToolExec(t *testing.T) {
	if fn := makePackToolExec(nil, &config.CatCfg{ToolPack: ""}, nil, nil, nil, "c1", nil, nil); fn != nil {
		t.Fatal("mau 模式不应装配工具包执行器")
	}
	if fn := makePackToolExec(nil, &config.CatCfg{ToolPack: "mau"}, nil, nil, nil, "c1", nil, nil); fn != nil {
		t.Fatal("toolPack=mau 不应装配工具包执行器")
	}
	fn := makePackToolExec(nil, &config.CatCfg{ToolPack: "dsh"}, nil, nil, nil, "c1", nil, nil)
	if fn == nil {
		t.Fatal("dsh 包应装配原生执行器")
	}
	out, ok := fn("working_directory", `{}`)
	if !ok || !strings.HasPrefix(out, "cwd: ") {
		t.Fatalf("dsh working_directory 结果不符: ok=%v out=%q", ok, out)
	}
	if _, ok := fn("text-read", `{"path":"x"}`); ok {
		t.Fatal("dsh 执行器不应处理 mau 工具名 text-read")
	}
}
