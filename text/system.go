package text

import (
	"errors"
	"log/slog"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

const LayoutSystemName = "engine.text-layout"

// LayoutSystem maintains [ComputedText] for entities with [Text] and
// removes it when Text is removed. It requires an *[asset.Loader] resource.
// Valid text with no content has empty bounds and no lines.
// The engine registers it in Frame.Present under "engine.text-layout".
// Order presentation systems that change text before it for same-frame layout.
//
// If loading a font fails, the system logs a warning, leaves the entity
// without usable layout, and retries on the next pass. Invalid text instead
// contributes to the returned error; other entities are still processed.
func LayoutSystem(ctx *core.Context) error {
	world := ctx.World
	loader, err := world.Resource[*asset.Loader]()
	if err != nil {
		return errs.Wrapf("text", "TextLayoutSystem", err, "layout: resolve asset loader")
	}
	epoch := loader.Epoch()

	type update struct {
		entity   core.Entity
		computed ComputedText
	}
	var updates []update
	var errList []error
	for entity, row := range core.NewQuery2[Text, ComputedText](world).Execute() {
		computed, changed, err := reconcileText(entity, *row.A, row.B, loader, epoch)
		if err != nil {
			*row.B = ComputedText{}
			errList = append(errList, err)
		} else if changed {
			*row.B = computed
		}
	}
	for entity, row := range core.NewQuery1[Text](world).Exclude[ComputedText]().Execute() {
		computed, _, err := reconcileText(entity, *row.A, nil, loader, epoch)
		if err != nil {
			errList = append(errList, err)
		} else if computed.valid {
			updates = append(updates, update{entity: entity, computed: computed})
		}
	}

	var orphans []core.Entity
	for entity := range core.NewQuery1[ComputedText](world).Exclude[Text]().Execute() {
		orphans = append(orphans, entity)
	}

	invalidated := loader.Epoch() != epoch
	if invalidated {
		slog.Warn("text: font loader invalidated during layout; retrying next pass")
		for _, row := range core.NewQuery2[Text, ComputedText](world).Execute() {
			if row.A.Content != "" {
				*row.B = ComputedText{}
			}
		}
	}
	for _, item := range updates {
		if invalidated && item.computed.inputs.Font != "" {
			continue
		}
		if err := core.TryVoid(func() { item.entity.AddComponent(world, item.computed) }); err != nil {
			errList = append(errList, errs.Wrapf("text", "TextLayoutSystem", err, "layout: entity %d: store computed text", item.entity.ID()))
		}
	}
	for _, entity := range orphans {
		if err := core.TryVoid(func() { entity.RemoveComponent[ComputedText](world) }); err != nil {
			errList = append(errList, errs.Wrapf("text", "TextLayoutSystem", err, "layout: entity %d: remove computed text", entity.ID()))
		}
	}
	return errors.Join(errList...)
}

func reconcileText(entity core.Entity, src Text, previous *ComputedText, loader *asset.Loader, epoch uint64) (ComputedText, bool, error) {
	if err := src.Validate(); err != nil {
		return ComputedText{}, false, errs.Wrapf("text", "reconcileText", err, "layout: entity %d", entity.ID())
	}

	inputs := layoutInputs{}
	active := src.Content != ""
	if active {
		inputs = layoutInputs{
			Content: src.Content, Font: src.ResolvedFont(), Size: src.Size,
			Layout: src.TextLayout, FontEpoch: epoch,
		}
		if inputs.Layout.Wrap == WrapNone {
			inputs.Layout.MaxWidth = 0
		}
	}
	if previous != nil && previous.valid && previous.inputs == inputs &&
		(!active || loader.CachePolicy() != asset.CacheBypass) {
		return ComputedText{}, false, nil
	}

	var computed ComputedText
	if active {
		font, err := loader.Load[asset.FontData](string(inputs.Font))
		if err != nil {
			slog.Warn("text: failed to load font", "entity", entity.ID(), "font", inputs.Font, "error", err)
			return ComputedText{}, true, nil
		}
		computed, err = ComputeText(&font, src)
		if err != nil {
			return ComputedText{}, false, errs.Wrapf("text", "reconcileText", err, "layout: entity %d: compute text", entity.ID())
		}
	}
	computed.inputs = inputs
	computed.valid = true
	return computed, true, nil
}
