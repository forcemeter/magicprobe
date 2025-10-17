package detector

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/dhowden/tag"
	"github.com/h2non/filetype"
	"github.com/rwcarlsen/goexif/exif"
	_ "golang.org/x/image/webp"
)

// Result 探测结果
type Result struct {
	Source   string  `json:"source"`
	Type     string  `json:"type"`
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	Codec    string  `json:"codec,omitempty"`
	Bitrate  int     `json:"bitrate,omitempty"`
	TimeUse  int64   `json:"timeuse,omitempty"` // 耗时（毫秒）
	MemUse   int64   `json:"mem_use,omitempty"` // 内存占用（KB）
}

// Detector 文件探测器
type Detector struct {
	typeCheckBytes int64 // 类型识别字节数（第一阶段）
	pngBytes       int64 // PNG 图片总读取量
	gifBytes       int64 // GIF 图片总读取量
	webpBytes      int64 // WebP 图片总读取量
	jpegBytes      int64 // JPEG 图片总读取量
	videoBytes     int64 // 视频总读取量
	audioBytes     int64 // 音频总读取量
}

// NewDetector 创建探测器
func NewDetector() *Detector {
	return &Detector{
		typeCheckBytes: 64,    // 第一阶段：仅 64 字节识别类型
		pngBytes:       64,    // PNG: 64 字节足够（包含 IHDR chunk）
		gifBytes:       64,    // GIF: 64 字节足够（包含尺寸信息）
		webpBytes:      64,    // WebP: 64 字节足够（包含 VP8/VP8L header）
		jpegBytes:      2048,  // JPEG: 需要 2KB 扫描到 SOF 标记
		videoBytes:     65536, // 视频: 64KB 读取元数据
		audioBytes:     16384, // 音频: 16KB
	}
}

// DetectFile 探测本地文件
func (d *Detector) DetectFile(path string) (*Result, error) {
	// 记录开始时间和内存
	startTime := time.Now()
	var memStatsBefore runtime.MemStats
	runtime.ReadMemStats(&memStatsBefore)

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	// 第一阶段：只读取 64 字节用于类型识别
	typeCheckData := make([]byte, d.typeCheckBytes)
	n, err := f.Read(typeCheckData)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}
	typeCheckData = typeCheckData[:n]

	result := &Result{
		Source: path,
	}

	// 识别文件类型
	if err := d.detectType(typeCheckData, result); err != nil {
		return nil, err
	}

	// 第二阶段：根据文件类型决定是否需要读取更多数据
	var head []byte
	maxBytes := d.getMaxBytesForType(result.Type)

	if int64(len(typeCheckData)) >= maxBytes {
		// 64 字节已经足够（PNG/GIF/WebP）
		head = typeCheckData
	} else {
		// 需要读取更多数据（JPEG/视频/音频）
		head = make([]byte, maxBytes)
		_, err = f.Seek(0, 0)
		if err != nil {
			return nil, fmt.Errorf("重置文件指针失败: %w", err)
		}
		n, err = f.Read(head)
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("读取文件失败: %w", err)
		}
		head = head[:n]
	}

	// 重置文件指针
	_, err = f.Seek(0, 0)
	if err != nil {
		return nil, fmt.Errorf("重置文件指针失败: %w", err)
	}

	// 提取元数据
	if err := d.extractMetadata(f, head, result); err != nil {
		// 元数据提取失败不影响结果
		// 仅记录日志或忽略
	}

	// 对于 MP4/MOV 等视频格式，如果从头部没有获取到元数据，尝试读取文件尾部
	needsTailFetch := (result.Type == "video/mp4" ||
		result.Type == "video/quicktime" ||
		result.Type == "video/x-m4v" ||
		result.Type == "video/3gpp") && result.Duration == 0

	if needsTailFetch {
		// 获取文件大小
		fileInfo, err := f.Stat()
		if err == nil && fileInfo.Size() > int64(maxBytes) {
			// 读取文件尾部数据
			tailSize := int64(262144) // 256KB
			if fileInfo.Size() < tailSize {
				tailSize = fileInfo.Size() / 2
			}

			tailData := make([]byte, tailSize)
			_, err = f.Seek(-tailSize, io.SeekEnd)
			if err == nil {
				n, err := f.Read(tailData)
				if err == nil || err == io.EOF {
					tailData = tailData[:n]
					// 解析尾部数据
					info := parseMP4Info(tailData)
					if info != nil && info.Duration > 0 {
						result.Width = info.Width
						result.Height = info.Height
						result.Duration = info.Duration
						result.Codec = info.Codec
					}

					// 如果尾部没有编码信息，从头部获取
					if result.Codec == "" {
						headInfo := parseMP4Info(head)
						if headInfo != nil && headInfo.Codec != "" {
							result.Codec = headInfo.Codec
						}
					}
				}
			}
		}
	}

	// 计算性能指标
	result.TimeUse = time.Since(startTime).Milliseconds()

	// 计算内存使用（当前分配 - 开始时分配）
	var memStatsAfter runtime.MemStats
	runtime.ReadMemStats(&memStatsAfter)
	memoryUsed := int64(memStatsAfter.Alloc) - int64(memStatsBefore.Alloc)
	if memoryUsed > 0 {
		result.MemUse = memoryUsed / 1024
	}

	return result, nil
}

