package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tkmbr/mahjong-score/internal/domain"
)

const (
	BackupFormat  = "mahjong-score"
	BackupVersion = 3
)

type Backup struct {
	Players    []domain.Player `json:"players,omitempty"`
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	ExportedAt time.Time       `json:"exportedAt"`
	Sessions   []BackupSession `json:"sessions"`
}

type BackupSession struct {
	Name     string       `json:"name"`
	PlayedAt string       `json:"playedAt"`
	Games    []BackupGame `json:"games"`
}

type BackupGame struct {
	RuleCitation *domain.RuleCitation `json:"ruleCitation,omitempty"`
	CreatedAt    time.Time            `json:"createdAt"`
	Results      []domain.Result      `json:"results"`
}

func ValidateBackup(backup Backup) ([]domain.SessionWithGames, error) {
	if backup.Format != BackupFormat {
		return nil, errors.New("Mahjong Scoreのバックアップファイルではありません")
	}
	if backup.Version != 2 && backup.Version != BackupVersion {
		return nil, fmt.Errorf("対応していないバックアップバージョンです: %d", backup.Version)
	}
	if len(backup.Sessions) > 10000 {
		return nil, errors.New("対局日の件数が多すぎます")
	}

	catalog := make(map[string]bool, len(backup.Players))
	for _, p := range backup.Players {
		if p.ID == "" || len(p.ID) > 128 || strings.TrimSpace(p.Name) == "" || catalog[p.ID] {
			return nil, errors.New("プレイヤー一覧が正しくありません")
		}
		catalog[p.ID] = true
	}
	sessions := make([]domain.SessionWithGames, 0, len(backup.Sessions))
	gameCount := 0
	for sessionIndex, inputSession := range backup.Sessions {
		name := strings.TrimSpace(inputSession.Name)
		if name == "" {
			return nil, fmt.Errorf("%d件目の対局日の名前が空です", sessionIndex+1)
		}
		playedAt, err := time.Parse("2006-01-02", inputSession.PlayedAt)
		if err != nil {
			return nil, fmt.Errorf("%d件目の対局日の日付が正しくありません", sessionIndex+1)
		}

		item := domain.SessionWithGames{
			Session: domain.Session{Name: name, PlayedAt: playedAt},
			Games:   make([]domain.Game, 0, len(inputSession.Games)),
		}
		for gameIndex, inputGame := range inputSession.Games {
			gameCount++
			if gameCount > 100000 {
				return nil, errors.New("半荘結果の件数が多すぎます")
			}
			if inputGame.CreatedAt.IsZero() {
				return nil, fmt.Errorf("%d件目の対局日の%d件目の記録日時が正しくありません", sessionIndex+1, gameIndex+1)
			}
			for _, r := range inputGame.Results {
				if backup.Version == BackupVersion && !catalog[r.PlayerID] {
					return nil, errors.New("未登録のプレイヤーIDです")
				}
			}
			results, err := ValidateResults(inputGame.Results)
			if err != nil {
				return nil, fmt.Errorf("%d件目の対局日の%d件目の半荘結果: %w", sessionIndex+1, gameIndex+1, err)
			}
			citation, err := ValidateRuleCitation(inputGame.RuleCitation)
			if err != nil {
				return nil, fmt.Errorf("%d件目の対局日の%d件目のルール引用: %w", sessionIndex+1, gameIndex+1, err)
			}
			item.Games = append(item.Games, domain.Game{
				RuleCitation: citation,
				CreatedAt:    inputGame.CreatedAt,
				Results:      results,
			})
		}
		sessions = append(sessions, item)
	}
	return sessions, nil
}
