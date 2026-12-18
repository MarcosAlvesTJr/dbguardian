//go:build !e2e

package connection

// SystemStore returns the store dbguardian keeps connection settings in.
func SystemStore() Store {
	return KeychainStore{Service: "dbguardian"}
}
