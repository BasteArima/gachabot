package farewell

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gachabot/internal/service/season"
)

// Texts for chats. Like the season texts they carry no markup — names can hold
// "<" or "*" — so each delivery layer sends them as plain text.
//
// The wording avoids gendered verbs ("собрал/собрала"): the bot does not know
// who is reading, so the lines talk about what the player has ("у тебя"), not
// what they did.

// Nomination is how a category is named and described.
type Nomination struct {
	Emoji string
	Title string
}

var nominations = map[Metric]Nomination{
	MetricCollection: {"📚", "Коллекционер"},
	MetricLucky:      {"✨", "Любимчик удачи"},
	MetricSpawns:     {"🎯", "Гроза спавнов"},
	MetricMedals:     {"🏆", "Легенда сезонов"},
	MetricStreak:     {"🔥", "Железная воля"},
	MetricVeteran:    {"🕰", "Старожил"},
	MetricExclusive:  {"💎", "Уникум"},
	MetricSets:       {"🧩", "Мастер сетов"},
	MetricCopies:     {"🎴", "Сердце фарма"},
	MetricBalance:    {"💰", "Магнат"},
}

// NominationOf names a category.
func NominationOf(m Metric) Nomination { return nominations[m] }

// valuePhrase says a player's number in a category in words.
func valuePhrase(m Metric, p *Player) string {
	v := p.Stats[m].Value
	switch m {
	case MetricCollection:
		return fmt.Sprintf("%s из %s карт в коллекции", num(v), num(p.Catalog))
	case MetricLucky:
		return fmt.Sprintf("%s %s высших редкостей", num(v), plural(v, "карта", "карты", "карт"))
	case MetricSpawns:
		return fmt.Sprintf("%s %s", num(v), plural(v, "пойманный спавн", "пойманных спавна", "пойманных спавнов"))
	case MetricMedals:
		n := len(p.Medals)
		return fmt.Sprintf("%d %s сезонов", n, plural(n, "медаль", "медали", "медалей"))
	case MetricStreak:
		return fmt.Sprintf("стрик %s %s подряд", num(v), pluralDays(v))
	case MetricVeteran:
		return fmt.Sprintf("%s %s с ботом", num(v), pluralDays(v))
	case MetricExclusive:
		return fmt.Sprintf("%s %s, которых больше нет ни у кого", num(v), plural(v, "карта", "карты", "карт"))
	case MetricSets:
		return fmt.Sprintf("%s %s из %d", num(v), plural(v, "собранный сет", "собранных сета", "собранных сетов"), p.SetsTotal)
	case MetricCopies:
		return fmt.Sprintf("%s %s вместе с повторками", num(v), plural(v, "карта", "карты", "карт"))
	case MetricBalance:
		return fmt.Sprintf("%s %s на счету", num(v), plural(v, "монета", "монеты", "монет"))
	}
	return num(v)
}

// standingLine is the sentence under a nomination: first place is said as
// such, a strong showing as a share of the field, and a modest one as just the
// number — "better than 12 % of players" is not the note to end on.
func standingLine(m Metric, p *Player, field int) string {
	st := p.Stats[m]
	what := valuePhrase(m, p)
	switch {
	case st.Rank == 1 && st.Tied == 0:
		return fmt.Sprintf("Первое место среди всех %s %s: %s", num(field), pluralGen(field, "игрока", "игроков"), what)
	case st.Rank == 1:
		return fmt.Sprintf("Первое место (наравне ещё с %s): %s", num(st.Tied), what)
	case st.Beat >= 50:
		return fmt.Sprintf("%s — лучше, чем у %d%% игроков", capitalize(what), st.Beat)
	default:
		return capitalize(what)
	}
}

