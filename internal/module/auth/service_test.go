package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	jwtutil "insta-go/internal/shared/jwt"
	"insta-go/internal/shared/password"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type stubTxRunner struct{}

func (s *stubTxRunner) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubQuerier struct {
	sqlc.Querier
	createUserFn           func(ctx context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error)
	getUserByIDFn          func(ctx context.Context, id uuid.UUID) (sqlc.User, error)
	getUserByIdentifierFn  func(ctx context.Context, identifier string) (sqlc.GetUserByIdentifierRow, error)
	updateUserPasswordFn   func(ctx context.Context, arg sqlc.UpdateUserPasswordParams) error
	createRefreshTokenFn   func(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.CreateRefreshTokenRow, error)
	getRefreshForUpdateFn  func(ctx context.Context, tokenHash string) (sqlc.GetRefreshTokenByHashForUpdateRow, error)
	revokeRefreshByIDFn    func(ctx context.Context, id uuid.UUID) error
	revokeRefreshByHashFn  func(ctx context.Context, arg sqlc.RevokeRefreshTokenByHashParams) (int64, error)
	revokeAllRefreshFn     func(ctx context.Context, userID uuid.UUID) error
	revokedAllCalledForUID uuid.UUID
}

func (m *stubQuerier) CreateUser(ctx context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error) {
	return m.createUserFn(ctx, arg)
}
func (m *stubQuerier) GetUserByID(ctx context.Context, id uuid.UUID) (sqlc.User, error) {
	return m.getUserByIDFn(ctx, id)
}
func (m *stubQuerier) GetUserByIdentifier(ctx context.Context, identifier string) (sqlc.GetUserByIdentifierRow, error) {
	return m.getUserByIdentifierFn(ctx, identifier)
}
func (m *stubQuerier) UpdateUserPassword(ctx context.Context, arg sqlc.UpdateUserPasswordParams) error {
	return m.updateUserPasswordFn(ctx, arg)
}
func (m *stubQuerier) CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.CreateRefreshTokenRow, error) {
	if m.createRefreshTokenFn != nil {
		return m.createRefreshTokenFn(ctx, arg)
	}
	return sqlc.CreateRefreshTokenRow{ID: uuid.New(), UserID: arg.UserID, ExpiresAt: arg.ExpiresAt}, nil
}
func (m *stubQuerier) GetRefreshTokenByHashForUpdate(ctx context.Context, tokenHash string) (sqlc.GetRefreshTokenByHashForUpdateRow, error) {
	return m.getRefreshForUpdateFn(ctx, tokenHash)
}
func (m *stubQuerier) RevokeRefreshTokenByID(ctx context.Context, id uuid.UUID) error {
	if m.revokeRefreshByIDFn != nil {
		return m.revokeRefreshByIDFn(ctx, id)
	}
	return nil
}
func (m *stubQuerier) RevokeRefreshTokenByHash(ctx context.Context, arg sqlc.RevokeRefreshTokenByHashParams) (int64, error) {
	if m.revokeRefreshByHashFn != nil {
		return m.revokeRefreshByHashFn(ctx, arg)
	}
	return 1, nil
}
func (m *stubQuerier) RevokeAllUserRefreshTokens(ctx context.Context, userID uuid.UUID) error {
	m.revokedAllCalledForUID = userID
	if m.revokeAllRefreshFn != nil {
		return m.revokeAllRefreshFn(ctx, userID)
	}
	return nil
}

func newTestService(q sqlc.Querier) (*Service, *jwtutil.Manager) {
	jwtMgr := jwtutil.NewManager("test-secret-minimum-16-chars", 15*time.Minute, 7*24*time.Hour)
	return NewService(q, &stubTxRunner{}, jwtMgr), jwtMgr
}

func TestRegisterAndConflictMapping(t *testing.T) {
	userID := uuid.New()
	q := &stubQuerier{
		createUserFn: func(_ context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error) {
			if arg.Username != "nadia.id" || arg.Email != "nadia@serambi.id" {
				t.Fatalf("expected normalized username/email, got %q / %q", arg.Username, arg.Email)
			}
			return sqlc.CreateUserRow{
				ID:       userID,
				Username: arg.Username,
				FullName: arg.FullName,
				Email:    arg.Email,
			}, nil
		},
	}

	svc, jwtMgr := newTestService(q)
	res, err := svc.Register(context.Background(), RegisterRequest{
		FullName: " Nadia Putri ",
		Username: "Nadia.ID",
		Email:    "Nadia@Serambi.id",
		Password: "secretpassword123",
	}, "test-agent")
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if res.User.ID != userID || res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("incomplete register response: %+v", res)
	}
	claims, err := jwtMgr.ParseAccessToken(res.AccessToken)
	if err != nil || claims.UserID != userID {
		t.Fatalf("invalid issued access token: err=%v claims=%+v", err, claims)
	}

	// Duplicate email PG 23505 maps to 409 CONFLICT_EMAIL
	q.createUserFn = func(context.Context, sqlc.CreateUserParams) (sqlc.CreateUserRow, error) {
		return sqlc.CreateUserRow{}, &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}
	}
	_, err = svc.Register(context.Background(), RegisterRequest{
		FullName: "Nadia",
		Username: "nadia2",
		Email:    "nadia@serambi.id",
		Password: "secretpassword123",
	}, "test-agent")
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != constants.ErrCodeConflictEmail {
		t.Fatalf("expected CONFLICT_EMAIL, got %v", err)
	}
}

