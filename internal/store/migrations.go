package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type migration struct {
	version int
	name    string
	up      func(*DB) error
}

var schemaMigrations = []migration{
	{version: 1, name: "core schema", up: migrateCoreSchema},
	{version: 2, name: "messages display_text column", up: migrateMessagesDisplayText},
	{version: 3, name: "messages fts", up: migrateMessagesFTS},
}

func (d *DB) ensureSchema() error {
	if _, err := d.sql.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at BIGINT NOT NULL
		)
	`); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	applied := map[int]bool{}
	rows, err := d.sql.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("load applied migrations: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("scan applied migration: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate applied migrations: %w", err)
	}

	for _, m := range schemaMigrations {
		if applied[m.version] {
			continue
		}
		if err := m.up(d); err != nil {
			return fmt.Errorf("apply migration %03d %s: %w", m.version, m.name, err)
		}
		if _, err := d.sql.Exec(
			`INSERT INTO schema_migrations(version, name, applied_at) VALUES($1, $2, $3)`,
			m.version,
			m.name,
			time.Now().UTC().Unix(),
		); err != nil {
			return fmt.Errorf("record migration %03d: %w", m.version, err)
		}
	}

	return nil
}

func migrateCoreSchema(d *DB) error {
	if _, err := d.sql.Exec(`
		CREATE TABLE IF NOT EXISTS chats (
			jid TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			name TEXT,
			last_message_ts BIGINT
		);

		CREATE TABLE IF NOT EXISTS contacts (
			jid TEXT PRIMARY KEY,
			phone TEXT,
			push_name TEXT,
			full_name TEXT,
			first_name TEXT,
			business_name TEXT,
			updated_at BIGINT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS groups (
			jid TEXT PRIMARY KEY,
			name TEXT,
			owner_jid TEXT,
			created_ts BIGINT,
			updated_at BIGINT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS group_participants (
			group_jid TEXT NOT NULL,
			user_jid TEXT NOT NULL,
			role TEXT,
			updated_at BIGINT NOT NULL,
			PRIMARY KEY (group_jid, user_jid),
			FOREIGN KEY (group_jid) REFERENCES groups(jid) ON DELETE CASCADE
		);

		CREATE TABLE IF NOT EXISTS contact_aliases (
			jid TEXT PRIMARY KEY,
			alias TEXT NOT NULL,
			notes TEXT,
			updated_at BIGINT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS contact_tags (
			jid TEXT NOT NULL,
			tag TEXT NOT NULL,
			updated_at BIGINT NOT NULL,
			PRIMARY KEY (jid, tag)
		);

		CREATE TABLE IF NOT EXISTS messages (
			id BIGSERIAL PRIMARY KEY,
			chat_jid TEXT NOT NULL,
			chat_name TEXT,
			msg_id TEXT NOT NULL,
			sender_jid TEXT,
			sender_name TEXT,
			ts BIGINT NOT NULL,
			from_me BOOLEAN NOT NULL DEFAULT FALSE,
			text TEXT,
			display_text TEXT,
			media_type TEXT,
			media_caption TEXT,
			filename TEXT,
			mime_type TEXT,
			direct_path TEXT,
			media_key BYTEA,
			file_sha256 BYTEA,
			file_enc_sha256 BYTEA,
			file_length BIGINT,
			local_path TEXT,
			downloaded_at BIGINT,
			UNIQUE(chat_jid, msg_id),
			FOREIGN KEY (chat_jid) REFERENCES chats(jid) ON DELETE CASCADE
		);

		CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(chat_jid, ts);
		CREATE INDEX IF NOT EXISTS idx_messages_ts ON messages(ts);
	`); err != nil {
		return fmt.Errorf("create tables: %w", err)
	}
	return nil
}

func migrateMessagesDisplayText(d *DB) error {
	hasDisplayText, err := d.tableHasColumn("messages", "display_text")
	if err != nil {
		return err
	}
	if hasDisplayText {
		return nil
	}
	if _, err := d.sql.Exec(`ALTER TABLE messages ADD COLUMN display_text TEXT`); err != nil {
		return fmt.Errorf("add display_text column: %w", err)
	}
	return nil
}

func migrateMessagesFTS(d *DB) error {
	// Add tsvector column if it doesn't exist yet.
	hasVec, err := d.tableHasColumn("messages", "search_vector")
	if err != nil {
		return err
	}

	if !hasVec {
		if _, err := d.sql.Exec(`ALTER TABLE messages ADD COLUMN search_vector TSVECTOR`); err != nil {
			return fmt.Errorf("add search_vector column: %w", err)
		}
		// Backfill existing rows.
		if _, err := d.sql.Exec(`
			UPDATE messages SET search_vector = to_tsvector('english',
				coalesce(text,'') || ' ' ||
				coalesce(display_text,'') || ' ' ||
				coalesce(media_caption,'') || ' ' ||
				coalesce(filename,'') || ' ' ||
				coalesce(chat_name,'') || ' ' ||
				coalesce(sender_name,'')
			)
		`); err != nil {
			return fmt.Errorf("backfill search_vector: %w", err)
		}
	}

	// GIN index for fast tsvector search.
	if _, err := d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_fts ON messages USING GIN(search_vector)`); err != nil {
		return fmt.Errorf("create gin index: %w", err)
	}

	// Trigger to keep search_vector up to date on insert/update.
	if _, err := d.sql.Exec(`
		CREATE OR REPLACE FUNCTION messages_search_vector_update() RETURNS TRIGGER AS $$
		BEGIN
			NEW.search_vector := to_tsvector('english',
				coalesce(NEW.text,'') || ' ' ||
				coalesce(NEW.display_text,'') || ' ' ||
				coalesce(NEW.media_caption,'') || ' ' ||
				coalesce(NEW.filename,'') || ' ' ||
				coalesce(NEW.chat_name,'') || ' ' ||
				coalesce(NEW.sender_name,'')
			);
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
	`); err != nil {
		return fmt.Errorf("create fts function: %w", err)
	}

	if _, err := d.sql.Exec(`DROP TRIGGER IF EXISTS messages_fts_update ON messages`); err != nil {
		return fmt.Errorf("drop old fts trigger: %w", err)
	}
	if _, err := d.sql.Exec(`
		CREATE TRIGGER messages_fts_update
		BEFORE INSERT OR UPDATE ON messages
		FOR EACH ROW EXECUTE FUNCTION messages_search_vector_update()
	`); err != nil {
		return fmt.Errorf("create fts trigger: %w", err)
	}

	d.ftsEnabled = true
	return nil
}

func (d *DB) tableExists(table string) (bool, error) {
	row := d.sql.QueryRow(
		`SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name=$1`,
		table,
	)
	var one int
	if err := row.Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (d *DB) tableHasColumn(table, column string) (bool, error) {
	row := d.sql.QueryRow(
		`SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name=$2`,
		table,
		strings.ToLower(column),
	)
	var one int
	if err := row.Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
