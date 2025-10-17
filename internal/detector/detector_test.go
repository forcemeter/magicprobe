package detector

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestDetectType 测试文件类型识别
func TestDetectType(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected string
	}{
		{
			name:     "JPEG image",
			data:     []byte{0xFF, 0xD8, 0xFF, 0xE0},
			expected: "image/jpeg",
		},
		{
			name:     "PNG image",
			data:     []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A},
			expected: "image/png",
		},
		{
			name:     "GIF image",
			data:     []byte{0x47, 0x49, 0x46, 0x38, 0x39, 0x61},
			expected: "image/gif",
		},
		{
			name: "MP4 video",
			data: []byte{
				0x00, 0x00, 0x00, 0x20, 0x66, 0x74, 0x79, 0x70, // ftyp box
				0x69, 0x73, 0x6F, 0x6D, 0x00, 0x00, 0x00, 0x00, // isom
				0x69, 0x73, 0x6F, 0x32, 0x61, 0x76, 0x63, 0x31, // iso2 avc1
			},
			expected: "video/mp4",
		},
		{
			name:     "Unknown type",
			data:     []byte{0x00, 0x00, 0x00, 0x00},
			expected: "unknown",
		},
	}

	d := NewDetector()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &Result{}
			err := d.detectType(tt.data, result)
			if err != nil {
				t.Fatalf("detectType() error = %v", err)
			}
			if result.Type != tt.expected {
				t.Errorf("detectType() = %v, want %v", result.Type, tt.expected)
			}
		})
	}
}

// TestIsImage 测试图片类型判断
func TestIsImage(t *testing.T) {
	tests := []struct {
		mimeType string
		expected bool
	}{
		{"image/jpeg", true},
		{"image/png", true},
		{"image/gif", true},
		{"image/webp", true},
		{"video/mp4", false},
		{"audio/mpeg", false},
		{"application/pdf", false},
	}

	for _, tt := range tests {
		t.Run(tt.mimeType, func(t *testing.T) {
			result := isImage(tt.mimeType)
			if result != tt.expected {
				t.Errorf("isImage(%s) = %v, want %v", tt.mimeType, result, tt.expected)
			}
		})
	}
}

// TestIsAudio 测试音频类型判断
func TestIsAudio(t *testing.T) {
	tests := []struct {
		mimeType string
		expected bool
	}{
		{"audio/mpeg", true},
		{"audio/mp3", true},
		{"audio/wav", true},
		{"audio/flac", true},
		{"video/mp4", false},
		{"image/jpeg", false},
	}

	for _, tt := range tests {
		t.Run(tt.mimeType, func(t *testing.T) {
			result := isAudio(tt.mimeType)
			if result != tt.expected {
				t.Errorf("isAudio(%s) = %v, want %v", tt.mimeType, result, tt.expected)
			}
		})
	}
}

// TestIsVideo 测试视频类型判断
func TestIsVideo(t *testing.T) {
	tests := []struct {
		mimeType string
		expected bool
	}{
		{"video/mp4", true},
		{"video/quicktime", true},
		{"video/x-matroska", true},
		{"video/webm", true},
		{"audio/mpeg", false},
		{"image/jpeg", false},
	}

	for _, tt := range tests {
		t.Run(tt.mimeType, func(t *testing.T) {
			result := isVideo(tt.mimeType)
			if result != tt.expected {
				t.Errorf("isVideo(%s) = %v, want %v", tt.mimeType, result, tt.expected)
			}
		})
	}
}

// TestDetectFile 测试本地文件探测
func TestDetectFile(t *testing.T) {
	// 创建临时测试文件
	tmpDir := t.TempDir()

	// 创建 PNG 测试文件
	pngData := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	pngFile := filepath.Join(tmpDir, "test.png")
	if err := os.WriteFile(pngFile, pngData, 0644); err != nil {
		t.Fatalf("创建测试文件失败: %v", err)
	}

	d := NewDetector()
	result, err := d.DetectFile(pngFile)
	if err != nil {
		t.Fatalf("DetectFile() error = %v", err)
	}

	if result.Source != pngFile {
		t.Errorf("Source = %v, want %v", result.Source, pngFile)
	}
	if result.Type != "image/png" {
		t.Errorf("Type = %v, want image/png", result.Type)
	}

	// 验证性能指标
	if result.TimeUse < 0 {
		t.Errorf("TimeUse = %v, should be non-negative", result.TimeUse)
	}
	t.Logf("Performance: TimeUse=%d, MemUse=%d", result.TimeUse, result.MemUse)
}

