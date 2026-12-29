package backend

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

// TestFollowedSingersContract 钉住 /user/followed-singers 的路径、分页 query
// 与信封解包：契约里字段是 singers/hasmore（不是歌单接口的 playlists/total），
// 且空列表时 singers 必须是空切片而不是让调用方拿到解析错误。
func TestFollowedSingersContract(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[{"mid":"0025NhlN2yWrP4","name":"周杰伦","pic":"https://example.invalid/a.jpg"}],"hasmore":true}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	res, err := c.FollowedSingers(2, 50)
	if err != nil {
		t.Fatalf("FollowedSingers: %v", err)
	}
	mu.Lock()
	p, query := gotPath, gotQuery
	mu.Unlock()
	if p != "/user/followed-singers" {
		t.Errorf("path = %q, want /user/followed-singers", p)
	}
	if query != "num=50&page=2" {
		t.Errorf("query = %q, want num=50&page=2", query)
	}
	if len(res.Singers) != 1 || res.Singers[0].Mid != "0025NhlN2yWrP4" || res.Singers[0].Name != "周杰伦" || res.Singers[0].Pic != "https://example.invalid/a.jpg" {
		t.Fatalf("singers 解包不对：%+v", res.Singers)
	}
	if !res.Hasmore {
		t.Fatal("hasmore 应为 true")
	}

	// 空列表与 401：空列表 singers 解成非 nil 空切片，401 走 Unauthorized 判定。
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "9" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"msg":"请先登录","data":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[],"hasmore":false}}`))
	}))
	defer srv2.Close()
	c2 := NewClient(srv2.URL)
	empty, err := c2.FollowedSingers(1, 20)
	if err != nil {
		t.Fatalf("空列表不应报错：%v", err)
	}
	if empty.Singers == nil || len(empty.Singers) != 0 || empty.Hasmore {
		t.Fatalf("空列表结果异常：%+v", empty)
	}
	if _, err := c2.FollowedSingers(9, 20); !Unauthorized(err) {
		t.Fatalf("401 应被 Unauthorized 识别，got %v", err)
	}
}

// TestSingerFollowMethodsAndErrors 守住关注走 POST、取消走 DELETE、路径含转义后的
// mid；业务失败（HTTP 400 + code:-1）必须返回 *APIError；空白 mid 本地拦截不发请求。
func TestSingerFollowMethodsAndErrors(t *testing.T) {
	var count atomic.Int32
	var mu sync.Mutex
	var methods, paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		mu.Lock()
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.EscapedPath())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/singer/bad/follow" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"上游拒绝关注","data":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	if err := c.SingerFollow(" 0025NhlN2yWrP4 ", true); err != nil {
		t.Fatalf("关注失败：%v", err)
	}
	if err := c.SingerFollow("0025NhlN2yWrP4", false); err != nil {
		t.Fatalf("取消关注失败：%v", err)
	}
	if err := c.SingerFollow("a/b", true); err != nil {
		t.Fatalf("带特殊字符 mid 关注失败：%v", err)
	}

	mu.Lock()
	mCopy := append([]string(nil), methods...)
	pCopy := append([]string(nil), paths...)
	mu.Unlock()
	if len(mCopy) != 3 || mCopy[0] != http.MethodPost || mCopy[1] != http.MethodDelete || mCopy[2] != http.MethodPost {
		t.Fatalf("请求方法序列不对：%v", mCopy)
	}
	if pCopy[0] != "/singer/0025NhlN2yWrP4/follow" || pCopy[1] != "/singer/0025NhlN2yWrP4/follow" {
		t.Fatalf("请求路径不对：%v", pCopy)
	}
	if pCopy[2] != "/singer/a%2Fb/follow" {
		t.Fatalf("mid 应做路径转义，got %q", pCopy[2])
	}

	err := c.SingerFollow("bad", true)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest || apiErr.Msg != "上游拒绝关注" {
		t.Fatalf("400 业务错应透传成 *APIError，got %#v", err)
	}
	if err := c.SingerFollow("bad", false); err == nil {
		t.Fatal("取消关注业务失败同样应返回 error")
	}

	before := count.Load()
	// 空白 mid 必须在客户端直接报错，绝不发 HTTP 请求（后端只会给 422）。
	if err := c.SingerFollow("   ", true); err == nil {
		t.Fatal("空白 mid 关注应报错")
	}
	if err := c.SingerFollow("", false); err == nil {
		t.Fatal("空 mid 取消关注应报错")
	}
	if got := count.Load(); got != before {
		t.Fatalf("空 mid 不应发出请求：请求数从 %d 变成 %d", before, got)
	}
}
