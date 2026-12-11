package text

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
)

// TextLayoutSystem maintains [ComputedText] for entities with [Text] and
// removes it when Text is removed. It requires an *[asset.Loader] resource.
// Valid text with no content has empty bounds and no lines.
// The engine registers it in Frame.Present under "engine.text-layout".
// Order presentation systems that change text before it for same-frame layout.
//
// If loading a font fails, the system logs a warning, leaves the entity
// without usable layout, and retries on the next pass. Invalid text instead
// contributes to the returned error; other entities are still processed.
func TextLayoutSystem(ctx *core.Context) error {
	world := ctx.World
	loader, err := world.Resource[*asset.Loader]()
	if err != nil {
		return fmt.Errorf("castrum: text: TextLayoutSystem: layout: resolve asset loader: %w", err)
	}
	epoch := loader.Epoch()

	type update struct {
		entity   core.Entity
		computed ComputedText
	}
	var updates []update
	var errs []error
	for entity, row := range core.NewQuery2[Text, ComputedText](world).Execute() {
		computed, changed, err := reconcileText(entity, *row.A, row.B, loader, epoch)
		if err != nil {
			*row.B = ComputedText{}
			errs = append(errs, err)
		} else if changed {
			*row.B = computed
		}
	}
	for entity, row := range core.NewQuery1[Text](world).Exclude[ComputedText]().Execute() {
		computed, _, err := reconcileText(entity, *row.A, nil, loader, epoch)
		if err != nil {
			errs = append(errs, err)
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
		if err := item.entity.AddComponent(world, item.computed); err != nil {
			errs = append(errs, fmt.Errorf("castrum: text: TextLayoutSystem: layout: entity %d: store computed text: %w", item.entity.ID(), err))
		}
	}
	for _, entity := range orphans {
		if err := entity.RemoveComponent[ComputedText](world); err != nil {
			errs = append(errs, fmt.Errorf("castrum: text: TextLayoutSystem: layout: entity %d: remove computed text: %w", entity.ID(), err))
		}
	}
	return errors.Join(errs...)
}

func reconcileText(entity core.Entity, src Text, previous *ComputedText, loader *asset.Loader, epoch uint64) (ComputedText, bool, error) {
	if err := src.Validate(); err != nil {
		return ComputedText{}, false, fmt.Errorf("castrum: text: reconcileText: layout: entity %d: %w", entity.ID(), err)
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
			return ComputedText{}, false, fmt.Errorf("castrum: text: reconcileText: layout: entity %d: compute text: %w", entity.ID(), err)
		}
	}
	computed.inputs = inputs
	computed.valid = true
	return computed, true, nil
}