// DetectURL 探测远程文件
func (d *Detector) DetectURL(url string) (*Result, error) {
	// 记录开始时间和内存
	startTime := time.Now()
	var memStatsBefore runtime.MemStats
	runtime.ReadMemStats(&memStatsBefore)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	result := &Result{
		Source: url,
	}

	// 第一阶段：只读取 64 字节识别文件类型
	typeCheckData, err := d.fetchRangeData(url, client, 0, d.typeCheckBytes-1)
	if err != nil {
		return nil, err
	}

	// 识别文件类型
	if err := d.detectType(typeCheckData, result); err != nil {
		return nil, err
	}

	// 第二阶段：根据文件类型决定是否需要读取更多数据
	var head []byte
	maxBytes := d.getMaxBytesForType(result.Type)

	if int64(len(typeCheckData)) >= maxBytes {
		// 64 字节已经足够（PNG/GIF/WebP）
		head = typeCheckData
	} else {
		// 需要读取更多数据（JPEG 2KB / 视频 64KB / 音频 16KB）
		head, err = d.fetchRangeData(url, client, 0, maxBytes-1)
		if err != nil {
			// 如果读取失败，使用已有的类型检查数据
			head = typeCheckData
		}
	}

	// 提取元数据
	reader := bytes.NewReader(head)
	if err := d.extractMetadata(reader, head, result); err != nil {
		// 元数据提取失败不影响结果
	}

	// 对于 MP4/MOV 等 ISO 格式视频，如果没有获取到元数据，尝试读取文件尾部
	needsTailFetch := (result.Type == "video/mp4" ||
		result.Type == "video/quicktime" ||
		result.Type == "video/x-m4v" ||
		result.Type == "video/3gpp") && result.Duration == 0

	if needsTailFetch {
		// 尝试从尾部读取 moov box
		if tailData := d.fetchTailData(url, client); tailData != nil {
			// 直接解析尾部数据中的 moov box
			info := parseMP4Info(tailData)
			if info != nil && info.Duration > 0 {
				result.Width = info.Width
				result.Height = info.Height
				result.Duration = info.Duration
				result.Codec = info.Codec
			}

			// 如果尾部没有编码信息，从头部获取
			if result.Codec == "" {
				headInfo := parseMP4Info(head)
				if headInfo != nil && headInfo.Codec != "" {
					result.Codec = headInfo.Codec
				}
			}
		}
	}

	// 计算性能指标
	result.TimeUse = time.Since(startTime).Milliseconds()

	// 计算内存使用（当前分配 - 开始时分配）
	var memStatsAfter runtime.MemStats
	runtime.ReadMemStats(&memStatsAfter)
	memoryUsed := int64(memStatsAfter.Alloc) - int64(memStatsBefore.Alloc)
	if memoryUsed > 0 {
		result.MemUse = memoryUsed / 1024
	}

	return result, nil
}

// getMaxBytesForType 根据文件类型返回需要读取的最大字节数
func (d *Detector) getMaxBytesForType(mimeType string) int64 {
	// 针对不同图片类型返回精确的字节数
	switch mimeType {
	case "image/png":
		return d.pngBytes // 64 字节
	case "image/gif":
		return d.gifBytes // 64 字节
	case "image/webp":
		return d.webpBytes // 64 字节
	case "image/jpeg":
		return d.jpegBytes // 2KB (需要扫描 SOF)
	}

	// 其他类型按大类判断
	if isAudio(mimeType) {
		return d.audioBytes // 16KB
	} else if isVideo(mimeType) {
		return d.videoBytes // 64KB
	}

	// 未知类型只需要类型检查的字节数
	return d.typeCheckBytes // 64 字节
}

// fetchRangeData 使用 HTTP Range 请求获取指定范围的数据
func (d *Detector) fetchRangeData(url string, client *http.Client, start, end int64) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	return data, nil
}

