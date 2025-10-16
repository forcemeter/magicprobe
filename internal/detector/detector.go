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
	"time"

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
}

// Detector 文件探测器
type Detector struct {
	maxBytes int64
}

// NewDetector 创建探测器
func NewDetector() *Detector {
	return &Detector{
		maxBytes: 8192, // 默认读取 8KB
	}
}

// DetectFile 探测本地文件
func (d *Detector) DetectFile(path string) (*Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	// 读取文件头
	head := make([]byte, d.maxBytes)
	n, err := f.Read(head)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}
	head = head[:n]

	// 重置文件指针
	_, err = f.Seek(0, 0)
	if err != nil {
		return nil, fmt.Errorf("重置文件指针失败: %w", err)
	}

	result := &Result{
		Source: path,
	}

	// 识别文件类型
	if err := d.detectType(head, result); err != nil {
		return nil, err
	}

	// 提取元数据
	if err := d.extractMetadata(f, head, result); err != nil {
		// 元数据提取失败不影响结果
		// 仅记录日志或忽略
	}

	return result, nil
}

// DetectURL 探测远程文件
func (d *Detector) DetectURL(url string) (*Result, error) {
	// 创建 Range 请求
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", d.maxBytes-1))

	// 发送请求
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应数据
	head, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	result := &Result{
		Source: url,
	}

	// 识别文件类型
	if err := d.detectType(head, result); err != nil {
		return nil, err
	}

	// 提取元数据
	reader := bytes.NewReader(head)
	if err := d.extractMetadata(reader, head, result); err != nil {
		// 元数据提取失败不影响结果
	}

	return result, nil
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
	// 这里提供基础的 MP4 解析示例
	if result.Type == "video/mp4" {
		info := parseMP4Info(data)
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
	// 这是一个简化的实现，仅解析部分 MP4 box
	// 完整实现需要解析 moov/trak/mdia 等 box
	info := &MP4Info{}

	// 查找 ftyp box
	if len(data) < 12 {
		return nil
	}

	// 简单的尺寸和编码信息提取
	// 注意：这只是示例，实际需要完整的 MP4 解析库
	if bytes.Contains(data, []byte("avc1")) {
		info.Codec = "h264"
	} else if bytes.Contains(data, []byte("hvc1")) || bytes.Contains(data, []byte("hev1")) {
		info.Codec = "h265"
	}

	// 这里需要更复杂的 box 解析来获取准确的宽高和时长
	// 由于只读取了文件头，可能无法获取完整信息

	return info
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
	}
	for _, t := range videoTypes {
		if t == mimeType {
			return true
		}
	}
	return false
}
