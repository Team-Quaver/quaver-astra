package backend

import (
	"fmt"
	"strconv"
)

// 评论域。服务端（Typhoeus-go）把上游 music.globalComment 的原始形状原样
// 透传成 data，不做归一，所以这里的模型直接按上游字段名（PascalCase）解码。
//
// 读接口（计数 / 热评）匿名可用；写接口（点赞）需要登录，未登录时服务端
// 返回 401，用 Unauthorized(err) 判定。

// Comment 是上游的一条评论。SubComments 是上游附带的回复预览（通常只有一条，
// 头像与时间常为空）；完整回复用 ReplyComments 按 ReplyCnt 分页拉取。
// RepliedComments 只在回复列表里出现，是「回复了谁」的目标评论预览。
type Comment struct {
	CmID            string    `json:"CmId"`
	SeqNo           string    `json:"SeqNo"`
	Nick            string    `json:"Nick"`
	Avatar          string    `json:"Avatar"`
	Content         string    `json:"Content"`
	PraiseNum       int       `json:"PraiseNum"`
	IsPraised       int       `json:"IsPraised"`
	PubTime         int64     `json:"PubTime"`
	Location        string    `json:"Location"`
	ReplyCnt        int       `json:"ReplyCnt"`
	IsSelf          int       `json:"IsSelf"`
	Pic             string    `json:"Pic"`
	SubComments     []Comment `json:"SubComments"`
	RepliedComments []Comment `json:"RepliedComments"`
}

// CommentList 是上游的一页评论。HasMore / Total 是上游的 0/1 口径。
type CommentList struct {
	Comments []Comment `json:"Comments"`
	HasMore  int       `json:"HasMore"`
	Total    int       `json:"Total"`
}

// CommentPage 是评论读接口的 data：评论页 + 全曲评论总数。
type CommentPage struct {
	CommentList CommentList `json:"CommentList"`
	TotalCmNum  int         `json:"TotalCmNum"`
}

// HasMore 报告是否还有下一页。
func (p CommentPage) HasMore() bool { return p.CommentList.HasMore != 0 }

// CommentCount 是评论计数接口的 data。
type CommentCount struct {
	Response struct {
		Count     int    `json:"count"`
		CountView string `json:"count_view"`
	} `json:"response"`
	CmTabType int `json:"cmTabType"`
}

func commentSongPath(songID int64, suffix string) string {
	return "/song/" + strconv.FormatInt(songID, 10) + "/comments" + suffix
}

// CommentCountOf 取歌曲的评论总数。Response.Count 是数字口径（角标 99+ 用它），
// Response.CountView 是上游面向展示的缩写文案（如 "10w+"）。
func (c *Client) CommentCountOf(songID int64) (CommentCount, error) {
	var out CommentCount
	err := c.getJSON(commentSongPath(songID, "/count"), nil, &out)
	return out, err
}

// HotComments 取歌曲热评的一页。lastSeq 是上一页最后一条的 SeqNo（首页传空），
// 上游按页码翻页，lastSeq 只作游标兜底。
func (c *Client) HotComments(songID int64, page, num int, lastSeq string) (CommentPage, error) {
	var out CommentPage
	err := c.getJSON(commentSongPath(songID, "/hot"), q("page", page, "num", num, "last_seq", lastSeq), &out)
	return out, err
}

// NewComments 取歌曲最新评论的一页（分页与游标口径同 HotComments）。
func (c *Client) NewComments(songID int64, page, num int, lastSeq string) (CommentPage, error) {
	var out CommentPage
	err := c.getJSON(commentSongPath(songID, "/new"), q("page", page, "num", num, "last_seq", lastSeq), &out)
	return out, err
}

// CommentReplies 取某条评论下的回复一页。rootCmID 是顶层评论的 CmId（也是
// 回复里 RepliedCmId 指向的目标）；lastSeq 是上一页最后一条的 SeqNo，首页传空。
// 上游回复的 HasMore 偶有不实时，调用方可以结合 CommentList.Total 判断。
func (c *Client) CommentReplies(rootCmID string, page, num int, lastSeq string) (CommentPage, error) {
	var out CommentPage
	err := c.getJSON("/comment/replies", q("cm_id", rootCmID, "page", page, "num", num, "last_seq", lastSeq), &out)
	return out, err
}

// CommentAddResult 是发表评论的上游回执。SubCode 非 0 表示上游没接受
// （内容违规、需要验证等），Msg 是给用户看的理由。
type CommentAddResult struct {
	SubCode    int    `json:"SubCode"`
	Msg        string `json:"Msg"`
	AddedCmID  string `json:"AddedCmId"`
	ParentCmID string `json:"ParentCmId"`
	Floor      int    `json:"Floor"`
	VerifyURL  string `json:"VerifyUrl"`
}

// CommentAdd 发表评论（replyCmID 非空时为回复指定评论）。需要登录。
// 上游 HTTP 层成功但 SubCode 非 0 时同样按失败返回。
func (c *Client) CommentAdd(songID int64, content, replyCmID string) (CommentAddResult, error) {
	var out CommentAddResult
	body := map[string]any{"song_id": songID, "content": content}
	if replyCmID != "" {
		body["reply_cm_id"] = replyCmID
	}
	if err := c.postJSONInto(commentSongPath(songID, ""), body, &out); err != nil {
		return out, err
	}
	if out.SubCode != 0 {
		msg := out.Msg
		if msg == "" {
			msg = fmt.Sprintf("上游未接受（SubCode=%d）", out.SubCode)
		}
		return out, fmt.Errorf("发表失败：%s", msg)
	}
	return out, nil
}

// CommentPraise 点赞（praise=true）或取消点赞（praise=false）一条评论。
// commentID 是上游 CmId（形如 "1!xxxx"）。需要登录。
func (c *Client) CommentPraise(commentID string, praise bool) error {
	var out struct {
		OK     bool `json:"ok"`
		Praise bool `json:"praise"`
	}
	body := map[string]any{"comment_id": commentID, "praise": praise}
	if err := c.postJSONInto("/comment/praise", body, &out); err != nil {
		return err
	}
	if !out.OK {
		return fmt.Errorf("点赞失败：后端未接受该请求")
	}
	return nil
}
