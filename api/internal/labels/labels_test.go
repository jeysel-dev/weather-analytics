package labels

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

func parseTSRecord(t *testing.T, source, constName string) map[string]string {
	t.Helper()
	blockRe := regexp.MustCompile(`(?s)export const ` + regexp.QuoteMeta(constName) + `\b[^=]*=\s*\{(.*?)\};`)
	m := blockRe.FindStringSubmatch(source)
	if m == nil {
		t.Fatalf("%s não encontrado em web/src/labels.ts", constName)
	}
	pairRe := regexp.MustCompile(`["']?([A-Za-z_][A-Za-z0-9_]*)["']?\s*:\s*"([^"]*)"`)
	matches := pairRe.FindAllStringSubmatch(m[1], -1)
	out := make(map[string]string, len(matches))
	for _, pair := range matches {
		out[pair[1]] = pair[2]
	}
	return out
}

func TestTranslationDictsMatchWebLabelsTS(t *testing.T) {
	labelsTSPath := filepath.Join("..", "..", "..", "web", "src", "labels.ts")
	raw, err := os.ReadFile(labelsTSPath)
	if err != nil {
		t.Fatalf("erro lendo %s: %v", labelsTSPath, err)
	}
	src := string(raw)

	cases := []struct {
		name   string
		goDict map[string]string
	}{
		{"ALERT_TYPE_PT", AlertTypePT},
		{"SEVERITY_PT", SeverityPT},
		{"CLASS_LABELS_PT", ClassLabelsPT},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tsDict := parseTSRecord(t, src, tc.name)
			if !reflect.DeepEqual(tsDict, tc.goDict) {
				t.Fatalf("divergência entre web/src/labels.ts (%s) e Go:\nTS: %#v\nGo: %#v", tc.name, tsDict, tc.goDict)
			}
		})
	}
}
