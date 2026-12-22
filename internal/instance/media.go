package instance

import (
	"context"

	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

func (i *instance) fileLocation(ctx context.Context, fileID string, offset uint64) (*client.FileLocation, error) {
	if offset > 0 {
		i.fileMu.Lock()
		file := i.files[fileID]
		i.fileMu.Unlock()
		if file != nil {
			return file, nil
		}
	}
	// 新一轮取件刷新路径；网络请求留在锁外，其他文件可同时取件。
	file, err := i.client.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	i.fileMu.Lock()
	if i.files == nil {
		i.files = make(map[string]*client.FileLocation)
	}
	i.files[fileID] = file
	i.fileMu.Unlock()
	return file, nil
}

// ReadPlatformFile 经实例的 HTTP 客户端按需读取平台文件；内容缓存由 Core 持有。
// offset、length 与 next 均按字节计；offset 为 0 时刷新路径，后续分块复用，完成或出错时移除。
func (i *instance) ReadPlatformFile(ctx context.Context, fileID string, offset uint64, length uint32) (data []byte, next uint64, eof bool, err error) {
	// 新一轮取件刷新可信平台路径，避免沿用上次中途放弃的过期路径。
	file, err := i.fileLocation(ctx, fileID, offset)
	if err != nil {
		return nil, offset, false, err
	}
	defer func() {
		if err != nil || eof {
			i.fileMu.Lock()
			if i.files[fileID] == file {
				delete(i.files, fileID)
			}
			i.fileMu.Unlock()
		}
	}()
	return i.client.Download(ctx, file, offset, length)
}
