package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

const (
	ApprovalLifetime            = 10 * time.Minute
	approvalDecisionLockPrefix  = "ai-approval:"
	approvalExecutionLockPrefix = "ai-tool-execution:"
)

// PendingCallInfo describes a single tool call paused awaiting human approval.
type PendingCallInfo struct {
	ID        string         `json:"id"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	Reason    string         `json:"reason,omitzero"`
}

// PendingApprovalState represents the active paused approval turn on a stored
// conversation.
type PendingApprovalState struct {
	ConversationID ai.ConversationID `json:"conversation_id"`
	MessageID      string            `json:"message_id"`
	Expired        bool              `json:"expired"`
	Calls          []PendingCallInfo `json:"calls"`
}

// DecisionBundle pairs the native go.laravel.com/ai Decisions with per-call
// argument fingerprints verified inside approved tool handlers.
type DecisionBundle struct {
	Decisions ai.Decisions
	Approved  map[string]string
}

type storedPendingState struct {
	Pending []ai.PendingApproval `json:"pending"`
}

// AiToolApprovals inspects, validates, approves/rejects, and resumes paused
// human-in-the-loop tool calls on go.laravel.com/ai conversations.
type AiToolApprovals struct {
	Now func() time.Time
}

// NewAiToolApprovals returns a default AiToolApprovals service.
func NewAiToolApprovals() *AiToolApprovals {
	return &AiToolApprovals{}
}

func (a *AiToolApprovals) now(ctx context.Context) time.Time {
	if a != nil && a.Now != nil {
		return a.Now()
	}
	return date.Now(ctx)
}

// OwnerForMembership scopes persisted AI conversations to a specific family
// membership so users in multiple families keep isolated chat threads.
func OwnerForMembership(membership *models.FamilyMembership) ai.Owner {
	if membership == nil {
		return ai.Owner{}
	}
	return ai.OwnerFor(fmt.Sprintf("family_membership:%d", membership.ID))
}

// Membership verifies that user has an active membership in an active
// (non-archived, non-suspended) family.
func (a *AiToolApprovals) Membership(ctx context.Context, user *models.User, family *models.Family) (*models.FamilyMembership, error) {
	if user == nil || family == nil {
		return nil, newStatusError(http.StatusForbidden, "Family membership required.")
	}
	fresh, membership, err := freshMembershipForFamily(ctx, user, family.ID)
	if err != nil {
		return nil, err
	}
	if fresh == nil || fresh.IsArchived() || fresh.IsSuspended() || membership == nil {
		return nil, newStatusError(http.StatusForbidden, "Family membership required.")
	}
	return membership, nil
}

// Pending returns the active paused tool approval state for conversationID
// owned by owner, or nil if no approval is pending.
func (a *AiToolApprovals) Pending(ctx context.Context, conversationID ai.ConversationID, owner ai.Owner) (*PendingApprovalState, error) {
	if conversationID == "" {
		return nil, nil
	}
	conv, err := ai.Conversations().Find(ctx, conversationID, owner)
	if err != nil {
		return nil, err
	}
	if conv.PendingState == nil || strings.TrimSpace(*conv.PendingState) == "" {
		return nil, nil
	}

	var state storedPendingState
	if err := json.Unmarshal([]byte(*conv.PendingState), &state); err != nil {
		return nil, fmt.Errorf("decoding pending approval state: %w", err)
	}
	if len(state.Pending) == 0 {
		return nil, nil
	}

	msgRow, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", string(conversationID)).
		WhereEq("role", string(ai.RoleAssistant)).
		OrderByDesc("created_at").
		OrderByDesc("id").
		First[ai.ConversationMessage](ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}

	updatedAt := conv.UpdatedAt
	if msgRow.ID != "" && !msgRow.UpdatedAt.IsZero() {
		updatedAt = msgRow.UpdatedAt
	}

	calls := make([]PendingCallInfo, 0, len(state.Pending))
	for _, p := range state.Pending {
		args := map[string]any{}
		if len(p.Arguments) > 0 {
			_ = json.Unmarshal(p.Arguments, &args)
		}
		calls = append(calls, PendingCallInfo{
			ID:        p.CallID,
			Tool:      p.ToolName,
			Arguments: args,
			Reason:    p.Message,
		})
	}

	return &PendingApprovalState{
		ConversationID: conversationID,
		MessageID:      msgRow.ID,
		Expired:        !a.now(ctx).Before(updatedAt.Add(ApprovalLifetime)),
		Calls:          calls,
	}, nil
}

// Decide validates human approval choices ("approve" or "deny"/"reject") for
// every pending tool call on conversationID, enforces expiry, role permissions,
// and replay protection, and returns native ai.Decisions + fingerprints.
func (a *AiToolApprovals) Decide(ctx context.Context, membership *models.FamilyMembership, conversationID ai.ConversationID, messageID string, choices map[string]string) (*DecisionBundle, error) {
	if membership == nil {
		return nil, newStatusError(http.StatusForbidden, "Family membership required.")
	}
	owner := OwnerForMembership(membership)
	pending, err := a.Pending(ctx, conversationID, owner)
	if err != nil {
		return nil, err
	}
	if pending == nil || (messageID != "" && pending.MessageID != messageID) {
		return nil, newStatusError(http.StatusConflict, "This approval request has already changed.")
	}

	known := make(map[string]struct{}, len(pending.Calls))
	for _, call := range pending.Calls {
		known[call.ID] = struct{}{}
	}
	for id := range choices {
		if _, ok := known[id]; !ok {
			return nil, newStatusError(http.StatusUnprocessableEntity, "One of the decisions is for an unknown action.")
		}
	}

	items := make([]ai.ApprovalDecision, 0, len(pending.Calls))
	approved := make(map[string]string)
	callIDs := make([]string, 0, len(pending.Calls))

	for _, call := range pending.Calls {
		choice, ok := choices[call.ID]
		if !ok {
			return nil, newStatusError(http.StatusUnprocessableEntity, "Choose a decision for every proposed action.")
		}
		callIDs = append(callIDs, call.ID)
		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "approve":
			if pending.Expired {
				return nil, newStatusError(http.StatusGone, "The proposal expired. Ask the assistant to prepare a new one.")
			}
			if (call.Tool == ToolNameSendInvitation || call.Tool == "SendInvitation") && !canAddMembers(membership) {
				return nil, newStatusError(http.StatusForbidden, "Only family admins and financial secretaries can approve invitations.")
			}
			items = append(items, ai.ApprovalDecision{
				CallID: call.ID,
				Action: ai.ActionApprove,
			})
			fp, err := approvalFingerprint(call.Tool, call.Arguments)
			if err != nil {
				return nil, err
			}
			approved[call.ID] = fp
		case "deny", "reject":
			items = append(items, ai.ApprovalDecision{
				CallID: call.ID,
				Action: ai.ActionDeny,
				Reason: "The user declined this action.",
			})
		default:
			return nil, newStatusError(http.StatusUnprocessableEntity, "Decision must be approve or deny.")
		}
	}

	lockSum := sha256.Sum256([]byte(string(conversationID) + "|" + pending.MessageID + "|" + strings.Join(callIDs, "|")))
	lockKey := approvalDecisionLockPrefix + hex.EncodeToString(lockSum[:])
	added, err := cache.Add(ctx, lockKey, true, ApprovalLifetime)
	if err != nil {
		return nil, err
	}
	if !added {
		return nil, newStatusError(http.StatusConflict, "This decision is already being processed.")
	}

	return &DecisionBundle{
		Decisions: ai.DecisionsFrom(items...),
		Approved:  approved,
	}, nil
}

// Consume verifies before executing an approval-gated tool that the family is
// active, AI assistant entitlements and feature flag are active, the call ID
// matches the approved fingerprint (when enforced), and the tool call has not
// already been executed.
func (a *AiToolApprovals) Consume(ctx context.Context, membership *models.FamilyMembership, toolName, callID string, args any, approved map[string]string) (bool, error) {
	if membership == nil || membership.Family == nil {
		return false, nil
	}
	family := membership.Family
	if family.IsArchived() || family.IsSuspended() {
		return false, nil
	}

	allowedPlan, err := familyAllowsPlanFeature(ctx, family, PlanFeatureAiAssistant)
	if err != nil || !allowedPlan {
		return false, err
	}

	activeFlag, err := isAiAssistantActive(ctx, membership.User)
	if err != nil || !activeFlag {
		return false, err
	}

	if callID == "" {
		return false, nil
	}

	fp, err := approvalFingerprint(toolName, args)
	if err != nil {
		return false, err
	}

	if approved != nil {
		expected, ok := approved[callID]
		if !ok || expected != fp {
			return false, nil
		}
	}

	execSum := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s", membership.ID, callID, fp)))
	execKey := approvalExecutionLockPrefix + hex.EncodeToString(execSum[:])
	added, err := cache.Add(ctx, execKey, true, ApprovalLifetime)
	if err != nil {
		return false, err
	}
	return added, nil
}

// Resume validates decisions and resumes the paused conversation synchronously.
func (a *AiToolApprovals) Resume(ctx context.Context, user *models.User, membership *models.FamilyMembership, conversationID ai.ConversationID, messageID string, choices map[string]string, opts ...AssistantOption) (*ai.Response[string], error) {
	bundle, err := a.Decide(ctx, membership, conversationID, messageID, choices)
	if err != nil {
		return nil, err
	}
	allOpts := append([]AssistantOption{
		WithFamily(membership.Family),
		WithMembership(membership),
		WithApprovedFingerprints(bundle.Approved),
	}, opts...)

	agent := FamilyAssistant(ctx, user, allOpts...)
	return agent.Resume(conversationID, bundle.Decisions, OwnerForMembership(membership)).Run(ctx)
}

// ResumeStream validates decisions and resumes the paused conversation as a
// stream.
func (a *AiToolApprovals) ResumeStream(ctx context.Context, user *models.User, membership *models.FamilyMembership, conversationID ai.ConversationID, messageID string, choices map[string]string, opts ...AssistantOption) (*ai.Stream[string], error) {
	bundle, err := a.Decide(ctx, membership, conversationID, messageID, choices)
	if err != nil {
		return nil, err
	}
	allOpts := append([]AssistantOption{
		WithFamily(membership.Family),
		WithMembership(membership),
		WithApprovedFingerprints(bundle.Approved),
	}, opts...)

	agent := FamilyAssistant(ctx, user, allOpts...)
	return agent.Resume(conversationID, bundle.Decisions, OwnerForMembership(membership)).Stream(ctx), nil
}

func approvalFingerprint(toolName string, args any) (string, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return "", err
	}
	// Normalize through map[string]any so JSON key order is canonicalized.
	var canonical map[string]any
	if err := json.Unmarshal(raw, &canonical); err == nil && canonical != nil {
		// Remove empty optional strings to match decoded struct / raw JSON consistently.
		cleaned := make(map[string]any, len(canonical))
		for k, v := range canonical {
			if v == nil {
				continue
			}
			if s, ok := v.(string); ok && s == "" {
				continue
			}
			cleaned[k] = v
		}
		if norm, err := json.Marshal(cleaned, json.Deterministic(true)); err == nil {
			raw = norm
		}
	}
	sum := sha256.Sum256([]byte(toolName + "|" + string(raw)))
	return hex.EncodeToString(sum[:]), nil
}
