// Package farewell builds the closing wrap-up: a personal summary for every
// player and a hall of fame for every chat, sent once when the bot retires.
//
// The aim is to end on a high note, so every player gets a nomination — the
// category where they stand highest against everyone else — instead of a place
// in one table that most people would be near the bottom of. Someone who never
// led anything still beat 70 % of the field at something, and that is the line
// they read.
//
// Everything is computed from one snapshot (repository.FarewellSnapshot), so a
// player's percentages and the chat's hall of fame agree with each other.
package farewell

import (
	"sort"
	"time"

	"gachabot/internal/models"
	"gachabot/internal/repository"
)

// Metric is a category players are compared in.
type Metric string

const (
	MetricCollection Metric = "collection" // unique cards
	MetricLucky      Metric = "lucky"      // unique cards of the two rarest rarities
	MetricSpawns     Metric = "spawns"     // spawns caught
	MetricMedals     Metric = "medals"     // season medals, weighted by tier
	MetricStreak     Metric = "streak"     // best daily streak
	MetricVeteran    Metric = "veteran"    // days since joining
	MetricExclusive  Metric = "exclusive"  // cards nobody else holds
	MetricSets       Metric = "sets"       // sets completed
	MetricCopies     Metric = "copies"     // every copy held, duplicates included
	MetricBalance    Metric = "balance"    // coins on hand
)

// metricOrder is both the display order and the tie-break when two categories
// rank a player equally: the ones that say more about how someone played come
// first, coins last.
var metricOrder = []Metric{
	MetricCollection, MetricLucky, MetricSpawns, MetricMedals, MetricStreak,
	MetricVeteran, MetricExclusive, MetricSets, MetricCopies, MetricBalance,
}

// medalWeight turns a shelf into one number for the "medals" category.
var medalWeight = map[string]int{
	"champion": 5, "silver": 4, "bronze": 3, "elite": 2, "participant": 1,
}

// Standing is where a player is in one category.
type Standing struct {
	Value int `json:"value"`
	// Rank is 1-based; equal values share a rank.
	Rank int `json:"rank"`
	// Beat is the share of the rest of the field with a strictly lower value,
	// 0..100. With nobody else in the field it is 100.
	Beat int `json:"beat"`
	// Tied: how many others share this exact value.
	Tied int `json:"tied"`
}

// RarityProgress is one rarity's part of a collection.
type RarityProgress struct {
	RarityID int    `json:"rarityId"`
	Name     string `json:"name"`
	Owned    int    `json:"owned"`
	Total    int    `json:"total"`
}

// CardFact is a card worth naming in a wrap-up.
type CardFact struct {
	CardID   int    `json:"cardId"`
	Name     string `json:"name"`
	Rarity   string `json:"rarity"`
	ImageURL string `json:"imageUrl"`
	// Owners is how many players hold it.
	Owners int `json:"owners"`
}

// Medal is one finished season on the player's shelf.
type Medal struct {
	Season int    `json:"season"`
	Title  string `json:"title"`
	Tier   string `json:"tier"`
	Place  int    `json:"place"`
}

// Player is one player's wrap-up.
type Player struct {
	UserID   int64     `json:"userId"`
	Name     string    `json:"name"`
	JoinedAt time.Time `json:"joinedAt"`
	Days     int       `json:"days"`
	HasTG    bool      `json:"hasTelegram"`
	HasDS    bool      `json:"hasDiscord"`
	// Active: holds at least one card, so is part of the field. Players who
	// signed up and never pulled are not compared and get no wrap-up.
	Active bool `json:"active"`

	Unique     int                 `json:"unique"`
	Copies     int                 `json:"copies"`
	Catalog    int                 `json:"catalog"`
	ByRarity   []RarityProgress    `json:"byRarity"`
	Rarest     *CardFact           `json:"rarest,omitempty"`
	Exclusives []CardFact          `json:"exclusives"`
	SetsDone   int                 `json:"setsDone"`
	SetsTotal  int                 `json:"setsTotal"`
	Spawns     int                 `json:"spawns"`
	BestStreak int                 `json:"bestStreak"`
	Balance    int                 `json:"balance"`
	Medals     []Medal             `json:"medals"`
	Stats      map[Metric]Standing `json:"stats"`
	Nomination Metric              `json:"nomination"`
	// Podiums: other categories where the player is in the top three.
	Podiums []Metric `json:"podiums"`
}

// Leader is one line of a chat's hall of fame.
type Leader struct {
	Metric Metric `json:"metric"`
	UserID int64  `json:"userId"`
	Name   string `json:"name"`
	Value  int    `json:"value"`
}

// Catch is a spawn caught in a chat, for "the rarest catch here".
type Catch struct {
	Card   CardFact `json:"card"`
	UserID int64    `json:"userId"`
	Name   string   `json:"name"`
}

