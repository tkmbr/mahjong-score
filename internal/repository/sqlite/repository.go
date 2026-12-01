package sqlite

import (
	"context"
	"database/sql"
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
	const schemaVersion = 2
	const schema = `
CREATE TABLE sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	played_at TEXT NOT NULL
);

CREATE TABLE games (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	rule_revision TEXT,
	rule_path TEXT,
	rule_title TEXT,
	created_at TEXT NOT NULL
);

CREATE INDEX games_by_session ON games(session_id, created_at);

CREATE TABLE game_results (
	game_id INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	player_name TEXT NOT NULL,
	score INTEGER NOT NULL,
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
	session.ID, err = result.LastInsertId()
	return session, err
}

func (r *Repository) ListSessions(ctx context.Context) ([]domain.Session, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, played_at FROM sessions ORDER BY played_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]domain.Session, 0)
	for rows.Next() {
		var session domain.Session
		var playedAt string
		if err := rows.Scan(&session.ID, &session.Name, &playedAt); err != nil {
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
		`UPDATE sessions SET name = ?, played_at = ? WHERE id = ?`,
		session.Name, session.PlayedAt.Format(time.RFC3339), session.ID,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *Repository) DeleteSession(ctx context.Context, sessionID int64) (bool, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionID)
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

	game.CreatedAt = time.Now().UTC()
	revision, rulePath, title := citationValues(game.RuleCitation)
	result, err := tx.ExecContext(ctx,
		`INSERT INTO games (session_id, rule_revision, rule_path, rule_title, created_at) VALUES (?, ?, ?, ?, ?)`,
		game.SessionID, revision, rulePath, title, game.CreatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return domain.Game{}, err
	}
	game.ID, err = result.LastInsertId()
	if err != nil {
		return domain.Game{}, err
	}

	for position, score := range game.Results {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO game_results (game_id, position, player_name, score)
			VALUES (?, ?, ?, ?)`,
			game.ID, position, score.PlayerName, score.Score,
		)
		if err != nil {
			return domain.Game{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return domain.Game{}, err
	}
	return game, nil
}

func (r *Repository) ListGames(ctx context.Context, sessionID int64) ([]domain.Game, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.id, g.created_at, g.rule_revision, g.rule_path, g.rule_title, r.player_name, r.score
		FROM games g
		JOIN game_results r ON r.game_id = g.id
		WHERE g.session_id = ?
		ORDER BY g.created_at ASC, g.id ASC, r.position ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	games := make([]domain.Game, 0)
	indexByID := make(map[int64]int)
	for rows.Next() {
		var gameID int64
		var createdAt string
		var revision, rulePath, title sql.NullString
		var result domain.Result
		if err := rows.Scan(&gameID, &createdAt, &revision, &rulePath, &title, &result.PlayerName, &result.Score); err != nil {
			return nil, err
		}
		index, exists := indexByID[gameID]
		if !exists {
			parsed, err := time.Parse(time.RFC3339, createdAt)
			if err != nil {
				return nil, err
			}
			index = len(games)
			indexByID[gameID] = index
			games = append(games, domain.Game{
				ID:           gameID,
				SessionID:    sessionID,
				RuleCitation: citationFromValues(revision, rulePath, title),
				CreatedAt:    parsed,
			})
		}
		games[index].Results = append(games[index].Results, result)
	}
	// Compare instants so legacy offsets and UTC records can coexist.
	sort.SliceStable(games, func(i, j int) bool {
		if games[i].CreatedAt.Equal(games[j].CreatedAt) {
			return games[i].ID < games[j].ID
		}
		return games[i].CreatedAt.Before(games[j].CreatedAt)
	})
	return games, rows.Err()
}

func (r *Repository) UpdateGame(ctx context.Context, game domain.Game) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT 1 FROM games WHERE id = ? AND session_id = ?`, game.ID, game.SessionID,
	).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM game_results WHERE game_id = ?`, game.ID); err != nil {
		return false, err
	}
	revision, rulePath, title := citationValues(game.RuleCitation)
	if _, err := tx.ExecContext(ctx, `
		UPDATE games SET rule_revision = ?, rule_path = ?, rule_title = ?
		WHERE id = ? AND session_id = ?`,
		revision, rulePath, title, game.ID, game.SessionID,
	); err != nil {
		return false, err
	}
	for position, result := range game.Results {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO game_results (game_id, position, player_name, score)
			VALUES (?, ?, ?, ?)`,
			game.ID, position, result.PlayerName, result.Score,
		); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) DeleteGame(ctx context.Context, sessionID, gameID int64) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM games WHERE id = ? AND session_id = ?`, gameID, sessionID,
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *Repository) ImportSessions(ctx context.Context, sessions []domain.SessionWithGames) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Export data is ordered newest first. Insert it in reverse so ID-based
	// listing preserves the same order after import.
	for sessionIndex := len(sessions) - 1; sessionIndex >= 0; sessionIndex-- {
		item := sessions[sessionIndex]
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
			for position, result := range game.Results {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO game_results (game_id, position, player_name, score)
					VALUES (?, ?, ?, ?)`,
					gameID, position, result.PlayerName, result.Score,
				); err != nil {
					return err
				}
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
