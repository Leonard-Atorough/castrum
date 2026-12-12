package visual

import (
	"encoding/json"
	"testing"
)

func TestStyleValidateRejectsUnknownModes(t *testing.T) {
	tests := map[string]Style{
		"blend":  {Blend: Blend(99)},
		"filter": {Filter: Filter(99)},
	}
	for name, style := range tests {
		if err := style.Validate(); err == nil {
			t.Errorf("%s mode accepted", name)
		}
	}
}

func TestBlendJSONRoundTrip(t *testing.T) {
	for _, blend := range []Blend{BlendNormal, BlendAdditive, BlendScreen} {
		data, err := json.Marshal(blend)
		if err != nil {
			t.Fatalf("marshal %v: %v", blend, err)
		}
		var got Blend
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", data, err)
		}
		if got != blend {
			t.Errorf("round trip = %v, want %v", got, blend)
		}
	}
}
