package action

import "encoding/json"

// Chat 保留常用会话字段；完整平台结果可通过 Call 获取。
type Chat struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title,omitempty"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	IsForum   bool   `json:"is_forum,omitempty"`
}

// User 保存平台成员身份。
type User struct {
	ID        string `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
}

// ChatMember 保存成员状态；完整权限字段可通过 Call 获取。
type ChatMember struct {
	Status      string `json:"status"`
	User        User   `json:"user"`
	IsMember    bool   `json:"is_member,omitempty"`
	CustomTitle string `json:"custom_title,omitempty"`
	UntilDate   int64  `json:"until_date,omitempty"` // Unix 秒；缺省为零。
}

// UnmarshalJSON 将 Bot API 的整数 ID 精确读取为十进制字符串。
func (c *Chat) UnmarshalJSON(raw []byte) error {
	type fields Chat
	decoded := struct {
		*fields
		ID json.Number `json:"id"`
	}{fields: (*fields)(c)}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	c.ID = decoded.ID.String()
	return nil
}

// UnmarshalJSON 将 Bot API 的整数用户 ID 精确读取为十进制字符串。
func (u *User) UnmarshalJSON(raw []byte) error {
	type fields User
	decoded := struct {
		*fields
		ID json.Number `json:"id"`
	}{fields: (*fields)(u)}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	u.ID = decoded.ID.String()
	return nil
}
