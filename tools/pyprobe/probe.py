# -*- coding: utf-8 -*-
"""pyprobe —— py 异步任务面的跑测脚本（design-ch4-python-scripts §四）。

用途：py-run / py-list / py-get 全链跑测（运行时长 / 完成回执 / 失败态 / 大量输出截断 / 参数透传）。

模式（--mode）：
    echo   原样输出 --text（默认 hello）——测正常完成与回执
    sleep  睡 --ms 毫秒（默认 3000）再输出——测运行中状态与已运行时长
    fail   向 stderr 写一行并退出 1——测失败态
    big    输出 --lines 行（默认 3000）——测输出上限截断
    stats  打印 argv / cwd / python 版本——测参数透传与工作目录

依赖：无（纯标准库）。
退出码：0 成功 / 1 业务失败（fail 模式）/ 2 输入错误。
"""
import argparse
import os
import sys
import time

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", newline="\n")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8")


def main():
    """按 --mode 执行探针动作。"""
    parser = argparse.ArgumentParser(description="py 异步任务跑测脚本")
    parser.add_argument("--mode", default="echo", choices=["echo", "sleep", "fail", "big", "stats"])
    parser.add_argument("--text", default="hello")
    parser.add_argument("--ms", type=int, default=3000)
    parser.add_argument("--lines", type=int, default=3000)
    args = parser.parse_args()
    if args.mode == "echo":
        print(args.text)
        return 0
    if args.mode == "sleep":
        if args.ms < 0 or args.ms > 120000:
            print("ms out of range", file=sys.stderr)
            return 2
        time.sleep(args.ms / 1000.0)
        print("slept " + str(args.ms) + " ms")
        return 0
    if args.mode == "fail":
        print("requested failure", file=sys.stderr)
        return 1
    if args.mode == "big":
        for i in range(args.lines):
            print("line " + str(i + 1) + " " + "x" * 60)
        return 0
    if args.mode == "stats":
        print("argv " + " ".join(sys.argv[1:]))
        print("cwd " + os.getcwd())
        print("python " + sys.version.split()[0])
        return 0
    return 2


if __name__ == "__main__":
    sys.exit(main())
