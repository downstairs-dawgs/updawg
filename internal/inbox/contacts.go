package inbox

import (
	"database/sql"
	"errors"
)

// Names are display hints. Only explicitly pinned aliases can route messages.
type Contact struct {
	ID     string `json:"sender_id"`
	Name   string `json:"name,omitempty"`
	Source string `json:"source,omitempty"`
}

func (s *Store) Senders(chat string) ([]string, error) {
	rows, err := s.Query(`SELECT sender FROM messages WHERE mine=0 AND (?='' OR chat=?)
 UNION SELECT sender FROM reactions WHERE mine=0 AND (?='' OR chat=?) ORDER BY sender`, chat, chat, chat, chat)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) SaveContacts(contacts []Contact) error {
	tx, err := s.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range contacts {
		if c.Name == "" {
			_, err = tx.Exec("DELETE FROM contacts WHERE id=?", c.ID)
		} else {
			_, err = tx.Exec(`INSERT INTO contacts(id,name,source) VALUES(?,?,?)
    ON CONFLICT(id) DO UPDATE SET name=excluded.name,source=excluded.source`, c.ID, c.Name, c.Source)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Contact(id string) (Contact, error) {
	c := Contact{ID: id}
	err := s.QueryRow("SELECT name,source FROM contacts WHERE id=?", id).Scan(&c.Name, &c.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	return c, err
}

func (s *Store) Alias(name string) (string, error) {
	var id string
	err := s.QueryRow("SELECT chat FROM aliases WHERE name=?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
