package aichat

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/enums"
	"app/finance"
	"app/models"
	"app/plans"
	"app/services"
)

const (
	maxMessageLength       = 5000
	maxConversationIDLen   = 36
	maxConversationTitle   = 255
	maxApprovalDecisions   = 20
	maxConversationHistory = 50
	maxAudioUploadKB       = 10240
	maxAudioUploadBytes    = maxAudioUploadKB * 1024
)

var allowedAudioMimes = []string{
	"audio/webm",
	"video/webm",
	"audio/mp4",
	"video/mp4",
	"application/mp4",
	"audio/mpeg",
	"audio/mp3",
	"audio/ogg",
	"audio/wav",
	"audio/x-wav",
	"audio/wave",
	"audio/flac",
	"audio/x-m4a",
	"audio/x-flac",
	"application/octet-stream",
}

type ConversationSummary struct {
	ID        ai.ConversationID `json:"id"`
	Title     string            `json:"title"`
	UpdatedAt time.Time         `json:"updated_at"`
	ReadOnly  bool              `json:"read_only,omitzero"`
}

type MessageItem struct {
	ID          string           `json:"id"`
	Role        ai.Role          `json:"role"`
	Content     string           `json:"content"`
	CreatedAt   time.Time        `json:"created_at"`
	ToolCalls   []map[string]any `json:"tool_calls"`
	ToolResults []map[string]any `json:"tool_results"`
}

type QuotaStatus struct {
	Limit     *int    `json:"limit"`
	Used      int     `json:"used"`
	Remaining *int    `json:"remaining"`
	Exhausted bool    `json:"exhausted"`
	Error     *string `json:"error,omitzero"`
}

type IndexQuery struct {
	Conversation string `json:"conversation"`
	Prompt       string `json:"prompt"`
}

type StreamForm struct {
	Message           string            `json:"message"`
	ConversationID    string            `json:"conversation_id"`
	ApprovalMessageID string            `json:"approval_message_id"`
	Decisions         map[string]string `json:"decisions"`
}

func (f *StreamForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Message, rule.Max(maxMessageLength)),
		rule.Field(&f.ConversationID, rule.Max(maxConversationIDLen)),
		rule.Field(&f.Decisions, rule.Max(maxApprovalDecisions), rule.Each(rule.Required, rule.In("approve", "deny", "reject"))),
	)
}

type ApproveForm struct {
	ConversationID    string            `json:"conversation_id"`
	ApprovalMessageID string            `json:"approval_message_id"`
	Decisions         map[string]string `json:"decisions"`
}

func (f *ApproveForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ConversationID, rule.Max(maxConversationIDLen)),
		rule.Field(&f.Decisions, rule.Required, rule.Min(1), rule.Max(maxApprovalDecisions), rule.Each(rule.Required, rule.In("approve", "deny", "reject"))),
	)
}

type TranscribeForm struct {
	Audio           *web.Upload `json:"audio"`
	DurationSeconds *float64    `json:"duration_seconds"`
	AudioLevel      *float64    `json:"audio_level"`
	ChunkCount      *int        `json:"chunk_count"`
	ClientMimeType  *string     `json:"client_mime_type"`
}

func (f *TranscribeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Audio, rule.Required, rule.File, rule.Max(maxAudioUploadKB), rule.Mimes(allowedAudioMimes...)),
		rule.Field(&f.DurationSeconds, rule.Min(0.0), rule.Max(60.0)),
		rule.Field(&f.AudioLevel, rule.Min(0.0), rule.Max(1.0)),
		rule.Field(&f.ChunkCount, rule.Min(0)),
		rule.Field(&f.ClientMimeType, rule.Max(100)),
	)
}

type RenameForm struct {
	Title string `json:"title"`
}

func (f *RenameForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(maxConversationTitle)),
	)
}

