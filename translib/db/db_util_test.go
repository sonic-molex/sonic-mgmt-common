package db

import "testing"

func TestGetMDBNameFromEntity_missIsHost(t *testing.T) {
	savedNumAsic := NumAsic
	savedMap := multiDbsConfigMap
	t.Cleanup(func() {
		NumAsic = savedNumAsic
		multiDbsConfigMap = savedMap
	})

	NumAsic = 4
	multiDbsConfigMap = map[string]map[string]interface{}{
		"asic0": {},
		"asic1": {},
		"asic2": {},
		"host":  {},
	}

	// Without JSON, built-in name forms and numerics all become host.
	for _, entity := range []interface{}{
		"AMPLIFIER-1-1-1",
		"ATTENUATOR-1-2-1",
		"APS-1-2-1",
		"SLOT-2",
		"OA0-0",
		uint16(250),
		uint32(350),
	} {
		if got := GetMDBNameFromEntity(entity); got != "host" {
			t.Errorf("%v: got %q want host", entity, got)
		}
	}
}
