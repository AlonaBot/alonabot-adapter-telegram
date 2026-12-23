package outbound

import (
	"context"
	"errors"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

// CheckMessage 复用发送编排和纯校验，接受尚未签发 CoreToken 的按钮。
// 来源授权及可信 MIME 由 Core 提供；决定分组的 MIME 缺失时返回 unknown。
// 全程只读消息内容和元数据，不取件或调用平台。
func (*Sender) CheckMessage(ctx context.Context, to string, chain msg.Chain) (msg.SupportStatus, *errcode.Error) {
	// 1. 核对取消与组合拓扑，复用真实发送的片段分组和引用、按钮规则。
	if err := ctx.Err(); err != nil {
		code := errcode.Cancelled
		if errors.Is(err, context.DeadlineExceeded) {
			code = errcode.DeadlineExceeded
		}
		return msg.SupportUnknown, PlanError(code, err.Error())
	}
	target, safe := ParseTarget(to)
	if safe != nil {
		return msg.SupportUnsupported, safe
	}
	topology, safe := planTopology(target, chain)
	if safe != nil {
		return msg.SupportUnsupported, safe
	}

	// 2. 检查各组内容的可渲染性；媒体只检查已有来源参数，不取件。
	for _, group := range topology.groups {
		content := topology.content[group.start:group.end]
		if isHTML(content[0]) {
			continue
		}
		if isText(content[0]) {
			if _, safe := renderText(content); safe != nil {
				return msg.SupportUnsupported, safe
			}
			continue
		}
		for _, segment := range content {
			if _, safe := checkMedia(segment); safe != nil {
				return msg.SupportUnsupported, safe
			}
		}
	}
	if topology.unknown {
		return msg.SupportUnknown, nil
	}
	return msg.SupportSupported, nil
}
