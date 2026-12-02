package castrum

import (
	"io/fs"
	"time"

	"github.com/Leonard-Atorough/castrum/asset"
)

// Config contains game-wide settings for [NewWithFeatures].
// Use [DefaultConfig] to obtain valid defaults.
type Config struct {
	// Title is the title displayed by the runner.
	Title string
	// Filesystem supplies game asset files; nil uses the current directory.
	Filesystem fs.FS
	// AssetCodecs configures the game's loader; nil selects [NewAssetCodecs].
	AssetCodecs *asset.Codecs
	// FixedTPS is the number of fixed simulation ticks per second.
	FixedTPS int
	// MaxFrameTime is the maximum elapsed time accepted for one frame.
	MaxFrameTime time.Duration
	// MaxTicksPerFrame is the maximum fixed ticks run in one display frame.
	MaxTicksPerFrame int
}

// DefaultConfig returns the default game configuration.
func DefaultConfig() Config {
	o := defaultOptions()
	return Config{
		Title: o.Title, Filesystem: o.Filesystem, AssetCodecs: o.AssetCodecs,
		FixedTPS: o.FixedTPS, MaxFrameTime: o.MaxFrameTime, MaxTicksPerFrame: o.MaxTicksPerFrame,
	}
}
