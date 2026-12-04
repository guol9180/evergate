package store

import "gorm.io/gorm"

// CreateEnabled 创建记录并显式写入 enabled。
// GORM 对带 default 标签的零值字段不写入 INSERT，Enabled=false 会被列默认值 true 覆盖；
// 渠道 / 别名 / 令牌的创建与配置导入都走这里，避免「显式停用却以启用态落库」。
func CreateEnabled(tx *gorm.DB, row any, enabled bool) error {
	if err := tx.Create(row).Error; err != nil {
		return err
	}
	if enabled {
		return nil
	}
	return tx.Model(row).Update("enabled", false).Error
}
