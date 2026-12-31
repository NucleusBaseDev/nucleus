package sqlite

import (
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestExistingStatusesWaitForNobody(t *testing.T) {
	db := oldClaimsFile(t)
	if err := migrate(t.Context(), db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	if on := dump(t, db, `SELECT name FROM status WHERE waits_for_person <> 0`); len(on) != 0 {
		t.Fatalf("%v wait for a person", on)
	}
	if _, err := db.Exec(`UPDATE status SET waits_for_person = 2`); err == nil {
		t.Fatal("the switch takes a third value")
	}
}