// Index renders the AI chat page with conversations, selected messages,
// pending approval state, monthly AI quota status, and suggested prompts.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	family, err := currentFamily(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if family == nil {
		return inertia.Render("Ai/Chat", inertia.Props{
			"conversations":          []ConversationSummary{},
			"messages":               []MessageItem{},
			"activeConversationId":   nil,
			"memberNames":            []string{},
			"pendingApproval":        nil,
			"readOnly":               false,
			"invitationOptions":      nil,
			"openInvite":             false,
			"transcriptionAvailable": isTranscriptionAvailable(r),
			"aiQuota":                QuotaStatus{},
			"suggestedPrompts":       suggestedPromptsForRole(user.ActiveRole()),
		})
	}

	approvals := approvalsService(r)
	membership, err := approvals.Membership(r, user, family)
	if err != nil {
		return web.Fail(err)
	}

	membershipOwner := agents.OwnerForMembership(membership)
	userOwner := ai.OwnerForUser(user)

	conversations, err := loadConversationList(r, membershipOwner, userOwner)
	if err != nil {
		return web.Fail(err)
	}

	query, _ := r.Query[IndexQuery]()
	activeID := strings.TrimSpace(query.Conversation)
	messages := []MessageItem{}
	var pendingApproval *agents.PendingApprovalState
	readOnly := false
	var activeConversationID *string

	if activeID != "" {
		convID := ai.ConversationID(activeID)
		ownsConversation, err := conversationOwnedBy(r, convID, membershipOwner)
		if err != nil {
			return web.Fail(err)
		}

		if !ownsConversation {
			readOnly, err = conversationOwnedBy(r, convID, userOwner)
			if err != nil {
				return web.Fail(err)
			}
		}

		if ownsConversation || readOnly {
			activeConversationID = &activeID
			if ownsConversation {
				pendingApproval, err = approvals.Pending(r, convID, membershipOwner)
				if err != nil {
					return web.Fail(err)
				}
			}
			messages, err = loadConversationMessages(r, convID)
			if err != nil {
				return web.Fail(err)
			}
		}
	}

	memberNames, err := loadMemberNames(r, family.ID)
	if err != nil {
		return web.Fail(err)
	}

	quota, err := loadAIQuotaStatus(r, family)
	if err != nil {
		return web.Fail(err)
	}

	var invitationOptions *finance.InvitationOptions
	if !readOnly {
		invitationOptions, err = finance.InvitationOptionsFor(r, membership, family, user)
		if err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Ai/Chat", inertia.Props{
		"conversations":          conversations,
		"pendingApproval":        pendingApproval,
		"readOnly":               readOnly,
		"invitationOptions":      invitationOptions,
		"openInvite":             query.Prompt == "invite" && invitationOptions != nil && pendingApproval == nil,
		"messages":               messages,
		"activeConversationId":   activeConversationID,
		"memberNames":            memberNames,
		"transcriptionAvailable": isTranscriptionAvailable(r),
		"aiQuota":                quota,
		"suggestedPrompts":       suggestedPromptsForRole(membership.Role),
	})
}

