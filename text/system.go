package text

import (
	"log/slog"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

// LayoutSystemRef names the text layout system in Frame.Present.
const LayoutSystemRef = "engine.text-layout"

type layoutSystem struct {
	query      *core.Query2[Text, ComputedText]
	orphan     *core.Query1[ComputedText]
	uncomputed *core.Query1[Text]
}

// NewLayoutSystem returns a system that maintains [ComputedText] for entities
// with [Text] and removes it when Text is removed. Valid text with empty
// content has empty bounds and no lines.
//
// The game registers the system in Frame.Present under [LayoutSystemRef].
// Order presentation systems that edit text before it and systems that consume
// the layout after it. Additions and removals take effect when the system's
// commands are flushed.
//
// The world must have an *[asset.Loader] resource; Run panics if it is absent.
// Invalid text and font-loading failures are logged, leaving no usable layout
// for the affected entity. Other entities are processed and failed layouts
// are retried on the next pass.
func NewLayoutSystem() core.System {
	return &layoutSystem{}
}

func (s *layoutSystem) Init(w *core.World) {
	s.query = core.NewQuery2[Text, ComputedText](w)
	s.orphan = core.NewQuery1[ComputedText](w).Exclude[Text]()
	s.uncomputed = core.NewQuery1[Text](w).Exclude[ComputedText]()
}

func (s *layoutSystem) Run(ctx *core.Context) {
	world := ctx.World
	loader := core.Must(world.Resource[*asset.Loader]())
	epoch := loader.Epoch()

	for entity, row := range s.query.Execute() {
		computed, changed, err := reconcileText(entity, *row.A, row.B, loader, epoch)
		switch {
		case err != nil:
			*row.B = ComputedText{}
			slog.Warn("text: invalid text; cleared computed layout", "entity", entity.ID(), "error", err)
		case changed:
			*row.B = computed
		}
	}
	for entity, row := range s.uncomputed.Execute() {
		computed, _, err := reconcileText(entity, *row.A, nil, loader, epoch)
		if err != nil {
			slog.Warn("text: invalid text; layout skipped", "entity", entity.ID(), "error", err)
			continue
		}
		if !computed.valid {
			continue
		}
		if loader.Epoch() != epoch && computed.inputs.Font != "" {
			continue
		}
		ctx.Commands.Add(entity, computed)
	}
	for entity := range s.orphan.Execute() {
		ctx.Commands.Remove[ComputedText](entity)
	}

	if loader.Epoch() != epoch {
		slog.Warn("text: font loader invalidated during layout; retrying next pass")
		for _, row := range s.query.Execute() {
			if row.A.Content != "" {
				*row.B = ComputedText{}
			}
		}
	}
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
