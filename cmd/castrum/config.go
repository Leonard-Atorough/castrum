package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// configPath is the project config file, read from the working directory.
const configPath = "castrum.toml"

type Config struct {
	Game GameConfig `toml:"game"`
	Itch ItchConfig `toml:"itch"`
}

type GameConfig struct {
	Title string `toml:"title"`
	Main  string `toml:"main"` // default "./cmd/game"
}

type ItchConfig struct {
	User     string            `toml:"user"`
	Project  string            `toml:"project"`
	Channels map[string]string `toml:"channels"` // target -> channel, eg web = "html5"
}

// loadConfig parses the config at path and applies defaults. Unknown keys are
// rejected so typos surface immediately.
func loadConfig(path string) (Config, error) {
	var cfg Config
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, fmt.Errorf("no config at %s - run castrum from your project root: %w", path, err)
		}
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return Config{}, fmt.Errorf("%s: unknown keys: %v", path, undecoded)
	}
	cfg.setDefaults()
	return cfg, nil
}

func configOrDefault(path string) (Config, error) {
	cfg, err := loadConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg = Config{}
		cfg.setDefaults()
		return cfg, nil
	}
	return cfg, err
}

func (c *Config) setDefaults() {
	if c.Game.Main == "" {
		c.Game.Main = defaultMainPkg
	}
	if c.Game.Title == "" {
		c.Game.Title = defaultTitle
	}
}
