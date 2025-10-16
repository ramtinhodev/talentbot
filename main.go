package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type Step int

const (
	StepNone Step = iota
	StepWaitAmount
	StepWaitLink
	StepWaitIDStatus
	StepWaitReferralLink
	StepWaitReferralAmount
	StepWaitPremiumID
	StepWaitPremiumConfirm
	StepWaitGiftComment
	StepWaitGiftID
	StepWaitGiftConfirm
	StepWaitStarsAmount
	StepWaitStarsID
	StepWaitStarsConfirm
	StepWaitNFTType
	StepWaitSupportMessage
	SUPPORT_CHAT_ID = int64(8426098435) // آیدی @LeeCallahan ✅
)

type UserState struct {
	Step            Step
	Amount          int
	PostLink        string
	PremiumMonth    int
	PremiumPriceUSD float64
	GiftProduct     string
	GiftComment     string
	GiftRecipient   string
	GiftPriceUSD    float64
	StarsAmount     int
	StarsPriceUSD   float64
	NFTType         string
	SupportMessage  string
	LastTicketTime  time.Time
}

func getUSDToIRR() (float64, error) {
	resp, err := http.Get("https://api.tgju.org/v3/market/exchange")
	if err != nil {
		log.Printf("tgju error: %v", err)
		return 109500, nil
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return 109500, nil
	}

	var data struct {
		Data struct {
			Dollar struct {
				P float64 `json:"p"`
			} `json:"dollar"`
		} `json:"data"`
	}

	if err := json.Unmarshal(bodyBytes, &data); err != nil {
		log.Printf("JSON Error: %v", err)
		return 109500, nil
	}

	rate := data.Data.Dollar.P / 10
	if rate > 50000 && rate < 200000 {
		return rate, nil
	}
	return 109500, nil
}

func isValidTelegramID(id string) bool {
	if num, err := strconv.ParseInt(id, 10, 64); err == nil && num > 0 {
		return true
	}

	re := regexp.MustCompile(`^@?[a-zA-Z][a-zA-Z0-9_]{4,31}$`)
	return re.MatchString(id)
}

func calculatePriceWithProfit(baseUSD float64) float64 {
	usdToIRR, _ := getUSDToIRR()
	baseIRR := baseUSD * usdToIRR
	profitIRR := baseIRR * 1.10
	return profitIRR / usdToIRR
}

