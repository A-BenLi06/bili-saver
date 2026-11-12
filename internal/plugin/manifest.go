// Package plugin 实现事件总线与外部进程插件：
// 核心把事件以一行 JSON 写入插件 stdin；插件以一行一个 JSON op 应答，
// 只能写 derived 层数据（save_summary/save_subtitle/save_tag/save_relation/save_embedding/log）。
// The protocol restricts core writes; process plugins remain trusted local code,
// with the operating-system user's filesystem permissions.
package plugin

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manifest 插件清单（plugins/<dir>/manifest.yaml）。
type Manifest struct {
	PassEnv     []string          `yaml:"pass_env" json:"pass_env,omitempty"`
	ID          string            `yaml:"id" json:"id"`
	Version     string            `yaml:"version" json:"version"`
	Description string            `yaml:"description" json:"description"`
	Type        string            `yaml:"type" json:"type"` // process
	Entry       []string          `yaml:"entry" json:"entry"`
	Env         map[string]string `yaml:"env" json:"env"`
	Events      []string          `yaml:"events" json:"events"`
	TimeoutSec  int               `yaml:"timeout_sec" json:"timeout_sec"`
	Config      map[string]any    `yaml:"config" json:"config"`
}

// LoadManifest 从目录读取并校验 manifest.yaml。
func LoadManifest(dir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.yaml"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if err := decoder.Decode(&m); err != nil {
		return nil, fmt.Errorf("解析 %s: %w", filepath.Join(dir, "manifest.yaml"), err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("%s: expected one YAML document", filepath.Join(dir, "manifest.yaml"))
	}
	if !pluginIdentity.MatchString(m.ID) {
		return nil, fmt.Errorf("%s: invalid or missing plugin id", filepath.Join(dir, "manifest.yaml"))
	}
	if len(m.Entry) == 0 || strings.TrimSpace(m.Entry[0]) == "" {
		return nil, fmt.Errorf("插件 %s: 缺少 entry", m.ID)
	}
	if m.TimeoutSec <= 0 {
		m.TimeoutSec = 600
	}
	if m.Type == "" {
		m.Type = "process"
	}
	if m.Type != "process" {
		return nil, fmt.Errorf("unsupported plugin type %q", m.Type)
	}
	for _, name := range m.PassEnv {
		if !environmentName.MatchString(name) {
			return nil, fmt.Errorf("invalid pass_env name %q", name)
		}
	}
	for name, value := range m.Env {
		if !environmentName.MatchString(name) || strings.ContainsRune(value, '\x00') {
			return nil, fmt.Errorf("invalid plugin environment entry %q", name)
		}
	}
	return &m, nil
}

// LoadAll 扫描插件根目录下所有含 manifest.yaml 的子目录。
func LoadAll(root string) ([]*Manifest, []error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []error{err}
	}
	var out []*Manifest
	seen := map[string]bool{}
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := os.Stat(filepath.Join(dir, "manifest.yaml")); err != nil {
			if !os.IsNotExist(err) {
				errs = append(errs, err)
			}
			continue
		}
		m, err := LoadManifest(dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if m.ID != e.Name() || seen[m.ID] {
			errs = append(errs, fmt.Errorf("plugin identity %q must match its unique directory %q", m.ID, e.Name()))
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	return out, errs
}

var pluginIdentity = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
