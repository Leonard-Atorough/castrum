package ebitrun

import (
	"bytes"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

// FontProvider caches Ebitengine drawing faces for loaded fonts. The engine
// measures text separately using [asset.FontData.Measure].
//
// Loader cache invalidation clears cached faces and sources on the next lookup.
// Faces returned before invalidation remain usable. [New] provides the provider
// as a resource.
type FontProvider struct {
	world *core.World
	// mu protects the epoch and both caches.
	mu      sync.Mutex
	epoch   uint64
	sources map[asset.ID]*text.GoTextFaceSource
	faces   map[faceKey]*text.GoTextFace
}

type faceKey struct {
	font asset.ID
	size float64
}

func newFontProvider(world *core.World) *FontProvider {
	return &FontProvider{
		world:   world,
		sources: make(map[asset.ID]*text.GoTextFaceSource),
		faces:   make(map[faceKey]*text.GoTextFace),
	}
}

// Face returns the cached drawing face for font at size, creating it from the
// loaded font asset as needed. Errors identify the font.
func (p *FontProvider) Face(font asset.ID, size float64) (*text.GoTextFace, error) {
	key := faceKey{font: font, size: size}
	loader, err := resolveLoader(p.world)
	if err != nil {
		return nil, err
	}
	for {
		p.mu.Lock()
		epoch := p.syncEpochLocked(loader)
		face, ok := p.faces[key]
		source := p.sources[font]
		p.mu.Unlock()
		if ok {
			return face, nil
		}

		if source == nil {
			data, err := loader.Load[asset.FontData](string(font))
			if err != nil {
				if loader.Epoch() != epoch {
					continue
				}
				return nil, errs.Wrapf("ebitrun", "FontProvider.Face", err, "font %q", font)
			}
			source, err = text.NewGoTextFaceSource(bytes.NewReader(data.Raw))
			if err != nil {
				if loader.Epoch() != epoch {
					continue
				}
				return nil, errs.Wrapf("ebitrun", "FontProvider.Face", err, "font %q", font)
			}
		}

		p.mu.Lock()
		if p.syncEpochLocked(loader) != epoch {
			p.mu.Unlock()
			continue
		}
		if existing, ok := p.faces[key]; ok {
			p.mu.Unlock()
			return existing, nil
		}
		if existing, ok := p.sources[font]; ok {
			source = existing
		} else {
			p.sources[font] = source
		}
		face = &text.GoTextFace{Source: source, Size: size}
		p.faces[key] = face
		p.mu.Unlock()
		return face, nil
	}
}

// syncEpochLocked requires p.mu to be held.
func (p *FontProvider) syncEpochLocked(loader *asset.Loader) uint64 {
	epoch := loader.Epoch()
	if epoch != p.epoch {
		clear(p.sources)
		clear(p.faces)
		p.epoch = epoch
	}
	return epoch
}
