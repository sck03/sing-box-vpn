package manage

import (
	"slices"

	"github.com/sck03/sing-box-vpn/internal/configresource"
)

// The same reference graph drives backups, relocation, GC, root validation and
// usage labels. Registry-only material is retained but is not an active use.
func mapPlatformCertificates(c *PlatformConfig, visit func(path, owner string, used bool) (string, error)) error {
	pair := func(cert, key *string, owner string, used bool) error {
		for _, path := range []*string{cert, key} {
			if *path == "" {
				continue
			}
			next, err := visit(*path, owner, used)
			if err != nil {
				return err
			}
			if next != *path {
				*path = next
			}
		}
		return nil
	}
	if err := pair(&c.Listener.Certificate, &c.Listener.Key, "独立订阅", c.Listener.Enabled); err != nil {
		return err
	}
	for i := range c.App.Nodes {
		n := &c.App.Nodes[i]
		if err := pair(&n.TLS.Certificate, &n.TLS.Key, n.ID, !n.Disabled); err != nil {
			return err
		}
	}
	for name, profile := range c.VPN.Profiles {
		before := profile
		if err := pair(&profile.Certificate, &profile.Key, "vpngate/"+name, true); err != nil {
			return err
		}
		if profile.Certificate != before.Certificate || profile.Key != before.Key {
			c.VPN.Profiles[name] = profile
		}
	}
	for i := range c.Certificates {
		a := &c.Certificates[i]
		if err := pair(&a.Certificate, &a.Key, "证书/"+a.ID, false); err != nil {
			return err
		}
	}
	a := &c.App.Advanced
	for _, group := range []struct {
		name  string
		value any
	}{
		{"DNS", a.DNS}, {"出站", a.Outbounds}, {"端点", a.Endpoints}, {"服务", a.Services},
	} {
		if err := configresource.MapCertificates(group.value, func(path, field string) (string, error) {
			return visit(path, group.name+"/"+field, true)
		}); err != nil {
			return err
		}
	}
	return nil
}

func certificatePaths(c PlatformConfig) []string {
	paths := map[string]bool{}
	_ = mapPlatformCertificates(&c, func(path, _ string, _ bool) (string, error) {
		paths[path] = true
		return path, nil
	})
	result := make([]string, 0, len(paths))
	for path := range paths {
		result = append(result, path)
	}
	slices.Sort(result)
	return result
}
