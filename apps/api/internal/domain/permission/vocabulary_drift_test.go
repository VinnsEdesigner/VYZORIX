package permission_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/audit"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
)

func permissionVocabulary(t *testing.T) []byte {
	t.Helper()

	path := filepath.Join("..", "..", "..", "..", "..",
		"packages", "API_Client", "src", "domain", "permissions", "permissions-vocabulary.ts")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("console vocabulary not readable at %s: %v", path, err)
	}

	return raw
}

func readStringList(t *testing.T, raw []byte, name string) []string {
	t.Helper()

	re := regexp.MustCompile(`(?s)\b` + name + `\s*=\s*\[(.*?)\]\s*as const`)
	match := re.FindSubmatch(raw)
	if match == nil {
		t.Fatalf("could not find %s in the permissions vocabulary", name)
	}

	quoted := regexp.MustCompile(`'([^']*)'`)
	out := make([]string, 0, len(quoted.FindAllStringSubmatch(string(match[1]), -1)))
	for _, entry := range quoted.FindAllStringSubmatch(string(match[1]), -1) {
		out = append(out, entry[1])
	}
	return out
}

func TestPermissionVocabularyMatchesConsole(t *testing.T) {
	raw := permissionVocabulary(t)

	actions := make([]string, len(permission.AllActions()))
	for i, action := range permission.AllActions() {
		actions[i] = string(action)
	}

	sets := make([]string, len(permission.AllActionSets()))
	for i, action := range permission.AllActionSets() {
		sets[i] = string(action)
	}

	cases := []struct {
		list string
		want []string
	}{
		{"PERMISSION_ROLES", permission.RoleLadder()},
		{"PERMISSION_ACTIONS", actions},
		{"ACTION_SETS", sets},
		{"ACCESS_AUDIT_ACTIONS", audit.AccessActions()},
	}

	for _, tc := range cases {
		t.Run(tc.list, func(t *testing.T) {
			got := readStringList(t, raw, tc.list)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("%s = %v, want %v", tc.list, got, tc.want)
			}
		})
	}
}
