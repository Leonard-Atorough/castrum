package ebitrun

import (
	"image"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

// TextureProvider converts decoded textures to Ebitengine images and caches
// images and subimages.
//
// Loader cache invalidation clears cached images on the next lookup. Images
// returned before invalidation remain usable. [New] provides the provider as
// a resource.
type TextureProvider struct {
	world  *core.World
	mu     sync.Mutex
	epoch  uint64
	images map[asset.ID]*ebiten.Image // one GPU image per texture path
	subs   map[subKey]*ebiten.Image   // one subimage per texture path and rect
}

type subKey struct {
	texturePath asset.ID
	rect        image.Rectangle
}

func newTextureProvider(world *core.World) *TextureProvider {
	return &TextureProvider{
		world:  world,
		images: make(map[asset.ID]*ebiten.Image),
		subs:   make(map[subKey]*ebiten.Image),
	}
}

// Texture returns the whole GPU image for a texture path, converting it
// from the loader's decoded cache on first use. Errors name the path.
func (p *TextureProvider) Texture(path asset.ID) (*ebiten.Image, error) {
	img, _, err := p.texture(path)
	return img, err
}

// SubImageRect returns the GPU subimage of texturePath at rect, in
// pixel coordinates. The rect must be non-empty and lie within the
// texture; all rectangles are validated here. Errors name the texture path
// and the rect.
func (p *TextureProvider) SubImageRect(texturePath asset.ID, rect image.Rectangle) (*ebiten.Image, error) {
	for {
		texture, epoch, err := p.texture(texturePath)
		if err != nil {
			return nil, err
		}
		loader, err := resolveLoader(p.world)
		if err != nil {
			return nil, err
		}
		p.mu.Lock()
		if p.syncEpochLocked(loader) != epoch {
			p.mu.Unlock()
			continue
		}
		bounds := texture.Bounds()
		if rect.Empty() {
			p.mu.Unlock()
			return nil, errs.Newf("ebitrun", "TextureProvider.SubImageRect", "texture %q: rect %v is empty; use Texture for the whole image", texturePath, rect)
		}
		if !rect.In(bounds) {
			p.mu.Unlock()
			return nil, errs.Newf("ebitrun", "TextureProvider.SubImageRect", "texture %q: rect %v falls outside texture bounds %v", texturePath, rect, bounds)
		}
		key := subKey{texturePath: texturePath, rect: rect}
		sub, ok := p.subs[key]
		if !ok {
			sub = texture.SubImage(rect).(*ebiten.Image)
			p.subs[key] = sub
		}
		p.mu.Unlock()
		return sub, nil
	}
}

// SubImage resolves a sheet region to its GPU subimage. The sheet
// texture is converted on first use and shared by all its regions;
// errors name the document, missing region, or texture path.
func (p *TextureProvider) SubImage(source asset.SheetRef, regionName string) (*ebiten.Image, error) {
	loader, err := resolveLoader(p.world)
	if err != nil {
		return nil, err
	}
	sheet, err := source.Resolve(loader)
	if err != nil {
		return nil, err
	}
	region, err := sheet.Region(regionName)
	if err != nil {
		return nil, err
	}
	sub, err := p.SubImageRect(sheet.Texture, region)
	if err != nil {
		return nil, errs.Wrapf("ebitrun", "TextureProvider.SubImage", err, "sheet region %q", regionName)
	}
	return sub, nil
}

func (p *TextureProvider) texture(path asset.ID) (*ebiten.Image, uint64, error) {
	loader, err := resolveLoader(p.world)
	if err != nil {
		return nil, 0, err
	}
	for {
		p.mu.Lock()
		epoch := p.syncEpochLocked(loader)
		img, ok := p.images[path]
		p.mu.Unlock()
		if ok {
			return img, epoch, nil
		}

		data, err := loader.Load[asset.TextureData](string(path))
		if err != nil {
			if loader.Epoch() != epoch {
				continue
			}
			return nil, epoch, err
		}
		img = ebiten.NewImageFromImage(data.Image)

		p.mu.Lock()
		if p.syncEpochLocked(loader) != epoch {
			p.mu.Unlock()
			img.Dispose()
			continue
		}
		if existing, ok := p.images[path]; ok {
			p.mu.Unlock()
			img.Dispose()
			return existing, epoch, nil
		}
		p.images[path] = img
		p.mu.Unlock()
		return img, epoch, nil
	}
}

// syncEpochLocked requires p.mu to be held.
func (p *TextureProvider) syncEpochLocked(loader *asset.Loader) uint64 {
	epoch := loader.Epoch()
	if epoch != p.epoch {
		clear(p.images)
		clear(p.subs)
		p.epoch = epoch
	}
	return epoch
}
