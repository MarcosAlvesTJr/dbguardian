package connection

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestKeychainStore uses the login keychain, so it runs only when asked. The
// test binary reads the items it wrote without a macOS dialog.
func TestKeychainStore(t *testing.T) {
	if os.Getenv("DBGUARDIAN_KEYCHAIN_TEST") != "1" {
		t.Skip("set DBGUARDIAN_KEYCHAIN_TEST=1 to test the login keychain")
	}
	store := KeychainStore{Service: "dbguardian-test"}
	name := fmt.Sprintf("test-%d", time.Now().UnixNano())
	t.Cleanup(func() { _ = store.Delete(name) })

	if _, err := store.Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(missing) = %v, want ErrNotFound", err)
	}

	first := Settings{Host: "localhost", Port: 5432, Database: "app", User: "ro", Password: "p@ss", SSLMode: "prefer", Level: LevelRead,
		Limits: Limits{Timeout: 30 * time.Second, MaxRows: 100}}
	if err := store.Put(name, first); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(name); err != nil || got != first {
		t.Fatalf("Get = %+v, %v, want %+v", got, err, first)
	}

	second := first
	second.Password = "rotated"
	second.Level = LevelWrite
	if err := store.Put(name, second); err != nil {
		t.Fatalf("Put over an existing item: %v", err)
	}
	if got, err := store.Get(name); err != nil || got != second {
		t.Fatalf("Get after overwrite = %+v, %v, want %+v", got, err, second)
	}

	if err := store.Delete(name); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v, want ErrNotFound", err)
	}
	if err := store.Delete(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete(missing) = %v, want ErrNotFound", err)
	}
}
