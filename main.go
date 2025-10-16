package main

import (
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/text/gstr"
	"os"

	"github.com/forcemeter/magicprobe/internal/cmd"
	"github.com/gogf/gf/v2/os/gctx"
)

func main() {
	ctx := gctx.GetInitCtx()

	// 根据命令行参数判断执行哪个命令
	if len(os.Args) > 1 {
		var arg = os.Args[1]

		if gfile.IsFile(arg) {
			os.Args = append([]string{os.Args[0], "--file"}, os.Args[1:]...)
			cmd.Detect.Run(ctx)
			return
		}

		if gstr.ContainsI(arg, "http://") || gstr.ContainsI(arg, "https://") {
			os.Args = append([]string{os.Args[0], "--url"}, os.Args[1:]...)
			cmd.Detect.Run(ctx)
			return
		}

		switch os.Args[1] {
		case "detect":
			// 移除第一个参数 "detect"，让 gcmd 正确解析后面的参数
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			cmd.Detect.Run(ctx)
			return
		case "main", "server", "start":
			// 移除第一个参数，运行 HTTP 服务器
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			cmd.Main.Run(ctx)
			return
		}
	}

	// 默认运行 main 命令（HTTP 服务器）
	cmd.Main.Run(ctx)
}
