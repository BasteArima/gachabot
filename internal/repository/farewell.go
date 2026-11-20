package repository

import (
	"database/sql"
	"time"

	"gachabot/internal/models"
)

// The farewell wrap-up: everything the bot knows about everyone, read in one
// pass so every player's numbers are measured against the same field.
//
// There is no roll log, so this is what the tables keep — the collection,
// caught spawns, medals, streaks and the day a player arrived — rather than a
// history of every pull.

// FarewellPlayer is one player's raw counters.
type FarewellPlayer struct {
	UserID     int64
	Name       string
	JoinedAt   time.Time
	Balance    int
	Streak     int // current
	BestStreak int // the best any season recorded
	SetsDone   int
	HasTG      bool
	HasDS      bool
}

// FarewellHolding is one inventory line.
type FarewellHolding struct {
	UserID   int64
	CardID   int
	Quantity int
}

// FarewellMedal is one finished-season result.
type FarewellMedal struct {
	UserID int64
	Season int
	Title  string
	Tier   string
	Place  int
}

// FarewellCatch is one claimed spawn.
type FarewellCatch struct {
	Platform string
	ChatID   int64
	UserID   int64
	CardID   int
}

// FarewellMembership: where a player has been seen. Telegram stores the group
// id, Discord the guild id (see TrackUserChat callers).
type FarewellMembership struct {
	UserID int64
	ChatID int64
}

// FarewellData is the whole snapshot.
type FarewellData struct {
	Players     []FarewellPlayer
	Holdings    []FarewellHolding
	Medals      []FarewellMedal
	Catches     []FarewellCatch
	Memberships []FarewellMembership
	Chats       []models.Chat
	Cards       []models.Card
	Rarities    []models.Rarity
	SetsTotal   int
}

// FarewellSnapshot reads everything the wrap-up needs. It runs inside one
// read-only repeatable-read transaction, so a roll landing halfway through
// cannot make the collection and the field disagree.
func (r *PostgresRepo) FarewellSnapshot() (*FarewellData, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY`); err != nil {
		return nil, err
	}

	d := &FarewellData{}

	rows, err := tx.Query(`
		SELECT u.id,
		       COALESCE(NULLIF(u.first_name, ''), NULLIF(u.username, ''), ''),
		       COALESCE(u.created_at, NOW()),
		       u.balance, u.streak_days,
		       COALESCE(ss.best, 0),
		       COALESCE(st.done, 0),
		       u.telegram_id IS NOT NULL, u.discord_id IS NOT NULL
		FROM users u
		LEFT JOIN (SELECT user_id, MAX(best_streak) AS best FROM season_stats GROUP BY user_id) ss ON ss.user_id = u.id
		LEFT JOIN (SELECT user_id, COUNT(*) AS done FROM user_unlocked_sets WHERE is_completed GROUP BY user_id) st ON st.user_id = u.id
		ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p FarewellPlayer
		if err := rows.Scan(&p.UserID, &p.Name, &p.JoinedAt, &p.Balance, &p.Streak, &p.BestStreak, &p.SetsDone, &p.HasTG, &p.HasDS); err != nil {
			rows.Close()
			return nil, err
		}
		d.Players = append(d.Players, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT user_id, card_id, quantity FROM user_inventory WHERE quantity > 0`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h FarewellHolding
		if err := rows.Scan(&h.UserID, &h.CardID, &h.Quantity); err != nil {
			rows.Close()
			return nil, err
		}
		d.Holdings = append(d.Holdings, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`
		SELECT sr.user_id, s.number, s.title, sr.tier, sr.place
		FROM season_results sr JOIN seasons s ON s.id = sr.season_id
		ORDER BY s.number`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m FarewellMedal
		if err := rows.Scan(&m.UserID, &m.Season, &m.Title, &m.Tier, &m.Place); err != nil {
			rows.Close()
			return nil, err
		}
		d.Medals = append(d.Medals, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT platform, chat_id, claimed_by, card_id FROM spawns WHERE claimed_by IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c FarewellCatch
		if err := rows.Scan(&c.Platform, &c.ChatID, &c.UserID, &c.CardID); err != nil {
			rows.Close()
			return nil, err
		}
		d.Catches = append(d.Catches, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT user_id, chat_id FROM user_chats`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m FarewellMembership
		if err := rows.Scan(&m.UserID, &m.ChatID); err != nil {
			rows.Close()
			return nil, err
		}
		d.Memberships = append(d.Memberships, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT platform, chat_id, guild_id, COALESCE(title, ''), spawn_enabled FROM chats ORDER BY platform, chat_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c models.Chat
		var guild sql.NullInt64
		if err := rows.Scan(&c.Platform, &c.ChatID, &guild, &c.Title, &c.SpawnEnabled); err != nil {
			rows.Close()
			return nil, err
		}
		c.GuildID = guild
		d.Chats = append(d.Chats, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT id, name, rarity_id, COALESCE(image_url, ''), power_level, set_id FROM cards ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c models.Card
		if err := rows.Scan(&c.ID, &c.Name, &c.RarityID, &c.ImageURL, &c.PowerLevel, &c.SetID); err != nil {
			rows.Close()
			return nil, err
		}
		d.Cards = append(d.Cards, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(`SELECT id, name, drop_chance FROM rarities ORDER BY id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x models.Rarity
		if err := rows.Scan(&x.ID, &x.Name, &x.DropChance); err != nil {
			rows.Close()
			return nil, err
		}
		d.Rarities = append(d.Rarities, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.QueryRow(`SELECT COUNT(*) FROM card_sets`).Scan(&d.SetsTotal); err != nil {
		return nil, err
	}
	return d, tx.Commit()
}
