package inbox

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/models"
	"app/plans"
	"app/services"
	"app/whatsapp"
)

const (
	ReplyWindowHours = 24
	maxReplyLength   = 4096
)

type ThreadSummary struct {
	Phone        string    `json:"phone"`
	MemberID     *int64    `json:"member_id"`
	MemberName   *string   `json:"member_name"`
	LastAt       time.Time `json:"last_at"`
	LastBody     *string   `json:"last_body"`
	MessageCount int       `json:"message_count"`
}

type ThreadMessage struct {
	ID           int64                    `json:"id"`
	Direction    models.WhatsAppDirection `json:"direction"`
	Body         *string                  `json:"body"`
	TemplateName *string                  `json:"template_name"`
	Status       string                   `json:"status"`
	CreatedAt    string                   `json:"created_at"`
}

type ThreadMember struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ReplyForm struct {
	Body string `json:"body"`
}

func (f *ReplyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(maxReplyLength)),
	)
}

// Index renders the family's WhatsApp inbox with threads grouped by phone
// number. Restricted to Admin and Financial Secretary roles (or custom roles
// granting members.view).
func Index(r *web.Request) *web.Response {
	family, err := authorizeInboxAccess(r)
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.WhatsAppMessage]().
		WhereEq("family_id", family.ID).
		Where("type", "!=", models.WhatsAppPrivate).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	threads, err := groupThreads(r, messages)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Inbox/Index", inertia.Props{
		"threads": threads,
	})
}

// Show renders a single chronological WhatsApp conversation thread for a
// normalized numeric phone number.
func Show(r *web.Request) *web.Response {
	family, err := authorizeInboxAccess(r)
	if err != nil {
		return web.Fail(err)
	}

	phone := whatsapp.NormalisePhone(r.PathValue("phone"))
	if phone == "" {
		return web.Abort(http.StatusNotFound)
	}

	messages, err := model.Query[models.WhatsAppMessage]().
		WhereEq("family_id", family.ID).
		WhereGroup(func(q *model.Builder[models.WhatsAppMessage]) *model.Builder[models.WhatsAppMessage] {
			return q.WhereEq("from", phone).OrWhereEq("to", phone)
		}).
		OrderBy("created_at").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]ThreadMessage, 0, len(messages))
	for _, msg := range messages {
		items = append(items, ThreadMessage{
			ID:           msg.ID,
			Direction:    msg.Direction,
			Body:         msg.Body,
			TemplateName: msg.TemplateName,
			Status:       msg.Status,
			CreatedAt:    msg.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	lastInbound, hasLastInbound, err := latestInboundMessage(r, family.ID, phone)
	if err != nil {
		return web.Fail(err)
	}
	canReply := hasLastInbound && withinReplyWindow(date.Now(r), lastInbound.CreatedAt)

	member, err := latestThreadMember(r, family.ID, phone)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Inbox/Thread", inertia.Props{
		"phone":            phone,
		"messages":         items,
		"canReply":         canReply,
		"replyWindowHours": ReplyWindowHours,
		"member":           member,
	})
}

// Reply sends a free-form WhatsApp text reply to a normalized numeric phone
// number within the 24-hour customer service window and family monthly quota.
func Reply(r *web.Request) *web.Response {
	family, err := authorizeInboxAccess(r)
	if err != nil {
		return web.Fail(err)
	}

	phone := whatsapp.NormalisePhone(r.PathValue("phone"))
	if phone == "" {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[ReplyForm]()
	if err != nil {
		return web.Fail(err)
	}

	lastInbound, hasLastInbound, err := latestInboundMessage(r, family.ID, phone)
	if err != nil {
		return web.Fail(err)
	}
	if !hasLastInbound || !withinReplyWindow(date.Now(r), lastInbound.CreatedAt) {
		return web.Back().WithError("body", fmt.Sprintf("You can only reply within %d hours of the last inbound message.", ReplyWindowHours))
	}

	quotaErr, err := plans.WhatsAppQuotaError(r, family)
	if err != nil {
		return web.Fail(err)
	}
	if quotaErr != nil {
		return web.Back().WithError("body", *quotaErr)
	}

	var memberUserID *int64
	if lastInbound.UserID != nil {
		memberUserID = lastInbound.UserID
	}

	msg := whatsapp.NewTextMessage(form.Body)
	msg.FamilyID = &family.ID
	msg.UserID = memberUserID
	res := whatsappClient(r).Send(r, phone, msg, &family.ID, memberUserID)
	if !res.Success {
		errMsg := res.Error
		if errMsg == "" {
			errMsg = "unknown error"
		}
		return web.Back().WithError("body", "Could not send message: "+errMsg)
	}

	inertia.Flash(r, "success", "Reply sent.")
	return web.Back().With("success", "Reply sent.")
}

func authorizeInboxAccess(ctx context.Context) (*models.Family, error) {
	user := models.CurrentUser(ctx)
	if user == nil {
		return nil, &web.Error{Status: http.StatusUnauthorized}
	}

	familyID, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, &web.Error{Status: http.StatusForbidden}
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", familyID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, &web.Error{Status: http.StatusForbidden}
	}
	if err != nil {
		return nil, err
	}

	membership, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", family.ID).
		WhereEq("user_id", user.ID).
		WhereNull("archived_at").
		With("family_role").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, &web.Error{Status: http.StatusForbidden}
	}
	if err != nil {
		return nil, err
	}

	allowed := membership.Role.CanViewAllMembers()
	if membership.FamilyRole != nil {
		allowed = membership.FamilyRole.HasPermission(enums.FamilyPermissionMembersView)
	}
	if !allowed {
		return nil, &web.Error{Status: http.StatusForbidden}
	}

	return &family, nil
}

