package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	jwtutil "insta-go/internal/shared/jwt"
	"insta-go/internal/shared/password"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	jwtMgr   *jwtutil.Manager
	now      func() time.Time
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, jwtMgr *jwtutil.Manager) *Service {
	return &Service{
		q:        q,
		txRunner: txRunner,
		jwtMgr:   jwtMgr,
		now:      time.Now,
	}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest, userAgent string) (*AuthResponse, error) {
	username := strings.ToLower(strings.TrimSpace(req.Username))
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)

	passHash, err := password.Hash(req.Password)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	rawRefresh, refreshHash, err := jwtutil.NewRefreshToken()
	if err != nil {
		return nil, apperr.Internal(err)
	}

	now := s.now().UTC()
	var created sqlc.CreateUserRow

	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		var txErr error
		created, txErr = q.CreateUser(txCtx, sqlc.CreateUserParams{
			Username:     username,
			FullName:     fullName,
			Email:        email,
			PasswordHash: passHash,
		})
		if txErr != nil {
			return mapCreateUserError(txErr)
		}

		_, txErr = q.CreateRefreshToken(txCtx, sqlc.CreateRefreshTokenParams{
			UserID:    created.ID,
			TokenHash: refreshHash,
			UserAgent: userAgent,
			ExpiresAt: s.jwtMgr.RefreshExpiresAt(now),
		})
		if txErr != nil {
			return apperr.Internal(fmt.Errorf("create refresh token: %w", txErr))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	accessToken, err := s.jwtMgr.SignAccessToken(created.ID, created.Username, now)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    s.jwtMgr.AccessTTLSeconds(),
		User: UserSummary{
			ID:        created.ID,
			Username:  created.Username,
			FullName:  created.FullName,
			AvatarURL: nil,
			IsPrivate: created.IsPrivate,
		},
	}, nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest, userAgent string) (*AuthResponse, error) {
	identifier := strings.TrimSpace(req.Identifier)
	user, err := s.q.GetUserByIdentifier(ctx, identifier)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Unauthorized(constants.ErrCodeUnauthorized, "Username/email atau kata sandi salah")
		}
		return nil, apperr.Internal(fmt.Errorf("get user by identifier: %w", err))
	}

	ok, err := password.Verify(req.Password, user.PasswordHash)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !ok {
		return nil, apperr.Unauthorized(constants.ErrCodeUnauthorized, "Username/email atau kata sandi salah")
	}

	rawRefresh, refreshHash, err := jwtutil.NewRefreshToken()
	if err != nil {
		return nil, apperr.Internal(err)
	}

	now := s.now().UTC()
	if _, err := s.q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: refreshHash,
		UserAgent: userAgent,
		ExpiresAt: s.jwtMgr.RefreshExpiresAt(now),
	}); err != nil {
		return nil, apperr.Internal(fmt.Errorf("create refresh token: %w", err))
	}

	accessToken, err := s.jwtMgr.SignAccessToken(user.ID, user.Username, now)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresIn:    s.jwtMgr.AccessTTLSeconds(),
		User: UserSummary{
			ID:        user.ID,
			Username:  user.Username,
			FullName:  user.FullName,
			AvatarURL: nil,
			IsPrivate: user.IsPrivate,
		},
	}, nil
}

