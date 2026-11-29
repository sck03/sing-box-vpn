package manage

import (
	"errors"
	"fmt"
	"github.com/sck03/sing-box-vpn/internal/backuparchive"
	"github.com/sck03/sing-box-vpn/internal/domain"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (s *PlatformService) servePlatformBackup(w http.ResponseWriter, r *http.Request, actor string) {
	if r.Method != "POST" {
		apiFailure(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", false)
		return
	}
	if !s.backupBusy.CompareAndSwap(false, true) {
		w.Header().Set("Retry-After", "5")
		apiFailure(w, http.StatusTooManyRequests, "backup_busy", "another backup or restore is running", true)
		return
	}
	defer s.backupBusy.Store(false)
	controller := http.NewResponseController(w)
	if err := controller.SetReadDeadline(time.Now().Add(3 * time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		platformError(w, err)
		return
	}
	if err := controller.SetWriteDeadline(time.Now().Add(3 * time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		platformError(w, err)
		return
	}
	var v backupRequest
	defer v.Close()
	if err := readBackupRequest(w, r, &v); err != nil {
		platformError(w, err)
		return
	}
	var submission domain.TaskSubmission
	if v.Apply {
		var err error
		submission, err = taskSubmission(r, actor, struct {
			Digest   string `json:"backup_digest"`
			Password string `json:"password"`
			Revision int64  `json:"revision"`
		}{v.Digest, v.Password, v.Revision})
		if err != nil {
			platformError(w, err)
			return
		}
		id, err := s.Store.SubmittedTask(r.Context(), submission)
		if err != nil {
			platformError(w, err)
			return
		}
		if id != 0 {
			restoreTaskResponse(w, id)
			return
		}
	}
	if r.URL.Path == "/api/backup" {
		file, err := os.CreateTemp(s.Root, ".backup-download-*")
		if err != nil {
			platformError(w, err)
			return
		}
		defer func() { file.Close(); os.Remove(file.Name()) }()
		err = s.BackupTo(r.Context(), file, []byte(v.Password))
		if err != nil {
			platformError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sing-box-vpn-v%d.sbvpn"`, backuparchive.Schema))
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			platformError(w, err)
			return
		}
		_, _ = io.Copy(w, file)
		return
	}
	b, err := backuparchive.ReadFrom(v.Backup, []byte(v.Password))
	if err != nil {
		platformError(w, err)
		return
	}
	defer b.Close()
	stage, err := os.MkdirTemp(s.Root, ".restore-inspect-")
	if err != nil {
		platformError(w, err)
		return
	}
	defer os.RemoveAll(stage)
	c, summary, err := inspectBackupDatabase(r.Context(), filepath.Join(stage, "snapshot.db"), b.Database)
	if err != nil {
		platformError(w, err)
		return
	}
	if !v.Apply {
		state, err := s.Store.State(r.Context())
		if err != nil {
			platformError(w, err)
			return
		}
		previewConfig := c
		if err = relocateBackup(&previewConfig, b, stage); err == nil {
			for path, data := range b.Files {
				if err = atomicCopy(filepath.Join(stage, filepath.FromSlash(path)), data); err != nil {
					break
				}
			}
		}
		if err == nil {
			err = previewConfig.Validate()
		}
		if err != nil {
			platformError(w, err)
			return
		}
		summary["mode"] = "same-host configuration restore; current accounts, usage, credentials, administrators and revocations are retained"
		summary["created"] = b.Created
		summary["revision"] = state.Revision
		summary["backup_digest"] = v.Digest
		jsonResponse(w, summary)
		return
	}
	destination, err := os.MkdirTemp(filepath.Join(s.Root, "certificates"), "restored-")
	if err != nil {
		_ = os.MkdirAll(filepath.Join(s.Root, "certificates"), 0700)
		destination, err = os.MkdirTemp(filepath.Join(s.Root, "certificates"), "restored-")
	}
	if err != nil {
		platformError(w, err)
		return
	}
	if err = relocateBackup(&c, b, destination); err == nil {
		for path, data := range b.Files {
			if err = atomicCopy(filepath.Join(destination, filepath.FromSlash(path)), data); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = AtomicBytes(filepath.Join(destination, ".managed-material"), []byte("sing-box-vpn restored certificates\n"), 0600)
	}
	if err == nil {
		var id int64
		id, err = s.QueueApply(r.Context(), c, v.Revision, submission)
		if err == nil {
			restoreTaskResponse(w, id)
			return
		}
	}
	_ = os.RemoveAll(destination)
	platformError(w, err)
}

func restoreTaskResponse(w http.ResponseWriter, id int64) {
	jsonResponse(w, Object{"task_id": id, "ledger": "current ledger and revocations retained"})
}