// fetchTailData 获取文件尾部数据
func (d *Detector) fetchTailData(url string, client *http.Client) []byte {
	// 先发送 HEAD 请求获取文件大小
	headReq, err := http.NewRequest("HEAD", url, nil)
	if err != nil {
		return nil
	}

	headResp, err := client.Do(headReq)
	if err != nil {
		return nil
	}
	headResp.Body.Close()

	// 检查是否支持 Range 请求
	if headResp.Header.Get("Accept-Ranges") != "bytes" {
		return nil
	}

	// 获取文件大小
	contentLength := headResp.ContentLength
	if contentLength <= 0 {
		return nil
	}

	// 读取最后 256KB (moov box 可能较大)
	tailSize := int64(262144)
	if contentLength < tailSize {
		tailSize = contentLength / 2 // 如果文件太小，读取一半
	}

	start := contentLength - tailSize
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, contentLength-1))

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	tailData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	return tailData
}

// detectType 识别文件类型
func (d *Detector) detectType(data []byte, result *Result) error {
	kind, err := filetype.Match(data)
	if err != nil {
		return fmt.Errorf("识别文件类型失败: %w", err)
	}

	if kind == filetype.Unknown {
		result.Type = "unknown"
	} else {
		result.Type = kind.MIME.Value
	}

	return nil
}

// extractMetadata 提取元数据
func (d *Detector) extractMetadata(reader io.ReadSeeker, data []byte, result *Result) error {
	switch {
	case isImage(result.Type):
		return d.extractImageMetadata(reader, data, result)
	case isAudio(result.Type):
		return d.extractAudioMetadata(reader, result)
	case isVideo(result.Type):
		return d.extractVideoMetadata(data, result)
	}
	return nil
}

// extractImageMetadata 提取图片元数据
func (d *Detector) extractImageMetadata(reader io.ReadSeeker, data []byte, result *Result) error {
	// 尝试使用标准库解析图片尺寸
	_, err := reader.Seek(0, 0)
	if err != nil {
		return err
	}

	config, _, err := image.DecodeConfig(reader)
	if err == nil {
		result.Width = config.Width
		result.Height = config.Height
		return nil
	}

	// 尝试使用 EXIF 解析（主要针对 JPEG）
	if result.Type == "image/jpeg" {
		_, err := reader.Seek(0, 0)
		if err != nil {
			return err
		}

		x, err := exif.Decode(reader)
		if err == nil {
			if width, err := x.Get(exif.PixelXDimension); err == nil {
				if w, err := width.Int(0); err == nil {
					result.Width = w
				}
			}
			if height, err := x.Get(exif.PixelYDimension); err == nil {
				if h, err := height.Int(0); err == nil {
					result.Height = h
				}
			}
		}
	}

	return nil
}

// extractAudioMetadata 提取音频元数据
func (d *Detector) extractAudioMetadata(reader io.ReadSeeker, result *Result) error {
	_, err := reader.Seek(0, 0)
	if err != nil {
		return err
	}

	metadata, err := tag.ReadFrom(reader)
	if err != nil {
		return err
	}

	// 获取编码格式
	if metadata != nil {
		result.Codec = string(metadata.Format())
		// 注意：tag 库不提供时长信息，需要使用其他库或方法
		// 这里保留接口，但实际无法从标签中获取时长
	}

	return nil
}

// extractVideoMetadata 提取视频元数据
func (d *Detector) extractVideoMetadata(data []byte, result *Result) error {
	// 视频元数据提取比较复杂，需要解析容器格式
	switch result.Type {
	case "video/mp4", "video/quicktime", "video/x-m4v", "video/3gpp":
		// MP4/MOV/M4V/3GP 都使用 ISO Base Media File Format
		info := parseMP4Info(data)
		if info != nil && info.Duration > 0 {
			result.Width = info.Width
			result.Height = info.Height
			result.Duration = info.Duration
			result.Codec = info.Codec
		}
	case "video/x-flv":
		// FLV 格式元数据提取
		info := parseFLVInfo(data)
		if info != nil {
			result.Width = info.Width
			result.Height = info.Height
			result.Duration = info.Duration
			result.Codec = info.Codec
		}
	case "video/x-msvideo":
		// AVI 格式元数据提取
		info := parseAVIInfo(data)
		if info != nil {
			result.Width = info.Width
			result.Height = info.Height
			result.Duration = info.Duration
			result.Codec = info.Codec
		}
	case "video/mpeg":
		// MPEG 格式元数据提取
		info := parseMPEGInfo(data)
		if info != nil {
			result.Width = info.Width
			result.Height = info.Height
			result.Duration = info.Duration
			result.Codec = info.Codec
		}
	case "video/x-matroska", "video/webm":
		// MKV/WebM 使用 EBML 格式
		info := parseEBMLInfo(data)
		if info != nil {
			result.Width = info.Width
			result.Height = info.Height
			result.Duration = info.Duration
			result.Codec = info.Codec
		}
	}

	return nil
}

