package listeners

import (
	laravel "go.laravel.com"

	"app/agents"
)

var All = append([]laravel.Listener{
	laravel.Listen(HandleExample),
}, agents.UsageListeners()...)