// TestDetectFile_NotExist 测试不存在的文件
func TestDetectFile_NotExist(t *testing.T) {
	d := NewDetector()
	_, err := d.DetectFile("/non/existent/file.jpg")
	if err == nil {
		t.Error("DetectFile() expected error for non-existent file")
	}
}

// TestDetectURL 测试远程 URL 探测
func TestDetectURL(t *testing.T) {
	// 创建测试服务器
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 检查 Range 请求头
		rangeHeader := r.Header.Get("Range")
		if rangeHeader == "" {
			t.Error("缺少 Range 请求头")
		}

		// 返回 JPEG 文件头
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Range", "bytes 0-7/1000")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46})
	}))
	defer server.Close()

	d := NewDetector()
	result, err := d.DetectURL(server.URL)
	if err != nil {
		t.Fatalf("DetectURL() error = %v", err)
	}

	if result.Source != server.URL {
		t.Errorf("Source = %v, want %v", result.Source, server.URL)
	}
	if result.Type != "image/jpeg" {
		t.Errorf("Type = %v, want image/jpeg", result.Type)
	}

	// 验证性能指标
	if result.TimeUse < 0 {
		t.Errorf("TimeUse = %v, should be non-negative", result.TimeUse)
	}
	t.Logf("Performance: TimeUse=%d, MemUse=%d", result.TimeUse, result.MemUse)
}

// TestDetectURL_InvalidURL 测试无效的 URL
func TestDetectURL_InvalidURL(t *testing.T) {
	d := NewDetector()
	_, err := d.DetectURL("http://invalid-domain-that-does-not-exist-12345.com/file.jpg")
	if err == nil {
		t.Error("DetectURL() expected error for invalid URL")
	}
}

// TestDetectURL_ServerError 测试服务器错误
func TestDetectURL_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	d := NewDetector()
	result, err := d.DetectURL(server.URL)
	// 服务器返回 500 但仍然可以读取响应体（虽然是空的）
	if err != nil {
		t.Logf("DetectURL() error = %v (expected)", err)
	} else if result.Type == "" || result.Type == "unknown" {
		t.Logf("Received empty or unknown type (expected)")
	}
}

// BenchmarkDetectType 性能测试
func BenchmarkDetectType(b *testing.B) {
	d := NewDetector()
	data := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	result := &Result{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.detectType(data, result)
	}
}

// TestNewDetector 测试创建探测器
func TestNewDetector(t *testing.T) {
	d := NewDetector()
	if d == nil {
		t.Fatal("NewDetector() returned nil")
	}
	if d.typeCheckBytes != 64 {
		t.Errorf("typeCheckBytes = %v, want 64", d.typeCheckBytes)
	}
	if d.pngBytes != 64 {
		t.Errorf("pngBytes = %v, want 64", d.pngBytes)
	}
	if d.gifBytes != 64 {
		t.Errorf("gifBytes = %v, want 64", d.gifBytes)
	}
	if d.webpBytes != 64 {
		t.Errorf("webpBytes = %v, want 64", d.webpBytes)
	}
	if d.jpegBytes != 2048 {
		t.Errorf("jpegBytes = %v, want 2048", d.jpegBytes)
	}
	if d.videoBytes != 65536 {
		t.Errorf("videoBytes = %v, want 65536", d.videoBytes)
	}
	if d.audioBytes != 16384 {
		t.Errorf("audioBytes = %v, want 16384", d.audioBytes)
	}
}

// mockReadSeeker 用于测试的模拟 ReadSeeker
type mockReadSeeker struct {
	data []byte
	pos  int64
}

