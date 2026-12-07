// Package config 管理用户偏好的读写。
//
// 这一层不依赖任何 UI 或引擎代码：它只认识 Settings 结构和一个 JSON 文件。
// 这样界面可以随便改字段、引擎可以随便加参数，配置的持久化逻辑不用跟着动。
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// 外观选项，值与 mygo.ThemeSource 对应，便于直接切换系统/浅色/深色。
const (
	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"
)

// 界面语言，与 internal/i18n 的常量必须一致。
// 这里重复定义是为了不让 config 反过来依赖 i18n（配置是纯数据）。
const (
	LanguageZh = "zh"
	LanguageEn = "en"
)

// Settings 是用户可调偏好，整体序列化到配置文件。
// 下载参数（并发、分片）故意做成全局设置而非每个任务单独配置：
// 绝大多数人只关心「下载快不快」，逐任务的参数面板反而是噪音。
type Settings struct {
	// DownloadDir 默认下载目录，新任务默认落在这里
	DownloadDir string `json:"download_dir"`
	// MaxConnections 单任务最大并发连接数，1-64
	MaxConnections int `json:"max_connections"`
	// ChunkSizeKB 分片大小（KB），最小 64
	ChunkSizeKB int `json:"chunk_size_kb"`
	// MaxConcurrent 同时下载的任务数，其余进排队
	MaxConcurrent int `json:"max_concurrent"`
	// UserAgent 自定义 UA，空则用引擎默认
	UserAgent string `json:"user_agent"`
	// Language 界面语言 zh / en
	Language string `json:"language"`
	// Appearance system / light / dark
	Appearance string `json:"appearance"`
	// CloseToTray 关闭窗口时最小化到托盘而不是退出
	CloseToTray bool `json:"close_to_tray"`
}

// DefaultSettings 返回首次启动的默认设置。
// 下载目录取系统「下载」目录，拿不到就退回用户主目录。
func DefaultSettings() Settings {
	return Settings{
		DownloadDir:    DefaultDownloadDir(),
		MaxConnections: 8,
		ChunkSizeKB:    8192, // 8MB，与引擎默认一致
		MaxConcurrent:  3,
		Language:       LanguageZh,
		Appearance:     AppearanceSystem,
		CloseToTray:    true,
	}
}

// DefaultDownloadDir 定位系统下载目录
func DefaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	candidates := []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "下载"),
	}
	for _, dir := range candidates {
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return dir
		}
	}
	return home
}

// Store 负责设置的读写。配置文件放在 mygo 的用户数据目录，
// 与窗口位置等平台状态放在一起，卸载时一起清掉。
type Store struct {
	mu   sync.RWMutex
	path string
	cur  Settings
}

// Load 读取配置；文件缺失或损坏时返回默认值并重建。
// 损坏不报错中断启动：下载工具因为一个坏 JSON 打不开是不可接受的。
func Load(path string) *Store {
	store := &Store{path: path, cur: DefaultSettings()}
	data, err := os.ReadFile(path)
	if err != nil {
		return store
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return store
	}
	store.cur = s.normalized()
	return store
}

// Get 返回当前设置的副本，调用方可随意持有
func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cur
}

// Save 写入设置并落盘。校验与写盘在同一把锁里完成，
// 避免两次并发保存产生「内存是新值、磁盘是旧值」的错位。
func (s *Store) Save(next Settings) error {
	next = next.normalized()
	s.mu.Lock()
	s.cur = next
	err := s.write(next)
	s.mu.Unlock()
	return err
}

// write 原子写入：先写临时文件再改名，避免写入中途断电留下半个 JSON
func (s *Store) write(next Settings) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// normalized 把越界或缺失的字段拉回合法范围。
// 配置可能被手改，也可能来自旧版本，读入与保存两侧都过一遍。
func (s Settings) normalized() Settings {
	if s.DownloadDir == "" {
		s.DownloadDir = DefaultDownloadDir()
	}
	if s.MaxConnections < 1 {
		s.MaxConnections = 1
	}
	if s.MaxConnections > 64 {
		s.MaxConnections = 64
	}
	if s.ChunkSizeKB < 64 {
		s.ChunkSizeKB = 64
	}
	if s.ChunkSizeKB > 1024*1024 {
		s.ChunkSizeKB = 1024 * 1024
	}
	if s.MaxConcurrent < 1 {
		s.MaxConcurrent = 1
	}
	if s.MaxConcurrent > 16 {
		s.MaxConcurrent = 16
	}
	switch s.Appearance {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
	default:
		s.Appearance = AppearanceSystem
	}
	switch s.Language {
	case LanguageZh, LanguageEn:
	default:
		s.Language = LanguageZh
	}
	return s
}
