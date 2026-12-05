package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

var (
	profileIDRE = regexp.MustCompile(`^[0-9a-f]{32}$`)
	errNotFound = errors.New("配置不存在")
)

// Settings 只保存用户偏好，不触发任何网络操作。
type Settings struct {
	AutoConnect    bool   `json:"auto_connect"`
	AutoReconnect  bool   `json:"auto_reconnect"`
	RouteMode      string `json:"route_mode"`
	ActiveProfile  string `json:"active_profile_id"`
	LogLevel       string `json:"log_level"`
}

func defaultSettings() Settings {
	return Settings{RouteMode: "split", LogLevel: "info", AutoReconnect: true}
}

// Store 把所有用户数据限制在应用自己的数据目录内。
type Store struct {
	dir string
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) validID(id string) bool {
	return profileIDRE.MatchString(id)
}

func (s *Store) profilePath(id string) (string, error) {
	if !s.validID(id) {
		return "", fmt.Errorf("非法的配置 ID")
	}
	return filepath.Join(s.dir, id+".json"), nil
}

func (s *Store) List() ([]Profile, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	out := []Profile{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := entry.Name()[:len(entry.Name())-5]
		if !s.validID(id) {
			continue
		}
		p, err := s.Get(id)
		if err != nil {
			continue
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out, nil
}

func (s *Store) Get(id string) (*Profile, error) {
	path, err := s.profilePath(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Save 使用临时文件 + 原子重命名，并把文件权限固定为 0600。
func (s *Store) Save(p *Profile) error {
	if p.ID == "" {
		id, err := newID()
		if err != nil {
			return err
		}
		p.ID = id
	}
	if !s.validID(p.ID) {
		return fmt.Errorf("非法的配置 ID")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if p.CreatedAt == "" {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	p.Interface = "wg-fn"

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	path, err := s.profilePath(p.ID)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) Delete(id string) error {
	path, err := s.profilePath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errNotFound
		}
		return err
	}
	return nil
}

func (s *Store) Settings() (Settings, error) {
	path := filepath.Join(s.dir, "settings.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultSettings(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	settings := defaultSettings()
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

func (s *Store) SaveSettings(settings Settings) error {
	if settings.RouteMode != "split" && settings.RouteMode != "disabled" {
		return fmt.Errorf("仅支持 split / disabled 路由模式")
	}
	if settings.LogLevel != "debug" && settings.LogLevel != "info" && settings.LogLevel != "warn" && settings.LogLevel != "error" {
		return fmt.Errorf("日志级别不合法")
	}
	if settings.ActiveProfile != "" && !s.validID(settings.ActiveProfile) {
		return fmt.Errorf("非法的配置 ID")
	}
	if settings.ActiveProfile != "" {
		if _, err := s.Get(settings.ActiveProfile); err != nil {
			return err
		}
	}
	path := filepath.Join(s.dir, "settings.json")
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func newID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