func (s *Service) Refresh(ctx context.Context, req RefreshRequest, userAgent string) (*RefreshResponse, error) {
	tokenHash := jwtutil.HashToken(req.RefreshToken)
	now := s.now().UTC()

	rawNext, nextHash, err := jwtutil.NewRefreshToken()
	if err != nil {
		return nil, apperr.Internal(err)
	}

	var reusedUserID uuid.UUID
	var accessToken string

	err = s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		tok, txErr := q.GetRefreshTokenByHashForUpdate(txCtx, tokenHash)
		if txErr != nil {
			if errors.Is(txErr, pgx.ErrNoRows) {
				return apperr.Unauthorized(constants.ErrCodeUnauthorized, "Refresh token tidak valid")
			}
			return apperr.Internal(fmt.Errorf("lock refresh token: %w", txErr))
		}

		if tok.RevokedAt.Valid {
			reusedUserID = tok.UserID
			return apperr.Unauthorized(constants.ErrCodeUnauthorized, "Refresh token sudah tidak berlaku")
		}
		if now.After(tok.ExpiresAt) {
			return apperr.Unauthorized(constants.ErrCodeTokenExpired, "Refresh token kedaluwarsa, silakan login ulang")
		}

		if txErr := q.RevokeRefreshTokenByID(txCtx, tok.ID); txErr != nil {
			return apperr.Internal(fmt.Errorf("revoke refresh token: %w", txErr))
		}

		user, txErr := q.GetUserByID(txCtx, tok.UserID)
		if txErr != nil {
			if errors.Is(txErr, pgx.ErrNoRows) {
				return apperr.Unauthorized(constants.ErrCodeUnauthorized, "Akun tidak ditemukan")
			}
			return apperr.Internal(fmt.Errorf("get user on refresh: %w", txErr))
		}

		if _, txErr := q.CreateRefreshToken(txCtx, sqlc.CreateRefreshTokenParams{
			UserID:    user.ID,
			TokenHash: nextHash,
			UserAgent: userAgent,
			ExpiresAt: s.jwtMgr.RefreshExpiresAt(now),
		}); txErr != nil {
			return apperr.Internal(fmt.Errorf("insert rotated refresh token: %w", txErr))
		}

		accessToken, txErr = s.jwtMgr.SignAccessToken(user.ID, user.Username, now)
		if txErr != nil {
			return apperr.Internal(txErr)
		}
		return nil
	})
	if err != nil {

		if reusedUserID != uuid.Nil {
			_ = s.q.RevokeAllUserRefreshTokens(ctx, reusedUserID)
		}
		return nil, err
	}

	return &RefreshResponse{
		AccessToken:  accessToken,
		RefreshToken: rawNext,
		ExpiresIn:    s.jwtMgr.AccessTTLSeconds(),
	}, nil
}

func (s *Service) Logout(ctx context.Context, userID uuid.UUID, req LogoutRequest) error {
	tokenHash := jwtutil.HashToken(req.RefreshToken)
	if _, err := s.q.RevokeRefreshTokenByHash(ctx, sqlc.RevokeRefreshTokenByHashParams{
		TokenHash: tokenHash,
		UserID:    userID,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("logout revoke token: %w", err))
	}
	return nil
}

func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, req ChangePasswordRequest) error {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Pengguna tidak ditemukan")
		}
		return apperr.Internal(fmt.Errorf("get user: %w", err))
	}

	ok, err := password.Verify(req.CurrentPassword, user.PasswordHash)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.Validation("Kata sandi saat ini tidak cocok", map[string][]string{
			"current_password": {"Kata sandi saat ini salah"},
		})
	}

	newHash, err := password.Hash(req.NewPassword)
	if err != nil {
		return apperr.Internal(err)
	}

	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		if txErr := q.UpdateUserPassword(txCtx, sqlc.UpdateUserPasswordParams{
			ID:           userID,
			PasswordHash: newHash,
		}); txErr != nil {
			return apperr.Internal(fmt.Errorf("update password: %w", txErr))
		}
		if txErr := q.RevokeAllUserRefreshTokens(txCtx, userID); txErr != nil {
			return apperr.Internal(fmt.Errorf("revoke user tokens: %w", txErr))
		}
		return nil
	})
}

func mapCreateUserError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_username_key":
			return apperr.Conflict(constants.ErrCodeConflictUsername, "Username sudah digunakan", map[string][]string{
				"username": {"Username sudah terdaftar"},
			})
		case "users_email_key":
			return apperr.Conflict(constants.ErrCodeConflictEmail, "Email sudah terdaftar", map[string][]string{
				"email": {"Email sudah terdaftar"},
			})
		}
	}
	return apperr.Internal(fmt.Errorf("create user: %w", err))
}
