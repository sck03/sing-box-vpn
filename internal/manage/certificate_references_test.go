package manage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sck03/sing-box-vpn/internal/domain"
)

func TestAdvancedCertificateLifecycle(t *testing.T) {
	root, core, _ := appFixture(t)
	s, c, _ := platformFixture(t, root, core)
	dir := filepath.Join(root, "certificates", "dns-ca")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cert, key := filepath.Join(dir, "ca.crt"), filepath.Join(dir, "key.pem")
	if err := EnsureCertificate(cert, key, "resolver.example"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, ".managed-material")
	if err := os.WriteFile(marker, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	now, old := time.Now(), time.Now().Add(-8*24*time.Hour)
	if err := os.Chtimes(marker, old, old); err != nil {
		t.Fatal(err)
	}
	tls := Object{"enabled": true, "certificate_path": cert}
	c.App.Advanced.DNS = Object{"servers": []any{Object{"type": "tls", "tag": "dns-local", "server": "1.1.1.1", "tls": tls}}}
	c.Certificates = []CertificateAsset{{ID: "dns-ca", Provider: "import", Domain: "resolver.example", Certificate: cert, Key: key}}
	if _, err := s.build(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	queue := func(revision int64) {
		t.Helper()
		id, err := s.Store.Queue(t.Context(), "apply", domain.TaskSubmission{Actor: "test", Source: domain.TaskUser}, []byte(`{}`), revision, mustJSON(t, c))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Store.Finish(t.Context(), id, nil); err != nil {
			t.Fatal(err)
		}
	}
	queue(1)
	status, err := s.CertificateStatus(t.Context())
	if err != nil || len(status) != 1 || len(status[0].UsedBy) == 0 || !strings.Contains(status[0].UsedBy[0], "DNS/") {
		t.Fatal("missing advanced usage", status, err)
	}
	c.Certificates = nil
	queue(2)
	if !certificateUses(c, cert, "sb-core") || certificateUses(c, cert, "sb-vpngate-core") {
		t.Fatal("advanced certificate renewal targets the wrong services")
	}
	if err := s.pruneCertificates(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cert); err != nil {
		t.Fatal("deleted a referenced CA", err)
	}
	stage, files := t.TempDir(), map[string]string{}
	if err := s.captureBackup(t.Context(), stage, filepath.Join(stage, "snapshot.db"), files); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, cert)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files[filepath.ToSlash(rel)]; !ok {
		t.Fatal("backup omitted referenced CA")
	}
	tls["certificate_path"] = filepath.Join(t.TempDir(), "external.pem")
	if _, err := s.build(t.Context(), c); err == nil || !strings.Contains(err.Error(), "managed root") {
		t.Fatal("external reference accepted", err)
	}
	tls["certificate_path"] = cert
	if _, err := s.build(t.Context(), c); err != nil {
		t.Fatal("supported CA extension rejected", err)
	}
	b := platformBackup{Files: files}
	b.Root = root
	destination := t.TempDir()
	if err := relocateBackup(&c, b, destination); err != nil {
		t.Fatal(err)
	}
	if tls["certificate_path"] != filepath.ToSlash(filepath.Join(destination, rel)) {
		t.Fatal("CA was not relocated", tls)
	}
}

func TestValidationKeyTracksClientMaterial(t *testing.T) {
	root := t.TempDir()
	core, cert, key := filepath.Join(root, "core"), filepath.Join(root, "client.pem"), filepath.Join(root, "client.key")
	for _, path := range []string{core, cert, key} {
		if err := os.WriteFile(path, []byte("initial material"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := Object{"tls": Object{"client_certificate_path": cert, "client_key_path": key}}
	before, err := validationKey(core, config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("rotated key"), 0600); err != nil {
		t.Fatal(err)
	}
	after, err := validationKey(core, config)
	if err != nil || before == after {
		t.Fatal("client key rotation reused validation", err)
	}
}
