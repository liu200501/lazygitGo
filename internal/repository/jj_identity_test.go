package repository

import (
	"context"
	"os"
	"testing"
)

func TestJJIdentityIsSetInJJsOwnSettings(t *testing.T) {
	dir := newJJRepository(t)
	// The helper's JJ_USER and JJ_EMAIL would shadow the settings.
	for _, key := range []string{"JJ_USER", "JJ_EMAIL"} {
		old, had := os.LookupEnv(key)
		os.Unsetenv(key)
		t.Cleanup(func() {
			if had {
				os.Setenv(key, old)
			}
		})
	}
	session := openJJ(t, dir, true).(JJSetupSession)
	ctx := context.Background()
	if name, email, err := session.JJIdentity(ctx); err != nil || name != "" || email != "" {
		t.Fatalf("JJIdentity() = %q, %q, %v before it is set, want empty", name, email, err)
	}
	if err := session.SetJJIdentity(ctx, "  Ada Lovelace ", "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	if name, email, err := session.JJIdentity(ctx); err != nil || name != "Ada Lovelace" || email != "ada@example.com" {
		t.Fatalf("JJIdentity() = %q, %q, %v after it is set", name, email, err)
	}
	if err := session.SetJJIdentity(ctx, "Ada", ""); err == nil {
		t.Fatal("SetJJIdentity accepted an empty email")
	}
}