// MP4Info MP4 基础信息
type MP4Info struct {
	Width    int
	Height   int
	Duration float64
	Codec    string
}

// parseMP4Info 解析 MP4 基础信息
func parseMP4Info(data []byte) *MP4Info {
	if len(data) < 8 {
		return nil
	}

	info := &MP4Info{}

	// 解析 moov box 获取元数据
	// 首先尝试标准的 box 搜索
	moovBox := findBox(data, "moov")

	// 如果找不到，尝试直接搜索 "moov" 字符串（用于处理尾部数据）
	if moovBox == nil {
		moovPos := bytes.Index(data, []byte("moov"))
		if moovPos >= 4 {
			// 检查前面 4 字节是否是 size
			moovSize := readUint32BE(data[moovPos-4:])
			if moovSize > 8 && moovPos-4+int(moovSize) <= len(data) {
				moovBox = data[moovPos-4 : moovPos-4+int(moovSize)]
			} else if moovPos+8 <= len(data) {
				// 使用剩余数据作为 moov box
				moovBox = data[moovPos-4:]
			}
		}
	}

	if moovBox == nil {
		return info
	}

	// 跳过 moov box 的 header (8 bytes: size + type)
	moovData := moovBox[8:]

	// 解析 mvhd box 获取时长
	mvhdBox := findBox(moovData, "mvhd")
	if mvhdBox != nil {
		parseMvhd(mvhdBox, info)
	}

	// 解析 trak box 获取视频轨道信息
	trakBox := findBox(moovData, "trak")
	if trakBox != nil {
		// 跳过 trak box 的 header
		trakData := trakBox[8:]

		// 解析 tkhd box 获取宽高
		tkhdBox := findBox(trakData, "tkhd")
		if tkhdBox != nil {
			parseTkhd(tkhdBox, info)
		}

		// 解析编码信息
		mdiaBox := findBox(trakData, "mdia")
		if mdiaBox != nil {
			mdiaData := mdiaBox[8:]
			minfBox := findBox(mdiaData, "minf")
			if minfBox != nil {
				minfData := minfBox[8:]
				stblBox := findBox(minfData, "stbl")
				if stblBox != nil {
					stblData := stblBox[8:]
					stsdBox := findBox(stblData, "stsd")
					if stsdBox != nil {
						parseStsd(stsdBox, info)
					}
				}
			}
		}
	}

	return info
}

// findBox 在数据中查找指定类型的 box
func findBox(data []byte, boxType string) []byte {
	pos := 0
	for pos+8 <= len(data) {
		// 读取 box size (4 bytes, big-endian)
		size32 := readUint32BE(data[pos:])
		size := int64(size32)

		// 读取 box type (4 bytes)
		typ := string(data[pos+4 : pos+8])

		// 处理扩展大小（64-bit size）
		headerSize := 8
		if size32 == 1 && pos+16 <= len(data) {
			// 扩展大小格式：size=1 表示实际大小在接下来的 8 字节中
			size = int64(readUint64BE(data[pos+8:]))
			headerSize = 16
		}

		if size < int64(headerSize) {
			break
		}

		// 检查是否找到目标 box
		if typ == boxType {
			endPos := pos + int(size)
			if endPos > len(data) {
				return data[pos:]
			}
			return data[pos:endPos]
		}

		// 移动到下一个 box
		if size == 0 || pos+int(size) > len(data) {
			break
		}
		pos += int(size)
	}
	return nil
}

// parseMvhd 解析 mvhd box 获取时长
func parseMvhd(box []byte, info *MP4Info) {
	if len(box) < 32 {
		return
	}

	// mvhd box 结构：
	// 4 bytes: size
	// 4 bytes: 'mvhd'
	// 1 byte:  version
	// 3 bytes: flags
	version := box[8]

	var timescale, duration uint64
	if version == 1 {
		// 64-bit 版本
		if len(box) < 44 {
			return
		}
		timescale = uint64(readUint32BE(box[28:]))
		duration = uint64(readUint64BE(box[32:]))
	} else {
		// 32-bit 版本
		if len(box) < 32 {
			return
		}
		timescale = uint64(readUint32BE(box[20:]))
		duration = uint64(readUint32BE(box[24:]))
	}

	if timescale > 0 {
		info.Duration = float64(duration) / float64(timescale)
	}
}