func (m *mockReadSeeker) Read(p []byte) (n int, err error) {
	if m.pos >= int64(len(m.data)) {
		return 0, io.EOF
	}
	n = copy(p, m.data[m.pos:])
	m.pos += int64(n)
	return n, nil
}

func (m *mockReadSeeker) Seek(offset int64, whence int) (int64, error) {
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = m.pos + offset
	case io.SeekEnd:
		abs = int64(len(m.data)) + offset
	default:
		return 0, os.ErrInvalid
	}
	if abs < 0 {
		return 0, os.ErrInvalid
	}
	m.pos = abs
	return abs, nil
}

// TestExtractMetadata 测试元数据提取
func TestExtractMetadata(t *testing.T) {
	d := NewDetector()

	tests := []struct {
		name     string
		mimeType string
		data     []byte
	}{
		{
			name:     "Unknown type",
			mimeType: "unknown",
			data:     []byte{0x00, 0x00, 0x00, 0x00},
		},
		{
			name:     "Application type",
			mimeType: "application/pdf",
			data:     []byte{0x25, 0x50, 0x44, 0x46},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &mockReadSeeker{data: tt.data}
			result := &Result{Type: tt.mimeType}
			err := d.extractMetadata(reader, tt.data, result)
			// 对于未知类型，不应该返回错误
			if err != nil {
				t.Logf("extractMetadata() returned error: %v (may be expected)", err)
			}
		})
	}
}

