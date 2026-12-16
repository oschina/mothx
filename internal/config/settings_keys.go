package config

import (
	"reflect"
	"strings"
)

var settingsJSONKeys = func() map[string]struct{} {
	keys := make(map[string]struct{})
	t := reflect.TypeOf(Settings{})
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name != "" {
			keys[name] = struct{}{}
		}
	}
	return keys
}()

// IsKnownSettingsKey reports whether key is a top-level settings.json field
// defined by the Settings schema (as opposed to an unknown key preserved by
// sparse management updates).
func IsKnownSettingsKey(key string) bool {
	_, ok := settingsJSONKeys[key]
	return ok
}
