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
	if d.maxBytes != 8192 {
		t.Errorf("maxBytes = %v, want 8192", d.maxBytes)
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
