package manage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreSubmissionReusesReceiptBeforeStaging(t *testing.T) {
	root, core, _ := appFixture(t)
	s, _, _ := platformFixture(t, root, core)
	password := "restore-receipt-password"
	data, err := s.Backup(t.Context(), []byte(password))
	if err != nil {
		t.Fatal(err)
	}
	preview := httptest.NewRecorder()
	s.servePlatformBackup(preview, multipartRestoreRequest(t, data, map[string]string{"password": password}), "admin")
	var value struct {
		Digest string `json:"backup_digest"`
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &value); err != nil || preview.Code != 200 || len(value.Digest) != 64 {
		t.Fatal(preview.Body.String(), err)
	}
	submit := func(backup []byte, digest, secret string) *httptest.ResponseRecorder {
		t.Helper()
		r := multipartRestoreRequest(t, backup, map[string]string{"password": secret, "apply": "true", "revision": "1", "backup_digest": digest})
		r.Header.Set("Idempotency-Key", "restore-receipt-0000000001")
		w := httptest.NewRecorder()
		s.servePlatformBackup(w, r, "admin")
		return w
	}
	first := submit(data, value.Digest, password)
	if first.Code != http.StatusOK {
		t.Fatal(first.Code, first.Body.String())
	}
	dirs, err := os.ReadDir(filepath.Join(root, "certificates"))
	if err != nil {
		t.Fatal(err)
	}
	retry := submit(data, value.Digest, password)
	if retry.Code != 200 || retry.Body.String() != first.Body.String() {
		t.Fatal("retry lost original task", retry.Code, retry.Body.String())
	}
	after, err := os.ReadDir(filepath.Join(root, "certificates"))
	if err != nil || len(after) != len(dirs) {
		t.Fatal("retry staged duplicate material", err)
	}
	if w := submit(data, value.Digest, "different-password"); w.Code != http.StatusConflict {
		t.Fatal("key accepted changed password", w.Code, w.Body.String())
	}
	changed := append(append([]byte{}, data...), 0)
	hash := sha256.Sum256(changed)
	if w := submit(changed, hex.EncodeToString(hash[:]), password); w.Code != http.StatusConflict {
		t.Fatal("key accepted changed archive", w.Code, w.Body.String())
	}
	if w := submit(changed, value.Digest, password); w.Code == http.StatusOK {
		t.Fatal("apply accepted a file other than the preview")
	}
}
