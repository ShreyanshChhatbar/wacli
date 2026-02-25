package store

import (
	"fmt"
	"strings"
	"time"
)

type SearchMessagesParams struct {
	Query   string
	ChatJID string
	From    string
	Limit   int
	Before  *time.Time
	After   *time.Time
	Type    string
}

func (d *DB) SearchMessages(p SearchMessagesParams) ([]Message, error) {
	if strings.TrimSpace(p.Query) == "" {
		return nil, fmt.Errorf("query is required")
	}
	if p.Limit <= 0 {
		p.Limit = 50
	}
	// PostgreSQL always has tsvector FTS.
	return d.searchFTS(p)
}

func (d *DB) searchFTS(p SearchMessagesParams) ([]Message, error) {
	args := []interface{}{p.Query}
	argIdx := 2

	query := `
		SELECT m.chat_jid, COALESCE(c.name,''), m.msg_id, COALESCE(m.sender_jid,''), m.ts, m.from_me,
		       COALESCE(m.text,''), COALESCE(m.display_text,''), COALESCE(m.media_type,''),
		       ts_headline('english', COALESCE(m.text, m.display_text, ''), plainto_tsquery('english', $1), 'MaxWords=12, MinWords=4')
		FROM messages m
		LEFT JOIN chats c ON c.jid = m.chat_jid
		WHERE m.search_vector @@ plainto_tsquery('english', $1)`

	query, args, argIdx = applyMessageFilters(query, args, argIdx, p)
	query += fmt.Sprintf(` ORDER BY ts_rank(m.search_vector, plainto_tsquery('english', $1)) DESC LIMIT $%d`, argIdx)
	args = append(args, p.Limit)
	return d.scanMessages(query, args...)
}

// searchLIKE is a fallback used in tests where tsvector may not be set up.
func (d *DB) searchLIKE(p SearchMessagesParams) ([]Message, error) {
	args := []interface{}{}
	argIdx := 1
	needle := "%" + p.Query + "%"

	query := fmt.Sprintf(`
		SELECT m.chat_jid, COALESCE(c.name,''), m.msg_id, COALESCE(m.sender_jid,''), m.ts, m.from_me,
		       COALESCE(m.text,''), COALESCE(m.display_text,''), COALESCE(m.media_type,''), ''
		FROM messages m
		LEFT JOIN chats c ON c.jid = m.chat_jid
		WHERE (m.text ILIKE $%d OR m.display_text ILIKE $%d OR m.media_caption ILIKE $%d OR m.filename ILIKE $%d OR COALESCE(m.chat_name,'') ILIKE $%d OR COALESCE(m.sender_name,'') ILIKE $%d OR COALESCE(c.name,'') ILIKE $%d)`,
		argIdx, argIdx, argIdx, argIdx, argIdx, argIdx, argIdx)
	args = append(args, needle)
	argIdx++

	query, args, argIdx = applyMessageFilters(query, args, argIdx, p)
	query += fmt.Sprintf(" ORDER BY m.ts DESC LIMIT $%d", argIdx)
	args = append(args, p.Limit)
	return d.scanMessages(query, args...)
}

func applyMessageFilters(query string, args []interface{}, argIdx int, p SearchMessagesParams) (string, []interface{}, int) {
	if strings.TrimSpace(p.ChatJID) != "" {
		query += fmt.Sprintf(" AND m.chat_jid = $%d", argIdx)
		args = append(args, p.ChatJID)
		argIdx++
	}
	if strings.TrimSpace(p.From) != "" {
		query += fmt.Sprintf(" AND m.sender_jid = $%d", argIdx)
		args = append(args, p.From)
		argIdx++
	}
	if p.After != nil {
		query += fmt.Sprintf(" AND m.ts > $%d", argIdx)
		args = append(args, unix(*p.After))
		argIdx++
	}
	if p.Before != nil {
		query += fmt.Sprintf(" AND m.ts < $%d", argIdx)
		args = append(args, unix(*p.Before))
		argIdx++
	}
	if strings.TrimSpace(p.Type) != "" {
		query += fmt.Sprintf(" AND COALESCE(m.media_type,'') = $%d", argIdx)
		args = append(args, p.Type)
		argIdx++
	}
	return query, args, argIdx
}
