package settings

import (
	"encoding/json"
	"regexp"
	"slices"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// KeyTheme is a whole override. Missing fields fall back to the preset.
const KeyTheme = "theme"

func init() {
	Register(Def{Key: KeyTheme, Type: "theme", Levels: Levels, Default: json.RawMessage(`{}`), Normalize: normalizeTheme})
}

var (
	themeAccent  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	themeAssetID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

func normalizeTheme(raw json.RawMessage) (json.RawMessage, error) {
	var theme map[string]any
	if json.Unmarshal(raw, &theme) != nil || theme == nil {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "theme must be an object")
	}
	for key, value := range theme {
		switch key {
		case "preset":
			name, _ := value.(string)
			if !slices.Contains([]string{"nucleus", "deeper", "graphite", "ink", "obsidian", "slate", "warm-charcoal"}, name) {
				return nil, pipeline.Errorf(pipeline.CodeValidation, "unknown theme preset")
			}
		case "light", "dark":
			variant, ok := value.(map[string]any)
			if !ok {
				return nil, pipeline.Errorf(pipeline.CodeValidation, "theme.%s must be an object", key)
			}
			for token, v := range variant {
				if !validThemeToken(token, v) {
					return nil, pipeline.Errorf(pipeline.CodeValidation, "invalid theme.%s.%s", key, token)
				}
			}
		default:
			return nil, pipeline.Errorf(pipeline.CodeValidation, "unknown theme field %q", key)
		}
	}
	return json.Marshal(theme)
}

func validThemeToken(key string, value any) bool {
	s, _ := value.(string)
	switch key {
	case "accent":
		return themeAccent.MatchString(s)
	case "font":
		return slices.Contains([]string{"system", "inter", "source-sans-3", "ibm-plex-mono"}, s)
	case "density":
		return s == "airy" || s == "compact"
	case "radius":
		n, ok := value.(float64)
		return ok && n >= 0 && n <= 32 && n == float64(int(n))
	case "cover", "background":
		return themeAssetID.MatchString(s)
	}
	return false
}

// ThemeImages lists distinct asset IDs in a normalized theme, in stable order.
func ThemeImages(value json.RawMessage) []string {
	var theme struct {
		Light, Dark struct{ Cover, Background string }
	}
	if json.Unmarshal(value, &theme) != nil {
		return nil
	}
	var ids []string
	for _, id := range []string{theme.Light.Cover, theme.Light.Background, theme.Dark.Cover, theme.Dark.Background} {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}
