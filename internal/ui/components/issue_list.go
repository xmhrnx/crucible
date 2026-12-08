package components

import (
	"github.com/xmhrnx/giode/v2"

	"crucible/internal/manifest"
)

// IssueList shows issues under a field; nothing when there are none.
func IssueList(issues manifest.Issues) giode.Element {
	if len(issues) == 0 {
		return giode.Box(giode.Styles{Display: giode.DisplayNone})
	}
	rows := make([]giode.Element, 0, len(issues))
	for _, is := range issues.Sorted() {
		rows = append(rows, IssueLine(is))
	}
	return giode.Stack(giode.Styles{Gap: 4, Width: -1}, rows...)
}