func main() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if strings.TrimSpace(token) == "" {
		log.Fatal("توکن بات پیدا نشد. لطفاً TELEGRAM_BOT_TOKEN را تنظیم کنید.")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("ساخت بات ناموفق بود: %v", err)
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	userStates := make(map[int64]*UserState)
	supportTickets := make(map[int64][]string)
	ticketCounter := 1

	mainKeyboard := tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("⭐ استارز روی پست"),
			tgbotapi.NewKeyboardButton("⭐ استارز مستقیم"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("💎 زیرمجموعه گیری"),
			tgbotapi.NewKeyboardButton("🚀 پرمیوم تلگرام"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🎁 گیفت استارز"),
			tgbotapi.NewKeyboardButton("🖼️ گیفت NFT"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("📞 پشتیبانی"),
		),
	)

	backToMenuKeyboard := tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🏠 منوی اصلی"),
		),
	)

	for update := range updates {
		if update.Message != nil {
			chatID := update.Message.Chat.ID
			text := strings.TrimSpace(update.Message.Text)

			state := userStates[chatID]
			if state == nil {
				state = &UserState{Step: StepNone}
				userStates[chatID] = state
			}

			if text == "🏠 منوی اصلی" {
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "🏠 *به منوی اصلی خوش آمدید!*\n\nلطفاً یکی از خدمات را انتخاب کنید:")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)
				continue
			}

			if text == "📞 پشتیبانی" {
				if time.Since(state.LastTicketTime).Minutes() < 30 {
					remaining := 30 - int(time.Since(state.LastTicketTime).Minutes())
					msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("⏳ *لطفاً %d دقیقه دیگر برای ثبت تیکت جدید صبر کنید!*", remaining))
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = mainKeyboard
					bot.Send(msg)
					continue
				}
				state.Step = StepWaitSupportMessage
				msg := tgbotapi.NewMessage(chatID, "*📝 پیام خود را وارد کنید:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)
				continue
			}

			switch state.Step {
			case StepWaitSupportMessage:
				if text == "." {
					state.Step = StepNone
					state.LastTicketTime = time.Now()
					ticketID := fmt.Sprintf("T%d", ticketCounter)
					ticketCounter++

					supportTickets[chatID] = append(supportTickets[chatID], ticketID)

					msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("*✅ تیکت %s ارسال شد!*", ticketID))
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = mainKeyboard
					bot.Send(msg)

					supportMsg := tgbotapi.NewMessage(SUPPORT_CHAT_ID, fmt.Sprintf(
						"*📞 تیکت جدید: %s*\n👤 *کاربر:* %d\n💬 *پیام:* %s",
						ticketID, chatID, state.SupportMessage))
					supportMsg.ParseMode = "Markdown"
					bot.Send(supportMsg)

					state.SupportMessage = ""
					continue
				}
				state.SupportMessage = text
				msg := tgbotapi.NewMessage(chatID, "*✅ پیام ثبت شد!*\n\nبرای ارسال تیکت، نقطه (.) وارد کنید:")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case StepWaitAmount:
				value, err := strconv.Atoi(text)
				if err != nil {
					msg := tgbotapi.NewMessage(chatID, "⚠️ *فقط عدد وارد کنید!*")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				if value < 1 || value > 500000 {
					msg := tgbotapi.NewMessage(chatID, "🚫 *بین 1 تا 500,000 استارز!*")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				state.Amount = value
				state.Step = StepWaitLink
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("✅ *%d استارز ثبت شد!*\n\n🔗 *لینک پست را بفرستید:*", value))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case StepWaitStarsAmount:
				value, err := strconv.Atoi(text)
				if err != nil {
					msg := tgbotapi.NewMessage(chatID, "⚠️ *فقط عدد وارد کنید!*")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				if value < 50 || value > 1000000 {
					msg := tgbotapi.NewMessage(chatID, "🚫 *بین 50 تا 1,000,000 استارز!*")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				state.StarsAmount = value
				state.StarsPriceUSD = calculatePriceWithProfit(float64(value) * 0.015)
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.StarsPriceUSD * usdToIRR)
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"✅ *%d استارز*\n💰 *%s تومان (%.3f$)*\n\n🔑 *آیدی گیرنده:*",
					value, formatNumber(priceIRR), state.StarsPriceUSD))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				state.Step = StepWaitStarsID
				bot.Send(msg)

			case StepWaitStarsID:
				if !isValidTelegramID(text) {
					msg := tgbotapi.NewMessage(chatID, "❌ *آیدی وارد نیست!*\n\n*مثال:*\n`123456789`\n`@username`")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
					continue
				}
				state.PostLink = text
				state.Step = StepWaitStarsConfirm
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.StarsPriceUSD * usdToIRR)
				info := fmt.Sprintf("*اطلاعات استارز مستقیم:*\n\n⭐ *تعداد:* %d\n👤 *گیرنده:* `%s`\n💰 *قیمت:* %s تومان",
					state.StarsAmount, state.PostLink, formatNumber(priceIRR))
				confirmBtns := tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(
						tgbotapi.NewInlineKeyboardButtonData("✅ تایید", "stars_confirm"),
						tgbotapi.NewInlineKeyboardButtonData("❌ انصراف", "stars_cancel"),
					),
				)
				msg := tgbotapi.NewMessage(chatID, info)
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = confirmBtns
				bot.Send(msg)

			case StepWaitLink:
				if !isValidLink(text) {
					msg := tgbotapi.NewMessage(chatID, "❌ *لینک معتبر نیست!*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
					continue
				}
				state.PostLink = text
				state.Step = StepWaitIDStatus

				idStatusBtns := tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(
						tgbotapi.NewInlineKeyboardButtonData("🔓 آیدی باز", "id_open"),
						tgbotapi.NewInlineKeyboardButtonData("🔒 آیدی مخفی", "id_closed"),
					),
				)
				msg := tgbotapi.NewMessage(chatID, "*🔐 وضعیت آیدی انتخاب کنید:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = idStatusBtns
				bot.Send(msg)

			case StepWaitReferralLink:
				if !isValidLink(text) {
					msg := tgbotapi.NewMessage(chatID, "❌ *لینک معتبر نیست!*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
					continue
				}
				state.PostLink = text
				state.Step = StepWaitReferralAmount
				msg := tgbotapi.NewMessage(chatID, "*✨ تعداد زیرمجموعه‌ها را وارد کنید:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case StepWaitReferralAmount:
				value, err := strconv.Atoi(text)
				if err != nil {
					msg := tgbotapi.NewMessage(chatID, "⚠️ *فقط عدد وارد کنید!*")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				state.Amount = value
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"✅ *سفارش ثبت شد!*\n\n🔗 *لینک:* %s\n👥 *تعداد:* %d\n\n💡 *پیام تستی*",
					state.PostLink, state.Amount))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case StepWaitPremiumID:
				if !isValidTelegramID(text) {
					msg := tgbotapi.NewMessage(chatID, "❌ *آیدی وارد نیست!*\n\n*مثال:*\n`123456789`\n`@username`")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
					continue
				}
				state.PostLink = text
				state.Step = StepWaitPremiumConfirm
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.PremiumPriceUSD * usdToIRR)
				confirmBtns := tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(
						tgbotapi.NewInlineKeyboardButtonData("✅ تایید", "premium_confirm"),
						tgbotapi.NewInlineKeyboardButtonData("❌ انصراف", "premium_cancel"),
					),
				)
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"*اطلاعات پرمیوم:*\n\n⏳ *مدت:* %d ماه\n💰 *قیمت:* %s تومان\n🔑 *آیدی:* `%s`",
					state.PremiumMonth, formatNumber(priceIRR), state.PostLink))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = confirmBtns
				bot.Send(msg)

			case StepWaitGiftComment:
				if text == "." {
					state.GiftComment = "بدون کامنت"
				} else {
					state.GiftComment = text
				}
				state.Step = StepWaitGiftID
				msg := tgbotapi.NewMessage(chatID, "*🔑 آیدی گیرنده گیفت:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case StepWaitGiftID:
				if !isValidTelegramID(text) {
					msg := tgbotapi.NewMessage(chatID, "❌ *آیدی وارد نیست!*\n\n*مثال:*\n`123456789`\n`@username`")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
					continue
				}
				state.GiftRecipient = text
				state.Step = StepWaitGiftConfirm
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.GiftPriceUSD * usdToIRR)
				info := fmt.Sprintf("*اطلاعات گیفت:*\n\n📦 *محصول:* %s\n💬 *کامنت:* %s\n👤 *گیرنده:* `%s`\n💰 *قیمت:* %s تومان",
					state.GiftProduct, state.GiftComment, state.GiftRecipient, formatNumber(priceIRR))
				confirmBtns := tgbotapi.NewInlineKeyboardMarkup(
					tgbotapi.NewInlineKeyboardRow(
						tgbotapi.NewInlineKeyboardButtonData("✅ تایید", "gift_confirm"),
						tgbotapi.NewInlineKeyboardButtonData("❌ انصراف", "gift_cancel"),
					),
				)
				msg := tgbotapi.NewMessage(chatID, info)
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = confirmBtns
				bot.Send(msg)

			default:
				if update.Message.IsCommand() && update.Message.Command() == "start" {
					msg := tgbotapi.NewMessage(chatID, "*سلام! 👋 خوش آمدید*\n\n*لطفاً یکی از خدمات را انتخاب کنید:*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = mainKeyboard
					bot.Send(msg)
					continue
				}

				if text == "⭐ استارز روی پست" {
					state.Step = StepWaitAmount
					msg := tgbotapi.NewMessage(chatID, "*✨ تعداد استارز (1-500,000):*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
				}

				if text == "⭐ استارز مستقیم" {
					state.Step = StepWaitStarsAmount
					msg := tgbotapi.NewMessage(chatID, "*✨ تعداد استارز (50-1,000,000):*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
				}

				if text == "💎 زیرمجموعه گیری" {
					state.Step = StepWaitReferralLink
					msg := tgbotapi.NewMessage(chatID, "*🔗 لینک رفرال خود را بفرستید:*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
				}

				if text == "🚀 پرمیوم تلگرام" {
					sendPremiumProducts(bot, chatID, state)
				}

				if text == "🎁 گیفت استارز" {
					sendGiftProducts(bot, chatID, state)
				}

				if text == "🖼️ گیفت NFT" {
					sendNFTTypes(bot, chatID, state)
				}
			}
		}

		if update.CallbackQuery != nil {
			cb := update.CallbackQuery
			chatID := cb.Message.Chat.ID
			data := cb.Data

			state := userStates[chatID]
			if state == nil {
				state = &UserState{Step: StepNone}
				userStates[chatID] = state
			}

			bot.Request(tgbotapi.NewCallback(cb.ID, ""))

			switch data {
			case "id_open", "id_closed":
				status := "باز"
				if data == "id_closed" {
					status = "مخفی"
				}
				result := fmt.Sprintf("*✅ سفارش ثبت شد!*\n\n📦 *جزئیات:*\n• *تعداد:* %d\n• *لینک:* %s\n• *وضعیت:* %s",
					state.Amount, state.PostLink, status)
				msg := tgbotapi.NewMessage(chatID, result)
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)
				state.Step = StepNone

			case "premium_0":
				state.PremiumMonth = 3
				state.PremiumPriceUSD = calculatePriceWithProfit(12.0)
				state.Step = StepWaitPremiumID
				msg := tgbotapi.NewMessage(chatID, "*🔑 آیدی اکانت:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case "premium_1":
				state.PremiumMonth = 6
				state.PremiumPriceUSD = calculatePriceWithProfit(16.0)
				state.Step = StepWaitPremiumID
				msg := tgbotapi.NewMessage(chatID, "*🔑 آیدی اکانت:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case "premium_2":
				state.PremiumMonth = 12
				state.PremiumPriceUSD = calculatePriceWithProfit(29.0)
				state.Step = StepWaitPremiumID
				msg := tgbotapi.NewMessage(chatID, "*🔑 آیدی اکانت:*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = backToMenuKeyboard
				bot.Send(msg)

			case "premium_confirm":
				state.Step = StepNone
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.PremiumPriceUSD * usdToIRR)
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"*✅ پرمیوم ثبت شد! 🎉*\n\n⏳ *مدت:* %d ماه\n💰 *قیمت:* %s تومان\n🔑 *آیدی:* %s\n\n*💡 پیام تستی*",
					state.PremiumMonth, formatNumber(priceIRR), state.PostLink))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case "premium_cancel":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*❌ لغو شد*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case "stars_confirm":
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.StarsPriceUSD * usdToIRR)
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"*✅ استارز ثبت شد! 🎉*\n\n⭐ *تعداد:* %d\n👤 *گیرنده:* %s\n💰 *قیمت:* %s تومان\n\n*💡 پیام تستی*",
					state.StarsAmount, state.PostLink, formatNumber(priceIRR)))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)
				state.Step = StepNone

			case "stars_cancel":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*❌ لغو شد*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case "gift_back":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*🏠 منوی اصلی*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case "gift_confirm":
				usdToIRR, _ := getUSDToIRR()
				priceIRR := int(state.GiftPriceUSD * usdToIRR)
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
					"*✅ گیفت ثبت شد! 🎉*\n\n📦 *محصول:* %s\n💬 *کامنت:* %s\n👤 *گیرنده:* %s\n💰 *قیمت:* %s تومان\n\n*💡 پیام تستی*",
					state.GiftProduct, state.GiftComment, state.GiftRecipient, formatNumber(priceIRR)))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)
				state.Step = StepNone

			case "gift_cancel":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*❌ لغو شد*")
				msg.ParseMode = "Markdown"
				bot.Send(msg)
				sendGiftProducts(bot, chatID, state)

			case "premium_back":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*🏠 منوی اصلی*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			case "nft_back":
				state.Step = StepNone
				msg := tgbotapi.NewMessage(chatID, "*🏠 منوی اصلی*")
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

			default:
				if strings.HasPrefix(data, "gift_") {
					indexStr := strings.TrimPrefix(data, "gift_")
					index, err := strconv.Atoi(indexStr)
					if err != nil {
						continue
					}
					products := getProducts()
					if index < 0 || index >= len(products) {
						continue
					}
					p := products[index]
					state.GiftProduct = p.Name
					state.GiftPriceUSD = calculatePriceWithProfit(p.PriceUSD)
					state.Step = StepWaitGiftComment
					msg := tgbotapi.NewMessage(chatID, "*💬 کامنت ( . = بدون کامنت ):*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
				}

				if strings.HasPrefix(data, "premium_") {
					indexStr := strings.TrimPrefix(data, "premium_")
					index, err := strconv.Atoi(indexStr)
					if err != nil {
						continue
					}
					premiums := getPremiumProducts()
					if index < 0 || index >= len(premiums) {
						continue
					}
					p := premiums[index]
					state.PremiumMonth = p.Months
					state.PremiumPriceUSD = calculatePriceWithProfit(p.PriceUSD)
					state.Step = StepWaitPremiumID
					msg := tgbotapi.NewMessage(chatID, "*🔑 آیدی اکانت:*")
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = backToMenuKeyboard
					bot.Send(msg)
				}

				if strings.HasPrefix(data, "nft_") {
					indexStr := strings.TrimPrefix(data, "nft_")
					index, err := strconv.Atoi(indexStr)
					if err != nil {
						continue
					}
					nfts := getNFTTypes()
					if index < 0 || index >= len(nfts) {
						continue
					}
					n := nfts[index]
					state.NFTType = n.Name
					state.Step = StepNone
					msg := tgbotapi.NewMessage(chatID, fmt.Sprintf(
						"*✅ %s انتخاب شد! 🎉*\n\n🖼️ *نوع:* %s\n\n*💡 پیام تستی*",
						n.Name, n.Name))
					msg.ParseMode = "Markdown"
					msg.ReplyMarkup = mainKeyboard
					bot.Send(msg)
				}
			}
		}

		// ✅ مدیریت پاسخ‌های پشتیبانی از 8426098435 - فیکس شده!
		if update.Message != nil && update.Message.Chat.ID == SUPPORT_CHAT_ID {
			text := update.Message.Text
			if strings.HasPrefix(text, "/reply ") {
				parts := strings.SplitN(text, " ", 3)
				if len(parts) < 3 {
					msg := tgbotapi.NewMessage(update.Message.Chat.ID, "❌ *فرمت اشتباه!*\n\n*مثال:* /reply T123 پاسخ شما")
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}
				ticketID := parts[1]
				response := parts[2]

				var targetChatID int64
				for cID, tickets := range supportTickets {
					for _, ticket := range tickets {
						if ticket == ticketID {
							targetChatID = cID
							break
						}
					}
				}

				if targetChatID == 0 {
					msg := tgbotapi.NewMessage(update.Message.Chat.ID, fmt.Sprintf("❌ *تیکت %s یافت نشد!*", ticketID))
					msg.ParseMode = "Markdown"
					bot.Send(msg)
					continue
				}

				msg := tgbotapi.NewMessage(targetChatID, fmt.Sprintf("*📞 پاسخ به تیکت %s:*\n\n%s", ticketID, response))
				msg.ParseMode = "Markdown"
				msg.ReplyMarkup = mainKeyboard
				bot.Send(msg)

				confirmMsg := tgbotapi.NewMessage(update.Message.Chat.ID, fmt.Sprintf("*✅ پاسخ به تیکت %s ارسال شد!*", ticketID))
				confirmMsg.ParseMode = "Markdown"
				bot.Send(confirmMsg)
			}
		}
	}
}

