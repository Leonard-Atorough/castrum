package ebitrun

import (
	"bytes"
	"errors"
	"io"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	ebitaudio "github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

// audioStream is a decoded, seekable audio stream at the audio
// context's sample rate: what the streaming path feeds players from.
type audioStream interface {
	io.ReadSeeker
	// Length returns the decoded length in bytes.
	Length() int64
}

// audioProvider is the runner's [audio.Controller]: it owns the
// ebiten players and applies the reconciler's resolved
// [audio.Playback] state to them, one session per synced entity.
type audioProvider struct {
	audioCtx *ebitaudio.Context
	world    *core.World
	players  map[core.EntityID]*audioSession
	touched  map[core.EntityID]struct{}
}

// audioSession retains finished metadata after releasing playback resources
// so reconciliation cannot implicitly replay a completed source.
type audioSession struct {
	player  *ebitaudio.Player
	balance balanceStream
	// source is the open fs file behind a streaming play, if any;
	// eager plays share loader-cached bytes and have none.
	source   io.Closer
	loop     audio.LoopMode
	load     audio.LoadMode
	held     bool
	finished bool
}

func (s *audioSession) release() error {
	s.finished = true
	if s.player != nil {
		s.player.PauseAndStopReading()
		s.player = nil
	}
	s.balance = nil
	if s.source == nil {
		return nil
	}
	source := s.source
	s.source = nil
	return source.Close()
}

func newAudioProvider(audioCtx *ebitaudio.Context, world *core.World, codecs *asset.Codecs) (*audioProvider, error) {
	if err := registerAudioCodecs(codecs, audioCtx.SampleRate()); err != nil {
		return nil, err
	}
	return &audioProvider{
		audioCtx: audioCtx,
		world:    world,
		players:  make(map[core.EntityID]*audioSession),
		touched:  make(map[core.EntityID]struct{}),
	}, nil
}

// streamDecoders is the format-to-decoder table: one table, two
// consumers — the eager codecs registered into the asset loader, and
// the streaming path's per-player decode.
var streamDecoders = map[asset.Format]func(int, io.Reader) (audioStream, error){
	asset.FormatMP3: func(rate int, r io.Reader) (audioStream, error) {
		return mp3.DecodeWithSampleRate(rate, r)
	},
	asset.FormatWAV: func(rate int, r io.Reader) (audioStream, error) {
		return wav.DecodeWithSampleRate(rate, r)
	},
	asset.FormatOGG: func(rate int, r io.Reader) (audioStream, error) {
		return vorbis.DecodeWithSampleRate(rate, r)
	},
}

// registerAudioCodecs installs the runner's audio decoders on the game's
// shared codecs. A format that already has a decoder keeps it, so a
// user-set decoder is never replaced.
func registerAudioCodecs(codecs *asset.Codecs, sampleRate int) error {
	for format, decode := range streamDecoders {
		if codecs.HasDecoder[asset.AudioData](format) {
			continue
		}
		err := codecs.SetDecoder(format, func(r io.Reader) (asset.AudioData, error) {
			stream, err := decode(sampleRate, r)
			if err != nil {
				return asset.AudioData{}, err
			}
			return drain(stream, sampleRate)
		})
		if err != nil {
			return errs.Wrapf("ebitrun", "registerAudioCodecs", err, "audio: register codec %s", format)
		}
	}
	return nil
}

// drain reads a decoded stream into the cached AudioData value. The
// sample rate is the bound context rate by DecodeWithSampleRate's
// contract; the length is the stream's own report.
func drain(s audioStream, sampleRate int) (asset.AudioData, error) {
	pcm, err := io.ReadAll(s)
	if err != nil {
		return asset.AudioData{}, errs.Wrapf("ebitrun", "drain", err, "read decoded audio")
	}
	return asset.AudioData{PCM: pcm, SampleRate: sampleRate, Length: s.Length()}, nil
}

// Sync makes the playback of entityID match want, per the
// [audio.Controller] contract. This runner bakes the loop and load
// modes into the player at creation, so changing either in want
// recreates the playback from the beginning. Volume and balance apply to
// live sessions on every sync, including while held, without restarting.
// Finished sessions release playback resources but remain recorded until
// rebuilt or swept.
//
// Note: variable-speed playback is not supported; a rate other
// than 1 is an error. Errors name the audio source.
func (a *audioProvider) Sync(entityID core.EntityID, source asset.ID, want audio.Playback) (live bool, err error) {
	if want.Rate != 1 {
		return false, errs.Newf("ebitrun", "audioProvider.Sync", "audio: source %q: playback rate %v is not supported by this runner", source, want.Rate)
	}
	s, exists := a.players[entityID]

	if !exists && !want.Playing && !want.Restart {
		return false, nil
	}
	a.touched[entityID] = struct{}{}

	if exists && (want.Restart || want.Loop != s.loop || want.Load != s.load) {
		if err := s.release(); err != nil {
			return false, errs.Wrapf("ebitrun", "audioProvider.Sync", err, "audio: release source %q", source)
		}
		delete(a.players, entityID)
		exists = false
	}

	if !exists {
		s, err = a.createPlayer(source, want)
		if err != nil {
			return false, err
		}
		a.players[entityID] = s
		if want.Playing {
			s.player.Play()
		} else {
			s.held = true
		}
		return true, nil
	}

	if s.finished {
		return false, nil
	}

	if err := s.balance.setBalance(want.Balance); err != nil {
		return false, errs.Wrapf("ebitrun", "audioProvider.Sync", err, "audio: source %q", source)
	}

	if !want.Playing {
		if !s.held {
			s.player.Pause()
			s.held = true
		}
		s.player.SetVolume(want.Volume)
		return true, nil
	}

	if s.held {
		s.player.Play()
		s.held = false
	}

	if !s.player.IsPlaying() {
		if err := s.release(); err != nil {
			return false, errs.Wrapf("ebitrun", "audioProvider.Sync", err, "audio: complete source %q", source)
		}
		return false, nil
	}

	s.player.SetVolume(want.Volume)
	return true, nil
}

// Sweep releases the sessions of entities not synced since the
// previous sweep, per the [audio.Controller] contract: it stops the
// player and closes a streaming play's open file.
//
// Note: Sweep stops at the first error; sessions not yet examined
// are released by the next sweep.
func (a *audioProvider) Sweep() error {
	for id, s := range a.players {
		if _, ok := a.touched[id]; ok {
			continue
		}
		if err := s.release(); err != nil {
			return errs.Wrapf("ebitrun", "audioProvider.Sweep", err, "audio: sweep: release entity %d", id)
		}
		delete(a.players, id)
	}
	clear(a.touched)
	return nil
}

func (a *audioProvider) createPlayer(source asset.ID, want audio.Playback) (_ *audioSession, err error) {
	session := &audioSession{
		loop: want.Loop,
		load: want.Load,
	}
	defer func() {
		if err != nil && session.source != nil {
			if closeErr := session.source.Close(); closeErr != nil {
				err = errors.Join(err, errs.Wrapf("ebitrun", "audioProvider.createPlayer", closeErr, "audio: close source %q", source))
			}
		}
	}()

	var reader io.ReadSeeker
	var length int64
	loader, err := resolveLoader(a.world)
	if err != nil {
		return nil, err
	}
	switch want.Load {
	case audio.LoadEager:
		data, err := loader.Load[asset.AudioData](string(source))
		if err != nil {
			return nil, errs.Wrapf("ebitrun", "audioProvider.createPlayer", err, "audio: load eager audio")
		}
		reader = bytes.NewReader(data.PCM)
		length = int64(len(data.PCM))
	case audio.LoadStream:
		file, format, err := loader.Open(string(source))
		if err != nil {
			return nil, errs.Wrapf("ebitrun", "audioProvider.createPlayer", err, "audio: open stream source")
		}
		session.source = file
		decode, ok := streamDecoders[format]
		if !ok {
			return nil, errs.Newf("ebitrun", "audioProvider.createPlayer", "audio: no stream decoder for format %q", format)
		}
		if _, ok := file.(io.Seeker); !ok {
			return nil, errs.Newf("ebitrun", "audioProvider.createPlayer", "audio: stream source %q is not seekable", source)
		}
		decoded, err := decode(a.audioCtx.SampleRate(), file)
		if err != nil {
			return nil, errs.Wrapf("ebitrun", "audioProvider.createPlayer", err, "audio: decode stream")
		}
		reader = decoded
		length = decoded.Length()
	default:
		return nil, errs.Newf("ebitrun", "audioProvider.createPlayer", "audio: invalid load mode %d for source %q", want.Load, source)
	}
	if want.Loop == audio.LoopTrack {
		reader = ebitaudio.NewInfiniteLoop(reader, length)
	}
	session.balance, err = newBalanceReader(reader, want.Balance)
	if err != nil {
		return nil, errs.Wrapf("ebitrun", "audioProvider.createPlayer", err, "audio: source %q", source)
	}
	session.player, err = a.audioCtx.NewPlayer(session.balance)
	if err != nil {
		return nil, errs.Wrapf("ebitrun", "audioProvider.createPlayer", err, "audio: create player for source %q", source)
	}
	session.player.SetVolume(want.Volume)
	return session, nil
}
