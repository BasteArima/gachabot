package telegram

import (
	"log"
	"strconv"
	"strings"

	"gachabot/internal/service/farewell"

	tele "gopkg.in/telebot.v3"
)

// HandleFarewellPreview shows the owner what the closing wrap-up will say,
// before anything is sent to players. Owner-only and silent for everyone else.
//
//	/farewell            — in private: the owner's own wrap-up; in a group: this chat's
//	/farewell 42         — player by internal id
//	/farewell @nick      — player by username
//	/farewell tg:-100… / ds:123…  — a registered chat
//	/farewell all        — who got which nomination
//
// Texts go out without a parse mode: they are built from player names.
func (b *Bot) HandleFarewellPreview(ctx tele.Context) error {
	if ctx.Sender() == nil || ctx.Sender().ID != b.adminID {
		return nil
	}

	rep, err := b.farewell.Report()
	if err != nil {
		log.Printf("[FAREWELL] не удалось собрать итоги: %v", err)
		return ctx.Send("Не получилось собрать итоги: " + err.Error())
	}

	arg := ""
	if args := ctx.Args(); len(args) > 0 {
		arg = strings.TrimSpace(args[0])
	}

	switch {
	case arg == "all":
		return ctx.Send(farewell.SummaryText(rep))

	case arg == "" && ctx.Chat().Type != tele.ChatPrivate:
		c := rep.ChatByID("telegram", ctx.Chat().ID)
		if c == nil {
			return ctx.Send("Этого чата нет в реестре — итогов чата для него не будет.")
		}
		return ctx.Send(farewell.ChatText(rep, c))

	case arg == "":
		u, err := b.repo.GetUserByTelegramID(b.adminID)
		if err != nil || u == nil {
			return ctx.Send("Тебя нет среди игроков.")
		}
		return b.sendFarewellPlayer(ctx, rep, u.ID)

	case strings.HasPrefix(arg, "tg:") || strings.HasPrefix(arg, "ds:"):
		platform := "telegram"
		if strings.HasPrefix(arg, "ds:") {
			platform = "discord"
		}
		id, err := strconv.ParseInt(arg[3:], 10, 64)
		if err != nil {
			return ctx.Send("Не понял id чата.")
		}
		c := rep.ChatByID(platform, id)
		if c == nil {
			return ctx.Send("Такого чата нет в реестре.")
		}
		return ctx.Send(farewell.ChatText(rep, c))

	case strings.HasPrefix(arg, "@"):
		u, err := b.repo.GetUserByUsername(strings.TrimPrefix(arg, "@"))
		if err != nil {
			return ctx.Send("Игрок с таким ником не найден.")
		}
		return b.sendFarewellPlayer(ctx, rep, u.ID)

	default:
		id, err := strconv.ParseInt(arg, 10, 64)
		if err != nil {
			return ctx.Send("Формат: /farewell [ID | @ник | tg:ID | ds:ID | all]")
		}
		return b.sendFarewellPlayer(ctx, rep, id)
	}
}

func (b *Bot) sendFarewellPlayer(ctx tele.Context, rep *farewell.Report, userID int64) error {
	p := rep.PlayerByID(userID)
	if p == nil {
		return ctx.Send("Игрок не найден.")
	}
	return ctx.Send(farewell.PlayerText(rep, p))
}