func groupThreads(ctx context.Context, messages []models.WhatsAppMessage) ([]ThreadSummary, error) {
	type bucket struct {
		summary ThreadSummary
		userID  *int64
	}

	buckets := make(map[string]*bucket)
	order := make([]string, 0)
	userIDSet := make(map[int64]struct{})

	for _, msg := range messages {
		phone := threadPhone(msg)
		if phone == "" {
			continue
		}

		b, exists := buckets[phone]
		if !exists {
			b = &bucket{
				summary: ThreadSummary{
					Phone:    phone,
					LastAt:   msg.CreatedAt,
					LastBody: msg.Body,
				},
			}
			buckets[phone] = b
			order = append(order, phone)
		}

		b.summary.MessageCount++
		if b.userID == nil && msg.UserID != nil {
			b.userID = msg.UserID
			userIDSet[*msg.UserID] = struct{}{}
		}
	}

	users := make(map[int64]models.User, len(userIDSet))
	if len(userIDSet) > 0 {
		ids := make([]int64, 0, len(userIDSet))
		for id := range userIDSet {
			ids = append(ids, id)
		}
		slices.Sort(ids)

		rows, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range rows {
			users[u.ID] = u
		}
	}

	threads := make([]ThreadSummary, 0, len(order))
	for _, phone := range order {
		b := buckets[phone]
		if b.userID != nil {
			if u, ok := users[*b.userID]; ok {
				uid := u.ID
				name := u.Name
				b.summary.MemberID = &uid
				b.summary.MemberName = &name
			}
		}
		threads = append(threads, b.summary)
	}

	return threads, nil
}

func threadPhone(msg models.WhatsAppMessage) string {
	if msg.Direction == models.WhatsAppDirectionOutbound {
		if msg.To != nil {
			return whatsapp.NormalisePhone(*msg.To)
		}
		return ""
	}
	if msg.From != nil {
		return whatsapp.NormalisePhone(*msg.From)
	}
	return ""
}

func latestInboundMessage(ctx context.Context, familyID int64, phone string) (models.WhatsAppMessage, bool, error) {
	msg, err := model.Query[models.WhatsAppMessage]().
		WhereEq("family_id", familyID).
		WhereEq("from", phone).
		WhereEq("direction", models.WhatsAppDirectionInbound).
		OrderByDesc("created_at").
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return models.WhatsAppMessage{}, false, nil
	}
	if err != nil {
		return models.WhatsAppMessage{}, false, err
	}
	return msg, true, nil
}

func latestThreadMember(ctx context.Context, familyID int64, phone string) (*ThreadMember, error) {
	msg, err := model.Query[models.WhatsAppMessage]().
		WhereEq("family_id", familyID).
		WhereEq("from", phone).
		WhereNotNull("user_id").
		OrderByDesc("created_at").
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if msg.UserID == nil {
		return nil, nil
	}

	u, err := model.Query[models.User]().WhereEq("id", *msg.UserID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ThreadMember{ID: u.ID, Name: u.Name}, nil
}

func withinReplyWindow(now, lastInbound time.Time) bool {
	return now.Sub(lastInbound) < ReplyWindowHours*time.Hour
}

func whatsappClient(ctx context.Context) *whatsapp.Client {
	if svc := services.From(ctx); svc != nil && svc.WhatsApp != nil {
		return svc.WhatsApp
	}
	return whatsapp.NewClient()
}
