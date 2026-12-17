package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Load reads YAML configuration from file, returning defaults if the file does not exist.
func Load(file string) (*Config, error) {
	conf := DefaultConfig()
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return conf, nil
	} else if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, conf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if conf.SchemaVersion > 1 {
		return nil, fmt.Errorf("unsupported configuration version %d", conf.SchemaVersion)
	}
	conf.Normalize()
	return conf, nil
}

// Save atomically persists configuration to file via temp-file + sync + rename.
func Save(file string, data *Config) error {
	if data == nil {
		return nil
	}
	copyCfg := *data
	copyCfg.Normalize()

	buf, err := yaml.Marshal(&copyCfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".config-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if _, err = f.Write(buf); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}
