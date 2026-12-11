package domain

import (
	"context"
	"errors"
)

var ErrConflict = errors.New("他の端末で記録が変更または削除されました。最新の内容を確認してください")

type Repository interface {
	ExportSnapshot(context.Context) (Snapshot, error)
	ListPlayers(context.Context) ([]Player, error)
	CreateSession(ctx context.Context, session Session) (Session, error)
	ListSessions(ctx context.Context) ([]Session, error)
	UpdateSession(ctx context.Context, session Session) (bool, error)
	DeleteSession(ctx context.Context, sessionID, version int64) (bool, error)
	CreateGame(ctx context.Context, game Game) (Game, error)
	ListGames(ctx context.Context, sessionID int64) ([]Game, error)
	UpdateGame(ctx context.Context, game *Game) (bool, error)
	DeleteGame(ctx context.Context, sessionID, gameID, version int64) (bool, error)
	ImportSessions(ctx context.Context, sessions []SessionWithGames, players ...Player) error
}
