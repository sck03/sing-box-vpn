package accounting

import (
	"context"
	"errors"

	"github.com/sck03/sing-box-vpn/internal/domain"
)

// AccountCredentialSummaries reads only metadata, never the secret JSON.
func (s *Store) AccountCredentialSummaries(ctx context.Context, account, runtime string) ([]domain.CredentialSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,account,runtime,inbound,protocol,generation FROM credentials WHERE account=? AND runtime=? ORDER BY id LIMIT 10001`, account, runtime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.CredentialSummary{}
	for rows.Next() {
		var c domain.CredentialSummary
		if err := rows.Scan(&c.ID, &c.AccountID, &c.RuntimeID, &c.InboundID, &c.Protocol, &c.Generation); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	if len(result) > 10000 {
		return nil, errors.New("credential limit exceeded")
	}
	return result, rows.Err()
}
