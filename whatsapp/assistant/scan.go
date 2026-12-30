package assistant

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"

	"app/agents"
	"app/enums"
	"app/models"
	"app/policies"
	"app/services"
	"app/whatsapp"
)

const (
	scanHelp          = "📷 *Scan a transfer receipt*\n\nAttach your own clear JPG or PNG with the caption *SCAN*. I’ll ask before reading the image. For PDFs or manual entry, attach the receipt with the amount and date, for example *PROOF 4000 2026-03-28*."
	scanConsent       = "📷 *Read this receipt?*\n\nFamilyFund can read the transfer amount and date on its own server. The image stays out of external AI services. Only use your own receipt.\n\nYou’ll see a preview. Nothing is submitted to officers until you confirm separately."
	noScan            = "⌛ *No matching scan*\n\nUse the code from your latest scan request or resend the photo with *SCAN*."
	unreadableReceipt = "📎 *Please enter the details*\n\nI couldn’t safely read one completed transfer in this family’s currency. Nothing was submitted. Reattach the receipt with *PROOF* followed by the whole amount and payment date, for example *PROOF 4000 2026-03-28*."
)

func (d *draft) mayRead(in transactionInput, sent time.Time) bool {
	return d != nil && d.Input.Kind == "scan" && d.Code != "" && d.Code == in.Code &&
		sent.Unix() >= d.Created.Unix() && sent.Before(d.Expires)
}

