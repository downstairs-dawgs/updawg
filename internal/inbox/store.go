package inbox

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed routing.sql
var routing string

type Store struct {
	*sql.DB
	Dir, Name string
	Demo      bool
}

func CheckName(name string) error {
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`).MatchString(name) {
		return errors.New("use a context name with 1–48 letters, digits, underscores or hyphens")
	}
	return nil
}
func Active(root string) (string, error) {
	b, e := os.ReadFile(filepath.Join(root, "active"))
	if e != nil {
		return "", errors.New("select a context with -C or create one with config init")
	}
	return string(b), nil
}
func Select(root, name string) error {
	if e := CheckName(name); e != nil {
		return e
	}
	if _, e := os.Stat(filepath.Join(root, "contexts", name, "mode")); e != nil {
		return errors.New("unknown context")
	}
	f, e := os.CreateTemp(root, "active-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(name)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(root, "active"))
}
func Create(root, name string, demo bool) error {
	if e := CheckName(name); e != nil {
		return e
	}
	dir := filepath.Join(root, "contexts", name)
	if e := os.MkdirAll(filepath.Dir(dir), 0700); e != nil {
		return e
	}
	if e := os.Mkdir(dir, 0700); e != nil {
		return fmt.Errorf("create context: %w", e)
	}
	mode := "whatsapp"
	if demo {
		mode = "demo"
	}
	if e := os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0600); e != nil {
		return e
	}
	if _, e := os.Stat(filepath.Join(root, "active")); os.IsNotExist(e) {
		return Select(root, name)
	}
	return nil
}
func Open(root, name string) (*Store, error) {
	if e := CheckName(name); e != nil {
		return nil, e
	}
	dir := filepath.Join(root, "contexts", name)
	mode, e := os.ReadFile(filepath.Join(dir, "mode"))
	if e != nil {
		return nil, errors.New("unknown context")
	}
	if string(mode) != "whatsapp" && string(mode) != "demo" {
		return nil, errors.New("invalid context mode")
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "archive.db"))
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=5000;
 PRAGMA journal_mode=WAL;
 CREATE TABLE IF NOT EXISTS messages (
 seq INTEGER PRIMARY KEY AUTOINCREMENT, chat TEXT NOT NULL, id TEXT NOT NULL,
 sender TEXT NOT NULL, mine BOOLEAN NOT NULL, at INTEGER NOT NULL,
 body TEXT NOT NULL, quote TEXT NOT NULL, UNIQUE(chat,id));
 CREATE INDEX IF NOT EXISTS timeline ON messages(chat,at DESC,seq DESC);
 CREATE VIRTUAL TABLE IF NOT EXISTS search USING fts5(body);
 CREATE TRIGGER IF NOT EXISTS index_body AFTER INSERT ON messages BEGIN
 INSERT INTO search(rowid,body) VALUES(new.seq,new.body); END;
 CREATE TRIGGER IF NOT EXISTS forget_body AFTER DELETE ON messages BEGIN
 DELETE FROM search WHERE rowid=old.seq; END;
 CREATE TABLE IF NOT EXISTS contacts(id TEXT PRIMARY KEY,name TEXT NOT NULL,source TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS aliases(name TEXT PRIMARY KEY,chat TEXT NOT NULL);
 ` + routing + reactions)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Store{db, dir, name, string(mode) == "demo"}, nil
}

type Message struct {
	SenderName string     `json:"sender_name,omitempty"`
	Reactions  []Reaction `json:"reactions"`
	Seq        int64      `json:"cursor"`
	Chat       string     `json:"chat_id"`
	ID         string     `json:"id"`
	Sender     string     `json:"sender_id"`
	Mine       bool       `json:"from_me"`
	At         time.Time  `json:"at"`
	Text       string     `json:"text"`
	Quote      string     `json:"reply_to,omitempty"`
}

func (s *Store) Save(m Message) (bool, error) {
	seq, err := insertMessage(s, m)
	return seq != 0, err
}

func insertMessage(db interface {
	Exec(string, ...any) (sql.Result, error)
}, m Message) (int64, error) {
	if m.Chat == "" || m.ID == "" || m.Sender == "" || m.At.IsZero() {
		return 0, errors.New("missing message identity")
	}
	// Never allow a group event to satisfy the direct-message trigger.
	if m.Chat == m.Sender && strings.HasSuffix(m.Chat, "@g.us") {
		return 0, errors.New("missing participant")
	}
	r, e := db.Exec(`INSERT INTO messages(chat,id,sender,mine,at,body,quote) VALUES(?,?,?,?,?,?,?) ON CONFLICT(chat,id) DO NOTHING`, m.Chat, m.ID, m.Sender, m.Mine, m.At.UnixMilli(), m.Text, m.Quote)
	if e != nil {
		return 0, e
	}
	n, e := r.RowsAffected()
	if e != nil || n == 0 {
		return 0, e
	}
	return r.LastInsertId()
}

