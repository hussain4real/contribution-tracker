package listeners

import (
	"context"

	"go.laravel.com/crypt"
	"go.laravel.com/queue"

	"app/finance"
	"app/services"
	"app/whatsapp/assistant"
)

type SendInvitation finance.InvitationQueued

func queueInvitation(e finance.InvitationQueued) SendInvitation { return SendInvitation(e) }

func (SendInvitation) JobOptions() queue.Options { return queue.Options{Tries: 3} }

func (j SendInvitation) Handle(ctx context.Context) error {
	a, err := crypt.Decrypt[finance.InvitationAuthorization](ctx, j.Authorization)
	if err != nil || j.ID != a.ID {
		return err
	}
	if a.LinkID != 0 || a.GrantID != 0 {
		ok, err := assistant.CanSendInvitation(ctx, a)
		if err != nil {
			return err
		}
		if !ok {
			return finance.SkipQueuedInvitation(ctx, a.ID)
		}
	}
	return a.Send(ctx, services.From(ctx).WhatsApp)
}

func (j SendInvitation) Failed(ctx context.Context, _ error) error {
	return finance.SkipQueuedInvitation(ctx, j.ID)
}