// Chat is one chat's wrap-up.
type Chat struct {
	Platform string `json:"platform"`
	ChatID   int64  `json:"chatId,string"`
	Title    string `json:"title"`
	// Members: active players seen in this chat.
	Members []int64 `json:"members"`
	// Unique: distinct cards the members hold between them.
	Unique  int      `json:"unique"`
	Copies  int      `json:"copies"`
	Catalog int      `json:"catalog"`
	Spawns  int      `json:"spawns"`
	Rarest  *Catch   `json:"rarestCatch,omitempty"`
	Hall    []Leader `json:"hall"`
}

// Totals describe the whole bot.
type Totals struct {
	Players int       `json:"players"`
	Signups int       `json:"signups"`
	Catalog int       `json:"catalog"`
	Copies  int       `json:"copies"`
	Spawns  int       `json:"spawns"`
	Seasons int       `json:"seasons"`
	Since   time.Time `json:"since"`
	Days    int       `json:"days"`
	Chats   int       `json:"chats"`
}

// Report is the computed wrap-up for everyone.
type Report struct {
	Totals  Totals    `json:"totals"`
	Players []*Player `json:"players"`
	Chats   []*Chat   `json:"chats"`

	byID map[int64]*Player
}

// PlayerByID finds one player's wrap-up.
func (r *Report) PlayerByID(id int64) *Player { return r.byID[id] }

// ChatByID finds one chat's wrap-up.
func (r *Report) ChatByID(platform string, id int64) *Chat {
	for _, c := range r.Chats {
		if c.Platform == platform && c.ChatID == id {
			return c
		}
	}
	return nil
}

var msk = time.FixedZone("MSK", 3*60*60)

// daysSince counts calendar days in MSK, the day of joining included: someone
// who joined today has been here one day, not zero.
func daysSince(t, now time.Time) int {
	a := time.Date(t.In(msk).Year(), t.In(msk).Month(), t.In(msk).Day(), 0, 0, 0, 0, msk)
	b := time.Date(now.In(msk).Year(), now.In(msk).Month(), now.In(msk).Day(), 0, 0, 0, 0, msk)
	d := int(b.Sub(a).Hours()/24) + 1
	if d < 1 {
		d = 1
	}
	return d
}

