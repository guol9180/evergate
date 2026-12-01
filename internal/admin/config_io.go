package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"evergate/internal/settings"
	"evergate/internal/store"
	"evergate/internal/usage"
)

// configExportVersion 导出文件结构版本；导入端据此拒绝未知版本。
const configExportVersion = 1

// configChannelEntry 渠道导出项：与 channelReq 同构，便于导入时复用 normalize 校验；绝不含 key。
type configChannelEntry struct {
	Name              string                `json:"name"`
	Type              string                `json:"type"`
	PresetID          string                `json:"preset_id"`
	BaseURL           string                `json:"base_url"`
	Priority          int                   `json:"priority"`
	Weight            int                   `json:"weight"`
	Models            []string              `json:"models"`
	ModelMapping      map[string]string     `json:"model_mapping"`
	Enabled           bool                  `json:"enabled"`
	SupportsResponses bool                  `json:"supports_responses"`
	SupportsAnthropic bool                  `json:"supports_anthropic"`
	SupportsGemini    bool                  `json:"supports_gemini"`
	MessagesPath      string                `json:"messages_path"`
	BillingMode       string                `json:"billing_mode"`
	Timeouts          store.ChannelTimeouts `json:"timeout_config"`
}

type configFallbackEntry struct {
	Model           string   `json:"model"`
	BudgetThreshold int64    `json:"budget_threshold"`
	Fallbacks       []string `json:"fallbacks"`
}

// configPriceEntry 价格覆盖；ChannelName 用于跨实例重映射（id 不稳定）。
type configPriceEntry struct {
	ChannelName            string `json:"channel_name"`
	Model                  string `json:"model"`
	InputMicrosPerMillion  int64  `json:"input_micros_per_million"`
	OutputMicrosPerMillion int64  `json:"output_micros_per_million"`
	// 缓存价仅在导出时已设置才出现；旧版本导出文件没有这两项，导入时不触碰目标实例的现有值。
	CacheReadMicrosPerMillion  *int64 `json:"cache_read_micros_per_million,omitempty"`
	CacheWriteMicrosPerMillion *int64 `json:"cache_write_micros_per_million,omitempty"`
}

func (e configPriceEntry) priceInput() usage.PriceInput {
	return usage.PriceInput{
		Input: e.InputMicrosPerMillion, Output: e.OutputMicrosPerMillion,
		CacheRead: e.CacheReadMicrosPerMillion, CacheWrite: e.CacheWriteMicrosPerMillion,
	}
}

// configTokenEntry 令牌治理字段；KeyHash 永不导出，导入的令牌需用户重新创建明文。
type configTokenEntry struct {
	Name            string   `json:"name"`
	Enabled         bool     `json:"enabled"`
	Quota           int64    `json:"quota"`
	ExpiredAt       *string  `json:"expired_at,omitempty"`
	AllowedModels   []string `json:"allowed_models"`
	AllowedIPs      []string `json:"allowed_ips"`
	DisableFallback bool     `json:"disable_fallback"`
	// 0 = 不限；版本 1 早期导出文件没有这两项，导入时按 0 处理。
	RPMLimit         int `json:"rpm_limit"`
	ConcurrencyLimit int `json:"concurrency_limit"`
}

type configExport struct {
	Version        int                   `json:"version"`
	ExportedAt     string                `json:"exported_at"`
	Channels       []configChannelEntry  `json:"channels"`
	ModelFallbacks []configFallbackEntry `json:"model_fallbacks"`
	Settings       *settings.Values      `json:"settings"`
	PriceDefault   *configPriceEntry     `json:"price_default"`
	PriceOverrides []configPriceEntry    `json:"price_overrides"`
	Tokens         []configTokenEntry    `json:"tokens"`
	Note           string                `json:"note"`
}

type configImportResult struct {
	Created int64    `json:"created"`
	Updated int64    `json:"updated"`
	Skipped int64    `json:"skipped"`
	Errors  []string `json:"errors,omitempty"`
}

