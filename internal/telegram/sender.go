package telegram

import (
	"context"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

// Send 保留直接调用实例发送整链的入口及其物理回执。
func (i *instance) Send(ctx context.Context, to string, chain msg.Chain) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, chain)
}

// SendText 将单段文本交给共用发送编排，保留平台错误与物理回执。
func (i *instance) SendText(ctx context.Context, to string, text msg.TextSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{text})
}

// SendMention 将单段提及交给共用发送编排。
func (i *instance) SendMention(ctx context.Context, to string, mention msg.MentionSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{mention})
}

// SendImage 将单张图片交给共用发送编排，沿用 GIF 识别与媒体来源处理。
func (i *instance) SendImage(ctx context.Context, to string, image msg.ImageSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{image})
}

// SendVideo 将单段视频交给共用发送编排。
func (i *instance) SendVideo(ctx context.Context, to string, video msg.VideoSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{video})
}

// SendVoice 将单段语音交给共用发送编排。
func (i *instance) SendVoice(ctx context.Context, to string, voice msg.VoiceSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{voice})
}

// SendFile 将单个文件交给共用发送编排。
func (i *instance) SendFile(ctx context.Context, to string, file msg.FileSegment) (*msg.SendResult, *errcode.Error) {
	return i.SendChain(ctx, to, msg.Chain{file})
}
