//go:build integration

package database_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/database"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"github.com/AnkitSinha0/HashVault/internal/testutil"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// A29: in development every statement is logged, but never with its values.
func TestSQLLogger_NeverPrintsValues(t *testing.T) {
	env, stop, err := testutil.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)

	var out bytes.Buffer
	db := env.DB.Session(&gorm.Session{Logger: database.NewSQLLogger("development", &out)})
	const hash = "$2a$10$THIS-HASH-MUST-NOT-BE-LOGGED"
	require.NoError(t, db.Create(&models.User{Name: "N", Email: "secret-address@example.com", PasswordHash: hash}).Error)
	var u models.User
	require.NoError(t, db.Where("email = ?", "secret-address@example.com").First(&u).Error)

	logged := out.String()
	require.Contains(t, logged, `INSERT INTO "users"`, "development still logs every statement")
	require.NotContains(t, logged, hash)
	require.NotContains(t, logged, "secret-address@example.com")
	if testing.Verbose() {
		_, _ = os.Stdout.WriteString(logged)
	}
}
