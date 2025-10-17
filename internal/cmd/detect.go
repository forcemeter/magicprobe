package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/forcemeter/magicprobe/internal/detector"
	"github.com/gogf/gf/v2/os/gcmd"
)

var (
	Detect = gcmd.Command{
		Name:  "detect",
		Usage: "detect --file ./local/test.jpg",
		Brief: "探测本地文件或远程 URL 的类型和元数据",
		Description: `
探测媒体文件的类型和元数据信息。支持本地文件和远程 URL。

示例:
  detect --file ./local/test.jpg
  detect --url https://example.com/video.mp4
  detect --url https://example.com/audio.mp3 --json
`,
		Arguments: []gcmd.Argument{
			{
				Name:   "file",
				Short:  "f",
				Brief:  "本地文件路径",
				IsArg:  false,
				Orphan: false,
			},
			{
				Name:   "url",
				Short:  "u",
				Brief:  "远程文件 URL",
				IsArg:  false,
				Orphan: false,
			},
			{
				Name:   "json",
				Short:  "j",
				Brief:  "以 JSON 格式输出结果",
				IsArg:  false,
				Orphan: false,
			},
		},
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			filePath := parser.GetOpt("file").String()
			url := parser.GetOpt("url").String()
			// 检查是否指定了 json 输出格式（直接从命令行参数检查）
			jsonOutput := false
			for _, arg := range os.Args {
				if arg == "--json" || arg == "-j" {
					jsonOutput = true
					break
				}
			}

			// 参数验证
			if filePath == "" && url == "" {
				return fmt.Errorf("必须指定 --file 或 --url 参数")
			}

			if filePath != "" && url != "" {
				return fmt.Errorf("--file 和 --url 参数不能同时使用")
			}

			// 创建探测器
			d := detector.NewDetector()

			var result *detector.Result

			// 执行探测
			if filePath != "" {
				result, err = d.DetectFile(filePath)
				if err != nil {
					return fmt.Errorf("探测文件失败: %w", err)
				}
			} else {
				result, err = d.DetectURL(url)
				if err != nil {
					return fmt.Errorf("探测 URL 失败: %w", err)
				}
			}

			// 输出结果
			if jsonOutput {
				// JSON 格式输出
				data, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					return fmt.Errorf("生成 JSON 失败: %w", err)
				}
				fmt.Println(string(data))
			} else {
				// 简洁格式输出
				fmt.Printf("来源: %s\n", result.Source)
				fmt.Printf("类型: %s\n", result.Type)
				if result.Width > 0 {
					fmt.Printf("宽度: %d\n", result.Width)
				}
				if result.Height > 0 {
					fmt.Printf("高度: %d\n", result.Height)
				}
				if result.Duration > 0 {
					fmt.Printf("时长: %.2f 秒\n", result.Duration)
				}
				if result.Codec != "" {
					fmt.Printf("编码: %s\n", result.Codec)
				}
				if result.Bitrate > 0 {
					fmt.Printf("比特率: %d\n", result.Bitrate)
				}
				if result.TimeUse > 0 {
					fmt.Printf("耗时: %d 毫秒\n", result.TimeUse)
				}
				if result.MemUse > 0 {
					fmt.Printf("内存占用: %d KB\n", result.MemUse)
				}
			}

			return nil
		},
	}
)