// Read outside database locks. Recheck the single-use authorization under the link lock before saving a preview.
func (p pendingReply) readReceipt(ctx context.Context, m *agents.WhatsAppMember, msg whatsapp.Inbound, in *transactionInput) error {
	if !m.Transactions.Proof {
		return nil
	}
	link, err := model.Query[models.WhatsAppAssistantLink]().WhereEq("id", p.LinkID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	d, err := draftFor(ctx, &link, m)
	if err != nil || !d.mayRead(*in, msg.SentAt) {
		return err
	}
	ok, err := auth.Allows(ctx, m.User, policies.CreatePaymentProof())
	if err != nil || !ok {
		return err
	}
	if ok, err := d.campaignUnchanged(ctx, m); err != nil || !ok {
		return err
	}
	in.Media = d.Input.Media
	data, err := services.From(ctx).WhatsApp.Download(ctx, in.Media, 10<<20)
	if err != nil {
		return nil
	}
	input, ok := receiptPixels(data)
	if !ok {
		return nil
	}
	result, err := process.WithoutInheritingEnv().Env("OMP_THREAD_LIMIT", "1").
		Input(input).Timeout(10*time.Second).Run(ctx, "tesseract", "stdin", "stdout", "-l", "eng", "--psm", "6", "tsv")
	if err != nil || !result.Successful() {
		return nil
	}
	n, day := receiptDetails(result.Output, m.Family.Currency)
	if n == 0 || day == "" || day > date.Now(ctx).UTC().Format(time.DateOnly) {
		return nil
	}
	// Pin the exact previewed bytes even when the original webhook omitted the file digest.
	in.Media.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	in.Amount, in.Day, in.Method, in.Scanned = n, day, enums.PaymentMethodBankTransfer, true
	return nil
}

// Send only bounded grayscale pixels to the local reader, never the original file or its metadata.
func receiptPixels(data []byte) (string, bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > 6000 || cfg.Height > 6000 || cfg.Width*cfg.Height > 8_000_000 {
		return "", false
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	bounds := picture.Bounds()
	gray := image.NewGray(bounds)
	draw.Draw(gray, bounds, image.White, image.Point{}, draw.Src)
	draw.Draw(gray, bounds, picture, bounds.Min, draw.Over)
	return fmt.Sprintf("P5\n%d %d\n255\n", cfg.Width, cfg.Height) + string(gray.Pix), true
}

var (
	receiptLabel    = regexp.MustCompile("^(?:TRANSFER |TRANSACTION |PAYMENT )?(?:AMOUNT(?: SENT| TRANSFERRED)?|DATE(?: & TIME)?) *:?$")
	receiptAmount   = regexp.MustCompile("^(?:TRANSFER |TRANSACTION |PAYMENT )?AMOUNT(?: SENT| TRANSFERRED)? *:? *([A-Z]{3}|₦) *([0-9][0-9,.]*)$")
	receiptDate     = regexp.MustCompile("^(?:TRANSFER |TRANSACTION |PAYMENT )?DATE(?: & TIME)? *:? *([0-9]{4}-[0-9]{2}-[0-9]{2}|[0-9]{1,2} [A-Z]{3,9},? [0-9]{4})(?:[ ,T]+[0-9]{1,2}:[0-9]{2}(?::[0-9]{2})?(?: ?[AP]M)?)?$")
	transferStatus  = regexp.MustCompile("^(?:(?:BANK |FUNDS? |MONEY )?TRANSFER +(?:WAS )?(?:SUCCESSFUL|COMPLETED)|(?:SUCCESSFUL|COMPLETED) +(?:BANK )?TRANSFER|(?:TRANSACTION )?STATUS *:? *(?:SUCCESSFUL|COMPLETED|SUCCESS))$")
	transferWord    = regexp.MustCompile("^(?:(?:BANK |FUNDS? |MONEY )?TRANSFER(?: RECEIPT)?|(?:TRANSACTION )?TYPE *:? *(?:BANK )?TRANSFER)$")
	invalidTransfer = regexp.MustCompile("\\b(?:PENDING|PROCESSING|FAILED|UNSUCCESSFUL|REVERSED|REJECTED|CANCELLED|CANCELED|DECLINED|REFUNDED|SCHEDULED|INCOMPLETE)\\b")
)

// Read only unambiguous fields. Never treat a bare number, a fee or an account balance as the transfer.
func receiptDetails(tsv, currency string) (int64, string) {
	if len(tsv) > 256<<10 {
		return 0, ""
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "₦" || currency == "" {
		currency = "NGN"
	}
	var n int64
	var day string
	var transfer, success bool
	lines := receiptLines(tsv)
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if receiptLabel.MatchString(line.text) && i+1 < len(lines) {
			i++
			line.text += " " + lines[i].text
			line.confident = line.confident && lines[i].confident
		}
		if invalidTransfer.MatchString(line.text) {
			return 0, ""
		}
		if line.confident && transferWord.MatchString(line.text) {
			transfer = true
		}
		if line.confident && transferStatus.MatchString(line.text) {
			transfer = transfer || strings.Contains(line.text, "TRANSFER")
			success = true
		}
		if parts := receiptAmount.FindStringSubmatch(line.text); parts != nil {
			if n != 0 || !line.confident || (parts[1] != currency && !(currency == "NGN" && parts[1] == "₦")) {
				return 0, ""
			}
			n = amount(parts[2], currency)
			if n == 0 {
				return 0, ""
			}
		} else if strings.HasPrefix(line.text, "AMOUNT") || strings.Contains(line.text, " AMOUNT") {
			return 0, ""
		}
		if parts := receiptDate.FindStringSubmatch(line.text); parts != nil {
			if day != "" || !line.confident {
				return 0, ""
			}
			for _, layout := range []string{time.DateOnly, "2 Jan 2006", "2 January 2006"} {
				if paid, err := time.Parse(layout, strings.ReplaceAll(parts[1], ",", "")); err == nil && paid.Year() >= 2000 {
					day = paid.Format(time.DateOnly)
					break
				}
			}
			if day == "" {
				return 0, ""
			}
		} else if strings.HasPrefix(line.text, "DATE") || strings.Contains(line.text, " DATE") {
			return 0, ""
		}
	}
	if !success || !transfer || n == 0 || day == "" {
		return 0, ""
	}
	return n, day
}

type receiptLine struct {
	text      string
	confident bool
}

func receiptLines(tsv string) []receiptLine {
	var lines []receiptLine
	var words []string
	flush := func() {
		if len(words) > 0 {
			lines[len(lines)-1].text = strings.ToUpper(strings.Join(words, " "))
			words = words[:0]
		}
	}
	// Tesseract's TSV uses level 5 for words, each with its own confidence.
	for row := range strings.SplitSeq(tsv, "\n") {
		cols := strings.SplitN(row, "\t", 12)
		if len(cols) != 12 || cols[0] != "5" {
			flush()
			continue
		}
		if len(words) == 0 {
			lines = append(lines, receiptLine{confident: true})
		}
		confidence, err := strconv.ParseFloat(cols[10], 64)
		if err != nil || !(confidence >= 80 && confidence <= 100) {
			lines[len(lines)-1].confident = false
		}
		words = append(words, strings.TrimSpace(cols[11]))
	}
	flush()
	return lines
}
