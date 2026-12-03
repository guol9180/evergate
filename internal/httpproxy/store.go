package httpproxy

import (
	"errors"
	"net/url"
	"strings"

	"gorm.io/gorm"

	"evergate/internal/store"
)

// Store 把代理配置持久化到 runtime_settings 单行并驱动 Registry 热更新。
// 代理 URL 整体加密（含 userinfo），管理台只能读到去凭据的展示值。
type Store struct {
	db        *gorm.DB
	masterKey string
	registry  *Registry
}

// Saved 是管理台可见的代理状态：不含凭据。
type Saved struct {
	Enabled  bool   `json:"enabled"`
	Scheme   string `json:"scheme"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	// HasPassword 表示已保存密码；密码本身永不回显。
	HasPassword bool   `json:"has_password"`
	Bypass      string `json:"bypass"`
}

// LoadStore 读取已保存的代理并注入注册表。
func LoadStore(db *gorm.DB, masterKey string, registry *Registry) (*Store, error) {
	if db == nil || registry == nil {
		return nil, errors.New("proxy store 初始化参数不能为空")
	}
	s := &Store{db: db, masterKey: masterKey, registry: registry}
	if _, err := s.Load(); err != nil {
		return nil, err
	}
	cfg, err := s.config()
	if err != nil {
		// 库里的密文损坏（master_key 轮换等）：退回直连而不是让进程起不来
		cfg = Config{}
	}
	registry.Update(cfg)
	return s, nil
}

// Registry 返回底层注册表，供各出站客户端取 Transport。
func (s *Store) Registry() *Registry { return s.registry }

// Load 返回管理台可见的代理状态；密码永不回显。
func (s *Store) Load() (Saved, error) {
	var row store.RuntimeSetting
	if err := s.db.Select("proxy_enabled", "proxy_cipher").First(&row, "id = ?", 1).Error; err != nil {
		return Saved{}, err
	}
	saved := Saved{Enabled: row.ProxyEnabled}
	if !row.ProxyEnabled || row.ProxyCipher == "" {
		return saved, nil
	}
	u, err := s.decryptURL(row.ProxyCipher)
	if err != nil {
		return saved, nil
	}
	saved.Scheme = u.Scheme
	saved.Host = u.Hostname()
	saved.Port = u.Port()
	saved.Bypass = decodeBypass(u.Fragment)
	if u.User != nil {
		saved.Username = u.User.Username()
		_, saved.HasPassword = u.User.Password()
	}
	return saved, nil
}

// Save 写入新配置并热更新注册表；password 为空表示保留已保存的密码。
func (s *Store) Save(saved Saved, password string) (Saved, error) {
	if !saved.Enabled {
		return s.persist(Saved{}, "", Config{})
	}
	if password == "" && saved.HasPassword {
		password = s.SavedPassword()
	}
	cfg, err := ParseConfig(true, saved.Scheme, saved.Host, saved.Port, saved.Username, password, saved.Bypass)
	if err != nil {
		return Saved{}, err
	}
	cipher, err := store.Encrypt(cfg.URL.String()+encodeBypass(saved.Bypass), s.masterKey)
	if err != nil {
		return Saved{}, err
	}
	saved.HasPassword = password != ""
	saved.Bypass = strings.Join(cfg.Bypass, ", ")
	return s.persist(saved, cipher, cfg)
}

func (s *Store) persist(saved Saved, cipher string, cfg Config) (Saved, error) {
	updates := map[string]any{"proxy_enabled": saved.Enabled, "proxy_cipher": cipher}
	if err := s.db.Model(&store.RuntimeSetting{}).Where("id = ?", 1).Updates(updates).Error; err != nil {
		return Saved{}, err
	}
	s.registry.Update(cfg)
	return saved, nil
}

// config 从库里的密文重建完整 Config（含凭据），供启动时注入注册表。
func (s *Store) config() (Config, error) {
	var row store.RuntimeSetting
	if err := s.db.Select("proxy_enabled", "proxy_cipher").First(&row, "id = ?", 1).Error; err != nil {
		return Config{}, err
	}
	if !row.ProxyEnabled || row.ProxyCipher == "" {
		return Config{}, nil
	}
	u, err := s.decryptURL(row.ProxyCipher)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{URL: u, enabled: true}
	for _, item := range strings.Split(decodeBypass(u.Fragment), ",") {
		if item = strings.TrimSpace(item); item != "" {
			cfg.Bypass = append(cfg.Bypass, strings.ToLower(item))
		}
	}
	u.Fragment = ""
	return cfg, nil
}

// SavedPassword 从密文里取回密码供「测试连接」沿用；Load 永不返回它。
func (s *Store) SavedPassword() string {
	var row store.RuntimeSetting
	if err := s.db.Select("proxy_cipher").First(&row, "id = ?", 1).Error; err != nil {
		return ""
	}
	u, err := s.decryptURL(row.ProxyCipher)
	if err != nil || u.User == nil {
		return ""
	}
	pw, _ := u.User.Password()
	return pw
}

func (s *Store) decryptURL(cipher string) (*url.URL, error) {
	plain, err := store.Decrypt(cipher, s.masterKey)
	if err != nil {
		return nil, err
	}
	return url.Parse(plain)
}

// encodeBypass 把例外列表塞进 URL fragment，让整份配置只占一个密文列；fragment 不参与网络请求。
func encodeBypass(bypass string) string {
	bypass = strings.TrimSpace(bypass)
	if bypass == "" {
		return ""
	}
	return "#" + url.QueryEscape(bypass)
}

func decodeBypass(fragment string) string {
	if fragment == "" {
		return ""
	}
	decoded, err := url.QueryUnescape(fragment)
	if err != nil {
		return ""
	}
	return decoded
}
