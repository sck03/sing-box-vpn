package configresource

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestCertificateReferencesAndReadOnlyVisits(t *testing.T) {
	config := map[string]any{"outbounds": []map[string]any{{"tls": map[string]any{
		"certificate_path": "ca.pem", "client_certificate_path": "client.pem", "client_key_path": "client.key",
		"ech": map[string]any{"config_path": "ech.pem"},
	}}}, "services": []any{map[string]any{"tls": map[string]any{"client_certificate_path": []any{"ca-a.pem", "ca-b.pem"}, "key_path": "server.key"}}},
		"experimental": map[string]any{"config_path": "keep.db"}}
	want := []string{"ca.pem", "client.pem", "client.key", "ech.pem", "ca-a.pem", "ca-b.pem", "server.key"}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			var paths []string
			err := MapCertificates(config, func(path, _ string) (string, error) { paths = append(paths, path); return path, nil })
			if err != nil || !reflect.DeepEqual(paths, want) {
				t.Errorf("paths=%v err=%v", paths, err)
			}
		})
	}
	workers.Wait()
	if err := MapCertificates(config, func(path, _ string) (string, error) { return "restored/" + path, nil }); err != nil {
		t.Fatal(err)
	}
	if config["experimental"].(map[string]any)["config_path"] != "keep.db" {
		t.Fatal("mapped an unrelated path")
	}
	_ = MapCertificates(config, func(path, _ string) (string, error) {
		if !strings.HasPrefix(path, "restored/") {
			t.Errorf("unmapped path %s", path)
		}
		return path, nil
	})
}
