package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"evergate/internal/health"
	"evergate/internal/httpx"
	"evergate/internal/store"
)

const maxAliasBindings = 32

// modelAliasReq 别名写入载荷：绑定随别名整条提交（全量替换）。
type modelAliasReq struct {
	Name     string            `json:"name"`
	Enabled  *bool             `json:"enabled"`
	Bindings []aliasBindingReq `json:"bindings"`
}

type aliasBindingReq struct {
	ChannelID     int64  `json:"channel_id"`
	UpstreamModel string `json:"upstream_model"`
	Priority      *int   `json:"priority"`
	Weight        *int   `json:"weight"`
}

type modelAliasDTO struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	Enabled   bool              `json:"enabled"`
	Bindings  []aliasBindingDTO `json:"bindings"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

type aliasBindingDTO struct {
	ChannelID     int64  `json:"channel_id"`
	ChannelName   string `json:"channel_name"`
	ChannelStatus string `json:"channel_status"`
	UpstreamModel string `json:"upstream_model"`
	Priority      int    `json:"priority"`
	Weight        int    `json:"weight"`
}

func (a *API) listModelAliases(c *gin.Context) {
	var aliases []*store.ModelAlias
	if err := a.opt.DB.Order("name asc").Find(&aliases).Error; err != nil {
		fail(c, http.StatusInternalServerError, "alias_query_failed", "查询模型别名失败")
		return
	}
	var bindings []*store.ModelAliasBinding
	if err := a.opt.DB.Order("priority asc, id asc").Find(&bindings).Error; err != nil {
		fail(c, http.StatusInternalServerError, "alias_query_failed", "查询模型别名绑定失败")
		return
	}
	channels, err := a.channelsByID()
	if err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询渠道失败")
		return
	}
	byAlias := make(map[int64][]aliasBindingDTO, len(aliases))
	for _, b := range bindings {
		dto := aliasBindingDTO{
			ChannelID: b.ChannelID, UpstreamModel: b.UpstreamModel, Priority: b.Priority, Weight: b.Weight,
		}
		if ch := channels[b.ChannelID]; ch != nil {
			dto.ChannelName, dto.ChannelStatus = ch.Name, ch.Status
		}
		byAlias[b.AliasID] = append(byAlias[b.AliasID], dto)
	}
	items := make([]modelAliasDTO, 0, len(aliases))
	for _, alias := range aliases {
		bindings := byAlias[alias.ID]
		if bindings == nil {
			// 级联删渠道后会留下零绑定别名：空数组而不是 null，前端直接 .map()
			bindings = []aliasBindingDTO{}
		}
		items = append(items, modelAliasDTO{
			ID: alias.ID, Name: alias.Name, Enabled: alias.Enabled,
			Bindings: bindings, CreatedAt: alias.CreatedAt, UpdatedAt: alias.UpdatedAt,
		})
	}
	ok(c, gin.H{"items": items})
}

func (a *API) channelsByID() (map[int64]*store.Channel, error) {
	var channels []*store.Channel
	if err := a.opt.DB.Find(&channels).Error; err != nil {
		return nil, err
	}
	byID := make(map[int64]*store.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	return byID, nil
}

func (a *API) createModelAlias(c *gin.Context) {
	var req modelAliasReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	name, bindings, err := a.normalizeModelAlias(req, nil)
	if err != nil {
		respondAliasError(c, err)
		return
	}
	alias := &store.ModelAlias{Name: name, Enabled: derefBool(req.Enabled, true)}
	err = a.opt.DB.Transaction(func(tx *gorm.DB) error {
		if err := store.CreateEnabled(tx, alias, alias.Enabled); err != nil {
			return err
		}
		return replaceAliasBindings(tx, alias.ID, bindings)
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			fail(c, http.StatusConflict, "alias_name_taken", "别名名称已被占用")
			return
		}
		fail(c, http.StatusInternalServerError, "alias_save_failed", "创建模型别名失败")
		return
	}
	ok(c, gin.H{"id": alias.ID})
}

func (a *API) updateModelAlias(c *gin.Context) {
	alias, found := a.loadModelAlias(c)
	if !found {
		return
	}
	var req modelAliasReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	existing := make(map[string]bool)
	var current []*store.ModelAliasBinding
	if err := a.opt.DB.Where("alias_id = ?", alias.ID).Find(&current).Error; err != nil {
		respondAliasError(c, err)
		return
	}
	for _, b := range current {
		existing[fmt.Sprintf("%d\x00%s", b.ChannelID, b.UpstreamModel)] = true
	}
	name, bindings, err := a.normalizeModelAlias(req, existing)
	if err != nil {
		respondAliasError(c, err)
		return
	}
	alias.Name, alias.Enabled = name, derefBool(req.Enabled, alias.Enabled)
	err = a.opt.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(alias).Error; err != nil {
			return err
		}
		return replaceAliasBindings(tx, alias.ID, bindings)
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			fail(c, http.StatusConflict, "alias_name_taken", "别名名称已被占用")
			return
		}
		fail(c, http.StatusInternalServerError, "alias_save_failed", "更新模型别名失败")
		return
	}
	ok(c, gin.H{"id": alias.ID})
}

func (a *API) deleteModelAlias(c *gin.Context) {
	alias, found := a.loadModelAlias(c)
	if !found {
		return
	}
	err := a.opt.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("alias_id = ?", alias.ID).Delete(&store.ModelAliasBinding{}).Error; err != nil {
			return err
		}
		return tx.Delete(alias).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "alias_delete_failed", "删除模型别名失败")
		return
	}
	ok(c, gin.H{"deleted": true})
}

// testModelAlias 逐绑定探测渠道可用性：复用健康探测（模型列表 GET），不触发推理。
func (a *API) testModelAlias(c *gin.Context) {
	alias, found := a.loadModelAlias(c)
	if !found {
		return
	}
	if a.opt.Health == nil {
		fail(c, http.StatusInternalServerError, "prober_not_ready", "健康探测器未初始化")
		return
	}
	var bindings []*store.ModelAliasBinding
	if err := a.opt.DB.Where("alias_id = ?", alias.ID).Order("priority asc, id asc").Find(&bindings).Error; err != nil {
		fail(c, http.StatusInternalServerError, "alias_query_failed", "查询模型别名绑定失败")
		return
	}
	channels, err := a.channelsByID()
	if err != nil {
		fail(c, http.StatusInternalServerError, "query_failed", "查询渠道失败")
		return
	}
	timeout, nextInterval := 10*time.Second, 5*time.Minute
	if a.opt.Settings != nil {
		current := a.opt.Settings.Snapshot()
		timeout = time.Duration(current.HealthProbeTimeoutMS) * time.Millisecond
		nextInterval = time.Duration(current.HealthProbeIntervalMS) * time.Millisecond
	}
	type bindingTest struct {
		ChannelID     int64  `json:"channel_id"`
		UpstreamModel string `json:"upstream_model"`
		OK            bool   `json:"ok"`
		Status        string `json:"status"`
		LatencyMS     int64  `json:"latency_ms"`
		Error         string `json:"error,omitempty"`
	}
	results := make([]bindingTest, 0, len(bindings))
	for _, b := range bindings {
		item := bindingTest{ChannelID: b.ChannelID, UpstreamModel: b.UpstreamModel}
		ch := channels[b.ChannelID]
		switch {
		case ch == nil, !ch.Enabled:
			item.Status = "channel_disabled"
		default:
			var keys []*store.ChannelKey
			if err := a.opt.DB.Where("channel_id = ? AND enabled = ?", ch.ID, true).Order("id asc").Find(&keys).Error; err != nil {
				fail(c, http.StatusInternalServerError, "query_failed", "查询 key 失败")
				return
			}
			result, err := a.opt.Health.ProbeChannel(c.Request.Context(), ch, keys, timeout, nextInterval)
			switch {
			case err != nil:
				item.Status, item.Error = "error", probeErrorMessage(err)
			default:
				item.OK = result.Result == health.ProbeResultSuccess
				item.Status, item.LatencyMS, item.Error = result.Result, result.LatencyMS, result.Error
			}
		}
		results = append(results, item)
	}
	ok(c, gin.H{"items": results})
}

func probeErrorMessage(err error) string {
	switch {
	case errors.Is(err, health.ErrNoAvailableKey):
		return "渠道没有可用 key"
	case errors.Is(err, health.ErrChannelDisabled):
		return "渠道已停用"
	case errors.Is(err, context.Canceled):
		return "测试请求已取消"
	}
	return "测试失败"
}

func (a *API) loadModelAlias(c *gin.Context) (*store.ModelAlias, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_id", "非法 id")
		return nil, false
	}
	var alias store.ModelAlias
	if err := a.opt.DB.First(&alias, id).Error; err != nil {
		fail(c, http.StatusNotFound, "alias_not_found", "模型别名不存在")
		return nil, false
	}
	return &alias, true
}

// aliasError 是别名校验失败的类型化错误：status + 稳定错误码 + 文案，由 respondAliasError 统一回包。
type aliasError struct {
	status  int
	code    string
	message string
}

func (e *aliasError) Error() string { return e.message }

func invalidAlias(format string, args ...any) error {
	return &aliasError{status: http.StatusBadRequest, code: "alias_invalid", message: fmt.Sprintf(format, args...)}
}

func respondAliasError(c *gin.Context, err error) {
	var ae *aliasError
	if errors.As(err, &ae) {
		httpx.FailCode(c, ae.status, ae.code, ae.message)
		return
	}
	httpx.FailCode(c, http.StatusInternalServerError, "alias_query_failed", "查询渠道失败")
}

// normalizeModelAlias 校验别名与绑定：别名非空 / 无冒号空白 / ≤100；渠道存在且启用；上游名非空；三者不重复。
// existing 是该别名库里现有的绑定（channel_id\x00上游名）：编辑时原样保留的绑定即使渠道已停用 / 已删除也放行，
// 否则用户得先删掉那一行才能改启用或改名；新增或改动上游名的绑定仍严格校验。
func (a *API) normalizeModelAlias(req modelAliasReq, existing map[string]bool) (string, []store.ModelAliasBinding, error) {
	name := strings.TrimSpace(req.Name)
	if err := store.ValidateAliasName(name); err != nil {
		return "", nil, invalidAlias("%s", err.Error())
	}
	if len(req.Bindings) == 0 {
		return "", nil, invalidAlias("别名至少需要一个绑定")
	}
	if len(req.Bindings) > maxAliasBindings {
		return "", nil, invalidAlias("别名最多 %d 个绑定", maxAliasBindings)
	}
	channels, err := a.channelsByID()
	if err != nil {
		return "", nil, err
	}
	rows := make([]store.ModelAliasBinding, 0, len(req.Bindings))
	seen := make(map[string]bool, len(req.Bindings))
	for i, b := range req.Bindings {
		upstream := strings.TrimSpace(b.UpstreamModel)
		if upstream == "" || len(upstream) > 200 {
			return "", nil, invalidAlias("bindings[%d]: 上游模型名不能为空且不超过 200 字符", i)
		}
		key := fmt.Sprintf("%d\x00%s", b.ChannelID, upstream)
		if seen[key] {
			return "", nil, invalidAlias("bindings[%d]: 渠道与上游模型重复", i)
		}
		seen[key] = true
		ch := channels[b.ChannelID]
		if !existing[key] {
			switch {
			case ch == nil:
				return "", nil, invalidAlias("bindings[%d]: 渠道 %d 不存在", i, b.ChannelID)
			case !ch.Enabled:
				return "", nil, invalidAlias("bindings[%d]: 渠道 %q 已停用", i, ch.Name)
			}
		}
		defaultPriority, defaultWeight := 0, 1
		if ch != nil {
			defaultPriority, defaultWeight = ch.Priority, ch.Weight
		}
		priority, weight := derefInt(b.Priority, defaultPriority), derefInt(b.Weight, defaultWeight)
		if priority < -1000 || priority > 1000 {
			return "", nil, invalidAlias("bindings[%d]: priority 必须在 -1000-1000", i)
		}
		if weight < 1 || weight > 10000 {
			return "", nil, invalidAlias("bindings[%d]: weight 必须在 1-10000", i)
		}
		rows = append(rows, store.ModelAliasBinding{ChannelID: b.ChannelID, UpstreamModel: upstream, Priority: priority, Weight: weight})
	}
	return name, rows, nil
}

func replaceAliasBindings(tx *gorm.DB, aliasID int64, bindings []store.ModelAliasBinding) error {
	if err := tx.Where("alias_id = ?", aliasID).Delete(&store.ModelAliasBinding{}).Error; err != nil {
		return err
	}
	for i := range bindings {
		bindings[i].AliasID = aliasID
	}
	if len(bindings) == 0 {
		return nil
	}
	return tx.Create(&bindings).Error
}
