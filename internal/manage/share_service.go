package manage

import (
	"context"

	"github.com/sck03/sing-box-vpn/internal/accounting"
)

// shareService owns address issuance and availability checks. HTTP owns roles,
// CSRF and auditing; accounting owns token rotation and durable grant limits.
type shareService struct {
	accounts AccountService
	options  GrantOptions
}

func (s shareService) create(ctx context.Context, grant accounting.Grant) (ShareCreated, error) {
	if err := s.validate(ctx, grant); err != nil {
		return ShareCreated{}, err
	}
	store, err := s.accounts.requireStore()
	if err != nil {
		return ShareCreated{}, err
	}
	token, err := store.CreateGrant(ctx, grant)
	if err != nil {
		return ShareCreated{}, err
	}
	return s.result(grant, token), nil
}

func (s shareService) reissue(ctx context.Context, id string) (ShareCreated, error) {
	store, err := s.accounts.requireStore()
	if err != nil {
		return ShareCreated{}, err
	}
	grant, err := store.GrantByID(ctx, id)
	if err != nil {
		return ShareCreated{}, err
	}
	if grant.State != "active" {
		return ShareCreated{}, accounting.ErrDenied
	}
	if err := s.validate(ctx, grant); err != nil {
		return ShareCreated{}, err
	}
	token, err := store.ReissueGrant(ctx, id)
	if err != nil {
		return ShareCreated{}, err
	}
	return s.result(grant, token), nil
}

func (s shareService) validate(ctx context.Context, grant accounting.Grant) error {
	if err := s.options.validate(grant.Outputs); err != nil {
		return err
	}
	return s.accounts.validateShare(ctx, grant)
}

func (s shareService) result(grant accounting.Grant, token string) ShareCreated {
	result := ShareCreated{Token: token, URLs: []string{}}
	for _, id := range grant.Outputs {
		result.URLs = append(result.URLs, s.options.PublicURL+"/s/"+token+"/"+id)
	}
	if grant.AccountID != "" {
		result.UserURL = s.options.PublicURL + "/user#" + token
	}
	return result
}
