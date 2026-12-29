package backend

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// 关注的歌手相关接口：契约来自进程内嵌的 Typhoeus-go 路由
// （GET /user/followed-singers 与 POST/DELETE /singer/{mid}/follow）。
//
// 坑点备注：
//   - 未登录时 /user/followed-singers 返回 401，调用方用 Unauthorized(err) 判断，
//     不要按 msg 字符串匹配；空关注列表返回的是 singers: []（不是 null 报错）。
//   - 关注/取消关注的上游业务码非 0 时，后端统一回 HTTP 400 + 信封 code:-1，
//     Client.do 会把它解成 *APIError 返回，不能把 HTTP 200 当成唯一失败口径。
//   - mid 去空白后为空时后端回 422；这里在本地先拦掉并不发请求，省一次无效往返。

// FollowedSinger 是「关注的歌手」列表里的一个歌手条目。
type FollowedSinger struct {
	Mid  string `json:"mid"`
	Name string `json:"name"`
	Pic  string `json:"pic"`
}

// FollowedSingers 是 /user/followed-singers 的 data 载荷。接口不返回总条数，
// 分页只能看 hasmore 决定是否还有下一页。
type FollowedSingers struct {
	Singers []FollowedSinger `json:"singers"`
	Hasmore bool             `json:"hasmore"`
}

// FollowedSingers 拉取当前账号关注的歌手（需登录）。
// page 从 1 开始；num 后端默认 20、上限 100。
func (c *Client) FollowedSingers(page, num int) (FollowedSingers, error) {
	var out FollowedSingers
	err := c.getJSON("/user/followed-singers", q("page", page, "num", num), &out)
	return out, err
}

// SingerFollow 关注（follow=true）或取消关注（follow=false）指定 mid 的歌手。
func (c *Client) SingerFollow(mid string, follow bool) error {
	mid = strings.TrimSpace(mid)
	if mid == "" {
		return errors.New("歌手 mid 为空，无法关注或取消关注")
	}
	path := "/singer/" + url.PathEscape(mid) + "/follow"
	if follow {
		_, err := c.postJSON(path, nil)
		return err
	}
	_, err := c.do(http.MethodDelete, path, nil)
	return err
}
