package overview

import "time"

// PhoneExtraAI is one AI source added on the PC. It never carries the address,
// file path or key of the source.
type PhoneExtraAI struct {
	Name    string            `json:"name"`
	Updated time.Time         `json:"updated,omitzero"`
	Stale   bool              `json:"stale,omitempty"`
	Usage   AdditionalAIUsage `json:"usage"`
}
