//go:build !android

package ui

// openOnAndroid opens target on Android; elsewhere it does nothing.
func openOnAndroid(target string) bool { return false }
