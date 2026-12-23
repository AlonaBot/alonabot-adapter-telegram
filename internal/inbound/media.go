package inbound

import (
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
	"time"
)

// mediaSegment 将首个受支持的附件映射为带平台来源的片段，不下载内容。
func mediaSegment(m *protocol.Message, entities []msg.TextEntity) msg.Segment {
	var file *protocol.File
	switch {
	case len(m.Photo) > 0:
		file = &m.Photo[0]
		for n := range m.Photo {
			candidate := &m.Photo[n]
			if candidate.Width*candidate.Height > file.Width*file.Height {
				file = candidate
			}
		}
	case m.Video != nil:
		file = m.Video
	case m.Animation != nil:
		file = m.Animation
	case m.VideoNote != nil:
		file = m.VideoNote
	case m.Sticker != nil && !m.Sticker.IsAnimated && !m.Sticker.IsVideo:
		file = &m.Sticker.File
	case m.Document != nil:
		file = m.Document
	case m.Audio != nil:
		file = m.Audio
	case m.Voice != nil:
		file = m.Voice
	default:
		return nil
	}
	incoming := &msg.IncomingMedia{Token: file.ID, Size: deref(file.Size), MIME: deref(file.MIME)}
	source := incoming.Source()
	switch {
	case len(m.Photo) > 0 || m.Sticker != nil:
		return msg.ImageSegment{Source: source, Caption: deref(m.Caption), CaptionEntities: entities}
	case m.Video != nil || m.Animation != nil || m.VideoNote != nil:
		return msg.VideoSegment{Source: source, Caption: deref(m.Caption), CaptionEntities: entities, Duration: time.Duration(file.Duration) * time.Second}
	case m.Voice != nil:
		return msg.VoiceSegment{Source: source, Caption: deref(m.Caption), CaptionEntities: entities, Duration: time.Duration(file.Duration) * time.Second}
	default:
		return msg.FileSegment{Source: source, Filename: deref(file.Filename), MIME: deref(file.MIME), Caption: deref(m.Caption), CaptionEntities: entities}
	}
}
