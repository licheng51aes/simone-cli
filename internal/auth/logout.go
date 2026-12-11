package auth

import (
	"context"
	"fmt"
)

func (s *Service) Logout(ctx context.Context) error {
	if s.config.Token == "" {
		return s.log.Infof("Not logged in")
	}
	_, err := s.call(ctx, "auth.revoke-session", nil, s.config.Token)
	if err != nil && !isExpiredSession(err) {
		return fmt.Errorf("revoke session: %w", err)
	}
	if err := s.saveToken(""); err != nil {
		return fmt.Errorf("clear local session: %w", err)
	}
	return s.log.Successf("Logged out")
}
