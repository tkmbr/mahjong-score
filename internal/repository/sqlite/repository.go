package sqlite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/tkmbr/mahjong-score/internal/domain"
	_ "modernc.org/sqlite"
)

type Repository struct {
	db *sql.DB
}

func Open(path string) (*Repository, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	options := url.Values{"_pragma": {"busy_timeout(5000)", "foreign_keys(1)"}}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: options.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	repository := &Repository{db: db}
	if err := repository.initializeSchema(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable SQLite WAL: %w", err)
	}
	return repository, nil
}

func (r *Repository) Close() error {
	return r.db.Close()
}

func (r *Repository) Backup(ctx context.Context, destination string) error {
	_, err := r.db.ExecContext(ctx, "VACUUM INTO ?", destination)
	return err
}

func (r *Repository) initializeSchema(ctx context.Context) error {
	const schemaVersion = 3
	const schema = `
CREATE TABLE sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	played_at TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE games (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	rule_revision TEXT,
	rule_path TEXT,
	rule_title TEXT,
	created_at TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX games_by_session ON games(session_id, created_at);

CREATE TABLE players (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL
);
CREATE TABLE game_requests (
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	request_id TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	response BLOB NOT NULL,
	PRIMARY KEY (session_id, request_id)
);
CREATE TRIGGER game_added AFTER INSERT ON games BEGIN
	UPDATE sessions SET version = version + 1 WHERE id = NEW.session_id;
END;
CREATE TRIGGER game_changed AFTER UPDATE ON games BEGIN
	UPDATE sessions SET version = version + 1 WHERE id = NEW.session_id;
END;
CREATE TRIGGER game_removed AFTER DELETE ON games BEGIN
	UPDATE sessions SET version = version + 1 WHERE id = OLD.session_id;
END;
CREATE TABLE game_results (
	game_id INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	player_id TEXT NOT NULL REFERENCES players(id),
	player_name TEXT NOT NULL,
	score INTEGER NOT NULL,
	UNIQUE (game_id, player_id),
	PRIMARY KEY (game_id, position)
);`
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return tx.Commit()
	}
	if version != 0 {
		return fmt.Errorf("unsupported database schema version %d (expected %d)", version, schemaVersion)
	}
	var tables int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name NOT GLOB 'sqlite_*'
	`).Scan(&tables); err != nil {
		return err
	}
	if tables > 0 {
		return fmt.Errorf("unversioned database already contains tables; use a new v%d database", schemaVersion)
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("initialize database schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CreateSession(ctx context.Context, session domain.Session) (domain.Session, error) {
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (name, played_at) VALUES (?, ?)`,
		session.Name, session.PlayedAt.Format(time.RFC3339),
	)
	if err != nil {
		return domain.Session{}, err
	}
	session.Version = 1
	session.ID, err = result.LastInsertId()
	return session, err
}

func (r *Repository) ListSessions(ctx context.Context) ([]domain.Session, error) {
	return listSessions(ctx, r.db)
}

