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

// SetOldPreparationHookForTest pauses old-tree canonicalization.
func SetOldPreparationHookForTest(before func()) func() {
	old := oldPreparationHook
	oldPreparationHook = before
	return func() { oldPreparationHook = old }
}

// SetParseJSONHookForTest observes actual stored-tree parses.
func SetParseJSONHookForTest(before func([]byte)) func() {
	old := parseJSONHook
	parseJSONHook = before
	return func() { parseJSONHook = old }
}

// SetAcquirePreparationHookForTest coordinates races before slot acquisition.
func SetAcquirePreparationHookForTest(before func()) func() {
	old := acquirePreparationHook
	acquirePreparationHook = before
	return func() { acquirePreparationHook = old }
}
