package listeners

import (
	laravel "go.laravel.com"

	"app/agents"
)

var All []laravel.Listener = agents.UsageListeners()
