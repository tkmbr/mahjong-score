package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tkmbr/mahjong-score/internal/domain"
)

func TestOpenRejectsUnversionedDatabaseWithTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE sessions(id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	repository, err := Open(path)
	if err == nil {
		repository.Close()
		t.Fatal("Open accepted an unversioned database")
	}
	if !strings.Contains(err.Error(), "unversioned database") {
		t.Fatal(err)
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 0 {
		t.Fatalf("original schema version = %d, err=%v", version, err)
	}
}

func TestBackupPreservesSchemaAndRecords(t *testing.T) {
	dir := t.TempDir()
	repository, err := Open(filepath.Join(dir, "live with space.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	ctx := context.Background()
	session, err := repository.CreateSession(ctx, domain.Session{Name: "バックアップ確認", PlayedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot.db")
	if err := repository.Backup(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if deleted, err := repository.DeleteSession(ctx, session.ID, session.Version); err != nil || !deleted {
		t.Fatalf("DeleteSession() = (%v, %v)", deleted, err)
	}
	restored, err := Open(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	sessions, err := restored.ListSessions(ctx)
	if err != nil || len(sessions) != 1 || sessions[0].ID != session.ID {
		t.Fatalf("restored sessions = %v, err=%v", sessions, err)
	}
}

func TestListGamesOrdersTiedGamesAndTheirResults(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, err = r.db.Exec(`
INSERT INTO sessions(id, name, played_at) VALUES(1, 'test', '2026-01-01T00:00:00Z');
INSERT INTO games(id, session_id, created_at) VALUES
 (1, 1, '2026-01-01T00:30:00Z'),
 (2, 1, '2025-12-31T16:00:00Z'),
 (3, 1, '2025-12-31T16:00:00Z');
INSERT INTO players VALUES('a','A'),('b','B');
INSERT INTO game_results(game_id, position, player_id, player_name, score) VALUES
 (3, 0, 'a','A', 0), (2, 1, 'b','B', 0), (1, 0, 'a','A', 0), (2, 0, 'a','A', 0);`)
	if err != nil {
		t.Fatal(err)
	}
	games, err := r.ListGames(context.Background(), 1)
	if err != nil || len(games) != 3 || games[0].ID != 2 || games[1].ID != 3 || games[2].ID != 1 {
		t.Fatalf("games=%v err=%v", games, err)
	}
	results := games[0].Results
	if len(results) != 2 || results[0].PlayerName != "A" || results[1].PlayerName != "B" {
		t.Fatalf("game 2 results = %v", results)
	}
}

func TestUpdateAndDeleteRecords(t *testing.T) {
	repository, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	ctx := context.Background()
	session, err := repository.CreateSession(ctx, domain.Session{
		Name:     "変更前",
		PlayedAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	session.Name = "変更後"
	session.PlayedAt = time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC)
	if found, err := repository.UpdateSession(ctx, session); err != nil || !found {
		t.Fatalf("UpdateSession() = (%v, %v), want (true, nil)", found, err)
	}

	game, err := repository.CreateGame(ctx, domain.Game{
		SessionID: session.ID,
		Results: []domain.Result{
			{PlayerName: "A", Score: 30},
			{PlayerName: "B", Score: 10},
			{PlayerName: "C", Score: -10},
			{PlayerName: "D", Score: -30},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	game.Results[0].Score = 40
	game.Results[1].Score = 0
	game.RuleCitation = &domain.RuleCitation{
		Revision: "8baf4cb3b3861d89badfd53424a6d5cce73e904e",
		Path:     "5等サンマ/rule.pdf",
		Title:    "5等サンマ",
	}
	if found, err := repository.UpdateGame(ctx, &game); err != nil || !found {
		t.Fatalf("UpdateGame() = (%v, %v), want (true, nil)", found, err)
	}

	games, err := repository.ListGames(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1 || games[0].Results[0].Score != 40 || games[0].RuleCitation == nil || games[0].RuleCitation.Title != "5等サンマ" {
		t.Fatalf("ListGames() after update = %#v", games)
	}
	if found, err := repository.DeleteGame(ctx, session.ID+1, game.ID, games[0].Version); err != nil || found {
		t.Fatalf("DeleteGame() for another session = (%v, %v), want (false, nil)", found, err)
	}
	if found, err := repository.DeleteGame(ctx, session.ID, game.ID, games[0].Version); err != nil || !found {
		t.Fatalf("DeleteGame() = (%v, %v), want (true, nil)", found, err)
	}

	game, err = repository.CreateGame(ctx, domain.Game{SessionID: session.ID, Results: game.Results})
	if err != nil {
		t.Fatal(err)
	}
	latest, err := repository.ListSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if found, err := repository.DeleteSession(ctx, session.ID, latest[0].Version); err != nil || !found {
		t.Fatalf("DeleteSession() = (%v, %v), want (true, nil)", found, err)
	}
	var resultCount int
	if err := repository.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM game_results WHERE game_id = ?`, game.ID,
	).Scan(&resultCount); err != nil {
		t.Fatal(err)
	}
	if resultCount != 0 {
		t.Fatalf("game result count after deleting session = %d, want 0", resultCount)
	}
}

func TestUpdatesReturnNotFound(t *testing.T) {
	repository, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	ctx := context.Background()
	if found, err := repository.UpdateSession(ctx, domain.Session{ID: 999, Name: "なし"}); err != nil || found {
		t.Fatalf("UpdateSession() = (%v, %v), want (false, nil)", found, err)
	}
	if found, err := repository.UpdateGame(ctx, &domain.Game{ID: 999, SessionID: 999}); err != nil || found {
		t.Fatalf("UpdateGame() = (%v, %v), want (false, nil)", found, err)
	}
}

func TestImportSessions(t *testing.T) {
	repository, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	createdAt := time.Date(2026, 7, 30, 14, 30, 0, 0, time.FixedZone("JST", 9*60*60))
	laterCreatedAt := createdAt.Add(2 * time.Hour).UTC()
	results := []domain.Result{
		{PlayerName: "A", Score: 30},
		{PlayerName: "B", Score: 10},
		{PlayerName: "C", Score: -10},
		{PlayerName: "D", Score: -30},
	}
	citation := &domain.RuleCitation{
		Revision: "8baf4cb3b3861d89badfd53424a6d5cce73e904e",
		Path:     "5等サンマ/rule.pdf",
		Title:    "5等サンマ",
	}
	err = repository.ImportSessions(context.Background(), []domain.SessionWithGames{{
		Session: domain.Session{
			Name:     "インポート",
			PlayedAt: time.Date(2026, 7, 30, 0, 0, 0, 0, time.UTC),
		},
		Games: []domain.Game{
			{RuleCitation: citation, CreatedAt: laterCreatedAt, Results: results},
			{CreatedAt: createdAt, Results: results},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := repository.ListSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	games, err := repository.ListGames(context.Background(), sessions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || len(games) != 2 || !games[0].CreatedAt.Equal(createdAt) || !games[1].CreatedAt.Equal(laterCreatedAt) {
		t.Fatalf("imported sessions = %#v, games = %#v", sessions, games)
	}
	if games[0].CreatedAt.Location() != time.UTC || games[1].CreatedAt.Location() != time.UTC {
		t.Fatalf("imported game times = (%s, %s), want UTC", games[0].CreatedAt, games[1].CreatedAt)
	}
	if games[0].ID >= games[1].ID {
		t.Fatalf("imported game IDs = (%d, %d), want chronological IDs", games[0].ID, games[1].ID)
	}
	if games[0].RuleCitation != nil || games[1].RuleCitation == nil || games[1].RuleCitation.Title != "5等サンマ" {
		t.Fatalf("imported rule citations = (%#v, %#v)", games[0].RuleCitation, games[1].RuleCitation)
	}
}

func TestConcurrentGameSubmissionAndStaleEdits(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx := context.Background()
	s, err := r.CreateSession(ctx, domain.Session{Name: "卓", PlayedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	input := domain.Game{SessionID: s.ID, RequestID: "one-submission", Results: []domain.Result{{PlayerName: "A", Score: 2}, {PlayerName: "B", Score: -2}, {PlayerName: "C"}}}
	type outcome struct {
		game domain.Game
		err  error
	}
	completed := make(chan outcome, 2)
	for range 2 {
		go func() { g, err := r.CreateGame(ctx, input); completed <- outcome{g, err} }()
	}
	first, second := <-completed, <-completed
	if first.err != nil || second.err != nil || first.game.ID != second.game.ID || first.game.Results[0].PlayerID != second.game.Results[0].PlayerID {
		t.Fatalf("replays: %+v %+v", first, second)
	}
	g := first.game
	g.Results[0].Score = 3
	g.Results[1].Score = -3
	if ok, err := r.UpdateGame(ctx, &g); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := r.UpdateGame(ctx, &second.game); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	if ok, err := r.DeleteGame(ctx, s.ID, g.ID, second.game.Version); err != nil || ok {
		t.Fatal(ok, err)
	}
	if ok, err := r.DeleteSession(ctx, s.ID, s.Version); err != nil || ok {
		t.Fatal(ok, err)
	}
	altered := input
	altered.Results = g.Results
	if _, err := r.CreateGame(ctx, altered); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("reused key: %v", err)
	}
	snap, err := r.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	games := snap.Sessions[0].Games
	if len(snap.Players) != 3 || len(games) != 1 || games[0].Version != 2 || games[0].Results[0].Score != 3 {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestLegacyPlayerNamesStayWithinImportedSession(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx := context.Background()
	game := domain.Game{CreatedAt: time.Now(), Results: []domain.Result{{PlayerName: "A"}, {PlayerName: "B"}, {PlayerName: "C"}}}
	day := domain.SessionWithGames{Session: domain.Session{Name: "卓", PlayedAt: time.Now()}, Games: []domain.Game{game, game}}
	if err := r.ImportSessions(ctx, []domain.SessionWithGames{day, day}); err != nil {
		t.Fatal(err)
	}
	snap, err := r.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Players) != 6 {
		t.Fatalf("expected 6 scoped players, got %d", len(snap.Players))
	}
	for _, day := range snap.Sessions {
		if day.Games[0].Results[0].PlayerID != day.Games[1].Results[0].PlayerID {
			t.Fatal("legacy identity split within day")
		}
	}
	if snap.Sessions[0].Games[0].Results[0].PlayerID == snap.Sessions[1].Games[0].Results[0].PlayerID {
		t.Fatal("legacy identity merged across days")
	}
}
