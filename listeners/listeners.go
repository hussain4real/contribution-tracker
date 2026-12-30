package listeners

import (
	laravel "go.laravel.com"

	"app/agents"
)

var All = append(agents.UsageListeners(), laravel.ListenQueued(queueInvitation))
