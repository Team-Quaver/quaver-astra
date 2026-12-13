package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 评论读接口把上游 music.globalComment 的形状原样透传成 data（PascalCase
// 字段），这里用一段真实响应钉住解码口径。

func TestCommentCountOfDecodesUpstreamShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/song/228908/comments/count" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"response":{"biz_type":1,"biz_id":"228908","count":349,"count_view":"349"},"cmTabType":0}}`))
	}))
	defer srv.Close()

	out, err := NewClient(srv.URL).CommentCountOf(228908)
	if err != nil {
		t.Fatal(err)
	}
	if out.Response.Count != 349 || out.Response.CountView != "349" {
		t.Fatalf("count = %+v", out.Response)
	}
}

func TestHotCommentsSendsPagingAndDecodesList(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/song/228908/comments/hot" {
			t.Errorf("path = %q", r.URL.Path)
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"CommentList":{"Comments":[{"CmId":"1!abc","SeqNo":"654422644359749632","Nick":"hello","Avatar":"http://thirdqq.qlogo.cn/g?b=sdk","Content":"好听","PraiseNum":175,"IsPraised":1,"PubTime":1544532117}],"HasMore":1,"Total":65},"TotalCmNum":349}}`))
	}))
	defer srv.Close()

	out, err := NewClient(srv.URL).HotComments(228908, 2, 20, "654422644359749632")
	if err != nil {
		t.Fatal(err)
	}
	if query != "last_seq=654422644359749632&num=20&page=2" {
		t.Fatalf("query = %q", query)
	}
	if !out.HasMore() || out.TotalCmNum != 349 || len(out.CommentList.Comments) != 1 {
		t.Fatalf("page = %+v", out)
	}
	cm := out.CommentList.Comments[0]
	if cm.CmID != "1!abc" || cm.Nick != "hello" || cm.Content != "好听" || cm.PraiseNum != 175 || cm.IsPraised != 1 {
		t.Fatalf("comment = %+v", cm)
	}
}

func TestCommentPraiseSendsBodyAndRejectsNotOK(t *testing.T) {
	var got map[string]any
	ok := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/comment/praise" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		if ok {
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true,"praise":true}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":false,"praise":true}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if err := c.CommentPraise("1!abc", true); err != nil {
		t.Fatal(err)
	}
	if got["comment_id"] != "1!abc" || got["praise"] != true {
		t.Fatalf("body = %#v", got)
	}
	ok = false
	if err := c.CommentPraise("1!abc", false); err == nil {
		t.Fatal("ok=false 应报错：后端没接受这次点赞")
	}
}

func TestNewCommentsHitsNewEndpoint(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"CommentList":{"Comments":[{"CmId":"1!n","Nick":"新","Content":"新评","PraiseNum":0,"IsPraised":0}],"HasMore":0,"Total":349},"TotalCmNum":349}}`))
	}))
	defer srv.Close()

	out, err := NewClient(srv.URL).NewComments(228908, 1, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/song/228908/comments/new" || query != "num=20&page=1" {
		t.Fatalf("path=%q query=%q", path, query)
	}
	if out.HasMore() || len(out.CommentList.Comments) != 1 || out.TotalCmNum != 349 {
		t.Fatalf("page = %+v", out)
	}
}

func TestCommentRepliesSendsCmIDAndDecodesTarget(t *testing.T) {
	var path string
	var query map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"CommentList":{"Comments":[{"CmId":"1!r","Nick":"乙","Content":"回复内容","ReplyCnt":0,"RepliedComments":[{"CmId":"1!root","Nick":"甲","Content":"顶层"}]}],"HasMore":1,"Total":15}}}`))
	}))
	defer srv.Close()

	out, err := NewClient(srv.URL).CommentReplies("1!root", 2, 10, "")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/comment/replies" {
		t.Fatalf("path = %q", path)
	}
	if got := query["cm_id"]; len(got) != 1 || got[0] != "1!root" {
		t.Fatalf("cm_id = %#v", got)
	}
	if got := query["page"]; len(got) != 1 || got[0] != "2" {
		t.Fatalf("page = %#v", got)
	}
	if got := query["num"]; len(got) != 1 || got[0] != "10" {
		t.Fatalf("num = %#v", got)
	}
	if _, ok := query["last_seq"]; ok {
		t.Fatalf("首页不该带 last_seq：%#v", query)
	}
	if !out.HasMore() || out.CommentList.Total != 15 || len(out.CommentList.Comments) != 1 {
		t.Fatalf("page = %+v", out)
	}
	cm := out.CommentList.Comments[0]
	if len(cm.RepliedComments) != 1 || cm.RepliedComments[0].Nick != "甲" {
		t.Fatalf("replied target = %+v", cm.RepliedComments)
	}
}

func TestCommentAddSendsBodyAndRejectsSubCode(t *testing.T) {
	var got map[string]any
	subCode := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/song/228908/comments" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		if subCode == 0 {
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"SubCode":0,"Msg":"","AddedCmId":"1!new","Floor":3}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"SubCode":10001,"Msg":"内容包含敏感词"}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	out, err := c.CommentAdd(228908, "好听", "")
	if err != nil {
		t.Fatal(err)
	}
	if got["song_id"] != float64(228908) || got["content"] != "好听" {
		t.Fatalf("body = %#v", got)
	}
	if _, ok := got["reply_cm_id"]; ok {
		t.Fatalf("没有回复对象时不该带 reply_cm_id：%#v", got)
	}
	if out.AddedCmID != "1!new" || out.Floor != 3 {
		t.Fatalf("result = %+v", out)
	}

	// 上游 HTTP 成功但 SubCode 非 0：按失败返回，理由给用户看。
	subCode = 10001
	if _, err := c.CommentAdd(228908, "敏感", ""); err == nil || err.Error() != "发表失败：内容包含敏感词" {
		t.Fatalf("SubCode 非 0 应报错，实测 %v", err)
	}
}