// parseTkhd 解析 tkhd box 获取宽高
func parseTkhd(box []byte, info *MP4Info) {
	if len(box) < 84 {
		return
	}

	// tkhd box 结构：
	// 4 bytes: size
	// 4 bytes: 'tkhd'
	// 1 byte:  version
	// 3 bytes: flags
	version := box[8]

	var widthOffset, heightOffset int
	if version == 1 {
		// 64-bit 版本
		widthOffset = 88
		heightOffset = 92
	} else {
		// 32-bit 版本
		widthOffset = 84
		heightOffset = 88
	}

	if len(box) >= heightOffset+4 {
		// 宽高是 16.16 固定小数点格式（32 bits）
		width := readUint32BE(box[widthOffset:])
		height := readUint32BE(box[heightOffset:])
		info.Width = int(width >> 16)   // 取高 16 位
		info.Height = int(height >> 16) // 取高 16 位
	}
}

// parseStsd 解析 stsd box 获取编码信息
func parseStsd(box []byte, info *MP4Info) {
	if len(box) < 16 {
		return
	}

	// stsd box 结构：
	// 4 bytes: size
	// 4 bytes: 'stsd'
	// 1 byte:  version
	// 3 bytes: flags
	// 4 bytes: entry count
	// ... sample entries

	// 跳过 header (8 bytes) + version/flags (4 bytes) + entry count (4 bytes)
	if len(box) < 24 {
		return
	}

	// 读取第一个 sample entry 的编码类型
	// sample entry 格式：size (4) + format (4) + ...
	codec := string(box[20:24])

	// 识别常见的视频编码格式
	switch codec {
	case "avc1", "avc3":
		info.Codec = "h264"
	case "hvc1", "hev1":
		info.Codec = "h265"
	case "vp08", "vp09":
		info.Codec = "vp8"
	case "av01":
		info.Codec = "av1"
	default:
		info.Codec = codec
	}
}

