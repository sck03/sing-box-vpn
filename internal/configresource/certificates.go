// Package configresource visits external material in core configuration trees.
// It has no storage, filesystem, HTTP or runtime dependencies.
package configresource

import (
	"fmt"
	"slices"
)

// MapCertificates transforms TLS material paths, including listable CA paths
// and ECH material. An identity visitor performs no writes to the input tree.
// Other fields (log files, cache databases and sockets) are not certificates.
func MapCertificates(value any, visit func(path, field string) (string, error)) error {
	var walk func(any, string, string) error
	walk = func(value any, field, parent string) error {
		switch value := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(value))
			for key := range value {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			for _, key := range keys {
				name := key
				if field != "" {
					name = field + "." + key
				}
				if key == "certificate_path" || key == "key_path" || key == "client_certificate_path" || key == "client_key_path" || (parent == "ech" && key == "config_path") {
					next, changed, err := mapPaths(value[key], name, visit)
					if err != nil {
						return err
					}
					if changed {
						value[key] = next
					}
				} else if err := walk(value[key], name, key); err != nil {
					return err
				}
			}
		case []any:
			for i, item := range value {
				if err := walk(item, fmt.Sprintf("%s[%d]", field, i), parent); err != nil {
					return err
				}
			}
		case []map[string]any:
			for i, item := range value {
				if err := walk(item, fmt.Sprintf("%s[%d]", field, i), parent); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(value, "", "")
}

func mapPaths(value any, field string, visit func(string, string) (string, error)) (any, bool, error) {
	switch value := value.(type) {
	case string:
		if value == "" {
			return value, false, nil
		}
		next, err := visit(value, field)
		return next, next != value, err
	case []string:
		for i, path := range value {
			next, changed, err := mapPaths(path, fmt.Sprintf("%s[%d]", field, i), visit)
			if err != nil {
				return value, false, err
			}
			if changed {
				value[i] = next.(string)
			}
		}
	case []any:
		for i, path := range value {
			next, changed, err := mapPaths(path, fmt.Sprintf("%s[%d]", field, i), visit)
			if err != nil {
				return value, false, err
			}
			if changed {
				value[i] = next
			}
		}
	}
	// Core validation owns field types; a malformed value is not a file path.
	return value, false, nil
}
