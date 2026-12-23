package instance

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/outbound"
)

// Bot API setMyCommands 规定菜单条目数、命令名字节数和描述字符数。
const (
	maxMenuCommands            = 100
	maxCommandNameBytes        = 32
	maxCommandDescriptionRunes = 256
)

var _ adapter.CommandMenuController = (*instance)(nil)

// CommandMenuConfig 上报已解析的实例配置；模式、所有权和串行执行由 Core 管理。
func (i *instance) CommandMenuConfig() adapter.CommandMenuConfig { return i.commandConfig }

func (i *instance) commandMenuParams(scope adapter.CommandMenuScope, language string) (map[string]any, *errcode.Error) {
	position := map[string]any{"type": scope.Type}
	switch scope.Type {
	case "default":
		if scope.ChatID != "" || scope.UserID != "" {
			return nil, outbound.InvalidPlan("default scope must not contain chat_id or user_id")
		}
	case "chat", "chat_administrators", "chat_member":
		_, _, chat, thread, err := msg.ParseSID(i.id + ":" + scope.ChatID)
		id, valid := outbound.DecimalID(chat)
		if err != nil || thread != "" || !valid || id == 0 {
			return nil, outbound.InvalidPlan("menu scope requires type:chat_id with a non-zero decimal chat ID and no topic")
		}
		position["chat_id"] = id
		if scope.Type == "chat_member" {
			userID, valid := outbound.DecimalID(scope.UserID)
			if !valid || userID <= 0 {
				return nil, outbound.InvalidPlan("chat_member scope requires a positive decimal user_id")
			}
			position["user_id"] = userID
		} else if scope.UserID != "" {
			return nil, outbound.InvalidPlan("user_id requires chat_member scope")
		}
	default:
		return nil, outbound.InvalidPlan("unsupported command menu scope")
	}
	if language != "" && (len(language) != 2 || language[0] < 'a' || language[0] > 'z' || language[1] < 'a' || language[1] > 'z') {
		return nil, outbound.InvalidPlan("language_code must be a two-letter lowercase ISO 639-1 code")
	}
	return map[string]any{"scope": position, "language_code": language}, nil
}

type botCommand struct {
	Name        string `json:"command"`
	Description string `json:"description"`
}

// SetCommandMenu 在首个请求前验证整份菜单；空集合也按原位置整份覆盖。
func (i *instance) SetCommandMenu(ctx context.Context, menu adapter.CommandMenu) *errcode.Error {
	// 1. 完整验证菜单，确保后续条目失败时平台仍保留原菜单。
	params, safe := i.commandMenuParams(menu.Scope, menu.LanguageCode)
	if safe != nil {
		return safe
	}
	if len(menu.Commands) > maxMenuCommands {
		return outbound.InvalidPlan(fmt.Sprintf("command menu exceeds %d commands", maxMenuCommands))
	}
	if menu.Scope.Type == "default" && len(menu.Commands) > 0 {
		return outbound.InvalidPlan("managed default command menu must be empty")
	}
	commands := make([]botCommand, 0, len(menu.Commands))
	seen := make(map[string]bool)
	for _, command := range menu.Commands {
		if len(command.Name) < 1 || len(command.Name) > maxCommandNameBytes {
			return outbound.InvalidPlan(fmt.Sprintf("command must contain 1 to %d lowercase letters, digits or underscores", maxCommandNameBytes))
		}
		for _, c := range command.Name {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
				return outbound.InvalidPlan("invalid Telegram command name: " + command.Name)
			}
		}
		if seen[command.Name] {
			return outbound.InvalidPlan("duplicate command: " + command.Name)
		}
		seen[command.Name] = true
		description := command.Description
		if description == "" || !utf8.ValidString(description) {
			return outbound.InvalidPlan("command description must be nonempty valid UTF-8")
		}
		// 一条说明过长会让平台拒绝整份菜单，因此缩短后提交。
		if utf8.RuneCountInString(description) > maxCommandDescriptionRunes {
			description = string([]rune(description)[:maxCommandDescriptionRunes-1]) + "…"
		}
		commands = append(commands, botCommand{Name: command.Name, Description: description})
	}

	// 2. 同一 scope 和语言整份覆盖，只以平台 true 作为接受回执。
	params["commands"] = commands
	var accepted bool
	if err := i.client.Call(ctx, "setMyCommands", params, &accepted); err != nil {
		return i.client.SendError(ctx, err)
	}
	if !accepted {
		return i.client.SendError(ctx, errors.New("telegram setMyCommands returned false"))
	}
	return nil
}

// GetCommandMenu 读取指定 scope 和语言的完整当前菜单。
func (i *instance) GetCommandMenu(ctx context.Context, scope adapter.CommandMenuScope, languageCode string) ([]adapter.CommandMenuEntry, *errcode.Error) {
	params, safe := i.commandMenuParams(scope, languageCode)
	if safe != nil {
		return nil, safe
	}
	var commands []botCommand
	if err := i.client.Call(ctx, "getMyCommands", params, &commands); err != nil {
		return nil, i.client.SendError(ctx, err)
	}
	if commands == nil {
		return nil, i.client.SendError(ctx, errors.New("telegram getMyCommands result is not an array"))
	}
	result := make([]adapter.CommandMenuEntry, 0, len(commands))
	for _, command := range commands {
		result = append(result, adapter.CommandMenuEntry{Name: command.Name, Description: command.Description})
	}
	return result, nil
}

// DeleteCommandMenu 只删除显式位置，错误交给 Core 保留及重处理。
func (i *instance) DeleteCommandMenu(ctx context.Context, scope adapter.CommandMenuScope, languageCode string) *errcode.Error {
	params, safe := i.commandMenuParams(scope, languageCode)
	if safe != nil {
		return safe
	}
	var accepted bool
	if err := i.client.Call(ctx, "deleteMyCommands", params, &accepted); err != nil {
		return i.client.SendError(ctx, err)
	}
	if !accepted {
		return i.client.SendError(ctx, errors.New("telegram deleteMyCommands returned false"))
	}
	return nil
}
