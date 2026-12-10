package service

import (
	"context"
	"errors"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const OIDCRegistrationTTL = 10 * time.Minute

func (s *Service) oidcRegistrationID(token string) string {
	return digest(s.Config.OIDCIssuerURL + "\x00" + s.Config.OIDCClientID + "\x00" + token)
}

func (s *Service) createOIDCRegistrationTx(tx *gorm.DB, identity OAuthIdentity, email string) (string, error) {
	now := s.Now()
	token := randomToken(32)
	row := OAuthRegistration{
		ID: s.oidcRegistrationID(token), IdentityID: identity.ID, IssuerID: identity.IssuerID,
		Email: email, ExpiresAt: now.Add(OIDCRegistrationTTL),
	}
	if err := tx.Where("expires_at <= ?", now).Delete(&OAuthRegistration{}).Error; err != nil {
		return "", err
	}
	if err := tx.Create(&row).Error; err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) beginOIDCRegistration(ctx context.Context, identity OAuthIdentity, email string) (string, error) {
	var token string
	err := s.runTransaction(ctx, func(tx *gorm.DB) error {
		var createErr error
		token, createErr = s.createOIDCRegistrationTx(tx, identity, email)
		return createErr
	}, nil)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) lookupOIDCRegistration(db *gorm.DB, token string) (OAuthRegistration, error) {
	var row OAuthRegistration
	if s.oidc == nil || len(token) != 64 {
		return row, &Error{"oauth_registration_expired", 400}
	}
	err := db.Where(&OAuthRegistration{ID: s.oidcRegistrationID(token)}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !s.Now().Before(row.ExpiresAt) {
		return row, &Error{"oauth_registration_expired", 400}
	}
	return row, err
}

func (s *Service) OIDCRegistrationEmail(ctx context.Context, token string) (string, error) {
	row, err := s.lookupOIDCRegistration(s.DB.WithContext(ctx), token)
	return row.Email, err
}

func (s *Service) RegisterOIDC(ctx context.Context, registrationToken, name, password, ip string) (string, error) {
	if _, err := s.OIDCRegistrationEmail(ctx, registrationToken); err != nil {
		return "", err
	}
	if err := s.rateLimit(ctx, "register-ip:"+ip, 20, time.Hour, 0); err != nil {
		return "", err
	}
	name, err := registrationName(name)
	if err != nil {
		return "", err
	}
	passwordHash, err := s.hashPassword(ctx, password)
	if err != nil {
		return "", err
	}

	var sessionToken string
	err = s.runTransaction(ctx, func(tx *gorm.DB) error {
		row, err := s.lookupOIDCRegistration(tx.Clauses(clause.Locking{Strength: "UPDATE"}), registrationToken)
		if err != nil {
			return err
		}
		user, err := s.createUser(tx, row.Email, name, passwordHash)
		if err != nil {
			if duplicateMySQLKey(err) {
				return &Error{"account_exists", 409}
			}
			return err
		}
		identity := OAuthIdentity{ID: row.IdentityID, UserID: user.ID, IssuerID: row.IssuerID, CreatedAt: s.Now()}
		if err := tx.Create(&identity).Error; err != nil {
			if duplicateMySQLKey(err) {
				return &Error{"oauth_identity_conflict", 409}
			}
			return err
		}
		if err := tx.Delete(&row).Error; err != nil {
			return err
		}
		sessionToken, err = s.newSession(tx, user.ID)
		return err
	}, nil)
	if err != nil {
		return "", err
	}
	return sessionToken, nil
}

func duplicateMySQLKey(err error) bool {
	var mysqlError *driver.MySQLError
	return errors.As(err, &mysqlError) && mysqlError.Number == 1062
}