// Build computes the wrap-up from a snapshot. It is pure, so the tests can feed
// it a hand-made snapshot.
func Build(d *repository.FarewellData, now time.Time) *Report {
	rep := &Report{byID: map[int64]*Player{}}

	// Rarities from the most common to the rarest; rank 0 is the most common.
	rarities := append([]models.Rarity(nil), d.Rarities...)
	sort.Slice(rarities, func(i, j int) bool {
		if rarities[i].DropChance != rarities[j].DropChance {
			return rarities[i].DropChance > rarities[j].DropChance
		}
		return rarities[i].ID < rarities[j].ID
	})
	rarityRank := map[int]int{}
	rarityName := map[int]string{}
	for i, r := range rarities {
		rarityRank[r.ID] = i
		rarityName[r.ID] = r.Name
	}
	// "Lucky" counts the two rarest tiers (or the only one, with one rarity).
	luckyFrom := len(rarities) - 2
	if luckyFrom < 0 {
		luckyFrom = 0
	}

	cards := map[int]models.Card{}
	perRarityTotal := map[int]int{}
	for _, c := range d.Cards {
		cards[c.ID] = c
		perRarityTotal[c.RarityID]++
	}

	owners := map[int]int{}
	holdings := map[int64][]repository.FarewellHolding{}
	for _, h := range d.Holdings {
		if _, ok := cards[h.CardID]; !ok {
			continue
		}
		owners[h.CardID]++
		holdings[h.UserID] = append(holdings[h.UserID], h)
	}

	fact := func(cardID int) CardFact {
		c := cards[cardID]
		return CardFact{CardID: c.ID, Name: c.Name, Rarity: rarityName[c.RarityID], ImageURL: c.ImageURL, Owners: owners[c.ID]}
	}
	// rarer reports whether card a outranks card b: a rarer tier, then fewer
	// owners, then the lower id so the answer never depends on map order.
	rarer := func(a, b int) bool {
		ra, rb := rarityRank[cards[a].RarityID], rarityRank[cards[b].RarityID]
		if ra != rb {
			return ra > rb
		}
		if owners[a] != owners[b] {
			return owners[a] < owners[b]
		}
		return a < b
	}

	spawnsBy := map[int64]int{}
	for _, c := range d.Catches {
		spawnsBy[c.UserID]++
	}
	medalsBy := map[int64][]Medal{}
	seasons := map[int]bool{}
	for _, m := range d.Medals {
		medalsBy[m.UserID] = append(medalsBy[m.UserID], Medal{Season: m.Season, Title: m.Title, Tier: m.Tier, Place: m.Place})
		seasons[m.Season] = true
	}

	tot := Totals{Catalog: len(d.Cards), Spawns: len(d.Catches), Seasons: len(seasons), Signups: len(d.Players), Chats: len(d.Chats)}

	for _, raw := range d.Players {
		p := &Player{
			UserID: raw.UserID, Name: raw.Name, JoinedAt: raw.JoinedAt,
			Days: daysSince(raw.JoinedAt, now), HasTG: raw.HasTG, HasDS: raw.HasDS,
			Catalog: len(d.Cards), SetsDone: raw.SetsDone, SetsTotal: d.SetsTotal,
			Spawns: spawnsBy[raw.UserID], Balance: raw.Balance,
			BestStreak: max(raw.BestStreak, raw.Streak),
			Medals:     medalsBy[raw.UserID],
			Exclusives: []CardFact{},
			Stats:      map[Metric]Standing{},
		}
		if p.Name == "" {
			p.Name = "Игрок"
		}
		if p.Medals == nil {
			p.Medals = []Medal{}
		}
		if tot.Since.IsZero() || raw.JoinedAt.Before(tot.Since) {
			tot.Since = raw.JoinedAt
		}

		owned := map[int]int{}
		rarest := 0
		for _, h := range holdings[raw.UserID] {
			p.Unique++
			p.Copies += h.Quantity
			owned[cards[h.CardID].RarityID]++
			if rarest == 0 || rarer(h.CardID, rarest) {
				rarest = h.CardID
			}
			if owners[h.CardID] == 1 {
				p.Exclusives = append(p.Exclusives, fact(h.CardID))
			}
		}
		sort.Slice(p.Exclusives, func(i, j int) bool { return rarer(p.Exclusives[i].CardID, p.Exclusives[j].CardID) })
		if rarest != 0 {
			f := fact(rarest)
			p.Rarest = &f
		}
		for _, r := range rarities {
			p.ByRarity = append(p.ByRarity, RarityProgress{RarityID: r.ID, Name: r.Name, Owned: owned[r.ID], Total: perRarityTotal[r.ID]})
		}
		p.Active = p.Unique > 0
		tot.Copies += p.Copies

		lucky := 0
		for i := luckyFrom; i < len(rarities); i++ {
			lucky += owned[rarities[i].ID]
		}
		medals := 0
		for _, m := range p.Medals {
			medals += medalWeight[m.Tier]
		}
		p.Stats = map[Metric]Standing{
			MetricCollection: {Value: p.Unique},
			MetricLucky:      {Value: lucky},
			MetricSpawns:     {Value: p.Spawns},
			MetricMedals:     {Value: medals},
			MetricStreak:     {Value: p.BestStreak},
			MetricVeteran:    {Value: p.Days},
			MetricExclusive:  {Value: len(p.Exclusives)},
			MetricSets:       {Value: p.SetsDone},
			MetricCopies:     {Value: p.Copies},
			MetricBalance:    {Value: p.Balance},
		}

		rep.Players = append(rep.Players, p)
		rep.byID[p.UserID] = p
		if p.Active {
			tot.Players++
		}
	}
	if !tot.Since.IsZero() {
		tot.Days = daysSince(tot.Since, now)
	}

	rankField(rep.Players)
	for _, p := range rep.Players {
		nominate(p)
	}

	rep.Chats = buildChats(d, rep, fact, rarer)
	rep.Totals = tot
	return rep
}

// rankField fills Rank and Beat for every active player in every category.
func rankField(players []*Player) {
	var field []*Player
	for _, p := range players {
		if p.Active {
			field = append(field, p)
		}
	}
	for _, m := range metricOrder {
		values := make([]int, len(field))
		for i, p := range field {
			values[i] = p.Stats[m].Value
		}
		sort.Sort(sort.Reverse(sort.IntSlice(values)))
		for _, p := range field {
			st := p.Stats[m]
			above := sort.Search(len(values), func(i int) bool { return values[i] <= st.Value })
			atLeast := sort.Search(len(values), func(i int) bool { return values[i] < st.Value })
			below := len(values) - atLeast
			st.Rank = above + 1
			st.Tied = atLeast - above - 1
			if len(field) > 1 {
				st.Beat = below * 100 / (len(field) - 1)
			} else {
				st.Beat = 100
			}
			p.Stats[m] = st
		}
	}
}

