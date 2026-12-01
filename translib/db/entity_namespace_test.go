package db

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Azure/sonic-mgmt-common/internal/mdb"
)

func withEntityNamespaceFile(t *testing.T, contents string, writeEmpty bool) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "entity_namespace.json")
	switch {
	case writeEmpty:
		if err := os.WriteFile(path, []byte{}, 0644); err != nil {
			t.Fatalf("write empty config: %v", err)
		}
	case contents != "":
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatalf("write config: %v", err)
		}
	default:
		path = filepath.Join(dir, "missing_entity_namespace.json")
	}
	prev := getEntityNamespaceConfig()
	loadEntityNamespaceConfig(path)
	t.Cleanup(func() {
		setEntityNamespaceConfig(prev)
	})
}

func withMultiAsicNamespaces(t *testing.T) {
	t.Helper()
	savedNumAsic := NumAsic
	savedMap := multiDbsConfigMap
	savedSep := GlobalKeySeperator
	t.Cleanup(func() {
		NumAsic = savedNumAsic
		multiDbsConfigMap = savedMap
		GlobalKeySeperator = savedSep
	})
	NumAsic = 4
	GlobalKeySeperator = mdb.DefaultKeySeparator
	multiDbsConfigMap = map[string]map[string]interface{}{
		"asic0": {},
		"asic1": {},
		"asic2": {},
		"asic3": {},
		"host":  {},
	}
}

func TestEntityNamespace_missIsHost(t *testing.T) {
	withMultiAsicNamespaces(t)

	type row struct {
		name     string
		contents string
		empty    bool
		entity   string
	}
	cases := []row{
		{name: "no_file", entity: "AMPLIFIER-1-1-1"},
		{name: "no_file_attenuator", entity: "ATTENUATOR-1-2-1"},
		{name: "malformed", contents: `{"names": "not-an-object"}`, entity: "AMPLIFIER-1-1-1"},
		{name: "empty_file", empty: true, entity: "AMPLIFIER-1-1-1"},
		{name: "empty_object_no_match", contents: `{}`, entity: "AMPLIFIER-1-1-1"},
		{name: "no_matching_name_or_rule", contents: `{"names":{"OTHER":"asic0"},"rules":[{"match":"^ZZ(\\d+)","slot_group":1,"slot_offset":0}]}`, entity: "AMPLIFIER-1-1-1"},
		{name: "unknown_namespace_exact", contents: `{"names":{"AMPLIFIER-1-1-1":"asic99"}}`, entity: "AMPLIFIER-1-1-1"},
		{name: "unknown_namespace_rule", contents: `{"rules":[{"match":"^AMPLIFIER-\\d+-(\\d+)-","namespace":"not-a-db"}]}`, entity: "AMPLIFIER-1-1-1"},
		{name: "slot_group_non_numeric", contents: `{"rules":[{"match":"^AMPLIFIER-(\\D+)-","slot_group":1,"slot_offset":0}]}`, entity: "AMPLIFIER-x-1"},
		{name: "slot_group_out_of_range", contents: `{"rules":[{"match":"^AMPLIFIER-\\d+-(\\d+)-","slot_group":1,"slot_offset":0}]}`, entity: "AMPLIFIER-1-99-1"},
		{name: "compact_without_rule", entity: "OA0-0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withEntityNamespaceFile(t, tc.contents, tc.empty)
			if got := GetMDBNameFromEntity(tc.entity); got != mdb.HostNamespace {
				t.Fatalf("GetMDBNameFromEntity(%q)=%q want host", tc.entity, got)
			}
		})
	}
}

func TestEntityNamespace_loadsOncePerConfig(t *testing.T) {
	withMultiAsicNamespaces(t)
	withEntityNamespaceFile(t, `{
  "names": { "AMPLIFIER-1-1-1": "asic0" },
  "rules": [
    {"match": "^AMPLIFIER-\\d+-(\\d+)-", "slot_group": 1, "slot_offset": 0}
  ]
}`, false)

	before := entityNamespaceLoads()
	for i := 0; i < 100; i++ {
		if got := GetMDBNameFromEntity("AMPLIFIER-1-1-1"); got != "asic0" {
			t.Fatalf("call %d: got %q want asic0", i, got)
		}
		if got := GetMDBNameFromEntity("ATTENUATOR-1-2-1"); got != "host" {
			t.Fatalf("call %d unmatched: got %q want host", i, got)
		}
	}
	after := entityNamespaceLoads()
	if after != before {
		t.Fatalf("entity namespace loads increased from %d to %d during GetMDBNameFromEntity; file must not be re-read per call", before, after)
	}
}

func TestEntityNamespace_exactName(t *testing.T) {
	withMultiAsicNamespaces(t)
	withEntityNamespaceFile(t, `{
  "names": {
    "AMPLIFIER-1-1-1": "asic0",
    "ATTENUATOR-1-2-1": "asic1"
  }
}`, false)

	if got := GetMDBNameFromEntity("AMPLIFIER-1-1-1"); got != "asic0" {
		t.Fatalf("exact AMPLIFIER-1-1-1: got %q want asic0", got)
	}
	if got := GetMDBNameFromEntity("ATTENUATOR-1-2-1"); got != "asic1" {
		t.Fatalf("exact ATTENUATOR-1-2-1: got %q want asic1", got)
	}
}

func TestEntityNamespace_regexSlotRule(t *testing.T) {
	withMultiAsicNamespaces(t)
	withEntityNamespaceFile(t, `{
  "rules": [
    {"match": "^AMPLIFIER-\\d+-(\\d+)-", "slot_group": 1, "slot_offset": 0},
    {"match": "^ATTENUATOR-\\d+-(\\d+)-", "slot_group": 1, "slot_offset": 0},
    {"match": "^OSC-\\d+-(\\d+)-", "namespace": "asic0"}
  ]
}`, false)

	// AMPLIFIER-1-1-1 → capture slot 1 → asic0
	if got := GetMDBNameFromEntity("AMPLIFIER-1-1-1"); got != "asic0" {
		t.Fatalf("regex slot AMPLIFIER-1-1-1: got %q want asic0", got)
	}
	if got := GetMDBNameFromEntity("ATTENUATOR-1-2-1"); got != "asic1" {
		t.Fatalf("regex slot ATTENUATOR-1-2-1: got %q want asic1", got)
	}
	if got := GetMDBNameFromEntity("OSC-1-2-1"); got != "asic0" {
		t.Fatalf("regex namespace: got %q want asic0", got)
	}
	// Unmatched name → host (no built-in 3-part parser).
	if got := GetMDBNameFromEntity("APS-1-2-1"); got != "host" {
		t.Fatalf("unmatched APS-1-2-1: got %q want host", got)
	}
}

func TestEntityNamespace_compactOptionalRule(t *testing.T) {
	withMultiAsicNamespaces(t)
	withEntityNamespaceFile(t, `{
  "rules": [
    {"match": "^AMPLIFIER-\\d+-(\\d+)-", "slot_group": 1, "slot_offset": 0},
    {"match": "^ATTENUATOR-\\d+-(\\d+)-", "slot_group": 1, "slot_offset": 0},
    {"match": "^[A-Z]+(\\d+)-", "slot_group": 1, "slot_offset": 1}
  ]
}`, false)

	cases := map[string]string{
		"AMPLIFIER-1-1-1":  "asic0",
		"ATTENUATOR-1-2-1": "asic1",
		"OA0-0":            "asic0",
		"OA1-0":            "asic1",
		"VOA0-1":           "asic0",
	}
	for name, want := range cases {
		if got := GetMDBNameFromEntity(name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}
