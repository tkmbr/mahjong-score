package domain

import "time"

const (
	MinPlayerCount = 3
	MaxPlayerCount = 4
)

type Session struct {
	Version  int64     `json:"version"`
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	PlayedAt time.Time `json:"playedAt"`
}

type Player struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Result struct {
	PlayerID   string `json:"playerId,omitempty"`
	PlayerName string `json:"playerName"`
	Score      int    `json:"score"`
}

type RuleCitation struct {
	Revision string `json:"revision"`
	Path     string `json:"path"`
	Title    string `json:"title"`
}

type Game struct {
	Version      int64         `json:"version"`
	RequestID    string        `json:"-"`
	ID           int64         `json:"id"`
	SessionID    int64         `json:"sessionId"`
	RuleCitation *RuleCitation `json:"ruleCitation,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
	Results      []Result      `json:"results"`
}

type Snapshot struct {
	Players  []Player
	Sessions []SessionWithGames
}

type SessionWithGames struct {
	Session Session
	Games   []Game
}