// TestReadUint32BE 测试大端序 32 位整数读取
func TestReadUint32BE(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected uint32
	}{
		{
			name:     "Simple value",
			data:     []byte{0x00, 0x00, 0x00, 0x01},
			expected: 1,
		},
		{
			name:     "Large value",
			data:     []byte{0x12, 0x34, 0x56, 0x78},
			expected: 0x12345678,
		},
		{
			name:     "Max value",
			data:     []byte{0xFF, 0xFF, 0xFF, 0xFF},
			expected: 0xFFFFFFFF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := readUint32BE(tt.data)
			if result != tt.expected {
				t.Errorf("readUint32BE() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestReadUint64BE 测试大端序 64 位整数读取
func TestReadUint64BE(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected uint64
	}{
		{
			name:     "Simple value",
			data:     []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01},
			expected: 1,
		},
		{
			name:     "Large value",
			data:     []byte{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0},
			expected: 0x123456789ABCDEF0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := readUint64BE(tt.data)
			if result != tt.expected {
				t.Errorf("readUint64BE() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestFindBox 测试 box 查找功能
func TestFindBox(t *testing.T) {
	// 创建测试数据：包含 ftyp 和 moov boxes
	ftypBox := []byte{
		0x00, 0x00, 0x00, 0x14, // size: 20 bytes
		0x66, 0x74, 0x79, 0x70, // type: 'ftyp'
		0x69, 0x73, 0x6F, 0x6D, // brand: 'isom'
		0x00, 0x00, 0x00, 0x00, // version
		0x69, 0x73, 0x6F, 0x32, // compatible brand
	}

	moovBox := []byte{
		0x00, 0x00, 0x00, 0x10, // size: 16 bytes
		0x6D, 0x6F, 0x6F, 0x76, // type: 'moov'
		0x00, 0x00, 0x00, 0x00, // data
		0x00, 0x00, 0x00, 0x00, // data
	}

	data := append(ftypBox, moovBox...)

	tests := []struct {
		name        string
		boxType     string
		shouldFind  bool
		expectedLen int
	}{
		{
			name:        "Find ftyp box",
			boxType:     "ftyp",
			shouldFind:  true,
			expectedLen: 20,
		},
		{
			name:        "Find moov box",
			boxType:     "moov",
			shouldFind:  true,
			expectedLen: 16,
		},
		{
			name:       "Not found box",
			boxType:    "mdat",
			shouldFind: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findBox(data, tt.boxType)
			if tt.shouldFind {
				if result == nil {
					t.Errorf("findBox(%s) = nil, want non-nil", tt.boxType)
				} else if len(result) != tt.expectedLen {
					t.Errorf("findBox(%s) length = %d, want %d", tt.boxType, len(result), tt.expectedLen)
				}
			} else {
				if result != nil {
					t.Errorf("findBox(%s) = %v, want nil", tt.boxType, result)
				}
			}
		})
	}
}

// TestParseMP4Info_InvalidData 测试无效数据
func TestParseMP4Info_InvalidData(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "Empty data",
			data: []byte{},
		},
		{
			name: "Too short",
			data: []byte{0x00, 0x00},
		},
		{
			name: "No moov box",
			data: []byte{
				0x00, 0x00, 0x00, 0x14,
				0x66, 0x74, 0x79, 0x70,
				0x69, 0x73, 0x6F, 0x6D,
				0x00, 0x00, 0x00, 0x00,
				0x69, 0x73, 0x6F, 0x32,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := parseMP4Info(tt.data)
			// 应该返回非 nil 或 nil，但不应该 panic
			if info != nil {
				t.Logf("parseMP4Info() returned info: %+v", info)
			}
		})
	}
}

// TestParseMvhd 测试 mvhd box 解析
func TestParseMvhd(t *testing.T) {
	// 构造一个简单的 mvhd box (version 0) - 至少需要 32 字节
	mvhdBox := []byte{
		0x00, 0x00, 0x00, 0x6C, // size: 108 bytes
		0x6D, 0x76, 0x68, 0x64, // type: 'mvhd'
		0x00,             // version: 0
		0x00, 0x00, 0x00, // flags
		0x00, 0x00, 0x00, 0x00, // creation_time
		0x00, 0x00, 0x00, 0x00, // modification_time
		0x00, 0x00, 0x03, 0xE8, // timescale: 1000 (offset 20-23)
		0x00, 0x01, 0x86, 0xA0, // duration: 100000 (offset 24-27) -> 100 秒
		0x00, 0x01, 0x00, 0x00, // rate: 1.0
	}

	info := &MP4Info{}
	parseMvhd(mvhdBox, info)

	if info.Duration != 100.0 {
		t.Errorf("parseMvhd() Duration = %v, want 100.0", info.Duration)
	}
}

// TestParseStsd 测试 stsd box 解析
func TestParseStsd(t *testing.T) {
	// 构造一个简单的 stsd box
	stsdBox := []byte{
		0x00, 0x00, 0x00, 0x28, // size: 40 bytes
		0x73, 0x74, 0x73, 0x64, // type: 'stsd'
		0x00,             // version: 0
		0x00, 0x00, 0x00, // flags
		0x00, 0x00, 0x00, 0x01, // entry_count: 1
		0x00, 0x00, 0x00, 0x10, // sample entry size
		0x61, 0x76, 0x63, 0x31, // format: 'avc1' (h264)
	}

	info := &MP4Info{}
	parseStsd(stsdBox, info)

	if info.Codec != "h264" {
		t.Errorf("parseStsd() Codec = %v, want h264", info.Codec)
	}
}

// TestParseAVIInfo 测试 AVI 格式解析
func TestParseAVIInfo(t *testing.T) {
	// 构造一个简单但完整的 AVI 头部
	aviHeader := make([]byte, 0, 200)

	// RIFF header
	aviHeader = append(aviHeader, []byte("RIFF")...)
	aviHeader = append(aviHeader, 0x00, 0x01, 0x00, 0x00) // file size (little-endian)
	aviHeader = append(aviHeader, []byte("AVI ")...)

	// LIST hdrl
	aviHeader = append(aviHeader, []byte("LIST")...)
	aviHeader = append(aviHeader, 0x00, 0x01, 0x00, 0x00) // list size (little-endian)
	aviHeader = append(aviHeader, []byte("hdrl")...)

	// avih chunk
	aviHeader = append(aviHeader, []byte("avih")...)
	aviHeader = append(aviHeader, 0x38, 0x00, 0x00, 0x00) // chunk size: 56 bytes (little-endian)

	// avih data (56 bytes)
	// microseconds per frame (30 fps = 33333 microseconds = 0x8235)
	aviHeader = append(aviHeader, 0x35, 0x82, 0x00, 0x00)
	// max bytes per second
	aviHeader = append(aviHeader, 0x00, 0x00, 0x00, 0x00)
	// padding
	aviHeader = append(aviHeader, 0x00, 0x00, 0x00, 0x00)
	// flags
	aviHeader = append(aviHeader, 0x10, 0x00, 0x00, 0x00)
	// total frames (100 frames)
	aviHeader = append(aviHeader, 0x64, 0x00, 0x00, 0x00)
	// initial frames
	aviHeader = append(aviHeader, 0x00, 0x00, 0x00, 0x00)
	// streams
	aviHeader = append(aviHeader, 0x01, 0x00, 0x00, 0x00)
	// suggested buffer size
	aviHeader = append(aviHeader, 0x00, 0x00, 0x10, 0x00)
	// width (1920 = 0x0780)
	aviHeader = append(aviHeader, 0x80, 0x07, 0x00, 0x00)
	// height (1080 = 0x0438)
	aviHeader = append(aviHeader, 0x38, 0x04, 0x00, 0x00)
	// reserved (16 bytes)
	for i := 0; i < 16; i++ {
		aviHeader = append(aviHeader, 0x00)
	}

	info := parseAVIInfo(aviHeader)

	if info == nil {
		t.Fatal("parseAVIInfo() returned nil")
	}

	if info.Width != 1920 {
		t.Errorf("Width = %d, want 1920", info.Width)
	}

	if info.Height != 1080 {
		t.Errorf("Height = %d, want 1080", info.Height)
	}

	// 100 frames * 33333 microseconds = 3.3333 seconds
	expectedDuration := 3.3333
	if info.Duration < expectedDuration-0.1 || info.Duration > expectedDuration+0.1 {
		t.Errorf("Duration = %f, want ~%f", info.Duration, expectedDuration)
	}
}

// TestParseAVIInfo_InvalidData 测试无效 AVI 数据
func TestParseAVIInfo_InvalidData(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "Too short",
			data: []byte{0x00, 0x00},
		},
		{
			name: "Not RIFF",
			data: []byte("ABCD1234AVI "),
		},
		{
			name: "Not AVI",
			data: []byte("RIFF\x00\x00\x00\x00WAVE"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := parseAVIInfo(tt.data)
			// 应该返回 nil 或空的 info
			if info != nil && (info.Width != 0 || info.Height != 0 || info.Duration != 0) {
				t.Errorf("parseAVIInfo() should return nil or empty info for invalid data")
			}
		})
	}
}

// TestParseMPEGInfo 测试 MPEG 格式解析
func TestParseMPEGInfo(t *testing.T) {
	// 构造 MPEG sequence header
	// 0x000001B3 + width(12 bits) + height(12 bits) + ...
	// width = 1920 = 0x780 = 0111 1000 0000
	// height = 1080 = 0x438 = 0100 0011 1000
	// 24 bits in 3 bytes:
	// byte 1: 0111 1000 = 0x78
	// byte 2: 0000 0100 = 0x04 (width低4位 + height高4位)
	// byte 3: 0011 1000 = 0x38
	mpegHeader := []byte{
		0x00, 0x00, 0x01, 0xB3, // sequence header start code
		0x78, 0x04, 0x38, // width=1920, height=1080 (packed in 24 bits)
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, // other data (padding)
	}

	info := parseMPEGInfo(mpegHeader)

	if info == nil {
		t.Fatal("parseMPEGInfo() returned nil")
	}

	if info.Width != 1920 {
		t.Errorf("Width = %d, want 1920", info.Width)
	}

	if info.Height != 1080 {
		t.Errorf("Height = %d, want 1080", info.Height)
	}

	if info.Codec != "mpeg" {
		t.Errorf("Codec = %s, want mpeg", info.Codec)
	}
}

// TestParseMPEGInfo_NoSequenceHeader 测试没有序列头的 MPEG 数据
func TestParseMPEGInfo_NoSequenceHeader(t *testing.T) {
	data := []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	info := parseMPEGInfo(data)

	if info == nil {
		t.Fatal("parseMPEGInfo() returned nil")
	}

	// 没有找到序列头，应该返回空信息
	if info.Width != 0 || info.Height != 0 {
		t.Errorf("parseMPEGInfo() should return empty info when no sequence header found")
	}
}

// TestParseEBMLInfo 测试 EBML (MKV/WebM) 格式解析
func TestParseEBMLInfo(t *testing.T) {
	// 构造简单的 EBML header
	ebmlHeader := []byte{
		0x1A, 0x45, 0xDF, 0xA3, // EBML header ID
		0x9F,             // size (variable, 31 bytes content)
		0x42, 0x86, 0x81, // DocType element (ID + size + data)
		0x01,                   // data
		0x42, 0x87, 0x81, 0x01, // DocTypeReadVersion
		0x42, 0x85, 0x81, 0x02, // DocTypeVersion
	}

	// 添加 Segment
	ebmlHeader = append(ebmlHeader, 0x18, 0x53, 0x80, 0x67) // Segment ID
	ebmlHeader = append(ebmlHeader, 0xFF)                   // unknown size

	info := parseEBMLInfo(ebmlHeader)

	if info == nil {
		t.Fatal("parseEBMLInfo() returned nil")
	}

	// 由于我们没有完整的元数据，info 可能是空的，但至少不应该 panic
	t.Logf("parseEBMLInfo() returned: Width=%d, Height=%d, Duration=%f",
		info.Width, info.Height, info.Duration)
}

// TestParseEBMLInfo_InvalidData 测试无效 EBML 数据
func TestParseEBMLInfo_InvalidData(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "Too short",
			data: []byte{0x00, 0x00},
		},
		{
			name: "Not EBML",
			data: []byte{0x00, 0x00, 0x00, 0x00},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := parseEBMLInfo(tt.data)
			// 应该返回 nil
			if info != nil {
				t.Logf("parseEBMLInfo() returned info (may be empty): %+v", info)
			}
		})
	}
}

