package inbox

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

const RexSignature = "`[rex]`"

var address = regexp.MustCompile(`(?i)^(?:(?:hey|hi|hello)[, ]+)?@?rex(?:$|[[:space:],.!?:]+)`)
var tag = regexp.MustCompile(`@[0-9]+\b`)

func Participant(id string) bool {
	user, server, _ := strings.Cut(id, "@")
	return user != "" && (server == "s.whatsapp.net" || server == "lid")
}

// GroupText keeps WhatsApp mention numbers out of the model's input.
func GroupText(body string) string {
	text := strings.TrimSpace(address.ReplaceAllString(strings.TrimSpace(body), ""))
	return tag.ReplaceAllString(text, "@member")
}

// ReceiveGroup is only for incoming events. Local sends and imports use Save.
func (s *Store) ReceiveGroup(m Message, mentioned bool) (bool, error) {
	if !strings.HasSuffix(m.Chat, "@g.us") || !Participant(m.Sender) {
		return false, errors.New("invalid group or participant")
	}
	tx, err := s.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	seq, err := insertMessage(tx, m)
	if err != nil || seq == 0 {
		return false, err
	}
	if err = routeGroup(tx, seq, m, mentioned); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func signed(text string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(text, RexSignature) || strings.HasPrefix(text, "[rex]")
}

func routeGroup(tx *sql.Tx, seq int64, m Message, mentioned bool) error {
	body := strings.TrimSpace(m.Text)
	if signed(body) || body == "" {
		return nil
	}
	if !mentioned && !address.MatchString(body) {
		if m.Quote == "" {
			return nil
		}
		var parent string
		err := tx.QueryRow("SELECT body FROM messages WHERE chat=? AND id=? AND mine=1", m.Chat, m.Quote).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !signed(parent) {
			return nil
		}
	}
	var bot string
	err := tx.QueryRow("SELECT bot FROM bindings WHERE chat=? AND since<=?", m.Chat, m.At.UnixMilli()).Scan(&bot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	text := GroupText(body)
	if mentioned {
		text = strings.TrimSpace(strings.TrimPrefix(text, "@member"))
	}
	switch text {
	case "/stop", "/new":
		// Mine comes from the linked device envelope, never a name or quote.
		if !m.Mine {
			return nil
		}
		if _, err = tx.Exec("UPDATE jobs SET state='cancelled' WHERE chat=? AND state IN ('pending','running')", m.Chat); err != nil {
			return err
		}
		if text == "/new" {
			_, err = tx.Exec("UPDATE bindings SET thread='' WHERE chat=?", m.Chat)
		}
		return err
	default:
		// An unmarked responder may quote every answer. Bound the burst per peer.
		const burst = 5
		at := m.At.UnixMilli()
		_, err = tx.Exec(`INSERT INTO jobs(seq,chat,bot)
 SELECT ?,?,? WHERE (
   SELECT count(*) FROM messages m JOIN jobs j USING(seq)
   WHERE m.chat=? AND m.sender=? AND m.at>? AND m.at<=?
 ) < ?`, seq, m.Chat, bot, m.Chat, m.Sender, at-30000, at, burst)
		return err
	}
}
