package sqlite

import (
	driver "modernc.org/sqlite"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// byNameFold is the order of a list of folders or pages, for a name_fold
// column: numbers in a name compare by value. A cursor over such a list
// compares with it too, or items go missing between its pages.
//
// Only queries may name it. In a table or an index it would make the file
// unreadable for the sqlite3 tool and for an older Nucleus.
const byNameFold = `name_fold COLLATE nucleus_name`

// Registered with the driver before any file is opened, so every connection
// has it.
func init() {
	driver.MustRegisterCollationUtf8("nucleus_name", kb.CompareNames)
}