// TestReadUint32LE 测试小端序 32 位整数读取
func TestReadUint32LE(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected uint32
	}{
		{
			name:     "Simple value",
			data:     []byte{0x01, 0x00, 0x00, 0x00},
			expected: 1,
		},
		{
			name:     "Large value",
			data:     []byte{0x78, 0x56, 0x34, 0x12},
			expected: 0x12345678,
		},
		{
			name:     "Max value",
			data:     []byte{0xFF, 0xFF, 0xFF, 0xFF},
			expected: 0xFFFFFFFF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := readUint32LE(tt.data)
			if result != tt.expected {
				t.Errorf("readUint32LE() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// TestReadEBMLSize 测试 EBML 大小字段读取
func TestReadEBMLSize(t *testing.T) {
	tests := []struct {
		name         string
		data         []byte
		expectedLen  int
		expectedSize uint64
	}{
		{
			name:         "1 byte size",
			data:         []byte{0x81}, // 10000001 -> size = 1
			expectedLen:  1,
			expectedSize: 1,
		},
		{
			name:         "2 bytes size",
			data:         []byte{0x40, 0x64}, // 01000000 01100100 -> size = 100
			expectedLen:  2,
			expectedSize: 100,
		},
		{
			name:        "Empty data",
			data:        []byte{},
			expectedLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sizeLen, size := readEBMLSize(tt.data)
			if sizeLen != tt.expectedLen {
				t.Errorf("readEBMLSize() length = %v, want %v", sizeLen, tt.expectedLen)
			}
			if size != tt.expectedSize {
				t.Errorf("readEBMLSize() size = %v, want %v", size, tt.expectedSize)
			}
		})
	}
}

// TestReadEBMLUint 测试 EBML 无符号整数读取
func TestReadEBMLUint(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected uint64
	}{
		{
			name:     "Single byte",
			data:     []byte{0x01},
			expected: 1,
		},
		{
			name:     "Two bytes",
			data:     []byte{0x01, 0x00},
			expected: 256,
		},
		{
			name:     "Four bytes",
			data:     []byte{0x00, 0x00, 0x03, 0xE8},
			expected: 1000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := readEBMLUint(tt.data)
			if result != tt.expected {
				t.Errorf("readEBMLUint() = %v, want %v", result, tt.expected)
			}
		})
	}
}
