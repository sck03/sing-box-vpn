package manage

import (
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/sck03/sing-box-vpn/internal/certificates"
	"os"
	"path/filepath"
)

func validateBackupPairs(c PlatformConfig, root string, files map[string]string) error {
	b := platformBackup{Files: files}
	b.Root = root
	return validateArchivedPairs(c, b)
}

func validateArchivedPairs(c PlatformConfig, b platformBackup) error {
	return validateCertificatePairs(c, func(path string) ([]byte, error) {
		rel, err := filepath.Rel(b.Root, path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, errors.New("invalid certificate archive path")
		}
		data, ok := b.Files[filepath.ToSlash(rel)]
		if !ok {
			return nil, os.ErrNotExist
		}
		return os.ReadFile(data)
	})
}

func validateCertificatePairs(c PlatformConfig, read func(string) ([]byte, error)) error {
	pending := pendingCertificatePaths(c)
	pairs := [][2]string{{c.Listener.Certificate, c.Listener.Key}}
	for _, n := range c.App.Nodes {
		pairs = append(pairs, [2]string{n.TLS.Certificate, n.TLS.Key})
	}
	for _, p := range c.VPN.Profiles {
		pairs = append(pairs, [2]string{p.Certificate, p.Key})
	}
	for _, a := range c.Certificates {
		pairs = append(pairs, [2]string{a.Certificate, a.Key})
	}
	for _, pair := range pairs {
		if pair[0] == "" && pair[1] == "" {
			continue
		}
		cert, certErr := read(pair[0])
		key, keyErr := read(pair[1])
		if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) && pending[pair[0]] && pending[pair[1]] {
			continue
		}
		if certErr != nil {
			return certErr
		}
		if keyErr != nil {
			return keyErr
		}
		if _, e := tls.X509KeyPair(cert, key); e != nil {
			return fmt.Errorf("backup certificate pair: %w", e)
		}
	}
	return nil
}
func pendingCertificatePaths(c PlatformConfig) map[string]bool {
	pending := map[string]bool{}
	for _, a := range c.Certificates {
		if certificates.Automatic(a) {
			pending[a.Certificate], pending[a.Key] = true, true
		}
	}
	_ = mapPlatformCertificates(&c, func(path, _ string, used bool) (string, error) {
		if used {
			delete(pending, path)
		}
		return path, nil
	})
	for _, n := range c.App.Nodes {
		delete(pending, n.TLS.Certificate)
		delete(pending, n.TLS.Key)
	}
	return pending
}
func relocateBackup(c *PlatformConfig, b platformBackup, destination string) error {
	if err := validateArchivedPairs(*c, b); err != nil {
		return err
	}
	pending := pendingCertificatePaths(*c)
	return mapPlatformCertificates(c, func(path, _ string, _ bool) (string, error) {
		if path == "" {
			return "", nil
		}
		rel, err := filepath.Rel(b.Root, path)
		if err != nil || !filepath.IsLocal(rel) {
			return "", errors.New("certificate path escapes backup root")
		}
		rel = filepath.ToSlash(rel)
		if _, ok := b.Files[rel]; !ok && !pending[path] {
			return "", fmt.Errorf("backup is missing certificate %s", rel)
		}
		return filepath.ToSlash(filepath.Join(destination, filepath.FromSlash(rel))), nil
	})
}
