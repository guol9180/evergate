package store

import "gorm.io/gorm"

// presetEndpointBackfill 把 T168 之前按单 BaseURL 创建的预设渠道补齐协议端点。
// 只在 preset_id 与旧 base_url 同时匹配且新字段为空时执行：用户手改过地址的渠道不动。
type presetEndpointBackfill struct {
	presetID     string
	legacyBase   string
	responsesURL string
	messagesURL  string
	responses    *bool
	anthropic    *bool
}

func boolPtr(v bool) *bool { return &v }

var presetEndpointBackfills = []presetEndpointBackfill{
	{presetID: "deepseek", legacyBase: "https://api.deepseek.com", messagesURL: "https://api.deepseek.com/anthropic", anthropic: boolPtr(true)},
	{presetID: "kimi", legacyBase: "https://api.moonshot.cn/v1", messagesURL: "https://api.moonshot.cn/anthropic", anthropic: boolPtr(true)},
	{presetID: "kimi-intl", legacyBase: "https://api.moonshot.ai/v1", messagesURL: "https://api.moonshot.ai/anthropic", anthropic: boolPtr(true)},
	{
		presetID: "bigmodel", legacyBase: "https://open.bigmodel.cn/api/paas/v4",
		responsesURL: "https://open.bigmodel.cn/api/v1", messagesURL: "https://open.bigmodel.cn/api/anthropic", anthropic: boolPtr(true),
	},
	{
		presetID: "bigmodel-coding", legacyBase: "https://open.bigmodel.cn/api/coding/paas/v4",
		responsesURL: "https://open.bigmodel.cn/api/v1", messagesURL: "https://open.bigmodel.cn/api/anthropic",
		responses: boolPtr(true), anthropic: boolPtr(true),
	},
	{
		presetID: "zai-coding", legacyBase: "https://api.z.ai/api/coding/paas/v4",
		responsesURL: "https://api.z.ai/api/v1", messagesURL: "https://api.z.ai/api/anthropic",
		responses: boolPtr(true), anthropic: boolPtr(true),
	},
	{
		presetID: "opencode-go", legacyBase: "https://opencode.ai/inference/go/openai/v1",
		messagesURL: "https://opencode.ai/inference/go/anthropic", anthropic: boolPtr(true),
	},
}

// BackfillPresetEndpoints 为旧版按单 BaseURL 创建的预设渠道补齐协议端点；幂等。
func BackfillPresetEndpoints(db *gorm.DB) error {
	for _, item := range presetEndpointBackfills {
		updates := map[string]any{}
		if item.responsesURL != "" {
			updates["responses_base_url"] = item.responsesURL
		}
		if item.messagesURL != "" {
			updates["messages_base_url"] = item.messagesURL
		}
		if item.responses != nil {
			updates["supports_responses"] = *item.responses
		}
		if item.anthropic != nil {
			updates["supports_anthropic"] = *item.anthropic
		}
		if len(updates) == 0 {
			continue
		}
		err := db.Model(&Channel{}).
			Where("preset_id = ? AND base_url = ? AND (responses_base_url IS NULL OR responses_base_url = '') AND (messages_base_url IS NULL OR messages_base_url = '')",
				item.presetID, item.legacyBase).
			Updates(updates).Error
		if err != nil {
			return err
		}
	}
	return nil
}