func TestLoginPasswordVerification(t *testing.T) {
	hash, err := password.Hash("correcthorse99")
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	q := &stubQuerier{
		getUserByIdentifierFn: func(_ context.Context, id string) (sqlc.GetUserByIdentifierRow, error) {
			if id == "missing" {
				return sqlc.GetUserByIdentifierRow{}, pgx.ErrNoRows
			}
			return sqlc.GetUserByIdentifierRow{
				ID:           uid,
				Username:     "raka.motret",
				FullName:     "Raka",
				PasswordHash: hash,
			}, nil
		},
	}

	svc, _ := newTestService(q)
	if _, err := svc.Login(context.Background(), LoginRequest{Identifier: "missing", Password: "x"}, ""); err == nil {
		t.Fatal("expected error for missing user")
	}
	if _, err := svc.Login(context.Background(), LoginRequest{Identifier: "raka.motret", Password: "wrong"}, ""); err == nil {
		t.Fatal("expected error for wrong password")
	}
	res, err := svc.Login(context.Background(), LoginRequest{Identifier: "raka@serambi.id", Password: "correcthorse99"}, "")
	if err != nil || res.User.ID != uid {
		t.Fatalf("expected login success, got err=%v res=%+v", err, res)
	}
}

func TestRefreshRotationAndReuseRevocation(t *testing.T) {
	uid := uuid.New()
	tokID := uuid.New()
	var revoked bool

	q := &stubQuerier{
		getRefreshForUpdateFn: func(context.Context, string) (sqlc.GetRefreshTokenByHashForUpdateRow, error) {
			return sqlc.GetRefreshTokenByHashForUpdateRow{
				ID:        tokID,
				UserID:    uid,
				ExpiresAt: time.Now().Add(time.Hour),
				RevokedAt: pgtype.Timestamptz{Valid: revoked, Time: time.Now()},
			}, nil
		},
		getUserByIDFn: func(context.Context, uuid.UUID) (sqlc.User, error) {
			return sqlc.User{ID: uid, Username: "tari"}, nil
		},
	}

	svc, _ := newTestService(q)
	res, err := svc.Refresh(context.Background(), RefreshRequest{RefreshToken: "raw-token-1"}, "ua")
	if err != nil || res.RefreshToken == "" || res.RefreshToken == "raw-token-1" {
		t.Fatalf("expected rotated refresh token, got err=%v res=%+v", err, res)
	}

	// Simulate reuse of an already revoked token -> triggers RevokeAllUserRefreshTokens.
	revoked = true
	_, err = svc.Refresh(context.Background(), RefreshRequest{RefreshToken: "raw-token-1"}, "ua")
	if err == nil {
		t.Fatal("expected reuse failure")
	}
	if q.revokedAllCalledForUID != uid {
		t.Fatalf("expected RevokeAllUserRefreshTokens for %s, got %s", uid, q.revokedAllCalledForUID)
	}
}

func TestChangePasswordRevokesSessions(t *testing.T) {
	oldHash, err := password.Hash("oldpassword1")
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	var updatedHash string

	q := &stubQuerier{
		getUserByIDFn: func(context.Context, uuid.UUID) (sqlc.User, error) {
			return sqlc.User{ID: uid, Username: "nadia", PasswordHash: oldHash}, nil
		},
		updateUserPasswordFn: func(_ context.Context, arg sqlc.UpdateUserPasswordParams) error {
			updatedHash = arg.PasswordHash
			return nil
		},
	}

	svc, _ := newTestService(q)
	if err := svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "wrongoldpassword",
		NewPassword:     "newpassword2",
	}); err == nil {
		t.Fatal("expected error on wrong current password")
	}

	if err := svc.ChangePassword(context.Background(), uid, ChangePasswordRequest{
		CurrentPassword: "oldpassword1",
		NewPassword:     "newpassword2",
	}); err != nil {
		t.Fatalf("unexpected change password error: %v", err)
	}
	if ok, _ := password.Verify("newpassword2", updatedHash); !ok {
		t.Fatal("new password hash does not verify")
	}
	if q.revokedAllCalledForUID != uid {
		t.Fatalf("expected session revocation on password change")
	}
}
