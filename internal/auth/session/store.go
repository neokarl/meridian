// store.go — Postgres persistence for opaque sessions.

package session

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

type sessionRow struct {
	Token        string    `gorm:"primaryKey;column:token"`
	UserID       string    `gorm:"not null;index;column:user_id"`
	ExpiresAt    time.Time `gorm:"not null;index;column:expires_at"`
	CreatedAt    time.Time `gorm:"not null;column:created_at;default:now()"`
	AccessToken  string    `gorm:"column:access_token"`
	RefreshToken string    `gorm:"column:refresh_token"`
	IDToken      string    `gorm:"column:id_token"`
}

func (sessionRow) TableName() string { return "sessions" }

type sessionStore interface {
	Create(ctx context.Context, s *Session) error
	Get(ctx context.Context, token string) (*Session, error)
	UpdateTokens(ctx context.Context, token, access, refresh, id string) error
	Delete(ctx context.Context, token string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type sessionPostgresStore struct {
	db *gorm.DB
}

func newSessionPostgresStore(db *gorm.DB) (*sessionPostgresStore, error) {
	return &sessionPostgresStore{db: db}, nil
}

func (s *sessionPostgresStore) Create(ctx context.Context, sess *Session) error {
	row := sessionRow{
		Token:        sess.Token,
		UserID:       sess.UserID,
		ExpiresAt:    sess.ExpiresAt,
		CreatedAt:    sess.CreatedAt,
		AccessToken:  sess.AccessToken,
		RefreshToken: sess.RefreshToken,
		IDToken:      sess.IDToken,
	}
	return s.db.WithContext(ctx).Create(&row).Error
}

func (s *sessionPostgresStore) Get(ctx context.Context, token string) (*Session, error) {
	var row sessionRow
	if err := s.db.WithContext(ctx).Where("token = ?", token).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return &Session{
		Token:        row.Token,
		UserID:       row.UserID,
		ExpiresAt:    row.ExpiresAt,
		CreatedAt:    row.CreatedAt,
		AccessToken:  row.AccessToken,
		RefreshToken: row.RefreshToken,
		IDToken:      row.IDToken,
	}, nil
}

func (s *sessionPostgresStore) UpdateTokens(ctx context.Context, token, access, refresh, id string) error {
	res := s.db.WithContext(ctx).Model(&sessionRow{}).Where("token = ?", token).
		Updates(map[string]any{"access_token": access, "refresh_token": refresh, "id_token": id})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (s *sessionPostgresStore) Delete(ctx context.Context, token string) error {
	res := s.db.WithContext(ctx).Where("token = ?", token).Delete(&sessionRow{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (s *sessionPostgresStore) DeleteExpired(ctx context.Context, now time.Time) error {
	return s.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&sessionRow{}).Error
}
