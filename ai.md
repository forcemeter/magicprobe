# 🧠 项目提示词：轻量级媒体文件探测器 (Lightweight Media Detector)

> **目标**  
> 实现一个用 **Golang** 编写的命令行工具（CLI），能够在 **本地文件** 或 **远程 URL** 中，仅通过读取少量文件头（Magic Bytes）识别文件类型，并在可能的情况下提取基础元信息（如图片尺寸、音视频时长等）。  
> 该工具应 **避免完整下载文件**，支持 HTTP Range 请求，仅读取前若干 KB。
> 该工具支持通过命令行传入参数，也支持启动 Server 通过 api 调用

---

## 🎯 核心功能目标

### 1️⃣ 文件类型识别（MIME）
- 通过文件头（magic number）检测文件真实类型。
- 支持：
  - 图片（JPEG / PNG / WebP / GIF）
  - 音频（MP3 / WAV / FLAC）
  - 视频（MP4 / MOV / MKV / WebM）
- 使用库：[`github.com/h2non/filetype`](https://github.com/h2non/filetype)
- 对于未知类型返回 `"unknown"`。

### 2️⃣ 元数据提取
- **图片**：提取宽高（width, height）；
- **音频**：读取时长、码率（若在头部存在）；
- **视频**：读取分辨率、时长（若可从 header 推断）；
- 使用库：
  - [`github.com/dhowden/tag`](https://github.com/dhowden/tag)（音频标签解析）
  - [`github.com/rwcarlsen/goexif`](https://github.com/rwcarlsen/goexif)（图片 EXIF）
  - 如果有其它库，可以使用，要求控制内存和流量
  - 如果没有请编写代码实现，要求控制内存和流量
- 若信息缺失，字段可为空。

### 3️⃣ 远程 URL 支持
- 支持使用 HTTP Range 请求（`Range: bytes=0-4095`）仅下载文件头；
- 不需要完整下载整个文件；
- 可兼容 HTTP / HTTPS；
- 对 URL 的 MIME 检测与本地文件保持一致。

### 4️⃣ 输出格式
- 默认打印简洁信息；
- 通过 `--json` 参数输出结构化 JSON：

```json
{
  "source": "https://example.com/sample.mp4",
  "type": "video/mp4",
  "width": 1920,
  "height": 1080,
  "duration": 82.3,
  "codec": "h264"
}
```


### 命令行接口设计


```shell
detect --file ./local/test.jpg
detect --url https://example.com/video.mp4
detect --url https://example.com/audio.mp3 --json

```

| 参数       | 类型     | 说明            |
| -------- | ------ | ------------- |
| `--file` | string | 本地文件路径        |
| `--url`  | string | 远程文件 URL      |
| `--json` | bool   | 以 JSON 格式输出结果 |


### 技术要点与提示

文件类型识别

```
import "github.com/h2non/filetype"
kind, _ := filetype.Match(head)
fmt.Println(kind.MIME.Value) // e.g. "video/mp4"
```


远程文件读取（只下载部分）

```
req, _ := http.NewRequest("GET", url, nil)
req.Header.Set("Range", "bytes=0-4095")
resp, _ := http.DefaultClient.Do(req)
defer resp.Body.Close()
```

音频元信息提取


```
import "github.com/dhowden/tag"
meta, _ := tag.ReadFrom(reader)
fmt.Println(meta.Format(), meta.Title(), meta.Length())
```


图片尺寸解析（JPEG 示例）

JPEG 的宽高可从 SOF 段（Start of Frame）中读取，仅需文件头部分。


### 开发要求

请根据以上说明生成高质量、模块化的 Golang 代码。

要求：
在现有代码结构上继续开发，要求代码结构清晰、可维护；
尽量减少依赖；
对 URL 仅请求必要的文件头；
使用 JSON 输出；
对错误友好处理；
编写部分单元测试（*_test.go）；
涉及文件读取的时候要注意内存控制；
所有 I/O 操作必须考虑性能与资源释放。


### 验收标准


| 功能      | 验证方式            |
| ------- | --------------- |
| MIME 检测 | 正确识别常见图片/音频/视频  |
| URL 探测  | 不下载完整文件即可识别     |
| 元数据提取   | 能提取宽高或时长        |
| JSON 输出 | 格式合法，可被 `jq` 解析 |
| 稳定性     | 对未知文件不崩溃        |


### 测试资源

1. https://www.baidu.com/img/PCtm_d9c8750bed0b3c7d089fa7d55720d6cf.png
2. https://img.alicdn.com/imgextra/i4/O1CN01UgtuFS1kDkm9YugNQ_!!6000000004650-1-tps-1248-1260.gif
3. https://cloud.video.taobao.com/vod/DxP-AhmiOBdT03YPIc2qWWL9aDkt2e3ut0TDdahsU7Y.mp4
4. /Users/shuhai/Downloads/wallpaper.jpeg
5. /Users/shuhai/Downloads/media.avi
6. /Users/shuhai/Downloads/media.flv
7. /Users/shuhai/Downloads/media.m4v
8. /Users/shuhai/Downloads/media.mov
9. /Users/shuhai/Downloads/media.mp4
10. /Users/shuhai/Downloads/media.mpeg
11. /Users/shuhai/Downloads/media.webm
