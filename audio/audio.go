// Package audio provides backend-independent playback. [Player] components
// select tracks from a [Source], while a [Mixer] controls global volume and
// pause state. [NewAudioSystem] reconciles them with a runner's [Controller]
// and emits [Finished] signals. [OneShot] creates a temporary player that the
// system destroys when its sequence finishes.
package audio

import (
	"encoding/json"
	"math"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// LoadMode selects how a play's audio reaches players.
type LoadMode int

const (
	// LoadEager decodes the audio once and caches it for all players.
	LoadEager LoadMode = iota
	// LoadStream decodes the audio from its asset source for each player.
	LoadStream
)

// LoopMode controls how a player advances and repeats its tracks.
type LoopMode int

const (
	// LoopNone plays the sequence once.
	LoopNone LoopMode = iota
	// LoopTrack repeats the current track without advancing the sequence.
	LoopTrack
	// LoopAll repeats the sequence after its last track.
	LoopAll
)

// PauseMode controls what a global [Mixer] pause does to a play.
type PauseMode int

const (
	// PauseHolds holds the play's position during a mixer-wide pause.
	PauseHolds PauseMode = iota
	// PauseContinues excludes the play from mixer-wide pauses.
	PauseContinues
)

// Source is a sequence of audio asset IDs for a [Player].
type Source struct{ tracks []asset.ID }

// Track returns a source with the given track ID.
func Track(id asset.ID) Source {
	return Source{tracks: []asset.ID{id}}
}

// Tracks returns a source with a copy of the given track IDs.
func Tracks(ids ...asset.ID) Source {
	cloned := make([]asset.ID, len(ids))
	copy(cloned, ids)

	return Source{tracks: cloned}
}

// Len returns the number of tracks.
func (s Source) Len() int { return len(s.tracks) }

// At returns the track at index i. It panics if i is out of range.
func (s Source) At(i int) asset.ID { return s.tracks[i] }

// Validate reports an error if the source has no tracks or a track ID is
// empty.
func (s Source) Validate() error {
	if len(s.tracks) == 0 {
		return errs.Newf("audio", "Source.Validate", "source must have at least one track")
	}
	for i, track := range s.tracks {
		if track == "" {
			return errs.Newf("audio", "Source.Validate", "track at index %d is empty", i)
		}
	}
	return nil
}

// MarshalJSON encodes the source as its track sequence.
func (s Source) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.tracks)
}

// UnmarshalJSON decodes a track sequence without validating it.
func (s *Source) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &s.tracks)
}

// Settings controls how a [Player] plays its source.
type Settings struct {
	// Bus selects the mixer volume bus; the zero value selects the empty-named bus.
	Bus BusName `json:"bus"`
	// Volume is the finite per-player volume in [0, 1]. Zero is silence;
	// use mixer levels for muting.
	Volume float64 `json:"volume"`
	// Loop selects how the player advances and repeats tracks. The ebitrun
	// runner restarts the current track when its track-repeat setting changes.
	Loop LoopMode `json:"loop"`
	// Pause selects how the player responds to a mixer-wide pause.
	Pause PauseMode `json:"pause"`
	// Load selects eager decoding or streaming. The ebitrun runner restarts
	// the current track when this changes.
	Load LoadMode `json:"load"`
	// PlaybackMultiplier is the finite non-negative playback rate; zero means
	// normal speed. A runner may reject unsupported rates.
	PlaybackMultiplier float64 `json:"playbackMultiplier"`
	// Balance attenuates the opposite stereo channel; it must be finite and
	// from -1 to 1.
	Balance float64 `json:"balance"`
	// Spatial enables listener-relative volume and balance. It requires a
	// [Listener] resource; an enabled listener also requires a [core.WorldTransform]
	// on the player entity.
	Spatial bool `json:"spatial"`
	// Attenuation names the geom ease that maps normalized distance to
	// volume falloff. Empty is linear; unknown names are rejected by
	// [Settings.Validate] so the curve round-trips through serialization.
	Attenuation string `json:"attenuation"`
}

// DefaultSettings returns settings with unity volume and zero-valued options.
func DefaultSettings() Settings {
	return Settings{Volume: 1}
}

// Validate reports an error for invalid numeric or enum settings.
func (s Settings) Validate() error {
	if math.IsNaN(s.Volume) || s.Volume < 0 || s.Volume > 1 {
		return errs.Newf("audio", "Settings.Validate", "settings volume must be finite and in [0, 1], got %v", s.Volume)
	}
	if math.IsNaN(s.PlaybackMultiplier) || math.IsInf(s.PlaybackMultiplier, 0) || s.PlaybackMultiplier < 0 {
		return errs.Newf("audio", "Settings.Validate", "settings playback multiplier must be finite and not negative (0 is the normal rate), got %v", s.PlaybackMultiplier)
	}
	if s.Loop != LoopNone && s.Loop != LoopTrack && s.Loop != LoopAll {
		return errs.Newf("audio", "Settings.Validate", "invalid loop mode %d", s.Loop)
	}
	if s.Pause != PauseHolds && s.Pause != PauseContinues {
		return errs.Newf("audio", "Settings.Validate", "invalid pause mode %d", s.Pause)
	}
	if s.Load != LoadEager && s.Load != LoadStream {
		return errs.Newf("audio", "Settings.Validate", "invalid load mode %d", s.Load)
	}
	if math.IsNaN(s.Balance) || s.Balance < -1 || s.Balance > 1 {
		return errs.Newf("audio", "Settings.Validate", "settings balance must be finite and in [-1, 1], got %v", s.Balance)
	}
	if s.Attenuation != "" {
		if _, ok := geom.EaseByName(s.Attenuation); !ok {
			return errs.Newf("audio", "Settings.Validate", "settings attenuation %q is not a registered geom ease", s.Attenuation)
		}
	}
	return nil
}

