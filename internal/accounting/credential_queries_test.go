package accounting

import (
	"path/filepath"
	"testing"

	"github.com/sck03/sing-box-vpn/internal/domain"
)

func TestCredentialSummariesDoNotDecodeSecrets(t *testing.T) {
	s, _ := fixture(t, 1000)
	c := domain.Credential{ID: "c", AccountID: "alice", RuntimeID: "normal", InboundID: "in", Protocol: "vless", Generation: 1, UUID: "00000000-0000-4000-8000-000000000001"}
	if err := s.BindBatch(t.Context(), []domain.Credential{c}); err != nil {
		t.Fatal(err)
	}
	// Keep valid JSON for the identity index, but make its UUID undecodable as
	// a credential. The metadata-only repair view must remain usable.
	if _, err := s.db.Exec(`UPDATE credentials SET secret='{"uuid":123}' WHERE id='c'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AccountCredentials(t.Context(), "alice", "normal"); err == nil {
		t.Fatal("fixture did not exercise a broken credential payload")
	}
	rows, err := s.AccountCredentialSummaries(t.Context(), "alice", "normal")
	if err != nil || len(rows) != 1 || rows[0].ID != "c" || rows[0].Generation != 1 || rows[0].InboundID != "in" {
		t.Fatal(rows, err)
	}
	rows, err = s.AccountCredentialSummaries(t.Context(), "alice", "vpngate")
	if err != nil || len(rows) != 0 {
		t.Fatal("scope leak", rows, err)
	}
}

// Compare the old runtime-wide secret read with a single membership lookup
// against identical rows. Only the indexed query is used by the worker.
func BenchmarkCredentialMembership(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "control.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	_, err = s.db.Exec(`INSERT INTO accounts(id,name,disabled,revision,created) VALUES('a','a',0,1,0);
	WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<1000)
	INSERT INTO credentials(id,account,runtime,inbound,protocol,generation,secret)
	SELECT 'c'||i,'a','normal','in'||i,'vless',1,json_object('id','c'||i,'uuid','u'||i) FROM n`)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("runtime-list", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			cs, err := s.Credentials(b.Context(), "normal")
			if err != nil || len(cs) != 1000 {
				b.Fatal(err)
			}
		}
	})
	b.Run("indexed", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ok, err := s.HasCredential(b.Context(), "normal", "c500")
			if err != nil || !ok {
				b.Fatal(err)
			}
		}
	})
}
