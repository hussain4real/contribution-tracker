package whatsapp

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

type Inbound struct {
	ID, From, Type, Text      string
	BusinessID, PhoneNumberID string
	SentAt                    time.Time
	ReplyPending              bool
	Media                     Media
	VoiceNote                 bool
	Caption                   string
	Contacts                  []Contact
}

// DisplayName is only for the sender's private group preview.
type Contact struct {
	DisplayName string `json:"-"`
	Phones      []ContactPhone
	Emails      []string
}

type ContactPhone struct{ Phone, ID string }

func sharedContacts(msg map[string]any) []Contact {
	cards, _ := msg["contacts"].([]any)
	contacts := make([]Contact, 0, len(cards))
	for _, rawCard := range cards {
		card, _ := rawCard.(map[string]any)
		phones, _ := card["phones"].([]any)
		emails, _ := card["emails"].([]any)
		var contact Contact
		if len(cards) > 1 {
			name, _ := card["name"].(map[string]any)
			contact.DisplayName, _ = name["formatted_name"].(string)
			if strings.TrimSpace(contact.DisplayName) == "" {
				first, _ := name["first_name"].(string)
				middle, _ := name["middle_name"].(string)
				last, _ := name["last_name"].(string)
				contact.DisplayName = strings.Join([]string{first, middle, last}, " ")
			}
		}
		for _, raw := range phones {
			item, _ := raw.(map[string]any)
			phone, _ := item["phone"].(string)
			id, _ := item["wa_id"].(string)
			contact.Phones = append(contact.Phones, ContactPhone{Phone: phone, ID: id})
		}
		for _, raw := range emails {
			item, _ := raw.(map[string]any)
			email, _ := item["email"].(string)
			contact.Emails = append(contact.Emails, email)
		}
		contacts = append(contacts, contact)
	}
	return contacts
}

type PrivateHandler func(context.Context, Inbound) (bool, error)

func ProcessWebhookPayload(ctx context.Context, payload map[string]any, handle PrivateHandler) error {
	entries, ok := payload["entry"].([]any)
	if !ok {
		return nil
	}

	for _, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		changes, ok := entry["changes"].([]any)
		if !ok {
			continue
		}
		for _, rawChange := range changes {
			change, ok := rawChange.(map[string]any)
			if !ok {
				continue
			}
			field, _ := change["field"].(string)
			value, ok := change["value"].(map[string]any)
			if !ok {
				continue
			}

			switch field {
			case "messages":
				businessID, _ := entry["id"].(string)
				if err := handleMessagesChange(ctx, businessID, value, handle); err != nil {
					return err
				}
			case "message_template_status_update":
				slog.InfoContext(ctx, "WhatsApp template status update",
					"template_name", value["message_template_name"],
					"event", value["event"],
					"reason", value["reason"],
				)
			}
		}
	}

	return nil
}

