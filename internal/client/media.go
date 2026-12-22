package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
)

// Bot API 公共服务的 getFile 下载上限，见 CONTRACTS §1.4。
const maxDownloadSize = 20 * 1024 * 1024

// FileLocation 保存 getFile 返回的路径和可选大小。
type FileLocation struct {
	Path string  `json:"file_path"`
	Size *uint64 `json:"file_size"` // 字节；nil 时通过下载响应确定 EOF。
}

// GetFile 查询并验证下载路径与平台声明的文件大小。
func (c *Client) GetFile(ctx context.Context, fileID string) (*FileLocation, error) {
	file := &FileLocation{}
	if err := c.Call(ctx, "getFile", struct {
		ID string `json:"file_id"`
	}{fileID}, file); err != nil {
		var api *APIError
		if errors.As(err, &api) && api.Status == http.StatusBadRequest && strings.Contains(api.description, "file is too big") {
			return nil, &sdk.Error{Code: errcode.Unsupported, Message: api.Error()}
		}
		return nil, err
	}
	if file.Size != nil && *file.Size > maxDownloadSize {
		return nil, downloadUnsupported()
	}
	if file.Path == "" {
		return nil, fmt.Errorf("telegram getFile returned no file_path")
	}
	return file, nil
}

// Download 按字节范围读取文件并返回下一偏移量和结束标记。
func (c *Client) Download(ctx context.Context, file *FileLocation, offset uint64, length uint32) (data []byte, next uint64, eof bool, err error) {
	if offset > maxDownloadSize {
		return nil, offset, false, &sdk.Error{Code: errcode.InvalidArgument, Message: "media offset exceeds download limit"}
	}
	if file.Size != nil {
		if offset > *file.Size {
			return nil, offset, false, &sdk.Error{Code: errcode.InvalidArgument, Message: "media offset exceeds file size"}
		}
		if offset == *file.Size {
			return nil, offset, true, nil
		}
	}
	requested := min(uint64(length), maxDownloadSize-offset)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.fileBase+file.Path, nil)
	if err != nil {
		return nil, offset, false, c.SafeError(err)
	}

	// 1. 请求精确范围；206 的总大小用于判断 EOF，避免相邻分块重复传输。
	if requested > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+requested-1))
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return nil, offset, false, c.SafeError(err)
	}
	defer response.Body.Close() //nolint:errcheck // 响应体只读，关闭仅释放连接，操作结果由状态码和读取错误决定。
	if response.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		var total uint64
		header := response.Header.Get("Content-Range")
		if n, parseErr := fmt.Sscanf(header, "bytes */%d", &total); parseErr == nil && n == 1 && header == fmt.Sprintf("bytes */%d", total) {
			if total > maxDownloadSize {
				return nil, offset, false, downloadUnsupported()
			}
			if offset == total {
				return nil, offset, true, nil
			}
			if offset > total {
				return nil, offset, false, &sdk.Error{Code: errcode.InvalidArgument, Message: "media offset exceeds file size"}
			}
		}
	}
	if response.StatusCode == http.StatusPartialContent {
		var start, end, total uint64
		header := response.Header.Get("Content-Range")
		n, parseErr := fmt.Sscanf(header, "bytes %d-%d/%d", &start, &end, &total)
		if parseErr != nil || n != 3 || header != fmt.Sprintf("bytes %d-%d/%d", start, end, total) || start != offset || end < start || end >= total || end-start >= requested {
			return nil, offset, false, c.SafeError(fmt.Errorf("telegram invalid Content-Range: %q", header))
		}
		if total > maxDownloadSize {
			return nil, offset, false, downloadUnsupported()
		}
		data, err = io.ReadAll(io.LimitReader(response.Body, int64(end-start)+2))
		if err != nil {
			return nil, offset, false, c.SafeError(err)
		}
		if uint64(len(data)) != end-start+1 {
			return nil, offset, false, fmt.Errorf("telegram range body size mismatch")
		}
		return data, end + 1, end+1 == total, nil
	}
	if response.StatusCode != http.StatusOK {
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return nil, offset, false, c.SafeError(err)
		}
		return nil, offset, false, c.SafeError(fmt.Errorf("telegram download status %d: %s", response.StatusCode, body))
	}
	if response.ContentLength > maxDownloadSize {
		return nil, offset, false, downloadUnsupported()
	}

	// 2. 平台忽略 Range 返回 200 时，沿用流式跳过前缀和一个字节的 EOF 探测。
	if _, err := io.CopyN(io.Discard, response.Body, int64(offset)); err != nil {
		if err == io.EOF {
			return nil, offset, false, &sdk.Error{Code: errcode.InvalidArgument, Message: "media offset exceeds file size"}
		}
		return nil, offset, false, c.SafeError(err)
	}
	data, err = io.ReadAll(io.LimitReader(response.Body, int64(requested)+1))
	if err != nil {
		return nil, offset, false, c.SafeError(err)
	}
	if offset+uint64(len(data)) > maxDownloadSize {
		return nil, offset, false, downloadUnsupported()
	}
	eof = uint64(len(data)) <= requested
	if !eof {
		data = data[:requested]
	}
	return data, offset + uint64(len(data)), eof, nil
}

func downloadUnsupported() error {
	return &sdk.Error{Code: errcode.Unsupported, Message: "telegram file exceeds 20 MiB download limit"}
}