// Stream validates a chat turn (or inline approval resume), checks AI access
// and monthly quota, and streams SSE events via go.laravel.com/ai.
func Stream(r *web.Request) *web.Response {
	form, err := r.Validate[StreamForm]()
	if err != nil {
		return web.Fail(err)
	}

	hasMessage := strings.TrimSpace(form.Message) != ""
	hasDecisions := len(form.Decisions) > 0
	if hasMessage && hasDecisions {
		return web.Invalid("message", "Submit either a message or approval decisions, not both.")
	}
	if !hasMessage && !hasDecisions {
		return web.Invalid("message", "A message or approval decision is required.")
	}

	conversationID := strings.TrimSpace(form.ConversationID)
	if hasDecisions && conversationID == "" {
		return web.Invalid("conversation_id", "A conversation ID is required when submitting decisions.")
	}

	user := models.CurrentUser(r)
	family, membership, err := agents.CheckAccess(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if quotaResp, err := enforceAIQuota(r, family); err != nil {
		return web.Fail(err)
	} else if quotaResp != nil {
		return quotaResp
	}

	if hasDecisions {
		approvals := approvalsService(r)
		stream, err := approvals.ResumeStream(
			r,
			user,
			membership,
			ai.ConversationID(conversationID),
			strings.TrimSpace(form.ApprovalMessageID),
			form.Decisions,
		)
		if err != nil {
			return web.Fail(err)
		}

		return stream.Response().WithHeader("X-Conversation-Id", conversationID)
	}

	stream, err := agents.StreamChat(r, user, ai.ConversationID(conversationID), form.Message)
	if err != nil {
		return web.Fail(err)
	}

	resp := stream.Response()
	if conversationID != "" {
		resp = resp.WithHeader("X-Conversation-Id", conversationID)
	}
	return resp
}

// Approve validates explicit approval decisions for a paused tool call, calls
// AiToolApprovals.Decide, and resumes streaming the assistant response.
func Approve(r *web.Request) *web.Response {
	form, err := r.Validate[ApproveForm]()
	if err != nil {
		return web.Fail(err)
	}

	conversationID := strings.TrimSpace(form.ConversationID)
	if conversationID == "" {
		conversationID = strings.TrimSpace(r.PathValue("conversation"))
	}
	if conversationID == "" {
		return web.Invalid("conversation_id", "A conversation ID is required.")
	}

	user := models.CurrentUser(r)
	family, membership, err := agents.CheckAccess(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if quotaResp, err := enforceAIQuota(r, family); err != nil {
		return web.Fail(err)
	} else if quotaResp != nil {
		return quotaResp
	}

	convID := ai.ConversationID(conversationID)
	approvals := approvalsService(r)
	bundle, err := approvals.Decide(r, membership, convID, strings.TrimSpace(form.ApprovalMessageID), form.Decisions)
	if err != nil {
		return web.Fail(err)
	}

	agent := agents.FamilyAssistant(
		r,
		user,
		agents.WithFamily(family),
		agents.WithMembership(membership),
		agents.WithApprovedFingerprints(bundle.Approved),
	)
	stream := agent.Resume(convID, bundle.Decisions, agents.OwnerForMembership(membership)).Stream(r)

	return stream.Response().WithHeader("X-Conversation-Id", conversationID)
}

// Transcribe accepts an uploaded audio clip, enforces AI access, quota, size,
// and MIME validation, and returns the transcribed text as JSON.
func Transcribe(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	family, _, err := agents.CheckAccess(r, user)
	if err != nil {
		return web.Fail(err)
	}

	if quotaResp, err := enforceAIQuota(r, family); err != nil {
		return web.Fail(err)
	} else if quotaResp != nil {
		return quotaResp
	}

	form, err := r.Validate[TranscribeForm]()
	if err != nil {
		return web.Fail(err)
	}

	f, err := form.Audio.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxAudioUploadBytes+1))
	if err != nil {
		return web.Fail(err)
	}
	if len(data) > maxAudioUploadBytes {
		return web.Invalid("audio", "The audio file may not be greater than 10 MB.")
	}

	mimeType := form.Audio.ContentType()
	if form.ClientMimeType != nil && strings.TrimSpace(*form.ClientMimeType) != "" {
		mimeType = strings.TrimSpace(*form.ClientMimeType)
	}

	var opts []agents.TranscribeOption
	if form.AudioLevel != nil {
		opts = append(opts, agents.WithAudioLevel(*form.AudioLevel))
	}

	res, err := agents.TranscribeAudio(r, data, form.Audio.Name, mimeType, opts...)
	if err != nil {
		return web.Fail(err)
	}

	resp := web.JSON(map[string]any{"text": res.Text})
	if res.Model != "" {
		resp = resp.WithHeader("X-FamilyFunds-Transcription-Model", res.Model)
	}
	return resp
}

