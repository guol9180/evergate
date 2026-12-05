package store

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
)

// aliasMigratedKey 标记 model_mapping → 别名绑定的一次性归并已完成；旧版本没有别名表时不会执行。
const aliasMigratedKey = "alias_migrated"

// MigrateModelAliases 把历史 `channel.model_mapping` 里「上游名 ≠ 对外名」的条目归并为别名绑定：
// 同一对外名在多个渠道上的映射合并成一条别名，priority / weight 取渠道值；同名映射不生成。
// 幂等：标记存在即跳过。
func MigrateModelAliases(db *gorm.DB) error {
	migrated, err := GetSchemaMeta(db, aliasMigratedKey)
	if err != nil {
		return err
	}
	if migrated != "" {
		return nil
	}
	var channels []Channel
	if err := db.Find(&channels).Error; err != nil {
		return err
	}
	type binding struct {
		channelID int64
		upstream  string
		priority  int
		weight    int
	}
	byName := make(map[string][]binding)
	names := make([]string, 0)
	for _, ch := range channels {
		for public, upstream := range ch.ModelMapping {
			public, upstream = strings.TrimSpace(public), strings.TrimSpace(upstream)
			if public == "" || upstream == "" || public == upstream {
				continue
			}
			if _, seen := byName[public]; !seen {
				names = append(names, public)
			}
			byName[public] = append(byName[public], binding{channelID: ch.ID, upstream: upstream, priority: ch.Priority, weight: ch.Weight})
		}
	}
	if len(names) == 0 {
		return SetSchemaMeta(db, aliasMigratedKey, time.Now().UTC().Format(time.RFC3339))
	}
	now := time.Now().UTC()
	return db.Transaction(func(tx *gorm.DB) error {
		for _, name := range names {
			if err := validateAliasName(name); err != nil {
				slog.Warn("model alias migration skipped invalid mapping name",
					slog.String("name", name), slog.String("reason", err.Error()))
				continue
			}
			alias := ModelAlias{Name: name, Enabled: true, CreatedAt: now, UpdatedAt: now}
			if err := tx.Where(ModelAlias{Name: name}).FirstOrCreate(&alias).Error; err != nil {
				return fmt.Errorf("迁移别名 %q: %w", name, err)
			}
			for _, b := range byName[name] {
				row := ModelAliasBinding{
					AliasID: alias.ID, ChannelID: b.channelID, UpstreamModel: b.upstream,
					Priority: b.priority, Weight: b.weight, CreatedAt: now, UpdatedAt: now,
				}
				if err := tx.Where(ModelAliasBinding{AliasID: alias.ID, ChannelID: b.channelID, UpstreamModel: b.upstream}).
					FirstOrCreate(&row).Error; err != nil {
					return fmt.Errorf("迁移别名绑定 %q: %w", name, err)
				}
			}
		}
		return SetSchemaMeta(tx, aliasMigratedKey, now.Format(time.RFC3339))
	})
}

// ValidateAliasName 别名规则：非空、不含 `:` 与空白、≤100 字符。
func ValidateAliasName(name string) error { return validateAliasName(name) }

func validateAliasName(name string) error {
	if name == "" {
		return errors.New("别名不能为空")
	}
	if len(name) > 100 {
		return errors.New("别名不能超过 100 字符")
	}
	if strings.ContainsAny(name, " \t\r\n:") {
		return errors.New("别名不能包含冒号或空白")
	}
	return nil
}
