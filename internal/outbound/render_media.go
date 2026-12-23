package outbound

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
)

func isStandaloneMedia(s msg.Segment) bool {
	if _, ok := s.(msg.VoiceSegment); ok {
		return true
	}
	image, ok := s.(msg.ImageSegment)
	if !ok {
		return false
	}
	if image.Source.MediaRef != "" || image.Source.PlatformFile != "" || image.Source.Incoming != nil {
		return image.Source.MIME == "image/gif"
	}
	if image.Source.InlineBase64 != "" {
		// 此处只识别前缀；完整 Base64 编码由 checkMedia 在预检或发送时验证。
		prefix, _ := base64.StdEncoding.DecodeString(image.Source.InlineBase64[:min(8, len(image.Source.InlineBase64))])
		return bytes.HasPrefix(prefix, []byte("GIF8"))
	}
	return false
}

// renderMedia 使用输入链原下标命名上传字段；引用来源须已由 Core 准备为平台文件或读取令牌。
func renderMedia(segment msg.Segment, index uint32) (map[string]any, *client.Upload, *errcode.Error) {
	// 1. 校验媒体并解码内联内容，再确定平台媒体类型与附加参数。
	content, entities, err := checkMedia(segment)
	if err != nil {
		return nil, nil, err
	}
	var source msg.MediaSource
	var caption string
	kind, filename := "", ""
	result := make(map[string]any)
	switch media := segment.(type) {
	case msg.ImageSegment:
		source, caption, kind = media.Source, media.Caption, "photo"
		if isStandaloneMedia(media) {
			kind = "animation"
		}
	case msg.VoiceSegment:
		source, caption, kind = media.Source, media.Caption, "voice"
		if media.Duration != 0 {
			result["duration"] = uint64(media.Duration / time.Second)
		}
	case msg.VideoSegment:
		source, caption, kind = media.Source, media.Caption, "video"
		result["supports_streaming"] = true
		if media.Duration != 0 {
			result["duration"] = uint64(media.Duration / time.Second)
		}
	case msg.FileSegment:
		source, caption, kind = media.Source, media.Caption, "document"
		filename = media.Filename
	}
	if len(entities) > 0 {
		result["caption_entities"] = entities
	}
	if caption != "" {
		result["caption"] = caption
	}
	result["type"] = kind

	// 2. 平台文件和 URL 直接引用；内联字节或 Core 令牌生成 multipart 上传描述。
	switch {
	case source.PlatformFile != "":
		result["media"] = source.PlatformFile
		return result, nil, nil
	case source.MediaRef != "" || source.InlineBase64 != "":
		field := fmt.Sprintf("media_%d", index)
		result["media"] = "attach://" + field
		contentType := source.MIME
		if kind == "animation" {
			contentType = "image/gif"
		}
		if filename == "" {
			filename = field
			if contentType == "image/gif" {
				filename += ".gif"
			}
		}
		return result, &client.Upload{Field: field, Token: source.MediaRef, Filename: filename, MIME: contentType, Content: content}, nil
	case source.HTTPSURL != "":
		result["media"] = source.HTTPSURL
		return result, nil, nil
	default:
		return nil, nil, InvalidPlan("media source must be platform_file, media_ref, inline_base64 or https_url")
	}
}

func mediaSource(segment msg.Segment) (msg.MediaSource, string, []msg.TextEntity) {
	switch media := segment.(type) {
	case msg.ImageSegment:
		return media.Source, media.Caption, media.CaptionEntities
	case msg.VideoSegment:
		return media.Source, media.Caption, media.CaptionEntities
	case msg.VoiceSegment:
		return media.Source, media.Caption, media.CaptionEntities
	case msg.FileSegment:
		return media.Source, media.Caption, media.CaptionEntities
	}
	return msg.MediaSource{}, "", nil
}

// checkMedia 校验媒体参数；返回内联字节和按说明自身偏移渲染的实体。
func checkMedia(segment msg.Segment) ([]byte, []map[string]any, *errcode.Error) {
	// 1. 按文件名与 UTF-16 码元数检查发送限制。
	source, caption, entities := mediaSource(segment)
	if file, ok := segment.(msg.FileSegment); ok && strings.ContainsAny(file.Filename, "/\\") {
		return nil, nil, InvalidPlan("file filename must not contain a path")
	}
	if telegramtext.UTF16Length(caption) > maxCaptionUTF16 {
		return nil, nil, InvalidPlan("telegram caption exceeds UTF-16 length limit")
	}

	var rendered []map[string]any
	for _, entity := range entities {
		field, err := telegramtext.Entity(caption, entity, 0)
		if err != nil {
			return nil, nil, err
		}
		rendered = append(rendered, field)
	}

	// 2. 校验 URL 或内联编码；引用来源仅使用 Core 已授权的元数据。
	switch {
	case source.PlatformFile != "", source.MediaRef != "", source.Incoming != nil:
		return nil, rendered, nil
	case source.InlineBase64 != "":
		content, err := base64.StdEncoding.DecodeString(source.InlineBase64)
		if err != nil {
			return nil, nil, InvalidPlan("invalid inline_base64: " + err.Error())
		}
		return content, rendered, nil
	case source.HTTPSURL != "":
		parsed, err := url.Parse(source.HTTPSURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return nil, nil, InvalidPlan("media URL must use https")
		}
		return nil, rendered, nil
	default:
		return nil, nil, InvalidPlan("media source must be platform_file, media_ref, incoming, inline_base64 or https_url")
	}
}

func imageMIMEUnknown(segment msg.Segment) bool {
	image, ok := segment.(msg.ImageSegment)
	if !ok {
		return false
	}
	source := image.Source
	return source.MIME == "" && (source.MediaRef != "" || source.Incoming != nil || source.PlatformFile != "")
}