// readUint32BE 读取大端序 32 位整数
func readUint32BE(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// readUint64BE 读取大端序 64 位整数
func readUint64BE(b []byte) uint64 {
	return uint64(b[0])<<56 | uint64(b[1])<<48 | uint64(b[2])<<40 | uint64(b[3])<<32 |
		uint64(b[4])<<24 | uint64(b[5])<<16 | uint64(b[6])<<8 | uint64(b[7])
}

// parseFLVInfo 解析 FLV 基础信息
func parseFLVInfo(data []byte) *MP4Info {
	if len(data) < 13 {
		return nil
	}

	// FLV 文件结构：
	// 0-2: 'FLV' signature
	// 3: version
	// 4: flags (audio/video)
	// 5-8: header size (big-endian)
	// 9-12: previous tag size (always 0 for first tag)

	// 检查 FLV 签名
	if string(data[0:3]) != "FLV" {
		return nil
	}

	info := &MP4Info{}

	// FLV 的元数据通常在 onMetaData 标签中
	// 需要解析 AMF0 格式的元数据
	// 这里提供基础的元数据搜索
	metaPos := bytes.Index(data, []byte("onMetaData"))
	if metaPos > 0 && metaPos+100 < len(data) {
		// 搜索常见的元数据字段
		parseAMFMetadata(data[metaPos:], info)
	}

	return info
}

// parseAMFMetadata 解析 FLV 的 AMF 元数据
func parseAMFMetadata(data []byte, info *MP4Info) {
	// 简化的 AMF0 解析，搜索常见字段
	// AMF0 格式：type (1 byte) + data

	// 搜索 width
	if pos := bytes.Index(data, []byte("width")); pos > 0 && pos+15 < len(data) {
		// AMF number type is 0x00, followed by 8-byte double
		if data[pos+6] == 0x00 {
			width := readAMFNumber(data[pos+7:])
			info.Width = int(width)
		}
	}

	// 搜索 height
	if pos := bytes.Index(data, []byte("height")); pos > 0 && pos+16 < len(data) {
		if data[pos+7] == 0x00 {
			height := readAMFNumber(data[pos+8:])
			info.Height = int(height)
		}
	}

	// 搜索 duration
	if pos := bytes.Index(data, []byte("duration")); pos > 0 && pos+18 < len(data) {
		if data[pos+9] == 0x00 {
			duration := readAMFNumber(data[pos+10:])
			info.Duration = duration
		}
	}

	// 搜索 videocodecid
	if pos := bytes.Index(data, []byte("videocodecid")); pos > 0 && pos+22 < len(data) {
		if data[pos+13] == 0x00 {
			codecId := readAMFNumber(data[pos+14:])
			info.Codec = getFLVCodecName(int(codecId))
		}
	}
}

// readAMFNumber 读取 AMF0 Number 类型（8 字节 double）
func readAMFNumber(b []byte) float64 {
	if len(b) < 8 {
		return 0
	}
	bits := readUint64BE(b)
	return float64frombits(bits)
}

// float64frombits 将 uint64 转换为 float64
func float64frombits(b uint64) float64 {
	// 使用标准库的转换
	return *(*float64)(unsafe.Pointer(&b))
}

// getFLVCodecName 根据 FLV codec ID 返回编码名称
func getFLVCodecName(codecId int) string {
	switch codecId {
	case 2:
		return "h263"
	case 3:
		return "screen"
	case 4:
		return "vp6"
	case 5:
		return "vp6a"
	case 6:
		return "screen2"
	case 7:
		return "h264"
	case 12:
		return "h265"
	default:
		return fmt.Sprintf("unknown(%d)", codecId)
	}
}

// isImage 判断是否为图片
func isImage(mimeType string) bool {
	imageTypes := []string{
		"image/jpeg",
		"image/png",
		"image/gif",
		"image/webp",
	}
	for _, t := range imageTypes {
		if t == mimeType {
			return true
		}
	}
	return false
}

// isAudio 判断是否为音频
func isAudio(mimeType string) bool {
	audioTypes := []string{
		"audio/mpeg",
		"audio/mp3",
		"audio/wav",
		"audio/x-wav",
		"audio/flac",
		"audio/x-flac",
	}
	for _, t := range audioTypes {
		if t == mimeType {
			return true
		}
	}
	return false
}

// isVideo 判断是否为视频
func isVideo(mimeType string) bool {
	videoTypes := []string{
		"video/mp4",
		"video/quicktime",
		"video/x-matroska",
		"video/webm",
		"video/x-flv",
		"video/x-msvideo",
		"video/x-ms-wmv",
		"video/mpeg",
		"video/x-m4v",
		"video/3gpp",
		"video/3gpp2",
	}
	for _, t := range videoTypes {
		if t == mimeType {
			return true
		}
	}
	return false
}

// parseAVIInfo 解析 AVI 基础信息
func parseAVIInfo(data []byte) *MP4Info {
	if len(data) < 12 {
		return nil
	}

	// AVI 文件结构：RIFF header
	// 0-3: 'RIFF'
	// 4-7: file size - 8
	// 8-11: 'AVI ' or 'AVIX'
	if string(data[0:4]) != "RIFF" {
		return nil
	}

	if len(data) < 12 || (string(data[8:12]) != "AVI " && string(data[8:12]) != "AVIX") {
		return nil
	}

	info := &MP4Info{}

	// 查找 'hdrl' (header list) chunk
	hdrlPos := bytes.Index(data, []byte("hdrl"))
	if hdrlPos < 0 || hdrlPos+8 > len(data) {
		return info
	}

	// 查找 'avih' (AVI header) chunk
	avihPos := bytes.Index(data[hdrlPos:], []byte("avih"))
	if avihPos < 0 {
		return info
	}
	avihPos += hdrlPos

	// avih chunk 结构（从 'avih' 之后的数据开始）：
	// 4 bytes: 'avih'
	// 4 bytes: chunk size
	// 4 bytes: microseconds per frame
	// 4 bytes: max bytes per second
	// 4 bytes: padding
	// 4 bytes: flags
	// 4 bytes: total frames
	// 4 bytes: initial frames
	// 4 bytes: streams
	// 4 bytes: suggested buffer size
	// 4 bytes: width
	// 4 bytes: height

	if avihPos+56 > len(data) {
		return info
	}

	// 跳过 'avih' (4) + chunk size (4) = 8
	avihData := data[avihPos+8:]

	// 读取 microseconds per frame（微秒/帧）
	microSecPerFrame := readUint32LE(avihData[0:4])

	// 读取 total frames
	totalFrames := readUint32LE(avihData[16:20])

	// 读取宽高
	info.Width = int(readUint32LE(avihData[32:36]))
	info.Height = int(readUint32LE(avihData[36:40]))

	// 计算时长：总帧数 * 每帧微秒 / 1000000 = 秒
	if microSecPerFrame > 0 && totalFrames > 0 {
		info.Duration = float64(totalFrames) * float64(microSecPerFrame) / 1000000.0
	}

	// 尝试查找视频流的编码信息（在 strf chunk 中）
	strlPos := bytes.Index(data[hdrlPos:], []byte("strl"))
	if strlPos >= 0 {
		strlPos += hdrlPos
		// 在 strl 中查找 strf (stream format)
		strfPos := bytes.Index(data[strlPos:], []byte("strf"))
		if strfPos >= 0 && strlPos+strfPos+28 < len(data) {
			// strf 结构（视频 - BITMAPINFOHEADER）：
			// 0-3: 'strf'
			// 4-7: chunk size
			// 8-11: biSize (BITMAPINFOHEADER size, usually 40)
			// 12-15: biWidth
			// 16-19: biHeight
			// 20-21: biPlanes
			// 22-23: biBitCount
			// 24-27: biCompression (FourCC codec)
			compressionPos := strlPos + strfPos + 24
			if compressionPos+4 <= len(data) {
				codec := data[compressionPos : compressionPos+4]
				// 过滤掉空值
				if codec[0] != 0 || codec[1] != 0 || codec[2] != 0 || codec[3] != 0 {
					info.Codec = string(codec)
				}
			}
		}
	}

	return info
}

// parseMPEGInfo 解析 MPEG 基础信息
func parseMPEGInfo(data []byte) *MP4Info {
	info := &MP4Info{}

	if len(data) < 12 {
		return info
	}

	// 查找 MPEG sequence header (0x000001B3)
	for i := 0; i < len(data)-7; i++ {
		if data[i] == 0x00 && data[i+1] == 0x00 && data[i+2] == 0x01 && data[i+3] == 0xB3 {
			// 找到 sequence header
			// 接下来的 12 bits 是水平尺寸
			// 然后 12 bits 是垂直尺寸
			if i+7 > len(data) {
				break
			}

			// 读取宽高（大端序）
			width := (uint16(data[i+4]) << 4) | (uint16(data[i+5]) >> 4)
			height := ((uint16(data[i+5]) & 0x0F) << 8) | uint16(data[i+6])

			info.Width = int(width)
			info.Height = int(height)

			// MPEG 编码
			info.Codec = "mpeg"

			// MPEG 时长无法从头部获取，需要扫描整个文件或读取最后的 PTS
			// 这里仅提供分辨率信息
			break
		}
	}

	return info
}

// parseEBMLInfo 解析 EBML (MKV/WebM) 基础信息
func parseEBMLInfo(data []byte) *MP4Info {
	if len(data) < 4 {
		return nil
	}

	// EBML 文件以 EBML header 开始
	// EBML ID: 0x1A45DFA3
	if !(data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3) {
		return nil
	}

	info := &MP4Info{}
	pos := 0

	// 查找 Segment element (0x18538067)
	segmentPos := findEBMLElement(data, []byte{0x18, 0x53, 0x80, 0x67})
	if segmentPos < 0 {
		return info
	}

	pos = segmentPos
	segmentData := data[pos:]

	// 跳过 Segment ID 和 size
	pos = 4
	sizeLen, _ := readEBMLSize(segmentData[pos:])
	pos += sizeLen

	if pos >= len(segmentData) {
		return info
	}

	segmentContent := segmentData[pos:]

	// 查找 Info element (0x1549A966) 获取时长
	infoElemPos := findEBMLElement(segmentContent, []byte{0x15, 0x49, 0xA9, 0x66})
	if infoElemPos >= 0 {
		infoData := segmentContent[infoElemPos+4:]
		sizeLen, _ := readEBMLSize(infoData)
		infoContent := infoData[sizeLen:]

		// 查找 Duration element (0x4489)
		durationPos := findEBMLElement(infoContent, []byte{0x44, 0x89})
		if durationPos >= 0 {
			durationData := infoContent[durationPos+2:]
			sizeLen, size := readEBMLSize(durationData)
			if size > 0 && size <= 8 && sizeLen+int(size) <= len(durationData) {
				// Duration 是 float (通常是毫秒)
				durationBytes := durationData[sizeLen : sizeLen+int(size)]
				if len(durationBytes) == 8 {
					durationBits := readUint64BE(durationBytes)
					durationFloat := float64frombits(durationBits)
					// Duration 单位通常是毫秒，需要除以 1000
					info.Duration = durationFloat / 1000.0
				} else if len(durationBytes) == 4 {
					durationBits := readUint32BE(durationBytes)
					durationFloat := float32frombits(durationBits)
					info.Duration = float64(durationFloat) / 1000.0
				}
			}
		}
	}

	// 查找 Tracks element (0x1654AE6B) 获取视频轨道信息
	tracksPos := findEBMLElement(segmentContent, []byte{0x16, 0x54, 0xAE, 0x6B})
	if tracksPos >= 0 {
		tracksData := segmentContent[tracksPos+4:]
		sizeLen, _ := readEBMLSize(tracksData)
		tracksContent := tracksData[sizeLen:]

		// 查找 TrackEntry element (0xAE)
		trackEntryPos := findEBMLElement(tracksContent, []byte{0xAE})
		if trackEntryPos >= 0 {
			trackData := tracksContent[trackEntryPos+1:]
			sizeLen, _ := readEBMLSize(trackData)
			trackContent := trackData[sizeLen:]

			// 查找 Video element (0xE0)
			videoPos := findEBMLElement(trackContent, []byte{0xE0})
			if videoPos >= 0 {
				videoData := trackContent[videoPos+1:]
				sizeLen, _ := readEBMLSize(videoData)
				videoContent := videoData[sizeLen:]

				// 查找 PixelWidth (0xB0)
				widthPos := findEBMLElement(videoContent, []byte{0xB0})
				if widthPos >= 0 {
					widthData := videoContent[widthPos+1:]
					sizeLen, size := readEBMLSize(widthData)
					if size > 0 && size <= 8 && sizeLen+int(size) <= len(widthData) {
						info.Width = int(readEBMLUint(widthData[sizeLen : sizeLen+int(size)]))
					}
				}

				// 查找 PixelHeight (0xBA)
				heightPos := findEBMLElement(videoContent, []byte{0xBA})
				if heightPos >= 0 {
					heightData := videoContent[heightPos+1:]
					sizeLen, size := readEBMLSize(heightData)
					if size > 0 && size <= 8 && sizeLen+int(size) <= len(heightData) {
						info.Height = int(readEBMLUint(heightData[sizeLen : sizeLen+int(size)]))
					}
				}
			}

			// 查找 CodecID (0x86)
			codecPos := findEBMLElement(trackContent, []byte{0x86})
			if codecPos >= 0 {
				codecData := trackContent[codecPos+1:]
				sizeLen, size := readEBMLSize(codecData)
				if size > 0 && sizeLen+int(size) <= len(codecData) {
					codecStr := string(codecData[sizeLen : sizeLen+int(size)])
					// 简化 codec 名称
					if bytes.Contains([]byte(codecStr), []byte("VP8")) {
						info.Codec = "vp8"
					} else if bytes.Contains([]byte(codecStr), []byte("VP9")) {
						info.Codec = "vp9"
					} else if bytes.Contains([]byte(codecStr), []byte("AV1")) {
						info.Codec = "av1"
					} else if bytes.Contains([]byte(codecStr), []byte("H264")) || bytes.Contains([]byte(codecStr), []byte("AVC")) {
						info.Codec = "h264"
					} else if bytes.Contains([]byte(codecStr), []byte("H265")) || bytes.Contains([]byte(codecStr), []byte("HEVC")) {
						info.Codec = "h265"
					} else {
						info.Codec = codecStr
					}
				}
			}
		}
	}

	return info
}

// findEBMLElement 在 EBML 数据中查找指定的元素 ID
func findEBMLElement(data []byte, elementID []byte) int {
	return bytes.Index(data, elementID)
}

// readEBMLSize 读取 EBML 可变长度大小字段
// 返回：(size字段的字节数, 实际大小值)
func readEBMLSize(data []byte) (int, uint64) {
	if len(data) == 0 {
		return 0, 0
	}

	firstByte := data[0]
	if firstByte == 0 {
		return 0, 0
	}

	// 计算长度：找到第一个 1 bit 的位置
	var numBytes int
	var mask byte
	for i := 0; i < 8; i++ {
		mask = byte(1 << uint(7-i))
		if firstByte&mask != 0 {
			numBytes = i + 1
			break
		}
	}

	if numBytes == 0 || numBytes > len(data) {
		return 0, 0
	}

	// 读取大小值
	var size uint64
	size = uint64(firstByte & ^mask) // 清除标记位

	for i := 1; i < numBytes; i++ {
		size = (size << 8) | uint64(data[i])
	}

	return numBytes, size
}

// readEBMLUint 读取 EBML 无符号整数
func readEBMLUint(data []byte) uint64 {
	var result uint64
	for _, b := range data {
		result = (result << 8) | uint64(b)
	}
	return result
}

// readUint32LE 读取小端序 32 位整数
func readUint32LE(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// float32frombits 将 uint32 转换为 float32
func float32frombits(b uint32) float32 {
	return *(*float32)(unsafe.Pointer(&b))
}