// importFailure 是导入事务内可直接回给客户端的校验失败（400），与内部错误区分。
type importFailure struct {
	status  int
	code    string
	message string
}

func (e *importFailure) Error() string { return e.message }

func (a *API) exportConfig(c *gin.Context) {
	var channels []*store.Channel
	if err := a.opt.DB.Order("id asc").Find(&channels).Error; err != nil {
		fail(c, http.StatusInternalServerError, "channels_query_failed", "查询渠道失败")
		return
	}
	var fallbacks []*store.ModelFallback
	if err := a.opt.DB.Order("model asc").Find(&fallbacks).Error; err != nil {
		fail(c, http.StatusInternalServerError, "fallbacks_query_failed", "查询降级链失败")
		return
	}
	var prices []*store.ModelPrice
	if err := a.opt.DB.Order("channel_id asc, model asc").Find(&prices).Error; err != nil {
		fail(c, http.StatusInternalServerError, "prices_query_failed", "查询价格失败")
		return
	}
	var tokens []*store.Token
	if err := a.opt.DB.Order("id asc").Find(&tokens).Error; err != nil {
		fail(c, http.StatusInternalServerError, "tokens_query_failed", "查询令牌失败")
		return
	}
	channelName := make(map[int64]string, len(channels))
	out := configExport{
		Version: configExportVersion, ExportedAt: a.now().UTC().Format("2006-01-02T15:04:05Z"),
		Channels:       make([]configChannelEntry, 0, len(channels)),
		ModelFallbacks: make([]configFallbackEntry, 0, len(fallbacks)),
		PriceOverrides: make([]configPriceEntry, 0, len(prices)),
		Tokens:         make([]configTokenEntry, 0, len(tokens)),
		Note:           "Upstream keys and token hashes are never exported. Import tokens to restore governance only; create new token keys afterwards.",
	}
	for _, ch := range channels {
		channelName[ch.ID] = ch.Name
		out.Channels = append(out.Channels, configChannelEntry{
			Name: ch.Name, Type: ch.Type, BaseURL: ch.BaseURL, Priority: ch.Priority, Weight: ch.Weight,
			PresetID: ch.PresetID,
			Models:   ch.Models, ModelMapping: ch.ModelMapping, Enabled: ch.Enabled,
			SupportsResponses: ch.SupportsResponses, SupportsAnthropic: ch.SupportsAnthropic, SupportsGemini: ch.SupportsGemini,
			MessagesPath: ch.MessagesPath,
			BillingMode:  ch.BillingMode,
			Timeouts:     ch.Timeouts,
		})
	}
	for _, f := range fallbacks {
		out.ModelFallbacks = append(out.ModelFallbacks, configFallbackEntry{Model: f.Model, BudgetThreshold: f.BudgetThreshold, Fallbacks: f.Fallbacks})
	}
	if a.opt.Settings != nil {
		values := a.opt.Settings.Snapshot().Values
		out.Settings = &values
	}
	for _, p := range prices {
		entry := configPriceEntry{
			Model: p.Model, InputMicrosPerMillion: p.InputMicrosPerMillion, OutputMicrosPerMillion: p.OutputMicrosPerMillion,
		}
		if p.CacheReadMicrosPerMillion > 0 {
			entry.CacheReadMicrosPerMillion = &p.CacheReadMicrosPerMillion
		}
		if p.CacheWriteMicrosPerMillion > 0 {
			entry.CacheWriteMicrosPerMillion = &p.CacheWriteMicrosPerMillion
		}
		if p.ChannelID == 0 && p.Model == "" {
			out.PriceDefault = &entry
			continue
		}
		entry.ChannelName = channelName[p.ChannelID]
		out.PriceOverrides = append(out.PriceOverrides, entry)
	}
	for _, t := range tokens {
		entry := configTokenEntry{
			Name: t.Name, Enabled: t.Enabled, Quota: t.Quota, AllowedModels: t.AllowedModels, AllowedIPs: t.AllowedIPs,
			DisableFallback: t.DisableFallback, RPMLimit: t.RPMLimit, ConcurrencyLimit: t.ConcurrencyLimit,
		}
		if t.ExpiredAt != nil {
			iso := t.ExpiredAt.UTC().Format("2006-01-02T15:04:05Z")
			entry.ExpiredAt = &iso
		}
		out.Tokens = append(out.Tokens, entry)
	}
	c.Header("Content-Disposition", `attachment; filename="`+fmt.Sprintf("evergate-config-%s.json", a.now().Format("20060102T150405Z"))+`"`)
	ok(c, out)
}

