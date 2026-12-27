package activation

import (
	"fmt"

	"go.laravel.com/web"

	"app/handlers/branches"
)

func Store(r *web.Request) *web.Response {
	_, family, resp := branches.AuthorizeManage(r)
	if resp != nil {
		return resp
	}

	headOffice, err := branches.EnableFamilyBranches(r, family)
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("success", fmt.Sprintf("Multi-branch mode enabled. %s is now Head Office.", headOffice.Name))
}
