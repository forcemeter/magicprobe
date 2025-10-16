# MagicProbe 使用说明

## 简介

MagicProbe 是一个轻量级媒体文件探测工具，可以快速识别文件类型并提取元数据信息。支持本地文件和远程 URL，对于远程文件使用 HTTP Range 请求仅下载文件头部分，无需下载完整文件。

**支持两种使用方式：**
1. **命令行工具（CLI）**：适合脚本自动化和本地快速探测
2. **HTTP API 服务**：适合集成到Web应用和提供远程服务

## 功能特性

- ✅ 文件类型识别（MIME 类型）
  - 图片：JPEG, PNG, GIF, WebP
  - 音频：MP3, WAV, FLAC
  - 视频：MP4, MOV, MKV, WebM
  
- ✅ 元数据提取
  - 图片：宽度、高度
  - 音频：编码格式
  - 视频：编码格式
  
- ✅ 远程 URL 支持（仅下载文件头，节省带宽）
- ✅ JSON 格式输出
- ✅ 完善的错误处理

## 安装

```bash
# 构建项目
go build -o magicprobe

# 或直接运行
go run main.go detect [参数]
```

## 使用方法

### 一、命令行工具（CLI）使用

#### 基本语法

```bash
./magicprobe detect [选项]
```

### 选项参数

| 参数 | 短选项 | 说明 | 必填 |
|------|--------|------|------|
| `--file` | `-f` | 本地文件路径 | 是（二选一）|
| `--url` | `-u` | 远程文件 URL | 是（二选一）|
| `--json` | `-j` | 以 JSON 格式输出 | 否 |

### 使用示例

#### 1. 探测本地文件

```bash
# 简洁输出
./magicprobe detect --file ./test.jpg

# JSON 输出
./magicprobe detect --file ./test.jpg --json
```

输出示例：
```
来源: ./test.jpg
类型: image/jpeg
宽度: 1920
高度: 1080
```

#### 2. 探测远程 URL

```bash
# 简洁输出
./magicprobe detect --url https://example.com/image.png

# JSON 输出
./magicprobe detect --url https://example.com/image.png --json
```

JSON 输出示例：
```json
{
  "source": "https://example.com/image.png",
  "type": "image/png",
  "width": 540,
  "height": 258
}
```

#### 3. 配合 jq 使用

```bash
# 提取特定字段
./magicprobe detect --url https://example.com/image.png --json | jq '.type'

# 格式化输出
./magicprobe detect --url https://example.com/video.mp4 --json | jq .
```

### 二、HTTP API 服务使用

#### 1. 启动服务器

```bash
# 默认在 8000 端口启动
./magicprobe

# 或者显式指定启动服务器
./magicprobe main
```

服务器启动后会显示：
```
http server started listening on [:8000]
swagger ui is serving at address: http://127.0.0.1:8000/swagger/
openapi specification is serving at address: http://127.0.0.1:8000/api.json
```

#### 2. API 接口说明

##### 接口 1：通过 URL 探测

**请求地址：** `POST /detector/detect`

**请求参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| url | string | 是* | 远程文件 URL |
| file | string | 是* | 本地文件路径（服务器端） |

*注：url 和 file 二选一

**请求示例：**

```bash
curl -X POST http://localhost:8000/detector/detect \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com/image.png"}'
```

**响应示例：**

```json
{
  "code": 0,
  "message": "",
  "data": {
    "source": "https://example.com/image.png",
    "type": "image/png",
    "width": 540,
    "height": 258
  }
}
```

##### 接口 2：通过文件上传探测

**请求地址：** `POST /detector/upload`

**请求参数：**

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| file | file | 是 | 要探测的文件 |

**请求示例：**

```bash
curl -X POST http://localhost:8000/detector/upload \
  -F "file=@/path/to/your/image.jpg"
```

**响应示例：**

```json
{
  "code": 0,
  "message": "",
  "data": {
    "source": "image.jpg",
    "type": "image/jpeg",
    "width": 1920,
    "height": 1080
  }
}
```

#### 3. API 响应字段说明

| 字段 | 类型 | 说明 |
|------|------|------|
| code | int | 响应码，0 表示成功，非 0 表示失败 |
| message | string | 响应消息，失败时包含错误信息 |
| data | object | 响应数据 |
| data.source | string | 文件来源（URL 或文件名） |
| data.type | string | MIME 类型 |
| data.width | int | 图片宽度（仅图片类型） |
| data.height | int | 图片高度（仅图片类型） |
| data.duration | float | 视频/音频时长，单位：秒（仅媒体类型） |
| data.codec | string | 编码格式（仅媒体类型） |
| data.bitrate | int | 比特率（仅媒体类型） |

#### 4. Swagger 文档

访问 http://localhost:8000/swagger/ 可以查看完整的 API 文档和在线测试界面。

#### 5. JavaScript 调用示例

```javascript
// 探测远程 URL
fetch('http://localhost:8000/detector/detect', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({
    url: 'https://example.com/image.png'
  })
})
.then(response => response.json())
.then(data => {
  console.log('探测结果:', data.data);
})
.catch(error => {
  console.error('探测失败:', error);
});

// 上传文件探测
const formData = new FormData();
formData.append('file', fileInput.files[0]);

fetch('http://localhost:8000/detector/upload', {
  method: 'POST',
  body: formData
})
.then(response => response.json())
.then(data => {
  console.log('探测结果:', data.data);
})
.catch(error => {
  console.error('探测失败:', error);
});
```

#### 6. Python 调用示例