// Player describes playback of a [Source] on an entity. The audio system
// reconciles it with a [Controller].
//
// Construct a player with [NewPlayer]; its zero value is not valid.
//
// Player serializes its desired state: settings, pause, selection, and
// source. Runtime playback state rebuilds on the next sync after a load.
type Player struct {
	// Settings controls playback and may be updated while the player is active.
	Settings Settings `json:"settings"`
	// Paused holds playback independently of the mixer's pause.
	Paused bool `json:"paused"`
	// Index is the zero-based index of the selected track in [Player.Source].
	// Changing it restarts the selected track on the next sync. An out-of-range
	// index is rejected by [Player.Validate].
	Index int `json:"index"`
	// Source is the track sequence. Prefer [Player.SetSource], which validates
	// the replacement and restarts a completed play; a field write takes
	// effect on the next sync.
	Source Source `json:"source"`

	completed      bool
	syncedIndex    int
	restartPending bool
	syncedAudio    asset.ID
	synced         bool
}

// NewPlayer returns a player with the first track selected.
// It returns an error if src or settings is invalid.
func NewPlayer(src Source, settings Settings) (Player, error) {
	p := Player{
		Settings: settings,
		Source:   src,
	}
	err := p.Validate()
	if err != nil {
		return Player{}, err
	}
	return p, nil
}

// Validate reports an error if the player's settings, source, or selection
// is invalid.
func (p Player) Validate() error {
	err := p.Settings.Validate()
	if err != nil {
		return err
	}
	err = p.Source.Validate()
	if err != nil {
		return err
	}
	if p.Index < 0 || p.Index >= p.Source.Len() {
		return errs.Newf("audio", "Player.Validate", "track index %d out of range for %d tracks", p.Index, p.Source.Len())
	}
	return nil
}

// Completed reports whether the sequence has finished without repeating.
// Restart clears it immediately; selecting a track clears it on the next sync.
func (p Player) Completed() bool { return p.completed }

// Current returns the selected audio ID, whether or not it has been synced.
// It returns an empty ID for a player with no tracks or an out-of-range
// selection instead of panicking.
func (p Player) Current() asset.ID {
	if p.Index < 0 || p.Index >= len(p.Source.tracks) {
		return ""
	}
	return p.Source.At(p.Index)
}

// Restart selects the first track, clears completion and the player's pause,
// and requests a restart on the next audio system update. A mixer-wide pause
// can still hold playback.
func (p *Player) Restart() {
	p.completed = false
	p.Paused = false
	p.Index = 0
	p.restartPending = true
}

// Next selects the next track, wrapping to the first. Changing the selection
// restarts the track on the next sync. It does nothing for a player with no
// tracks.
func (p *Player) Next() {
	if len(p.Source.tracks) == 0 {
		return
	}
	p.Index = (p.Index + 1) % len(p.Source.tracks)
}

// Prev selects the previous track, wrapping to the last. Changing the
// selection restarts the track on the next sync. It does nothing for a player
// with no tracks.
func (p *Player) Prev() {
	if len(p.Source.tracks) == 0 {
		return
	}
	p.Index = (p.Index - 1 + len(p.Source.tracks)) % len(p.Source.tracks)
}

// SetSource replaces the source and selects its first track. Playback
// continues from its current position when the new source starts with the
// track the audio system last synced; otherwise the play restarts from the
// beginning. A completed play always restarts. It returns an error without
// changing the player if src is invalid.
func (p *Player) SetSource(src Source) error {
	err := src.Validate()
	if err != nil {
		return err
	}
	if p.completed && p.syncedAudio == src.At(0) {
		p.restartPending = true
	}
	p.Source = src
	p.Index = 0
	return nil
}

type oneshot struct{}

// OneShot creates a temporary entity for a non-looping play. The audio system
// destroys the entity when the sequence finishes. It returns an error if the
// source or settings is invalid or settings requests looping or spatial
// playback. Use [OneShotAt] for spatial playback.
func OneShot(world *core.World, src Source, s Settings) (core.Entity, error) {
	if s.Spatial {
		return core.Entity{}, errs.Newf("audio", "OneShot", "spatial one-shot requires OneShotAt")
	}
	return oneShot(world, src, s, geom.Vector2{})
}

// OneShotAt creates a temporary entity at pos. Set [Settings.Spatial] to enable
// listener-relative playback. It returns an error if the source or settings is
// invalid or settings requests looping.
func OneShotAt(world *core.World, src Source, s Settings, pos geom.Vector2) (core.Entity, error) {
	return oneShot(world, src, s, pos)
}

func oneShot(world *core.World, src Source, s Settings, pos geom.Vector2) (core.Entity, error) {
	if s.Loop == LoopTrack || s.Loop == LoopAll {
		return core.Entity{}, errs.Newf("audio", "oneShot", "one-shot must not loop")
	}
	player, err := NewPlayer(src, s)
	if err != nil {
		return core.Entity{}, err
	}
	if err := core.ValidateComponents(player, core.Transform{Position: pos}, oneshot{}); err != nil {
		return core.Entity{}, err
	}
	return world.NewEntity(player, core.Transform{Position: pos}, oneshot{}), nil
}