type Query struct {
	Chat, ID, Search, Sender, Quote string
	Recent, Incoming, Asc           bool
	After                           int64
	Limit                           int
}

func (s *Store) List(q Query) ([]Message, error) {
	if q.Limit < 1 || q.Limit > 100 {
		return nil, errors.New("limit must be 1–100")
	}
	stmt := "SELECT seq,chat,id,sender,mine,at,body,quote FROM messages m WHERE seq>?"
	args := []any{q.After}
	for _, p := range [][2]string{{"chat", q.Chat}, {"id", q.ID}, {"sender", q.Sender}, {"quote", q.Quote}} {
		if p[1] != "" {
			stmt += " AND " + p[0] + "=?"
			args = append(args, p[1])
		}
	}
	if q.Search != "" {
		stmt += " AND seq IN (SELECT rowid FROM search WHERE search MATCH ?)"
		args = append(args, `"`+strings.ReplaceAll(q.Search, `"`, `""`)+`"`)
	}
	if q.Recent {
		stmt += " AND seq=(SELECT seq FROM messages WHERE chat=m.chat ORDER BY at DESC,seq DESC LIMIT 1)"
	}
	order := "m.at DESC,m.seq DESC"
	if q.Incoming {
		stmt += " AND mine=0"
		order = "m.seq"
	}
	// Page messages before joining reactions so a popular message still
	// counts as one result. Select the latest event before hiding removals.
	stmt = "WITH page AS (" + stmt + " ORDER BY " + order + ` LIMIT ?)
 SELECT m.*,coalesce(r.sender,''),coalesce(r.mine,0),coalesce(r.at,0),coalesce(r.emoji,''),
 coalesce(author.name,''),coalesce(reactor.name,'')
 FROM page m LEFT JOIN reactions r ON r.message_seq=m.seq AND r.emoji!=''
 AND r.seq=(SELECT max(seq) FROM reactions WHERE message_seq=m.seq AND sender=r.sender)
 LEFT JOIN contacts author ON author.id=m.sender
 LEFT JOIN contacts reactor ON reactor.id=r.sender
 ORDER BY ` + order + ",r.seq"
	rows, e := s.Query(stmt, append(args, q.Limit)...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var at, reactionAt int64
		var reaction Reaction
		if e := rows.Scan(&m.Seq, &m.Chat, &m.ID, &m.Sender, &m.Mine, &at, &m.Text, &m.Quote, &reaction.Sender, &reaction.Mine, &reactionAt, &reaction.Emoji, &m.SenderName, &reaction.SenderName); e != nil {
			return nil, e
		}
		if len(out) == 0 || out[len(out)-1].Seq != m.Seq {
			m.At = time.UnixMilli(at).UTC()
			m.Reactions = []Reaction{}
			out = append(out, m)
		}
		if reaction.Emoji != "" {
			reaction.At = time.UnixMilli(reactionAt).UTC()
			last := &out[len(out)-1]
			last.Reactions = append(last.Reactions, reaction)
		}
	}
	if q.Asc {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, rows.Err()
}

// ChatIDs filters before paging and never loads message bodies.
func (s *Store) ChatIDs(query string, asc bool, limit int) ([]string, error) {
	order := "DESC"
	if asc {
		order = "ASC"
	}
	rows, err := s.Query(`SELECT chat FROM messages m WHERE instr(chat,?)>0
 AND seq=(SELECT seq FROM messages WHERE chat=m.chat ORDER BY at DESC,seq DESC LIMIT 1)
 ORDER BY at `+order+`, seq `+order+` LIMIT ?`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) Resolve(target string, group bool) (string, error) {
	name := strings.TrimLeft(target, "@#")
	var id string
	err := s.QueryRow("SELECT chat FROM aliases WHERE name=? UNION SELECT chat FROM messages WHERE chat=? LIMIT 1", name, target).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("resolve target: %w", err)
	}
	if group != strings.HasSuffix(id, "@g.us") {
		return "", errors.New("wrong chat type")
	}
	return id, nil
}
func (s *Store) Pin(name, id string, group bool) error {
	if e := CheckName(name); e != nil {
		return e
	}
	resolved, e := s.Resolve(id, group)
	if e != nil && !group {
		// A participant may have reacted in a group without a prior DM.
		e = s.QueryRow(`SELECT sender FROM messages WHERE sender=? AND mine=0
 UNION SELECT sender FROM reactions WHERE sender=? AND mine=0 LIMIT 1`, id, id).Scan(&resolved)
	}
	if e != nil {
		return e
	}
	if group != strings.HasSuffix(resolved, "@g.us") {
		return errors.New("wrong chat type")
	}
	_, e = s.Exec("INSERT INTO aliases VALUES(?,?)", name, resolved)
	return e
}