// PlayerText is a player's personal wrap-up.
func PlayerText(r *Report, p *Player) string {
	var b strings.Builder

	fmt.Fprintf(&b, "🎴 Итоги · %s\n\n", p.Name)
	fmt.Fprintf(&b, "Ты с нами %s %s — с %s.\n\n", num(p.Days), pluralDays(p.Days), dateRu(p.JoinedAt))

	if !p.Active {
		b.WriteString("Карт у тебя так и не появилось — но спасибо, что ты здесь ❤️")
		return b.String()
	}

	n := NominationOf(p.Nomination)
	fmt.Fprintf(&b, "%s Твоя номинация: «%s»\n", n.Emoji, n.Title)
	fmt.Fprintf(&b, "%s\n\n", standingLine(p.Nomination, p, r.Totals.Players))

	fmt.Fprintf(&b, "📚 Коллекция: %s из %s (%d%%)\n", num(p.Unique), num(p.Catalog), pct(p.Unique, p.Catalog))
	var tiers []string
	for _, rp := range p.ByRarity {
		if rp.Total == 0 {
			continue
		}
		mark := ""
		if rp.Owned == rp.Total {
			mark = " ✅"
		}
		tiers = append(tiers, fmt.Sprintf("%s %d/%d%s", rp.Name, rp.Owned, rp.Total, mark))
	}
	if len(tiers) > 0 {
		fmt.Fprintf(&b, "   %s\n", strings.Join(tiers, " · "))
	}

	if p.Rarest != nil {
		fmt.Fprintf(&b, "✨ Самая редкая карта: «%s» (%s) — %s\n", p.Rarest.Name, p.Rarest.Rarity, ownersPhrase(p.Rarest.Owners))
	}
	// The rarest card was just named; the exclusives line lists the others.
	var others []CardFact
	for _, c := range p.Exclusives {
		if p.Rarest == nil || c.CardID != p.Rarest.CardID {
			others = append(others, c)
		}
	}
	if k := len(others); k > 0 {
		const show = 3
		var names []string
		for i, c := range others {
			if i == show {
				break
			}
			names = append(names, "«"+c.Name+"»")
		}
		line := strings.Join(names, ", ")
		if k > show {
			line += fmt.Sprintf(" и ещё %d", k-show)
		}
		label := "Только у тебя"
		if len(others) < len(p.Exclusives) {
			label = "Ещё только у тебя"
		}
		fmt.Fprintf(&b, "💎 %s: %s\n", label, line)
	}
	if p.SetsDone > 0 {
		fmt.Fprintf(&b, "🧩 Сеты: %d из %d\n", p.SetsDone, p.SetsTotal)
	}
	if p.Spawns > 0 {
		fmt.Fprintf(&b, "🎯 Пойманные спавны: %s\n", num(p.Spawns))
	}
	if p.BestStreak > 1 {
		fmt.Fprintf(&b, "🔥 Лучший стрик: %s %s подряд\n", num(p.BestStreak), pluralDays(p.BestStreak))
	}
	if len(p.Medals) > 0 {
		var ms []string
		for _, m := range p.Medals {
			ms = append(ms, fmt.Sprintf("%s сезон %d", season.BadgeText(m.Tier, 1), m.Season))
		}
		fmt.Fprintf(&b, "🏆 Медали: %s\n", strings.Join(ms, " · "))
	}
	if p.Balance > 0 {
		fmt.Fprintf(&b, "💰 На счету: %s %s\n", num(p.Balance), plural(p.Balance, "монета", "монеты", "монет"))
	}

	if len(p.Podiums) > 0 {
		var ps []string
		for _, m := range p.Podiums {
			ps = append(ps, fmt.Sprintf("%s (%d место)", NominationOf(m).Title, p.Stats[m].Rank))
		}
		fmt.Fprintf(&b, "\nЕщё ты в тройке лучших: %s\n", strings.Join(ps, ", "))
	}

	b.WriteString("\nСпасибо за каждую крутку. Это было классно ❤️")
	return b.String()
}

