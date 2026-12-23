package inbox

import (
	"errors"
	"time"
)

// Keep reactions off the text timeline and out of the bot routing trigger.
// An empty emoji records a removal, so delayed deliveries cannot restore it.
const reactions = `
CREATE TABLE IF NOT EXISTS reactions (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    chat TEXT NOT NULL, id TEXT NOT NULL, message_seq INTEGER NOT NULL,
    sender TEXT NOT NULL, mine BOOLEAN NOT NULL, at INTEGER NOT NULL, emoji TEXT NOT NULL,
    UNIQUE(chat,id)
);
CREATE INDEX IF NOT EXISTS reaction_state ON reactions(message_seq,sender,seq DESC);
CREATE INDEX IF NOT EXISTS reaction_stream ON reactions(chat,seq);
CREATE TRIGGER IF NOT EXISTS forget_reactions AFTER DELETE ON messages BEGIN
    DELETE FROM reactions WHERE message_seq=old.seq;
END;
`

type Reaction struct {
	SenderName string    `json:"sender_name,omitempty"`
	Sender     string    `json:"sender_id"`
	Mine       bool      `json:"from_me"`
	Emoji      string    `json:"emoji"`
	At         time.Time `json:"at"`
}

type ReactionEvent struct {
	Reaction
	Seq     int64  `json:"cursor"`
	Chat    string `json:"chat_id"`
	ID      string `json:"id"`
	Target  string `json:"target_id"`
	Removed bool   `json:"removed"`
}

func (s *Store) SaveReaction(r ReactionEvent) (bool, error) {
	if r.Chat == "" || r.ID == "" || r.Target == "" || r.Sender == "" || r.At.IsZero() {
		return false, errors.New("missing reaction identity")
	}
	// Resolve the target and reject stale events in the same write. A
	// missing or revoked target cannot accept a reaction.
	result, err := s.Exec(`INSERT INTO reactions(chat,id,message_seq,sender,mine,at,emoji)
 SELECT chat,?,seq,?,?,?,? FROM messages m
 WHERE chat=? AND id=? AND NOT EXISTS (
    SELECT 1 FROM reactions r WHERE r.message_seq=m.seq AND r.sender=? AND r.at>?
 ) ON CONFLICT(chat,id) DO NOTHING`, r.ID, r.Sender, r.Mine, r.At.UnixMilli(), r.Emoji, r.Chat, r.Target, r.Sender, r.At.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) IncomingReactions(q Query) ([]ReactionEvent, error) {
	rows, err := s.Query(`SELECT r.seq,r.chat,r.id,m.id,r.sender,r.at,r.emoji,coalesce(c.name,'')
 FROM reactions r JOIN messages m ON m.seq=r.message_seq LEFT JOIN contacts c ON c.id=r.sender
 WHERE r.chat=? AND r.seq>? AND r.mine=0 AND (?='' OR r.sender=?) AND (?='' OR m.id=?)
 ORDER BY r.seq LIMIT 100`, q.Chat, q.After, q.Sender, q.Sender, q.Quote, q.Quote)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReactionEvent
	for rows.Next() {
		var r ReactionEvent
		var at int64
		if err := rows.Scan(&r.Seq, &r.Chat, &r.ID, &r.Target, &r.Sender, &at, &r.Emoji, &r.SenderName); err != nil {
			return nil, err
		}
		r.At = time.UnixMilli(at).UTC()
		r.Removed = r.Emoji == ""
		out = append(out, r)
	}
	return out, rows.Err()
}
