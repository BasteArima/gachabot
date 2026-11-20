package farewell

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"gachabot/internal/models"
	"gachabot/internal/repository"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, msk)

// snapshot: three rarities, six cards, four players and a Telegram group plus
// a Discord channel.
//
//	1 Ann  — veteran, biggest collection, owns the only mythic (exclusive)
//	2 Bob  — catches every spawn, holds a medal
//	3 Cat  — newest, few cards, longest streak
//	4 Dan  — signed up, never pulled
func snapshot() *repository.FarewellData {
	setID := 1
	return &repository.FarewellData{
		Rarities: []models.Rarity{
			{ID: 1, Name: "Обычная", DropChance: 70},
			{ID: 2, Name: "Редкая", DropChance: 25},
			{ID: 3, Name: "Мифическая", DropChance: 5},
		},
		Cards: []models.Card{
			{ID: 1, Name: "A", RarityID: 1}, {ID: 2, Name: "B", RarityID: 1}, {ID: 3, Name: "C", RarityID: 1},
			{ID: 4, Name: "D", RarityID: 2}, {ID: 5, Name: "E", RarityID: 2},
			{ID: 6, Name: "M", RarityID: 3, SetID: &setID},
		},
		SetsTotal: 2,
		Players: []repository.FarewellPlayer{
			{UserID: 1, Name: "Ann", JoinedAt: now.AddDate(0, 0, -99), Balance: 500, Streak: 3, BestStreak: 10, HasTG: true},
			{UserID: 2, Name: "Bob", JoinedAt: now.AddDate(0, 0, -50), Balance: 9000, Streak: 0, BestStreak: 5, HasDS: true},
			{UserID: 3, Name: "Cat", JoinedAt: now.AddDate(0, 0, -9), Balance: 10, Streak: 30, HasTG: true},
			{UserID: 4, Name: "Dan", JoinedAt: now, HasTG: true},
		},
		Holdings: []repository.FarewellHolding{
			{UserID: 1, CardID: 1, Quantity: 3}, {UserID: 1, CardID: 2, Quantity: 1}, {UserID: 1, CardID: 4, Quantity: 1}, {UserID: 1, CardID: 6, Quantity: 1},
			{UserID: 2, CardID: 1, Quantity: 2}, {UserID: 2, CardID: 4, Quantity: 1}, {UserID: 2, CardID: 5, Quantity: 1},
			{UserID: 3, CardID: 1, Quantity: 1},
		},
		Medals: []repository.FarewellMedal{{UserID: 2, Season: 1, Tier: "champion", Place: 1}},
		Catches: []repository.FarewellCatch{
			{Platform: "telegram", ChatID: -100, UserID: 2, CardID: 1},
			{Platform: "telegram", ChatID: -100, UserID: 2, CardID: 4},
			{Platform: "discord", ChatID: 77, UserID: 2, CardID: 5},
		},
		Memberships: []repository.FarewellMembership{
			{UserID: 1, ChatID: -100}, {UserID: 2, ChatID: -100}, {UserID: 3, ChatID: -100}, {UserID: 4, ChatID: -100},
			{UserID: 2, ChatID: 7000},
		},
		Chats: []models.Chat{
			{Platform: "telegram", ChatID: -100, Title: "Друзья"},
			{Platform: "discord", ChatID: 77, GuildID: sql.NullInt64{Int64: 7000, Valid: true}, Title: "general"},
		},
	}
}

