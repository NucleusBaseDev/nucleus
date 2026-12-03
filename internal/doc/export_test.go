package doc

// SetPreparationHookForTest pauses a real incoming parse in integration tests.
func SetPreparationHookForTest(before func()) func() {
	old := mainParseHook
	mainParseHook = before
	return func() { mainParseHook = old }
}