// importConfig 按名称幂等 upsert 渠道/令牌，整体替换降级链，upsert 设置与价格；所有条目先校验后落库，任一条目非法则整体拒绝。
func (a *API) importConfig(c *gin.Context) {
	var in configExport
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	if in.Version != configExportVersion {
		fail(c, http.StatusBadRequest, "unsupported_config_version", fmt.Sprintf("不支持的配置版本 %d", in.Version))
		return
	}
	// 先全量校验，避免半成功。
	reqs := make([]channelReq, 0, len(in.Channels))
	for i, ch := range in.Channels {
		req := channelReq{
			Name: ch.Name, Type: ch.Type, BaseURL: ch.BaseURL,
			PresetID: &ch.PresetID,
			Priority: &ch.Priority, Weight: &ch.Weight, Models: ch.Models, ModelMapping: ch.ModelMapping,
			SupportsResponses: &ch.SupportsResponses, SupportsAnthropic: &ch.SupportsAnthropic, SupportsGemini: &ch.SupportsGemini,
			MessagesPath: &ch.MessagesPath,
			BillingMode:  &ch.BillingMode,
			Timeouts:     ch.Timeouts,
		}
		if err := req.normalize(); err != nil {
			fail(c, http.StatusBadRequest, "config_channels_invalid", fmt.Sprintf("channels[%d]: %v", i, err))
			return
		}
		if err := a.validateEffectiveChannelTimeouts(req.Timeouts); err != nil {
			fail(c, http.StatusBadRequest, "config_channels_invalid", fmt.Sprintf("channels[%d]: %v", i, err))
			return
		}
		reqs = append(reqs, req)
	}
	fallbackRows, err := normalizeModelFallbacks(func() []modelFallbackReq {
		items := make([]modelFallbackReq, 0, len(in.ModelFallbacks))
		for _, f := range in.ModelFallbacks {
			items = append(items, modelFallbackReq(f))
		}
		return items
	}())
	if err != nil {
		fail(c, http.StatusBadRequest, "config_fallbacks_invalid", "model_fallbacks: "+err.Error())
		return
	}
	if in.Settings != nil && a.opt.Settings == nil {
		fail(c, http.StatusServiceUnavailable, "settings_not_ready", "系统设置未配置")
		return
	}
	// 价格数值先校验，渠道名映射在事务内完成；非法价格不开启事务。
	for _, p := range in.PriceOverrides {
		if err := usage.ValidatePrice(p.priceInput()); err != nil {
			fail(c, http.StatusBadRequest, "config_price_overrides_invalid", "price_overrides: "+err.Error())
			return
		}
	}
	if in.PriceDefault != nil {
		if err := usage.ValidatePrice(in.PriceDefault.priceInput()); err != nil {
			fail(c, http.StatusBadRequest, "config_price_default_invalid", "price_default: "+err.Error())
			return
		}
	}

	result := configImportResult{}
	// 全量写入在单事务内完成：任一表失败整体回滚，不产生半成品。
	err = a.opt.DB.Transaction(func(tx *gorm.DB) error {
		// 渠道：按名称 upsert，保留已启用状态与已有 key。
		for i, req := range reqs {
			var existing store.Channel
			ferr := tx.Where("name = ?", req.Name).First(&existing).Error
			switch {
			case errors.Is(ferr, gorm.ErrRecordNotFound):
				ch := &store.Channel{
					Name: req.Name, Type: req.Type, BaseURL: req.BaseURL,
					PresetID: derefString(req.PresetID, ""),
					Priority: derefInt(req.Priority, 0), Weight: derefInt(req.Weight, 1),
					Models: req.Models, ModelMapping: req.ModelMapping,
					Enabled: in.Channels[i].Enabled, Status: store.ChannelStatusActive,
					SupportsResponses: derefBool(req.SupportsResponses, false), SupportsAnthropic: derefBool(req.SupportsAnthropic, false),
					SupportsGemini: derefBool(req.SupportsGemini, false), Timeouts: req.Timeouts,
					MessagesPath: derefString(req.MessagesPath, ""),
					BillingMode:  derefString(req.BillingMode, store.BillingPayAsYouGo),
				}
				if err := tx.Create(ch).Error; err != nil {
					return fmt.Errorf("导入渠道失败: %w", err)
				}
				result.Created++
			case ferr != nil:
				return fmt.Errorf("查询渠道失败: %w", ferr)
			default:
				existing.Type, existing.BaseURL = req.Type, req.BaseURL
				existing.PresetID = derefString(req.PresetID, existing.PresetID)
				existing.Priority, existing.Weight = derefInt(req.Priority, existing.Priority), derefInt(req.Weight, existing.Weight)
				existing.Models, existing.ModelMapping, existing.Timeouts = req.Models, req.ModelMapping, req.Timeouts
				existing.SupportsResponses = derefBool(req.SupportsResponses, existing.SupportsResponses)
				existing.SupportsAnthropic = derefBool(req.SupportsAnthropic, existing.SupportsAnthropic)
				existing.SupportsGemini = derefBool(req.SupportsGemini, existing.SupportsGemini)
				existing.MessagesPath = derefString(req.MessagesPath, existing.MessagesPath)
				existing.BillingMode = derefString(req.BillingMode, existing.BillingMode)
				if err := tx.Save(&existing).Error; err != nil {
					return fmt.Errorf("更新渠道失败: %w", err)
				}
				result.Updated++
			}
		}
		// 降级链：整体替换（与管理台保存语义一致）。
		if in.ModelFallbacks != nil {
			if err := tx.Where("1 = 1").Delete(&store.ModelFallback{}).Error; err != nil {
				return fmt.Errorf("导入降级链失败: %w", err)
			}
			if len(fallbackRows) > 0 {
				if err := tx.Create(&fallbackRows).Error; err != nil {
					return fmt.Errorf("导入降级链失败: %w", err)
				}
			}
			result.Updated += int64(len(fallbackRows))
		}
		// 设置：复用管理台同一校验，事务内写入，提交后再发布快照。
		if in.Settings != nil {
			if err := a.opt.Settings.SaveTx(tx, *in.Settings); err != nil {
				return &importFailure{status: http.StatusBadRequest, code: "config_settings_invalid", message: "settings: " + err.Error()}
			}
			result.Updated++
		}
		// 价格：渠道名 → 本实例 id 重映射；找不到渠道的覆盖跳过。
		if a.opt.Usage != nil {
			var channels []*store.Channel
			if err := tx.Find(&channels).Error; err != nil {
				return fmt.Errorf("查询渠道失败: %w", err)
			}
			idByName := make(map[string]int64, len(channels))
			for _, ch := range channels {
				idByName[ch.Name] = ch.ID
			}
			var def *usage.PriceInput
			if in.PriceDefault != nil {
				price := in.PriceDefault.priceInput()
				def = &price
			}
			overrides := make([]usage.ImportPrice, 0, len(in.PriceOverrides))
			for _, p := range in.PriceOverrides {
				id, found := idByName[strings.TrimSpace(p.ChannelName)]
				if !found {
					result.Skipped++
					result.Errors = append(result.Errors, "price override skipped: channel not found: "+p.ChannelName)
					continue
				}
				overrides = append(overrides, usage.ImportPrice{ChannelID: id, Model: p.Model, Price: p.priceInput()})
			}
			if err := a.opt.Usage.ApplyImport(tx, def, overrides); err != nil {
				return &importFailure{status: http.StatusBadRequest, code: "config_price_overrides_invalid", message: "price_overrides: " + err.Error()}
			}
			if def != nil {
				result.Updated++
			}
			result.Updated += int64(len(overrides))
		} else if in.PriceDefault != nil || len(in.PriceOverrides) > 0 {
			result.Skipped += int64(len(in.PriceOverrides))
			if in.PriceDefault != nil {
				result.Skipped++
			}
			result.Errors = append(result.Errors, "prices skipped: usage pricing not initialised")
		}
		// 令牌：只恢复治理字段。导出不含明文 key，导入时以随机不可知 key 建为禁用，用户需在管理台重新创建令牌。
		for _, t := range in.Tokens {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				result.Skipped++
				result.Errors = append(result.Errors, "token skipped: empty name")
				continue
			}
			var count int64
			if err := tx.Model(&store.Token{}).Where("name = ?", name).Count(&count).Error; err != nil {
				return fmt.Errorf("查询令牌失败: %w", err)
			}
			if count > 0 {
				result.Skipped++
				continue
			}
			allowedModels, allowedIPs, nerr := normalizeTokenRules(t.AllowedModels, t.AllowedIPs)
			if nerr != nil {
				return &importFailure{status: http.StatusBadRequest, code: "config_tokens_invalid", message: fmt.Sprintf("tokens[%s]: %v", name, nerr)}
			}
			if t.Quota < 0 {
				return &importFailure{status: http.StatusBadRequest, code: "negative_quota", message: fmt.Sprintf("tokens[%s]: 额度不能为负数", name)}
			}
			if t.RPMLimit < 0 || t.ConcurrencyLimit < 0 {
				return &importFailure{status: http.StatusBadRequest, code: "config_tokens_invalid", message: fmt.Sprintf("tokens[%s]: 限流值不能为负数", name)}
			}
			raw := make([]byte, 24)
			if _, rerr := rand.Read(raw); rerr != nil {
				return fmt.Errorf("生成令牌失败: %w", rerr)
			}
			sum := sha256.Sum256(raw)
			token := store.Token{
				Name: name, KeyHash: hex.EncodeToString(sum[:]), Enabled: false, Quota: t.Quota,
				AllowedModels: allowedModels, AllowedIPs: allowedIPs, DisableFallback: t.DisableFallback,
				RPMLimit: t.RPMLimit, ConcurrencyLimit: t.ConcurrencyLimit,
			}
			if t.ExpiredAt != nil {
				if parsed, perr := time.Parse(time.RFC3339, *t.ExpiredAt); perr == nil {
					utc := parsed.UTC()
					token.ExpiredAt = &utc
				}
			}
			if err := tx.Create(&token).Error; err != nil {
				return fmt.Errorf("导入令牌失败: %w", err)
			}
			// Enabled=false 是零值，GORM Create 会回退到列默认值 true；导入令牌必须以禁用态落地，单独强制写一次。
			if err := tx.Model(&token).Update("enabled", false).Error; err != nil {
				return fmt.Errorf("导入令牌失败: %w", err)
			}
			token.Enabled = false
			result.Created++
			result.Errors = append(result.Errors, "token imported disabled without key; create a new token in the console: "+name)
		}
		return nil
	})
	if err != nil {
		var f *importFailure
		if errors.As(err, &f) {
			fail(c, f.status, f.code, f.message)
			return
		}
		if a.opt.Logger != nil {
			a.opt.Logger.Warn("config import failed", slog.Any("error", err))
		}
		fail(c, http.StatusInternalServerError, "import_rolled_back", "导入失败，改动已回滚")
		return
	}
	// 事务提交后再发布缓存快照，失败不会留下半成品。
	if in.Settings != nil {
		if rerr := a.opt.Settings.Reload(); rerr != nil && a.opt.Logger != nil {
			a.opt.Logger.Warn("reload settings after import failed", slog.Any("error", rerr))
		}
	}
	a.reloadPrices()
	ok(c, gin.H{"result": result})
}