type reader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func listSessions(ctx context.Context, q reader) ([]domain.Session, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name, played_at, version FROM sessions ORDER BY played_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]domain.Session, 0)
	for rows.Next() {
		var session domain.Session
		var playedAt string
		if err := rows.Scan(&session.ID, &session.Name, &playedAt, &session.Version); err != nil {
			return nil, err
		}
		session.PlayedAt, err = time.Parse(time.RFC3339, playedAt)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (r *Repository) UpdateSession(ctx context.Context, session domain.Session) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		`UPDATE sessions SET name = ?, played_at = ?, version = version + 1 WHERE id = ? AND version = ?`,
		session.Name, session.PlayedAt.Format(time.RFC3339), session.ID, session.Version,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *Repository) DeleteSession(ctx context.Context, sessionID, version int64) (bool, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND version = ?`, sessionID, version)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *Repository) CreateGame(ctx context.Context, game domain.Game) (domain.Game, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Game{}, err
	}
	defer tx.Rollback()

	game.Results = append([]domain.Result(nil), game.Results...)
	game.Version = 1
	payload, err := json.Marshal(game)
	if err != nil {
		return domain.Game{}, err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(payload))
	if game.RequestID != "" {
		var savedHash string
		var saved []byte
		err = tx.QueryRowContext(ctx, `SELECT fingerprint,response FROM game_requests WHERE session_id=? AND request_id=?`, game.SessionID, game.RequestID).Scan(&savedHash, &saved)
		if err == nil {
			if fingerprint != savedHash {
				return domain.Game{}, domain.ErrConflict
			}
			var previous domain.Game
			err = json.Unmarshal(saved, &previous)
			return previous, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.Game{}, err
		}
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=?)`, game.SessionID).Scan(&exists); err != nil {
		return domain.Game{}, err
	}
	if !exists {
		return domain.Game{}, domain.ErrConflict
	}
	game.CreatedAt = time.Now().UTC().Truncate(time.Second)
	revision, rulePath, title := citationValues(game.RuleCitation)
	result, err := tx.ExecContext(ctx,
		`INSERT INTO games (session_id, rule_revision, rule_path, rule_title, created_at) VALUES (?, ?, ?, ?, ?)`,
		game.SessionID, revision, rulePath, title, game.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return domain.Game{}, err
	}
	game.ID, err = result.LastInsertId()
	if err != nil {
		return domain.Game{}, err
	}

	if err := writeResults(ctx, tx, game.ID, game.Results); err != nil {
		return domain.Game{}, err
	}
	if game.RequestID != "" {
		response, err := json.Marshal(game)
		if err != nil {
			return domain.Game{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO game_requests VALUES(?,?,?,?)`, game.SessionID, game.RequestID, fingerprint, response); err != nil {
			return domain.Game{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.Game{}, err
	}
	return game, nil
}

func (r *Repository) ListGames(ctx context.Context, sessionID int64) ([]domain.Game, error) {
	return listGames(ctx, r.db, sessionID)
}

func listGames(ctx context.Context, q reader, sessionID int64) ([]domain.Game, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT g.id, g.version, r.player_id, g.created_at, g.rule_revision, g.rule_path, g.rule_title, r.player_name, r.score
		FROM games g
		JOIN game_results r ON r.game_id = g.id
		WHERE g.session_id = ?
		ORDER BY g.created_at ASC, g.id ASC, r.position ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	games := make([]domain.Game, 0)
	for rows.Next() {
		var gameID, version int64
		var createdAt string
		var revision, rulePath, title sql.NullString
		var result domain.Result
		if err := rows.Scan(&gameID, &version, &result.PlayerID, &createdAt, &revision, &rulePath, &title, &result.PlayerName, &result.Score); err != nil {
			return nil, err
		}
		if len(games) == 0 || games[len(games)-1].ID != gameID {
			parsed, err := time.Parse(time.RFC3339, createdAt)
			if err != nil {
				return nil, err
			}
			games = append(games, domain.Game{
				ID:           gameID,
				Version:      version,
				SessionID:    sessionID,
				RuleCitation: citationFromValues(revision, rulePath, title),
				CreatedAt:    parsed,
			})
		}
		game := &games[len(games)-1]
		game.Results = append(game.Results, result)
	}
	return games, rows.Err()
}

func (r *Repository) UpdateGame(ctx context.Context, game *domain.Game) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var version int64
	var created string
	if err := tx.QueryRowContext(ctx,
		`SELECT version, created_at FROM games WHERE id = ? AND session_id = ?`, game.ID, game.SessionID,
	).Scan(&version, &created); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if version != game.Version {
		return false, domain.ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM game_results WHERE game_id = ?`, game.ID); err != nil {
		return false, err
	}
	createdAt, err := time.Parse(time.RFC3339, created)
	if err != nil {
		return false, err
	}
	revision, rulePath, title := citationValues(game.RuleCitation)
	if _, err := tx.ExecContext(ctx, `
		UPDATE games SET version = version + 1, rule_revision = ?, rule_path = ?, rule_title = ?
		WHERE id = ? AND session_id = ?`,
		revision, rulePath, title, game.ID, game.SessionID,
	); err != nil {
		return false, err
	}
	if err := writeResults(ctx, tx, game.ID, game.Results); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	game.Version++
	game.CreatedAt = createdAt
	return true, nil
}

func (r *Repository) DeleteGame(ctx context.Context, sessionID, gameID, version int64) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM games WHERE id = ? AND session_id = ? AND version = ?`, gameID, sessionID, version,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *Repository) ImportSessions(ctx context.Context, sessions []domain.SessionWithGames, players ...domain.Player) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, p := range players {
		if _, err := tx.ExecContext(ctx, `INSERT INTO players(id,name) VALUES(?,?) ON CONFLICT(id) DO NOTHING`, p.ID, p.Name); err != nil {
			return err
		}
	}
	// Export data is ordered newest first. Insert it in reverse so ID-based
	// listing preserves the same order after import.
	for sessionIndex := len(sessions) - 1; sessionIndex >= 0; sessionIndex-- {
		item := sessions[sessionIndex]
		legacyIDs := map[string]string{}
		sessionResult, err := tx.ExecContext(ctx,
			`INSERT INTO sessions (name, played_at) VALUES (?, ?)`,
			item.Session.Name, item.Session.PlayedAt.Format(time.RFC3339),
		)
		if err != nil {
			return err
		}
		sessionID, err := sessionResult.LastInsertId()
		if err != nil {
			return err
		}
		games := append([]domain.Game(nil), item.Games...)
		sort.SliceStable(games, func(i, j int) bool {
			return games[i].CreatedAt.Before(games[j].CreatedAt)
		})
		for _, game := range games {
			game.Results = append([]domain.Result(nil), game.Results...)
			revision, rulePath, title := citationValues(game.RuleCitation)
			gameResult, err := tx.ExecContext(ctx,
				`INSERT INTO games (session_id, rule_revision, rule_path, rule_title, created_at) VALUES (?, ?, ?, ?, ?)`,
				sessionID, revision, rulePath, title, game.CreatedAt.UTC().Format(time.RFC3339),
			)
			if err != nil {
				return err
			}
			gameID, err := gameResult.LastInsertId()
			if err != nil {
				return err
			}
			for i, result := range game.Results {
				if result.PlayerID == "" {
					id := legacyIDs[result.PlayerName]
					if id == "" {
						id = rand.Text()
						legacyIDs[result.PlayerName] = id
					}
					game.Results[i].PlayerID = id
				}
			}
			if err := writeResults(ctx, tx, gameID, game.Results); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func citationValues(citation *domain.RuleCitation) (revision, rulePath, title any) {
	if citation == nil {
		return nil, nil, nil
	}
	return citation.Revision, citation.Path, citation.Title
}

func citationFromValues(revision, rulePath, title sql.NullString) *domain.RuleCitation {
	if !revision.Valid && !rulePath.Valid && !title.Valid {
		return nil
	}
	return &domain.RuleCitation{
		Revision: revision.String,
		Path:     rulePath.String,
		Title:    title.String,
	}
}

func writeResults(ctx context.Context, tx *sql.Tx, gameID int64, results []domain.Result) error {
	for i := range results {
		result := &results[i]
		if result.PlayerID == "" {
			result.PlayerID = rand.Text()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO players(id,name) VALUES(?,?) ON CONFLICT(id) DO NOTHING`, result.PlayerID, result.PlayerName); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_results(game_id,position,player_id,player_name,score) VALUES(?,?,?,?,?)`, gameID, i, result.PlayerID, result.PlayerName, result.Score); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ListPlayers(ctx context.Context) ([]domain.Player, error) {
	return listPlayers(ctx, r.db)
}

func listPlayers(ctx context.Context, q reader) ([]domain.Player, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,name FROM players ORDER BY name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	players := []domain.Player{}
	for rows.Next() {
		var p domain.Player
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		players = append(players, p)
	}
	return players, rows.Err()
}

func (r *Repository) ExportSnapshot(ctx context.Context) (domain.Snapshot, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return domain.Snapshot{}, err
	}
	defer tx.Rollback()
	sessions, err := listSessions(ctx, tx)
	if err != nil {
		return domain.Snapshot{}, err
	}
	items := make([]domain.SessionWithGames, 0, len(sessions))
	for _, s := range sessions {
		games, err := listGames(ctx, tx, s.ID)
		if err != nil {
			return domain.Snapshot{}, err
		}
		items = append(items, domain.SessionWithGames{Session: s, Games: games})
	}
	players, err := listPlayers(ctx, tx)
	if err != nil {
		return domain.Snapshot{}, err
	}
	return domain.Snapshot{Players: players, Sessions: items}, tx.Commit()
}
