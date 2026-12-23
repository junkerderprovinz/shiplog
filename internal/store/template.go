package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// TemplateOptions is what ShipLog keeps about the template Community
// Applications lists for a container, as option keys: those whose hint the
// user hid, and every one it has seen there. Seen is nil until the first look.
type TemplateOptions struct {
	Hidden, Seen []string
}

// TemplateOptions returns what is kept by container name.
func (s *Store) TemplateOptions() (map[string]TemplateOptions, error) {
	rows, err := s.db.Query(`SELECT name, hidden, seen FROM template_options`)
	if err != nil {
		return nil, fmt.Errorf("store: template options: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]TemplateOptions{}
	for rows.Next() {
		var name string
		var hidden, seen sql.NullString
		if err := rows.Scan(&name, &hidden, &seen); err != nil {
			return nil, fmt.Errorf("store: scan template options: %w", err)
		}
		o := TemplateOptions{}
		if o.Hidden, err = optionKeys(hidden); err == nil {
			o.Seen, err = optionKeys(seen)
		}
		if err != nil {
			return nil, fmt.Errorf("store: template options of %q: %w", name, err)
		}
		out[name] = o
	}
	return out, rows.Err()
}

func optionKeys(text sql.NullString) (keys []string, err error) {
	if text.Valid {
		err = json.Unmarshal([]byte(text.String), &keys)
	}
	return keys, err
}

// HideOptions keeps keys as the options of the named container whose hint
// stays hidden, in place of the earlier ones. None shows it again.
func (s *Store) HideOptions(name string, keys []string) error {
	return s.setOptions(name, "hidden", keys)
}

// SeeOptions keeps keys as the options seen in the named container's template.
func (s *Store) SeeOptions(name string, keys []string) error {
	return s.setOptions(name, "seen", keys)
}

func (s *Store) setOptions(name, column string, keys []string) error {
	var value any
	if keys != nil {
		b, err := json.Marshal(keys)
		if err != nil {
			return err
		}
		value = string(b)
	}
	if _, err := s.db.Exec(
		`INSERT INTO template_options (name, `+column+`) VALUES (?, ?)
		 ON CONFLICT(name) DO UPDATE SET `+column+` = excluded.`+column, name, value); err != nil {
		return fmt.Errorf("store: set %s template options of %q: %w", column, name, err)
	}
	return nil
}