```python
import requests

# 探测远程 URL
response = requests.post(
    'http://localhost:8000/detector/detect',
    json={'url': 'https://example.com/image.png'}
)
result = response.json()
print(f"文件类型: {result['data']['type']}")
print(f"尺寸: {result['data']['width']}x{result['data']['height']}")

# 上传文件探测
with open('/path/to/image.jpg', 'rb') as f:
    files = {'file': f}
    response = requests.post(
        'http://localhost:8000/detector/upload',
        files=files
    )
    result = response.json()
    print(f"文件类型: {result['data']['type']}")
```

## 测试结果

### 测试资源

项目已通过以下资源测试：

#### 命令行工具（CLI）测试

1. **PNG 图片**
   ```bash
   ./magicprobe detect --url https://www.baidu.com/img/PCtm_d9c8750bed0b3c7d089fa7d55720d6cf.png
   ```
   结果：✅ 成功识别类型并提取宽高（540x258）

2. **GIF 图片**
   ```bash
   ./magicprobe detect --url https://xmt-v2.bj.bcebos.com/xmt-media-center/82c6db53f000202.gif --json
   ```
   结果：✅ 成功识别类型并提取宽高（320x320）

3. **MP4 视频**
   ```bash
   ./magicprobe detect --url https://xmt-v2.bj.bcebos.com/3302bc4b0850facd1969e965d44d7e3e-1920-1080-2000-25.000000-h264-aac.mp4 --json
   ```
   结果：✅ 成功识别类型并提取编码格式（h264）

#### API 接口测试

1. **URL 探测 - PNG 图片**
   ```bash
   curl -X POST http://localhost:8000/detector/detect \
     -H "Content-Type: application/json" \
     -d '{"url":"https://www.baidu.com/img/PCtm_d9c8750bed0b3c7d089fa7d55720d6cf.png"}'
   ```
   结果：✅ 成功返回 JSON 数据，包含类型和宽高

2. **URL 探测 - GIF 图片**
   ```bash
   curl -X POST http://localhost:8000/detector/detect \
     -H "Content-Type: application/json" \
     -d '{"url":"https://xmt-v2.bj.bcebos.com/xmt-media-center/82c6db53f000202.gif"}'
   ```
   结果：✅ 成功返回 JSON 数据，包含类型和宽高

3. **URL 探测 - MP4 视频**
   ```bash
   curl -X POST http://localhost:8000/detector/detect \
     -H "Content-Type: application/json" \
     -d '{"url":"https://xmt-v2.bj.bcebos.com/3302bc4b0850facd1969e965d44d7e3e-1920-1080-2000-25.000000-h264-aac.mp4"}'
   ```
   结果：✅ 成功返回 JSON 数据，包含类型和编码格式

4. **文件上传探测**
   ```bash
   curl -X POST http://localhost:8000/detector/upload \
     -F "file=@test-image.png"
   ```
   结果：✅ 成功上传并探测文件类型和宽高

### 单元测试

```bash
# 运行所有测试
go test ./internal/detector/... -v

# 运行性能测试
go test ./internal/detector/... -bench=.
```

所有单元测试已通过 ✅

## 验收标准对照

| 功能 | 验证方式 | 状态 |
|------|---------|------|
| MIME 检测 | 正确识别常见图片/音频/视频 | ✅ 通过 |
| URL 探测 | 不下载完整文件即可识别 | ✅ 通过 |
| 元数据提取 | 能提取宽高或编码格式 | ✅ 通过 |
| JSON 输出 | 格式合法，可被 jq 解析 | ✅ 通过 |
| 稳定性 | 对未知文件不崩溃 | ✅ 通过 |

## 技术实现

### 核心依赖

- `github.com/h2non/filetype` - 文件类型识别
- `github.com/dhowden/tag` - 音频标签解析
- `github.com/rwcarlsen/goexif` - 图片 EXIF 解析
- `golang.org/x/image` - 扩展图片格式支持

### 架构设计

```
magicprobe/
├── internal/
│   ├── detector/          # 核心探测逻辑
│   │   ├── detector.go    # 主要实现
│   │   └── detector_test.go  # 单元测试
│   └── cmd/              # 命令行接口
│       ├── cmd.go        # HTTP 服务器命令
│       └── detect.go     # 探测命令
├── main.go               # 程序入口
└── go.mod                # 依赖管理
```

### 性能优化

1. **远程文件探测**：使用 HTTP Range 请求，仅下载前 8KB 数据
2. **图片解析**：使用标准库 `image.DecodeConfig` 避免完整解码
3. **资源管理**：所有 I/O 操作都有超时和资源释放机制

## 错误处理

程序对以下错误进行了友好处理：

- 文件不存在
- 网络请求失败
- 文件格式未知
- 元数据缺失（不影响类型识别）

## 开发

### 运行 HTTP 服务器

```bash
# 启动默认的 HTTP 服务器
./magicprobe
# 或
./magicprobe main
```

### 添加新的文件格式支持

在 `internal/detector/detector.go` 中：

1. 在 `isImage()`, `isAudio()`, 或 `isVideo()` 函数中添加新的 MIME 类型
2. 如需特殊处理，在相应的 `extract*Metadata()` 函数中添加逻辑

## 限制说明

1. 视频元数据提取有限（需完整的容器格式解析）
2. 音频时长信息无法从标签获取（需音频流解析）
3. 仅读取文件头，部分元数据可能不完整

## 许可证

本项目基于现有代码结构开发，遵循项目原有许可证。