type PremiumProduct struct {
	Name     string
	PriceUSD float64
	Months   int
}

func sendPremiumProducts(bot *tgbotapi.BotAPI, chatID int64, state *UserState) {
	usdToIRR, _ := getUSDToIRR()
	premiums := getPremiumProducts()

	var buttons [][]tgbotapi.InlineKeyboardButton
	for i, p := range premiums {
		profitPriceUSD := calculatePriceWithProfit(p.PriceUSD)
		priceIRR := int(profitPriceUSD * usdToIRR)
		formattedPrice := formatNumber(priceIRR)
		btn := tgbotapi.NewInlineKeyboardButtonData(
			fmt.Sprintf("%s - %s تومان", p.Name, formattedPrice),
			"premium_"+strconv.Itoa(i),
		)
		buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(btn))
	}

	buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("🏠 منوی اصلی", "premium_back"),
	))

	msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("*🚀 پرمیوم تلگرام*\n\n*نرخ دلار:* %s تومان\n━━━━━━━━━━━━━━━", formatNumber(int(usdToIRR))))
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(buttons...)
	bot.Send(msg)
}

func getPremiumProducts() []PremiumProduct {
	return []PremiumProduct{
		{"3 ماه", 12.0, 3},
		{"6 ماه", 16.0, 6},
		{"12 ماه", 29.0, 12},
	}
}

