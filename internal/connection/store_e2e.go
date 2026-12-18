//go:build e2e

package connection

import "os"

// SystemStore of the e2e build keeps settings in the JSON file named by
// DBGUARDIAN_E2E_STORE, in place of the Keychain.
func SystemStore() Store {
	return FileStore{Path: os.Getenv("DBGUARDIAN_E2E_STORE")}
}