func TestBuildPlayers(t *testing.T) {
	r := Build(snapshot(), now)

	if r.Totals.Players != 3 || r.Totals.Signups != 4 {
		t.Fatalf("field: %+v", r.Totals)
	}
	if r.Totals.Days != 100 {
		t.Errorf("bot days = %d, want 100 (joining day counts)", r.Totals.Days)
	}

	ann := r.PlayerByID(1)
	if ann.Unique != 4 || ann.Copies != 6 {
		t.Errorf("ann collection = %d/%d", ann.Unique, ann.Copies)
	}
	if ann.Rarest == nil || ann.Rarest.CardID != 6 || ann.Rarest.Owners != 1 {
		t.Errorf("ann rarest = %+v", ann.Rarest)
	}
	if len(ann.Exclusives) != 2 { // B and M are held by Ann alone
		t.Errorf("ann exclusives = %+v", ann.Exclusives)
	}
	if st := ann.Stats[MetricCollection]; st.Rank != 1 || st.Beat != 100 || st.Tied != 0 {
		t.Errorf("ann collection standing = %+v", st)
	}

	// Bob leads spawns and medals alone; spawns comes first in metricOrder.
	bob := r.PlayerByID(2)
	if bob.Nomination != MetricSpawns {
		t.Errorf("bob nomination = %s", bob.Nomination)
	}
	if bob.Rarest == nil || bob.Rarest.CardID != 5 { // E (rare, one owner) beats D (rare, two owners)
		t.Errorf("bob rarest = %+v", bob.Rarest)
	}

	// Cat leads nothing except the streak.
	cat := r.PlayerByID(3)
	if cat.Nomination != MetricStreak {
		t.Errorf("cat nomination = %s", cat.Nomination)
	}
	if st := cat.Stats[MetricCollection]; st.Rank != 3 || st.Beat != 0 {
		t.Errorf("cat collection = %+v", st)
	}

	dan := r.PlayerByID(4)
	if dan.Active || dan.Nomination != "" {
		t.Errorf("dan should be outside the field: %+v", dan)
	}
}

func TestNominationNeverPicksZero(t *testing.T) {
	r := Build(snapshot(), now)
	for _, p := range r.Players {
		if p.Active && p.Stats[p.Nomination].Value <= 0 {
			t.Errorf("%s nominated for %s with nothing in it", p.Name, p.Nomination)
		}
	}
}

func TestChats(t *testing.T) {
	r := Build(snapshot(), now)

	tg := r.ChatByID("telegram", -100)
	if len(tg.Members) != 3 { // Dan never pulled
		t.Fatalf("tg members = %v", tg.Members)
	}
	if tg.Spawns != 2 || tg.Rarest == nil || tg.Rarest.Card.CardID != 4 {
		t.Errorf("tg spawns = %d rarest = %+v", tg.Spawns, tg.Rarest)
	}
	if tg.Unique != 5 {
		t.Errorf("tg unique = %d", tg.Unique)
	}

	// Discord membership is keyed by guild, spawns by channel.
	ds := r.ChatByID("discord", 77)
	if len(ds.Members) != 1 || ds.Members[0] != 2 || ds.Spawns != 1 {
		t.Errorf("ds = %+v", ds)
	}

	leaders := map[Metric]string{}
	for _, l := range tg.Hall {
		leaders[l.Metric] = l.Name
	}
	want := map[Metric]string{MetricCollection: "Ann", MetricSpawns: "Bob", MetricStreak: "Cat", MetricVeteran: "Ann", MetricMedals: "Bob"}
	for m, name := range want {
		if leaders[m] != name {
			t.Errorf("hall %s = %q, want %q", m, leaders[m], name)
		}
	}
}

func TestTexts(t *testing.T) {
	r := Build(snapshot(), now)

	ann := PlayerText(r, r.PlayerByID(1))
	for _, s := range []string{"Итоги · Ann", "100 дней", "Первое место среди всех 3 игроков", "«M» (Мифическая) — есть только у тебя", "Ещё только у тебя: «B»"} {
		if !strings.Contains(ann, s) {
			t.Errorf("ann text lacks %q:\n%s", s, ann)
		}
	}

	cat := PlayerText(r, r.PlayerByID(3))
	if strings.Contains(cat, "лучше, чем у 0%") {
		t.Errorf("cat text praises a zero:\n%s", cat)
	}

	chat := ChatText(r, r.ChatByID("telegram", -100))
	for _, s := range []string{"Итоги · Друзья", "У 3 игроков отсюда вместе", "поймано 2 спавна", "Зал славы", "Гроза спавнов — Bob"} {
		if !strings.Contains(chat, s) {
			t.Errorf("chat text lacks %q:\n%s", s, chat)
		}
	}
}

func TestNum(t *testing.T) {
	cases := map[int]string{0: "0", 999: "999", 1000: "1\u202f000", 1234567: "1\u202f234\u202f567"}
	for n, want := range cases {
		if got := num(n); got != want {
			t.Errorf("num(%d) = %q, want %q", n, got, want)
		}
	}
}