type NFTProduct struct {
	Name string
}

func sendNFTTypes(bot *tgbotapi.BotAPI, chatID int64, state *UserState) {
	nfts := getNFTTypes()

	var buttons [][]tgbotapi.InlineKeyboardButton
	for i, n := range nfts {
		btn := tgbotapi.NewInlineKeyboardButtonData(
			n.Name,
			"nft_"+strconv.Itoa(i),
		)
		buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(btn))
	}

	buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("🏠 منوی اصلی", "nft_back"),
	))

	msg := tgbotapi.NewMessage(chatID, "*🖼️ گیفت NFT*\n\n*نوع NFT را انتخاب کنید:*\n━━━━━━━━━━━━━━━")
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(buttons...)
	bot.Send(msg)
}

func getNFTTypes() []NFTProduct {
	return []NFTProduct{
		{"🏪 مارکت تلگرام"},
		{"🌐 پورتال"},
		{"🛒 مارکت"},
		{"🚇 تونل"},
	}
}

func sendGiftProducts(bot *tgbotapi.BotAPI, chatID int64, state *UserState) {
	usdToIRR, _ := getUSDToIRR()
	products := getProducts()

	var buttons [][]tgbotapi.InlineKeyboardButton
	for i, p := range products {
		profitPriceUSD := calculatePriceWithProfit(p.PriceUSD)
		priceIRR := int(profitPriceUSD * usdToIRR)
		formattedPrice := formatNumber(priceIRR)
		btn := tgbotapi.NewInlineKeyboardButtonData(
			fmt.Sprintf("%s - %s تومان", p.Name, formattedPrice),
			"gift_"+strconv.Itoa(i),
		)
		buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(btn))
	}

	buttons = append(buttons, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("🏠 منوی اصلی", "gift_back"),
	))

	msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("*🎁 گیفت استارز*\n\n*نرخ دلار:* %s تومان\n━━━━━━━━━━━━━━━", formatNumber(int(usdToIRR))))
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(buttons...)
	bot.Send(msg)
}

func getProducts() []struct {
	Name     string
	PriceUSD float64
} {
	return []struct {
		Name     string
		PriceUSD float64
	}{
		{"🧸(15⭐)", 0.224},
		{"💝(15⭐)", 0.224},
		{"🎁(25⭐)", 0.375},
		{"🌹(25⭐)", 0.375},
		{"🎂(50⭐)", 0.75},
		{"🚀(50⭐)", 0.75},
		{"🍾(50⭐)", 0.75},
		{"🏆(100⭐)", 1.5},
		{"💍(100⭐)", 1.5},
		{"💎(100⭐)", 1.5},
	}
}

func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	length := len(s)
	if length <= 3 {
		return s
	}
	var result []string
	for i := length; i > 0; i -= 3 {
		start := i - 3
		if start < 0 {
			start = 0
		}
		result = append([]string{s[start:i]}, result...)
	}
	return strings.Join(result, ",")
}

func isValidLink(link string) bool {
	re := regexp.MustCompile(`(?i)^(https?:\/\/)?(t\.me|telegram\.me)\/[^\s]+$`)
	return re.MatchString(link)
}
