package settings

import (
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const (
	KeyLogo         = "logo"
	KeyProjectLogos = "allow_project_logos"
)

func init() {
	Register(Def{Key: KeyLogo, Type: "logo", Levels: []Level{LevelOrg, LevelWorkspace, LevelProject}, Default: mustJSON(""), Normalize: normalizeLogo})
	Register(Def{Key: KeyProjectLogos, Type: "bool", Levels: []Level{LevelOrg, LevelWorkspace}, Default: mustJSON(false), Normalize: normalizeBool})
}

func normalizeLogo(v json.RawMessage) (json.RawMessage, error) {
	var id string
	if json.Unmarshal(v, &id) != nil || !themeAssetID.MatchString(id) {
		return nil, pipeline.Errorf(pipeline.CodeValidation, "choose an uploaded logo for this level")
	}
	return json.Marshal(id)
}

// The workspace policy is resolved from the same chain as the project logo,
// including any organization lock. Disabling it preserves the dormant logo.
func projectLogosAllowed(rows []Row) bool {
	d, _ := Lookup(KeyProjectLogos)
	return Resolve(d, rows, LevelWorkspace).Bool()
}
