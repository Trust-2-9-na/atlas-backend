package auth

import (
	"encoding/json"
	"strings"
)

// MergeEffectivePermissions JSON merges tenant role permission payloads (each row is Role.Permissions JSON).
func MergeEffectivePermissionsJSON(raw [][]byte) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, b := range raw {
		if len(b) == 0 || string(b) == "null" {
			continue
		}
		var keys []string
		if err := json.Unmarshal(b, &keys); err != nil {
			continue
		}
		for _, k := range keys {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, k)
		}
	}
	return out
}

func sliceHasEffectiveKey(keys []string, key string) bool {
	want := strings.TrimSpace(key)
	if want == "" {
		return false
	}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "*" || strings.EqualFold(k, want) {
			return true
		}
	}
	return false
}

// HasEffectivePermission uses JWT embedded effective_permissions snapshot.
func (c *Claims) HasEffectivePermission(key string) bool {
	if c == nil || c.EffectivePermissions == nil {
		return false
	}
	return sliceHasEffectiveKey(*c.EffectivePermissions, key)
}
