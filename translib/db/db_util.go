package db

import (
	"github.com/Azure/sonic-mgmt-common/internal/mdb"
)

const (
	DEFAULT_KEY_SEPERATOR = mdb.DefaultKeySeparator
)

func isMultiAsic() bool {
	return mdb.IsMultiAsic(NumAsic)
}

func getNumAsic() int {
	return mdb.ReadNumAsic(DefaultAsicConfFilePath)
}

func fetchDbNameFromGlobalJson() string {
	keys := make([]string, 0, len(multiDbsConfigMap))
	for key := range multiDbsConfigMap {
		keys = append(keys, key)
	}
	return mdb.AsicPrefixFromMapKeys(keys)
}

func mdbSettings() mdb.Settings {
	return mdb.Settings{
		NumAsic:    NumAsic,
		AsicPrefix: fetchDbNameFromGlobalJson(),
	}
}

func GetMultiDbNames() []string {
	return mdb.MultiDBNames(mdbSettings())
}

func getDbNameBySlotNum(slotNum int) string {
	return mdb.DBNameBySlot(mdbSettings(), slotNum)
}

func GetKeySeperatorFromGlobalJson() string {
	if GlobalKeySeperator == "" {
		GlobalKeySeperator = DEFAULT_KEY_SEPERATOR
	}
	return GlobalKeySeperator
}

// GetMDBNameFromEntity resolves the multi-DB namespace for an entity.
// String entities are matched against optional entity_namespace.json first.
// No file, no match, non-string entities, or an invalid rule result → "host".
func GetMDBNameFromEntity(entity interface{}) string {
	if ns, ok := resolveEntityNamespace(entity); ok {
		return ns
	}
	return mdb.HostNamespace
}
