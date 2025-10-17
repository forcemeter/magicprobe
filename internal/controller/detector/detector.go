package detector

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/forcemeter/magicprobe/api/detector"
	detectorPkg "github.com/forcemeter/magicprobe/internal/detector"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/util/grand"
)

// Controller 探测器控制器
type Controller struct{}

// New 创建控制器
func New() *Controller {
	return &Controller{}
}

// Detect 探测媒体文件
func (c *Controller) Detect(ctx context.Context, req *detector.DetectReq) (res *detector.DetectRes, err error) {
	// 参数验证
	if req.URL == "" && req.File == "" {
		return nil, gerror.New("必须提供 URL 或 File 参数")
	}

	if req.URL != "" && req.File != "" {
		return nil, gerror.New("URL 和 File 参数不能同时使用")
	}

	// 创建探测器
	d := detectorPkg.NewDetector()

	var result *detectorPkg.Result

	// 执行探测
	if req.File != "" {
		result, err = d.DetectFile(req.File)
		if err != nil {
			return nil, gerror.Wrap(err, "探测文件失败")
		}
	} else {
		result, err = d.DetectURL(req.URL)
		if err != nil {
			return nil, gerror.Wrap(err, "探测 URL 失败")
		}
	}

	// 转换结果
	res = &detector.DetectRes{
		Source:   result.Source,
		Type:     result.Type,
		Width:    result.Width,
		Height:   result.Height,
		Duration: result.Duration,
		Codec:    result.Codec,
		Bitrate:  result.Bitrate,
		TimeUse:  result.TimeUse,
		MemUse:   result.MemUse,
	}

	return res, nil
}

// DetectUpload 上传文件并探测
func (c *Controller) DetectUpload(ctx context.Context, req *detector.DetectUploadReq) (res *detector.DetectRes, err error) {
	// 创建临时目录
	tempDir := filepath.Join(os.TempDir(), "magicprobe-uploads")
	if !gfile.Exists(tempDir) {
		if err := gfile.Mkdir(tempDir); err != nil {
			return nil, gerror.Wrap(err, "创建临时目录失败")
		}
	}

	// 生成唯一的临时文件名
	filename := req.File.Filename
	ext := filepath.Ext(filename)
	tempFileName := fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), grand.S(8), ext)
	tempFile := filepath.Join(tempDir, tempFileName)

	// 打开上传的文件
	srcFile, err := req.File.Open()
	if err != nil {
		return nil, gerror.Wrap(err, "打开上传文件失败")
	}
	defer srcFile.Close()

	// 创建目标文件
	dstFile, err := os.Create(tempFile)
	if err != nil {
		return nil, gerror.Wrap(err, "创建临时文件失败")
	}
	defer dstFile.Close()

	// 复制文件内容
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return nil, gerror.Wrap(err, "保存文件内容失败")
	}

	// 延迟删除临时文件
	defer func() {
		if removeErr := os.Remove(tempFile); removeErr != nil {
			g.Log().Warningf(ctx, "删除临时文件失败: %v", removeErr)
		}
	}()

	// 创建探测器
	d := detectorPkg.NewDetector()

	// 执行探测
	result, err := d.DetectFile(tempFile)
	if err != nil {
		return nil, gerror.Wrap(err, "探测文件失败")
	}

	// 转换结果
	res = &detector.DetectRes{
		Source:   filename,
		Type:     result.Type,
		Width:    result.Width,
		Height:   result.Height,
		Duration: result.Duration,
		Codec:    result.Codec,
		Bitrate:  result.Bitrate,
		TimeUse:  result.TimeUse,
		MemUse:   result.MemUse,
	}

	return res, nil
}
