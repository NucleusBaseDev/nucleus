package doc

// SetPreparationHookForTest pauses a real incoming parse in integration tests.
func SetPreparationHookForTest(before func()) func() {
	old := mainParseHook
	mainParseHook = before
	return func() { mainParseHook = old }
}

// SetSummaryParseHookForTest observes actual toggle-summary parser calls.
func SetSummaryParseHookForTest(before func()) func() {
	old := summaryParseHook
	summaryParseHook = before
	return func() { summaryParseHook = old }
}
