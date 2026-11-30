// Package audioassets embeds the music loops and stings shared by the audio
// examples. Asset attribution is recorded in CREDITS.md at the repository
// root.
package audioassets

import "embed"

// Files contains the music loops and stings.
//
//go:embed *.ogg
var Files embed.FS

// Stage1 is the seamless explore loop.
const Stage1 = "stage-1.ogg"

// Stage2 is the seamless second-stage loop.
const Stage2 = "stage-2.ogg"

// BossFight is the seamless combat loop.
const BossFight = "boss-fight.ogg"

// StageSelect is the seamless menu loop.
const StageSelect = "stage-select.ogg"

// Hit00, Hit01, and Hit02 are short stings for fire-and-forget plays.
const (
	Hit00 = "jingle-hit-00.ogg"
	Hit01 = "jingle-hit-01.ogg"
	Hit02 = "jingle-hit-02.ogg"
)
