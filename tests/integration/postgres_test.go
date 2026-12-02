package integration

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/francesandprincesss/new-telegram/internal/apperror"
	"github.com/francesandprincesss/new-telegram/internal/auth"
	"github.com/francesandprincesss/new-telegram/internal/database"
	"github.com/francesandprincesss/new-telegram/internal/presence"
	"github.com/francesandprincesss/new-telegram/internal/reaction"
	"github.com/francesandprincesss/new-telegram/internal/user"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testPostgres(t *testing.T, ctx context.Context) *gorm.DB {
	t.Helper()

	dsn := os.Getenv("CHAT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CHAT_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	databaseURL, err := url.Parse(dsn)
	if err != nil || (databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql") {
		t.Fatal("CHAT_TEST_DATABASE_URL must be a PostgreSQL connection URL")
	}
	params := databaseURL.Query()
	params.Set("connect_timeout", "5")
	databaseURL.RawQuery = params.Encode()
	_, admin, err := database.Open(ctx, databaseURL.String())
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })

	// DDL identifiers cannot use query parameters. This schema name is generated here.
	schema := "chat_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	params.Set("search_path", schema)
	databaseURL.RawQuery = params.Encode()
	db, pool, err := database.Open(ctx, databaseURL.String())
	if err != nil {
		t.Fatalf("connect to test schema: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	var currentSchema string
	if err := pool.QueryRowContext(ctx, "SELECT current_schema()").Scan(&currentSchema); err != nil {
		t.Fatalf("check test schema: %v", err)
	}
	if currentSchema != schema {
		t.Fatalf("connected to schema %q, want %q", currentSchema, schema)
	}

	migrations, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil || len(migrations) == 0 {
		t.Fatalf("locate PostgreSQL migrations: found %d, error %v", len(migrations), err)
	}
	for _, migration := range migrations {
		statements, err := os.ReadFile(migration)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.ExecContext(ctx, string(statements)); err != nil {
			t.Fatalf("apply %s: %v", filepath.Base(migration), err)
		}
	}
	return db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)})
}

func TestPostgresAccountLifecycle(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	db := testPostgres(t, ctx)
	accounts := auth.NewRepository(db)
	tokens := auth.NewJWTManager([]byte(uuid.NewString()), "integration", time.Hour)
	service := auth.NewService(accounts, auth.NewPasswordHasher(), tokens)

	password := strings.Repeat("🙂", 72)
	account, err := service.Register(ctx, "Integration_Alice", password)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	credentials, err := accounts.FindCredentialsByNormalizedUsername(ctx, "integration_alice")
	if err != nil {
		t.Fatalf("load persisted account: %v", err)
	}
	if credentials.UserID != account.UserID || !strings.HasPrefix(credentials.PasswordHash, "$argon2id$") {
		t.Fatal("account ID or stored Argon2id hash is incorrect")
	}
	if _, err := service.Register(ctx, "INTEGRATION_ALICE", uuid.NewString()); apperror.CodeOf(err) != apperror.CodeConflict {
		t.Fatalf("duplicate username: want conflict, got %v", err)
	}
	login, err := service.Login(ctx, "INTEGRATION_ALICE", password)
	if err != nil {
		t.Fatalf("login with original password: %v", err)
	}
	if id, err := tokens.Verify(login.Token); err != nil || id != account.UserID {
		t.Fatalf("verify login identity: got %v, error %v", id, err)
	}

	presences := presence.NewRepository(db)
	lastSeen := time.Now().UTC().Truncate(time.Microsecond)
	if err := presences.SetManualStatus(ctx, account.UserID, presence.DND); err != nil {
		t.Fatal(err)
	}
	if err := presences.SetLastSeen(ctx, account.UserID, lastSeen); err != nil {
		t.Fatal(err)
	}
	profile, err := user.NewRepository(db).GetByID(ctx, account.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Username != "Integration_Alice" || profile.ManualStatus != string(presence.DND) ||
		profile.LastSeenAt == nil || !profile.LastSeenAt.Equal(lastSeen) {
		t.Fatalf("unexpected stored profile: %+v", profile)
	}

	// Before the password migration, four Cyrillic letters met the eight-byte limit.
	legacyPassword := "парф"
	legacyHash, err := bcrypt.GenerateFromPassword([]byte(legacyPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	legacyAccount, err := accounts.CreateAccount(ctx, auth.NewAccount{
		ID: uuid.New(), Username: "Legacy_User", UsernameNormalized: "legacy_user",
		PasswordHash: string(legacyHash), CreatedAt: lastSeen,
	})
	if err != nil {
		t.Fatalf("save legacy account: %v", err)
	}
	legacyLogin, err := service.Login(ctx, "legacy_user", legacyPassword)
	if err != nil || legacyLogin.UserID != legacyAccount.ID {
		t.Fatalf("legacy login: got user %v, error %v", legacyLogin.UserID, err)
	}
}

func TestPostgresReactionUpsertAndDelete(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	db := testPostgres(t, ctx)
	service := auth.NewService(auth.NewRepository(db), auth.NewPasswordHasher(),
		auth.NewJWTManager([]byte(uuid.NewString()), "integration", time.Hour))
	author, err := service.Register(ctx, "Message_Author", uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := service.Register(ctx, "Message_Reader", uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	dialogID, messageID := uuid.New(), uuid.New()
	lowID, highID := author.UserID, reader.UserID
	if lowID.String() > highID.String() {
		lowID, highID = highID, lowID
	}
	if err := db.WithContext(ctx).Exec(
		"INSERT INTO dialogs (id, user_low_id, user_high_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		dialogID, lowID, highID, now, now,
	).Error; err != nil {
		t.Fatalf("seed dialog: %v", err)
	}
	if err := db.WithContext(ctx).Exec(
		"INSERT INTO messages (id, dialog_id, sender_id, body, created_at) VALUES (?, ?, ?, ?, ?)",
		messageID, dialogID, author.UserID, "Integration message", now,
	).Error; err != nil {
		t.Fatalf("seed message: %v", err)
	}

	repository := reaction.NewRepository(db)
	input := reaction.Reaction{
		MessageID: messageID, UserID: reader.UserID,
		Type: reaction.Like, CreatedAt: now, UpdatedAt: now,
	}
	initial, err := repository.Upsert(ctx, input)
	if err != nil || initial.Type != reaction.Like {
		t.Fatalf("initial reaction: got %+v, error %v", initial, err)
	}
	input.UpdatedAt = now.Add(time.Second)
	repeated, err := repository.Upsert(ctx, input)
	if err != nil || !repeated.UpdatedAt.Equal(initial.UpdatedAt) {
		t.Fatalf("repeated reaction should keep its timestamp: got %+v, error %v", repeated, err)
	}
	input.Type = reaction.Love
	updated, err := repository.Upsert(ctx, input)
	if err != nil || updated.Type != reaction.Love || !updated.UpdatedAt.After(initial.UpdatedAt) ||
		!updated.CreatedAt.Equal(initial.CreatedAt) {
		t.Fatalf("changed reaction: got %+v, error %v", updated, err)
	}
	if removed, err := repository.Delete(ctx, messageID, reader.UserID); err != nil || !removed {
		t.Fatalf("remove reaction: got %v, error %v", removed, err)
	}
	if removed, err := repository.Delete(ctx, messageID, reader.UserID); err != nil || removed {
		t.Fatalf("remove again: got %v, error %v", removed, err)
	}
}
