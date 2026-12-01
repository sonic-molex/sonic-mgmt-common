package db

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"sync"

	"github.com/Azure/sonic-mgmt-common/internal/mdb"
	log "github.com/golang/glog"
)

const (
	defaultEntityNamespacePath = "/usr/share/sonic/platform/entity_namespace.json"
	entityNamespaceEnvVar      = "ENTITY_NAMESPACE_CONFIG_PATH"
)

// entityNamespaceFile is the on-disk schema for vendor entity→namespace mapping.
// Installed from sonic-buildimage device/<vendor>/<platform>/entity_namespace.json
// to /usr/share/sonic/platform/entity_namespace.json.
type entityNamespaceFile struct {
	Names map[string]string     `json:"names"`
	Rules []entityNamespaceRule `json:"rules"`
}

// entityNamespaceRule is an ordered regex rule. Set Namespace for a fixed
// target, or SlotGroup (+ optional SlotOffset) to derive a slot for DBNameBySlot.
type entityNamespaceRule struct {
	Match      string `json:"match"`
	Namespace  string `json:"namespace"`
	SlotGroup  int    `json:"slot_group"`
	SlotOffset int    `json:"slot_offset"`
}

type compiledNamespaceRule struct {
	re         *regexp.Regexp
	namespace  string
	slotGroup  int
	slotOffset int
}

type entityNamespaceConfig struct {
	names map[string]string
	rules []compiledNamespaceRule
}

var (
	entityNsMu        sync.RWMutex
	entityNsConfig    *entityNamespaceConfig
	entityNsLoadCount int // increments only on load/parse attempts (not per GetMDBName)
)

func init() {
	// Load and compile once at process start. GetMDBNameFromEntity never re-reads
	// the file; a missing file stays nil with no per-call stat.
	loadEntityNamespaceConfig(entityNamespaceConfigPath())
}

// entityNamespaceLoads returns how many times the config file has been loaded
// (or attempted). Used by tests to prove GetMDBNameFromEntity does not re-read.
func entityNamespaceLoads() int {
	entityNsMu.RLock()
	defer entityNsMu.RUnlock()
	return entityNsLoadCount
}

func entityNamespaceConfigPath() string {
	if path, ok := os.LookupEnv(entityNamespaceEnvVar); ok && path != "" {
		return path
	}
	return defaultEntityNamespacePath
}

func loadEntityNamespaceConfig(path string) {
	entityNsMu.Lock()
	entityNsLoadCount++
	entityNsMu.Unlock()

	cfg, err := parseEntityNamespaceFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Errorf("entity namespace config %s: %v; GetMDBNameFromEntity will return host until a valid file is loaded", path, err)
		}
		setEntityNamespaceConfig(nil)
		return
	}
	setEntityNamespaceConfig(cfg)
	log.Infof("loaded entity namespace config from %s (%d names, %d rules)", path, len(cfg.names), len(cfg.rules))
}

func setEntityNamespaceConfig(cfg *entityNamespaceConfig) {
	entityNsMu.Lock()
	defer entityNsMu.Unlock()
	entityNsConfig = cfg
}

func getEntityNamespaceConfig() *entityNamespaceConfig {
	entityNsMu.RLock()
	defer entityNsMu.RUnlock()
	return entityNsConfig
}

func parseEntityNamespaceFile(path string) (*entityNamespaceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty file")
	}
	var raw entityNamespaceFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	cfg := &entityNamespaceConfig{
		names: raw.Names,
	}
	if cfg.names == nil {
		cfg.names = map[string]string{}
	}
	for i, rule := range raw.Rules {
		if rule.Match == "" {
			return nil, fmt.Errorf("rules[%d]: missing match", i)
		}
		re, err := regexp.Compile(rule.Match)
		if err != nil {
			return nil, fmt.Errorf("rules[%d]: invalid match %q: %v", i, rule.Match, err)
		}
		if rule.Namespace == "" && rule.SlotGroup <= 0 {
			return nil, fmt.Errorf("rules[%d]: need namespace or slot_group", i)
		}
		cfg.rules = append(cfg.rules, compiledNamespaceRule{
			re:         re,
			namespace:  rule.Namespace,
			slotGroup:  rule.SlotGroup,
			slotOffset: rule.SlotOffset,
		})
	}
	return cfg, nil
}

// resolveEntityNamespace applies the optional platform mapping file to a string
// entity name. Any miss or invalid resolution returns ok=false so
// GetMDBNameFromEntity returns "host". Compact OA0-0 style names need a JSON
// rule such as match ^[A-Z]+(\d+)- with slot_group 1 and slot_offset 1.
func resolveEntityNamespace(entity interface{}) (string, bool) {
	name, ok := entity.(string)
	if !ok || name == "" {
		return "", false
	}
	cfg := getEntityNamespaceConfig()
	if cfg == nil {
		return "", false
	}

	if ns, found := cfg.names[name]; found {
		if knownNamespace(ns) {
			return ns, true
		}
		log.Warningf("entity namespace names[%q]=%q is not a known namespace; returning host", name, ns)
		return "", false
	}

	for _, rule := range cfg.rules {
		m := rule.re.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		if rule.namespace != "" {
			if knownNamespace(rule.namespace) {
				return rule.namespace, true
			}
			log.Warningf("entity namespace rule %q => %q is not a known namespace; returning host", rule.re.String(), rule.namespace)
			return "", false
		}
		if rule.slotGroup <= 0 || rule.slotGroup >= len(m) {
			log.Warningf("entity namespace rule %q: slot_group %d out of range for %q; returning host", rule.re.String(), rule.slotGroup, name)
			return "", false
		}
		slotVal, err := strconv.Atoi(m[rule.slotGroup])
		if err != nil {
			log.Warningf("entity namespace rule %q: slot %q not an int; returning host", rule.re.String(), m[rule.slotGroup])
			return "", false
		}
		slotNum := slotVal + rule.slotOffset
		ns := mdb.DBNameBySlot(mdbSettings(), slotNum)
		if knownNamespace(ns) {
			return ns, true
		}
		log.Warningf("entity namespace rule %q => slot %d => %q is not a known namespace; returning host", rule.re.String(), slotNum, ns)
		return "", false
	}
	return "", false
}

func knownNamespace(ns string) bool {
	if ns == "" {
		return false
	}
	if _, ok := multiDbsConfigMap[ns]; ok {
		return true
	}
	for _, name := range GetMultiDbNames() {
		if name == ns {
			return true
		}
	}
	return false
}