// nominate picks the category a player stands highest in. A first place wins
// outright; otherwise the share of the field beaten decides, and metricOrder
// breaks ties. Categories where the player has nothing are never chosen — "you
// caught more spawns than 0 %" is not a compliment.
func nominate(p *Player) {
	if !p.Active {
		return
	}
	best := Metric("")
	better := func(a, b Standing) bool {
		if (a.Rank == 1) != (b.Rank == 1) {
			return a.Rank == 1
		}
		// A first place held alone says more than one shared with ten others.
		if a.Rank == 1 && a.Tied != b.Tied {
			return a.Tied < b.Tied
		}
		if a.Beat != b.Beat {
			return a.Beat > b.Beat
		}
		return a.Rank < b.Rank
	}
	for _, m := range metricOrder {
		st := p.Stats[m]
		if st.Value <= 0 {
			continue
		}
		if best == "" || better(st, p.Stats[best]) {
			best = m
		}
	}
	if best == "" {
		best = MetricVeteran
	}
	p.Nomination = best

	p.Podiums = []Metric{}
	for _, m := range metricOrder {
		if m == best || m == MetricBalance {
			continue
		}
		if st := p.Stats[m]; st.Value > 0 && st.Rank <= 3 {
			p.Podiums = append(p.Podiums, m)
		}
	}
	// The best three, highest places first: a list of five reads as filler.
	sort.SliceStable(p.Podiums, func(i, j int) bool { return p.Stats[p.Podiums[i]].Rank < p.Stats[p.Podiums[j]].Rank })
	if len(p.Podiums) > 3 {
		p.Podiums = p.Podiums[:3]
	}
}

// hallMetrics are the categories a chat's hall of fame names a leader for.
var hallMetrics = []Metric{MetricCollection, MetricLucky, MetricSpawns, MetricMedals, MetricStreak, MetricVeteran}

func buildChats(d *repository.FarewellData, rep *Report, fact func(int) CardFact, rarer func(a, b int) bool) []*Chat {
	members := map[int64][]int64{} // user_chats key (TG chat / DS guild) -> users
	for _, m := range d.Memberships {
		members[m.ChatID] = append(members[m.ChatID], m.UserID)
	}

	var out []*Chat
	for _, c := range d.Chats {
		key := c.ChatID
		if c.Platform == "discord" && c.GuildID.Valid {
			key = c.GuildID.Int64
		}

		ch := &Chat{Platform: c.Platform, ChatID: c.ChatID, Title: c.Title, Catalog: len(d.Cards), Members: []int64{}, Hall: []Leader{}}
		seen := map[int64]bool{}
		var ps []*Player
		for _, uid := range members[key] {
			p := rep.byID[uid]
			if p == nil || !p.Active || seen[uid] {
				continue
			}
			seen[uid] = true
			ps = append(ps, p)
			ch.Members = append(ch.Members, uid)
		}

		// Spawns are counted per chat, not per player career: this is what
		// happened here.
		spawnsHere := map[int64]int{}
		best := -1
		for i, x := range d.Catches {
			if x.Platform != c.Platform || x.ChatID != c.ChatID {
				continue
			}
			ch.Spawns++
			spawnsHere[x.UserID]++
			if best < 0 || rarer(x.CardID, d.Catches[best].CardID) {
				best = i
			}
		}
		if best >= 0 {
			x := d.Catches[best]
			catch := &Catch{Card: fact(x.CardID), UserID: x.UserID}
			if p := rep.byID[x.UserID]; p != nil {
				catch.Name = p.Name
			}
			ch.Rarest = catch
		}

		distinct := map[int]bool{}
		for _, p := range ps {
			ch.Copies += p.Copies
		}
		for _, h := range d.Holdings {
			if seen[h.UserID] {
				distinct[h.CardID] = true
			}
		}
		ch.Unique = len(distinct)

		for _, m := range hallMetrics {
			var lead *Player
			val := 0
			for _, p := range ps {
				v := p.Stats[m].Value
				if m == MetricSpawns {
					v = spawnsHere[p.UserID]
				}
				// Earliest arrival wins a tie: they were here first.
				if v > val || (v == val && v > 0 && lead != nil && p.JoinedAt.Before(lead.JoinedAt)) {
					lead, val = p, v
				}
			}
			if lead != nil && val > 0 {
				ch.Hall = append(ch.Hall, Leader{Metric: m, UserID: lead.UserID, Name: lead.Name, Value: val})
			}
		}
		out = append(out, ch)
	}
	return out
}

// Service reads the snapshot and builds the report on demand. Building is a
// handful of queries and some counting; at this bot's size there is nothing to
// cache.
type Service struct {
	repo *repository.PostgresRepo
}

func New(repo *repository.PostgresRepo) *Service { return &Service{repo: repo} }

// Report builds the wrap-up for everyone as of now.
func (s *Service) Report() (*Report, error) {
	d, err := s.repo.FarewellSnapshot()
	if err != nil {
		return nil, err
	}
	return Build(d, time.Now()), nil
}
