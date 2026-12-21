//go:build !unix

package config

// ownedByMe has no owner check on Windows: there the .cyall.toml search is
// bounded only by the repository root and the home folder.
func ownedByMe(string) bool { return true }
