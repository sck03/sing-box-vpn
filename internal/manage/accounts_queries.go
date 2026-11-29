package manage

import (
	"context"
	"errors"
	"slices"

	"github.com/sck03/sing-box-vpn/internal/domain"
)

func (s AccountService) Credentials(ctx context.Context, id, scope string) ([]domain.CredentialSummary, error) {
	if !slices.Contains([]string{normalScope, vpngateScope}, scope) {
		return nil, errors.New("invalid runtime scope")
	}
	store, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	return store.AccountCredentialSummaries(ctx, id, scope)
}

var errNoBoundInbound = errors.New("所选实例没有可用入站")
