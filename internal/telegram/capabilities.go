package telegram

import (
	_ "embed"
	"encoding/json"
	"fmt"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

//go:embed declarations/capabilities.json
var capabilitiesJSON []byte

func platformCapabilities() []msg.Capability {
	var capabilities []msg.Capability
	if err := json.Unmarshal(capabilitiesJSON, &capabilities); err != nil {
		panic(fmt.Errorf("decode declarations/capabilities.json: %w", err))
	}
	for index := range capabilities {
		if capabilities[index].Name == "message.send" {
			capabilities[index].TextLimit = &msg.TextLimit{Max: maxTextUTF16, Unit: msg.TextUTF16CodeUnits}
		}
	}
	return capabilities
}