// ChatText is a chat's wrap-up: what its players did together and who led.
func ChatText(r *Report, c *Chat) string {
	var b strings.Builder

	title := c.Title
	if title == "" {
		title = "этот чат"
	}
	fmt.Fprintf(&b, "🎴 Итоги · %s\n\n", title)

	m := len(c.Members)
	if m == 0 {
		b.WriteString("Здесь так никто и не открыл ни одной карты.\n")
	} else {
		together := " вместе"
		if m == 1 {
			together = ""
		}
		fmt.Fprintf(&b, "У %s %s отсюда%s %s из %s карт (%d%%), а с повторками — %s.\n",
			num(m), pluralGen(m, "игрока", "игроков"), together,
			num(c.Unique), num(c.Catalog), pct(c.Unique, c.Catalog), num(c.Copies))
	}
	if c.Spawns > 0 {
		fmt.Fprintf(&b, "🎯 Здесь %s %s %s.", plural(c.Spawns, "пойман", "поймано", "поймано"), num(c.Spawns), plural(c.Spawns, "спавн", "спавна", "спавнов"))
		if c.Rarest != nil {
			fmt.Fprintf(&b, " Самый редкий улов: «%s» (%s)", c.Rarest.Card.Name, c.Rarest.Card.Rarity)
			if c.Rarest.Name != "" {
				fmt.Fprintf(&b, " — %s", c.Rarest.Name)
			}
			b.WriteString(".")
		}
		b.WriteString("\n")
	}

	if len(c.Hall) > 0 {
		b.WriteString("\n🏛 Зал славы\n")
		for _, l := range c.Hall {
			n := NominationOf(l.Metric)
			fmt.Fprintf(&b, "%s %s — %s · %s\n", n.Emoji, n.Title, l.Name, hallValue(r, l))
		}
	}

	t := r.Totals
	fmt.Fprintf(&b, "\nА во всём боте за %s %s: %s %s, %s %s на руках",
		num(t.Days), pluralDays(t.Days),
		num(t.Players), plural(t.Players, "игрок", "игрока", "игроков"),
		num(t.Copies), plural(t.Copies, "карта", "карты", "карт"))
	if t.Spawns > 0 {
		fmt.Fprintf(&b, ", %s %s", num(t.Spawns), plural(t.Spawns, "пойманный спавн", "пойманных спавна", "пойманных спавнов"))
	}
	if t.Seasons > 0 {
		fmt.Fprintf(&b, ", %d %s", t.Seasons, plural(t.Seasons, "сезон", "сезона", "сезонов"))
	}
	b.WriteString(".\n\nСпасибо всем, кто играл ❤️")
	return b.String()
}

func hallValue(r *Report, l Leader) string {
	v := l.Value
	switch l.Metric {
	case MetricCollection:
		return fmt.Sprintf("%s %s", num(v), plural(v, "карта", "карты", "карт"))
	case MetricLucky:
		return fmt.Sprintf("%s %s высших редкостей", num(v), plural(v, "карта", "карты", "карт"))
	case MetricSpawns:
		return fmt.Sprintf("%s %s здесь", num(v), plural(v, "спавн", "спавна", "спавнов"))
	case MetricMedals:
		n := 0
		if p := r.PlayerByID(l.UserID); p != nil {
			n = len(p.Medals)
		}
		return fmt.Sprintf("%d %s", n, plural(n, "медаль", "медали", "медалей"))
	case MetricStreak:
		return fmt.Sprintf("%s %s подряд", num(v), pluralDays(v))
	case MetricVeteran:
		return fmt.Sprintf("%s %s с ботом", num(v), pluralDays(v))
	}
	return num(v)
}

// SummaryText is a one-screen overview of the whole field, for the owner: who
// got which nomination. Not sent to players.
func SummaryText(r *Report) string {
	var b strings.Builder
	t := r.Totals
	fmt.Fprintf(&b, "Итоги: %d из %d %s с картами, %d %s, %d %s.\n\n",
		t.Players, t.Signups, pluralGen(t.Signups, "игрока", "игроков"),
		len(r.Chats), plural(len(r.Chats), "чат", "чата", "чатов"),
		t.Days, pluralDays(t.Days))

	count := map[Metric]int{}
	for _, p := range r.Players {
		if p.Active {
			count[p.Nomination]++
		}
	}
	b.WriteString("Номинации:\n")
	for _, m := range metricOrder {
		if count[m] > 0 {
			n := NominationOf(m)
			fmt.Fprintf(&b, "%s %s — %d\n", n.Emoji, n.Title, count[m])
		}
	}
	return b.String()
}

func ownersPhrase(owners int) string {
	if owners <= 1 {
		return "есть только у тебя"
	}
	o := owners - 1
	return fmt.Sprintf("есть ещё только у %s %s", num(o), pluralGen(o, "игрока", "игроков"))
}

var monthsGen = []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

func dateRu(t time.Time) string {
	t = t.In(msk)
	return fmt.Sprintf("%d %s %d", t.Day(), monthsGen[t.Month()-1], t.Year())
}

func plural(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	m10, m100 := n%10, n%100
	switch {
	case m10 == 1 && m100 != 11:
		return one
	case m10 >= 2 && m10 <= 4 && (m100 < 10 || m100 >= 20):
		return few
	default:
		return many
	}
}

// pluralGen is the genitive after "у"/"среди": у 1 игрока, у 2 игроков.
func pluralGen(n int, one, many string) string {
	if n%10 == 1 && n%100 != 11 {
		return one
	}
	return many
}

func pluralDays(n int) string { return plural(n, "день", "дня", "дней") }

func pct(a, b int) int {
	if b <= 0 {
		return 0
	}
	return a * 100 / b
}

// num groups thousands with a narrow no-break space: 12 400.
func num(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var out []byte
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, " "...)
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
