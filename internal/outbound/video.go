package outbound

import (
	"context"
	"encoding/binary"
	"errors"
	"io"

	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

// videoUpload 关联待上传的视频与它在请求中的参数。
type videoUpload struct {
	upload client.Upload
	params map[string]any
}

// describeVideo 从 MP4 读取宽高和时长。Telegram 不解析较大的上传文件，缺少这些参数时会记为 320×320、0 秒。
// 无法识别的文件保持原参数发送；只返回读取媒体的错误。
func (s *Sender) describeVideo(ctx context.Context, video videoUpload) error {
	reader, err := s.openUpload(ctx, video.upload)
	if err != nil {
		return err
	}
	width, height, seconds, err := mp4Dimensions(reader)
	if err = errors.Join(err, reader.Close()); err != nil {
		return err
	}
	if width > 0 && height > 0 {
		video.params["width"], video.params["height"] = width, height
	}
	if _, provided := video.params["duration"]; !provided && seconds > 0 {
		video.params["duration"] = seconds
	}
	return nil
}

// mp4Dimensions 顺序查找顶层 moov，返回显示宽高和取整秒数；不是 MP4 或缺少字段时返回零值。
func mp4Dimensions(reader io.Reader) (width, height uint32, seconds uint64, err error) {
	for {
		// 1. 盒头为 4 字节大小和 4 字节类型，大小为 1 时后接 64 位大小。
		var header [16]byte
		if _, err = io.ReadFull(reader, header[:8]); err != nil {
			return 0, 0, 0, ignoreEOF(err)
		}
		size, used := uint64(binary.BigEndian.Uint32(header[:4])), uint64(8)
		if size == 1 {
			if _, err = io.ReadFull(reader, header[8:]); err != nil {
				return 0, 0, 0, ignoreEOF(err)
			}
			size, used = binary.BigEndian.Uint64(header[8:]), 16
		}
		// 大小为 0 表示延伸到文件末尾，后面不会再有 moov。
		if size < used || size-used > 1<<62 {
			return 0, 0, 0, nil
		}

		// 2. 跳过其他盒子；moov 只含索引，整体读入后解析。
		if string(header[4:8]) != "moov" {
			if _, err = io.CopyN(io.Discard, reader, int64(size-used)); err != nil {
				return 0, 0, 0, ignoreEOF(err)
			}
			continue
		}
		moov, err := io.ReadAll(io.LimitReader(reader, int64(size-used)))
		if err != nil {
			return 0, 0, 0, err
		}
		width, height, seconds = parseMoov(moov)
		return width, height, seconds, nil
	}
}

// ignoreEOF 将提前结束视为无法识别的视频，保留真实读取错误。
func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

// parseMoov 读取 mvhd 的时长和首个带画面轨道的 tkhd 尺寸，按旋转矩阵换算为显示方向。
func parseMoov(moov []byte) (width, height uint32, seconds uint64) {
	eachBox(moov, func(name string, body []byte) {
		switch name {
		case "mvhd":
			var scale, duration uint64
			switch {
			case len(body) >= 32 && body[0] == 1:
				scale, duration = uint64(binary.BigEndian.Uint32(body[20:])), binary.BigEndian.Uint64(body[24:])
			case len(body) >= 20 && body[0] == 0:
				scale, duration = uint64(binary.BigEndian.Uint32(body[12:])), uint64(binary.BigEndian.Uint32(body[16:]))
			}
			if scale > 0 {
				seconds = duration / scale
				if duration%scale >= (scale+1)/2 {
					seconds++
				}
			}
		case "trak":
			eachBox(body, func(name string, body []byte) {
				// tkhd 以 36 字节矩阵和 16.16 定点数宽高结尾。
				if name != "tkhd" || len(body) < 44 || width > 0 {
					return
				}
				tail := body[len(body)-44:]
				w, h := binary.BigEndian.Uint32(tail[36:])>>16, binary.BigEndian.Uint32(tail[40:])>>16
				if w == 0 || h == 0 {
					return
				}
				if binary.BigEndian.Uint32(tail) == 0 && binary.BigEndian.Uint32(tail[4:]) != 0 {
					w, h = h, w
				}
				width, height = w, h
			})
		}
	})
	return width, height, seconds
}

// eachBox 依次交付 data 中结构完整的盒子，遇到无效大小即停止。
func eachBox(data []byte, visit func(name string, body []byte)) {
	for len(data) >= 8 {
		size := uint64(binary.BigEndian.Uint32(data))
		if size < 8 || size > uint64(len(data)) {
			return
		}
		visit(string(data[4:8]), data[8:size])
		data = data[size:]
	}
}