// Rename updates a conversation title scoped to the current user's active
// family membership.
func Rename(r *web.Request) *web.Response {
	form, err := r.Validate[RenameForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	membership, err := requireMembership(r, user)
	if err != nil {
		return web.Fail(err)
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	if conversationID == "" {
		return web.Abort(http.StatusNotFound)
	}

	owner := agents.OwnerForMembership(membership)
	updated, err := db.Table("agent_conversations").
		WhereEq("id", conversationID).
		WhereEq("user_id", owner.UserID).
		Update(r, db.Values{
			"title":      strings.TrimSpace(form.Title),
			"updated_at": date.Now(r),
		})
	if err != nil {
		return web.Fail(err)
	}
	if updated == 0 {
		return web.Abort(http.StatusNotFound)
	}

	return web.Back()
}

// Destroy deletes a conversation and its messages scoped to the current user's
// family membership or legacy personal history.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	membership, err := requireMembership(r, user)
	if err != nil {
		return web.Fail(err)
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	if conversationID == "" {
		return web.Abort(http.StatusNotFound)
	}

	membershipOwner := agents.OwnerForMembership(membership)
	userOwner := ai.OwnerForUser(user)
	convID := ai.ConversationID(conversationID)

	found := false
	err = db.Transaction(r, func(ctx context.Context) error {
		deleted, err := db.Table("agent_conversations").
			WhereEq("id", string(convID)).
			WhereIn("user_id", []any{membershipOwner.UserID, userOwner.UserID}).
			Delete(ctx)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return nil
		}
		found = true

		_, err = db.Table("agent_conversation_messages").
			WhereEq("conversation_id", string(convID)).
			Delete(ctx)
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return web.Back()
}

func currentFamily(ctx context.Context, user *models.User) (*models.Family, error) {
	familyID, ok := user.CurrentFamilyIDOrDefault()
	if !ok {
		return nil, nil
	}

	family, err := model.Query[models.Family]().
		WhereEq("id", familyID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &family, nil
}

func requireMembership(ctx context.Context, user *models.User) (*models.FamilyMembership, error) {
	if user == nil {
		return nil, &web.Error{Status: http.StatusUnauthorized}
	}

	family, err := currentFamily(ctx, user)
	if err != nil {
		return nil, err
	}
	if family == nil {
		return nil, &agents.StatusError{Code: http.StatusForbidden, Message: "Family membership required."}
	}

	return approvalsService(ctx).Membership(ctx, user, family)
}

func approvalsService(ctx context.Context) *agents.AiToolApprovals {
	if svc := services.From(ctx); svc != nil && svc.AiApprovals != nil {
		return svc.AiApprovals
	}
	return agents.NewAiToolApprovals()
}

func loadConversationList(ctx context.Context, membershipOwner, userOwner ai.Owner) ([]ConversationSummary, error) {
	primary, err := ai.Conversations().ListFor(ctx, membershipOwner, maxConversationHistory)
	if err != nil {
		return nil, err
	}

	history, err := ai.Conversations().ListFor(ctx, userOwner, maxConversationHistory)
	if err != nil {
		return nil, err
	}

	seen := make(map[ai.ConversationID]struct{}, len(primary))
	out := make([]ConversationSummary, 0, len(primary)+len(history))
	for _, conv := range primary {
		seen[conv.ID] = struct{}{}
		out = append(out, ConversationSummary{
			ID:        conv.ID,
			Title:     conv.Title,
			UpdatedAt: conv.UpdatedAt,
		})
	}
	for _, conv := range history {
		if _, dup := seen[conv.ID]; dup {
			continue
		}
		out = append(out, ConversationSummary{
			ID:        conv.ID,
			Title:     conv.Title,
			UpdatedAt: conv.UpdatedAt,
			ReadOnly:  true,
		})
	}

	return out, nil
}

func conversationOwnedBy(ctx context.Context, convID ai.ConversationID, owner ai.Owner) (bool, error) {
	_, err := ai.Conversations().Find(ctx, convID, owner)
	if err == nil {
		return true, nil
	}
	if _, notFound := errors.AsType[*ai.ConversationNotFoundError](err); notFound {
		return false, nil
	}
	return false, err
}

func loadConversationMessages(ctx context.Context, convID ai.ConversationID) ([]MessageItem, error) {
	rows, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", string(convID)).
		OrderBy("created_at").
		OrderBy("id").
		Get[ai.ConversationMessage](ctx)
	if err != nil {
		return nil, err
	}

	items := make([]MessageItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, MessageItem{
			ID:          row.ID,
			Role:        row.Role,
			Content:     row.Content,
			CreatedAt:   row.CreatedAt,
			ToolCalls:   decodeActivitySlice(row.ToolCalls),
			ToolResults: decodeActivitySlice(row.ToolResults),
		})
	}
	return items, nil
}

func decodeActivitySlice(raw *string) []map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []map[string]any{}
	}

	var decoded []map[string]any
	if err := json.Unmarshal([]byte(*raw), &decoded); err != nil || decoded == nil {
		return []map[string]any{}
	}
	return decoded
}

func loadMemberNames(ctx context.Context, familyID int64) ([]string, error) {
	memberships, err := model.Query[models.FamilyMembership]().
		WhereEq("family_id", familyID).
		WhereNull("archived_at").
		With("user").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(memberships))
	for _, m := range memberships {
		if name := strings.TrimSpace(m.DisplayName()); name != "" {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return names, nil
}

func loadAIQuotaStatus(ctx context.Context, family *models.Family) (QuotaStatus, error) {
	ent, err := plans.ForFamily(ctx, family)
	if err != nil {
		return QuotaStatus{}, err
	}

	var limit *int
	if ent.Configured && !ent.Inactive && ent.EffectiveSlug != nil {
		limit = plans.MonthlyAIRequestLimit(*ent.EffectiveSlug)
	}

	now := date.Now(ctx).UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
	used, err := db.Table("ai_usage_events").
		WhereEq("family_id", family.ID).
		Where("kind", "!=", "tool").
		WhereEq("failed", false).
		Where("occurred_at", ">=", monthStart).
		Count(ctx)
	if err != nil {
		return QuotaStatus{}, err
	}

	status := QuotaStatus{
		Limit: limit,
		Used:  used,
	}
	if limit != nil {
		remaining := *limit - used
		if remaining < 0 {
			remaining = 0
		}
		status.Remaining = &remaining
		if used >= *limit {
			status.Exhausted = true
			msg, err := plans.AIQuotaError(ctx, family)
			if err != nil {
				return QuotaStatus{}, err
			}
			status.Error = msg
		}
	}

	return status, nil
}

func enforceAIQuota(ctx context.Context, family *models.Family) (*web.Response, error) {
	msg, err := plans.AIQuotaError(ctx, family)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		return nil, nil
	}

	return web.JSON(map[string]any{"message": *msg}).WithStatus(http.StatusTooManyRequests), nil
}

func isTranscriptionAvailable(ctx context.Context) bool {
	cfg := config.From(ctx)
	if cfg == nil {
		return false
	}
	return cfg.AI.OpenAI.APIKey != "" ||
		cfg.AI.Gemini.APIKey != "" ||
		cfg.AI.ElevenLabs.APIKey != ""
}

func suggestedPromptsForRole(role enums.Role) []string {
	prompts := []string{
		"What is our current family fund balance?",
		"Summarize this month's contributions and outstanding balances.",
		"What do I owe across all years?",
		"Show our recent family expenses.",
	}
	if role.CanRecordPayments() {
		prompts = append(prompts,
			"Who hasn't paid their contribution this month?",
			"Prepare a draft to record a member payment.",
		)
	}
	return prompts
}