func handleMessagesChange(ctx context.Context, businessID string, value map[string]any, handle PrivateHandler) error {
	metadata, _ := value["metadata"].(map[string]any)
	phoneNumberID, _ := metadata["phone_number_id"].(string)

	if statuses, ok := value["statuses"].([]any); ok {
		for _, raw := range statuses {
			if status, ok := raw.(map[string]any); ok {
				if err := updateDeliveryStatus(ctx, status); err != nil {
					return err
				}
			}
		}
	}

	if messages, ok := value["messages"].([]any); ok {
		for _, raw := range messages {
			if msg, ok := raw.(map[string]any); ok {
				if err := recordInboundMessage(ctx, businessID, phoneNumberID, msg, handle); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func updateDeliveryStatus(ctx context.Context, status map[string]any) error {
	waID, _ := status["id"].(string)
	newStatus, _ := status["status"].(string)
	if waID == "" || newStatus == "" {
		return nil
	}

	updates := db.Values{"status": newStatus}
	if errs, ok := status["errors"].([]any); ok && len(errs) > 0 {
		if first, ok := errs[0].(map[string]any); ok {
			if code, ok := first["code"]; ok {
				updates["error_code"] = stringifyScalar(code)
			}
			if title, ok := first["title"].(string); ok && title != "" {
				updates["error_message"] = title
			}
		}
	}

	// Playback proves delivery even if an earlier receipt arrives late.
	_, err := db.Table("whatsapp_messages").
		WhereEq("wa_message_id", waID).
		WhereEq("direction", models.WhatsAppDirectionOutbound).
		WhereNe("status", "played").
		Update(ctx, updates)

	return err
}

func recordInboundMessage(ctx context.Context, businessID, phoneNumberID string, msg map[string]any, handle PrivateHandler) error {
	waID, _ := msg["id"].(string)
	from, _ := msg["from"].(string)
	msgType, _ := msg["type"].(string)
	if msgType == "" {
		msgType = "unknown"
	}

	var replyPending bool
	if waID != "" {
		existing, err := model.Query[models.WhatsAppMessage]().Select("id", "pending_assistant_reply").WhereEq("wa_message_id", waID).First[models.WhatsAppMessage](ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		replyPending = existing.PendingReply != nil
		if err == nil && !replyPending {
			return nil
		}
	}

	var body *string
	if msgType == "text" {
		if txt, ok := msg["text"].(map[string]any); ok {
			if b, ok := txt["body"].(string); ok {
				body = &b
			}
		}
	}

	var waTS *time.Time
	if rawTS, ok := msg["timestamp"]; ok {
		if sec, err := strconv.ParseInt(stringifyScalar(rawTS), 10, 64); err == nil && sec > 0 {
			t := time.Unix(sec, 0).UTC()
			waTS = &t
		}
	}

	inbound := Inbound{ID: waID, From: from, Type: msgType, BusinessID: businessID, PhoneNumberID: phoneNumberID, ReplyPending: replyPending}
	if body != nil {
		inbound.Text = *body
	}
	if msgType == "contacts" {
		inbound.Contacts = sharedContacts(msg)
	}
	if msgType == "image" || msgType == "document" || msgType == "audio" {
		attachment, _ := msg[msgType].(map[string]any)
		inbound.Media.ID, _ = attachment["id"].(string)
		inbound.Media.MimeType, _ = attachment["mime_type"].(string)
		inbound.Media.SHA256, _ = attachment["sha256"].(string)
		inbound.Caption, _ = attachment["caption"].(string)
		if msgType == "audio" {
			meta, _ := msg["context"].(map[string]any)
			voice, marked := attachment["voice"]
			inbound.VoiceNote = (!marked || voice == true) && meta["forwarded"] != true && meta["frequently_forwarded"] != true
			inbound.Caption = ""
		}
	}
	if waTS != nil {
		inbound.SentAt = *waTS
	}
	if handled, err := handle(ctx, inbound); handled || err != nil || replyPending {
		return err
	}

	var userID, familyID *int64
	if user, err := findUserByPhone(ctx, from); err == nil && user != nil {
		id := user.ID
		userID = &id
		if user.CurrentFamilyID != nil {
			fid := *user.CurrentFamilyID
			familyID = &fid
		} else if user.FamilyID != nil {
			fid := *user.FamilyID
			familyID = &fid
		}
	}

	row := models.WhatsAppMessage{
		Direction:   models.WhatsAppDirectionInbound,
		From:        &from,
		To:          &phoneNumberID,
		Type:        msgType,
		Body:        body,
		Payload:     &db.JSON[map[string]any]{V: msg},
		Status:      "received",
		FamilyID:    familyID,
		UserID:      userID,
		WATimestamp: waTS,
	}
	if waID != "" {
		row.WAMessageID = &waID
	}

	return model.Create(ctx, &row)
}

func findUserByPhone(ctx context.Context, phone string) (*models.User, error) {
	normalised := NormalisePhone(phone)
	if normalised == "" {
		return nil, nil
	}

	users, err := model.Query[models.User]().
		WhereNotNull("whatsapp_phone").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	for i := range users {
		if users[i].WhatsappPhone != nil && NormalisePhone(*users[i].WhatsappPhone) == normalised {
			return &users[i], nil
		}
	}

	return nil, nil
}

func stringifyScalar(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return strconv.FormatInt(int64(s), 10)
	case int64:
		return strconv.FormatInt(s, 10)
	case int:
		return strconv.Itoa(s)
	default:
		return ""
	}
}
