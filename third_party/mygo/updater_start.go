//go:build mygo_updates && !js

package mygo

import "github.com/egoist/mygo/internal/updatehttp"

// mygo build builds an app with updates with the tag mygo_updates, which
// has its start judge the first start of an update (judgeUpdatedStart)
// and fetches updates over HTTPS: other apps carry neither, nor net/http.
func init() {
	updatedStart = judgeUpdatedStart
	httpGet = updatehttp.Get
}
