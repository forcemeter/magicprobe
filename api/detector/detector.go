package detector

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// DetectReq 探测请求（通过 URL）
type DetectReq struct {
	g.Meta `path:"/detector/detect" method:"post" tags:"Detector" summary:"探测媒体文件类型和元数据"`
	URL    string `json:"url" v:"required-without:File#请提供 URL 或上传文件" dc:"远程文件 URL"`
	File   string `json:"file" dc:"本地文件路径（服务器端）"`
}

// DetectRes 探测响应
type DetectRes struct {
	Source   string  `json:"source" dc:"文件来源"`
	Type     string  `json:"type" dc:"MIME 类型"`
	Width    int     `json:"width,omitempty" dc:"图片宽度"`
	Height   int     `json:"height,omitempty" dc:"图片高度"`
	Duration float64 `json:"duration,omitempty" dc:"视频/音频时长（秒）"`
	Codec    string  `json:"codec,omitempty" dc:"编码格式"`
	Bitrate  int     `json:"bitrate,omitempty" dc:"比特率"`
	TimeUse  int64   `json:"time_use,omitempty" dc:"耗时（毫秒）"`
	MemUse   int64   `json:"mem_use,omitempty" dc:"内存占用（KB）"`
}

// DetectUploadReq 探测请求（通过文件上传）
type DetectUploadReq struct {
	g.Meta `path:"/detector/upload" method:"post" tags:"Detector" summary:"上传文件并探测类型和元数据"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#请上传文件" dc:"要探测的文件"`
}
