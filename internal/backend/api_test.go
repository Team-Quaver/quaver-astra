package backend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestResolveStreamSendsDuration 锁住与 Typhoeus 新版 stream guard 的契约：
// 曲长提示必须随 resolve 一起到达，否则后端只能按 2 分钟兜底限速。
func TestResolveStreamSendsDuration(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream/resolve" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"token":"t","path":"/stream/t","tier":"flac","tier_label":"FLAC","mime":"audio/flac","size":123}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if _, err := c.ResolveStream("mid", "", 1, "flac", true, nil, 245000, ""); err != nil {
		t.Fatal(err)
	}
	if got["duration_ms"] != float64(245000) {
		t.Fatalf("duration_ms = %#v, want 245000", got["duration_ms"])
	}
	if _, ok := got["cache_seed"]; ok {
		t.Fatalf("cache_seed should be omitted when empty, got %#v", got["cache_seed"])
	}
}

// TestResolveStreamSendsCacheSeed 锁住本地缓存前端半种的上行契约：
// 非空时必须原样随 resolve 交给后端（LocalCache 命中判断与落盘都靠它）。
func TestResolveStreamSendsCacheSeed(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"token":"t","path":"/stream/t","tier":"128","cached":true}}`))
	}))
	defer srv.Close()

	if _, err := NewClient(srv.URL).ResolveStream("mid", "", 1, "auto", true, nil, 0, "c2VlZC1zZWVkLXNlZWQtc2VlZC1zZWVkLXNlZWQ"); err != nil {
		t.Fatal(err)
	}
	if got["cache_seed"] != "c2VlZC1zZWVkLXNlZWQtc2VlZC1zZWVkLXNlZWQ" {
		t.Fatalf("cache_seed = %#v", got["cache_seed"])
	}
}

func TestReportListenTimeSendsSoundPowerBody(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sound-power/report" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true,"duration":60}}`))
	}))
	defer srv.Close()

	res, err := NewClient(srv.URL).ReportListenTime(SoundPowerReport{
		StreamToken: "token", SongID: 735018740, Mid: "004Bjrow3AzR86",
		AudioTimeMS: 208000, PlayDurationSecond: 60, SongType: 1,
		SingerID: 50, CoSinger: "测试歌手",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Duration != 60 {
		t.Fatalf("result = %+v", res)
	}
	for k, want := range map[string]any{
		"stream_token": "token", "song_id": float64(735018740), "mid": "004Bjrow3AzR86",
		"audio_time_ms": float64(208000), "play_duration_seconds": float64(60),
		"song_type": float64(1), "singer_id": float64(50), "co_singer": "测试歌手",
	} {
		if got[k] != want {
			t.Errorf("%s = %#v, want %#v", k, got[k], want)
		}
	}
}

func TestEnvelopeDecode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"logged_in": true}})
		case "/err":
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": -401, "msg": "凭证无效"})
		case "/big":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "ok", "data": map[string]any{"id": json.Number("8231558328")}})
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	var out struct {
		LoggedIn bool `json:"logged_in"`
	}
	if err := c.getJSON("/ok", nil, &out); err != nil {
		t.Fatal(err)
	}
	if !out.LoggedIn {
		t.Error("logged_in should be true")
	}

	if _, err := c.do(http.MethodGet, "/err", nil); err == nil {
		t.Fatal("expected error")
	} else if !Unauthorized(err) {
		t.Errorf("should be unauthorized: %v", err)
	}

	var big struct {
		ID json.Number `json:"id"`
	}
	if err := c.getJSON("/big", nil, &big); err != nil {
		t.Fatal(err)
	}
	if v, err := big.ID.Int64(); err != nil || v != 8231558328 {
		t.Errorf("big id: %v %v", big.ID, err)
	}
}

func TestHotkeyParse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"vec_hotkey":[{"query":"茶汤 郁可唯"},{"query":"阿楚姑娘"}]}}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	hot, err := c.SearchHotkey()
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != 2 || hot[0] != "茶汤 郁可唯" {
		t.Errorf("hotkey: %v", hot)
	}
}

func TestSearchCompleteParse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/complete" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("keyword"); got != "周杰伦" {
			t.Errorf("keyword = %q", got)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"items":[
			{"hint":"周杰伦 晴天","res_type":"search"},
			{"hint":"周杰伦 发如雪","res_type":"search"},
			{"hint":"周杰伦 晴天","res_type":"search"},
			{"hint":"  ","res_type":"search"}
		]}}`))
	}))
	defer srv.Close()

	got, err := NewClient(srv.URL).SearchComplete("周杰伦")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"周杰伦 晴天", "周杰伦 发如雪"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("suggestions = %v, want %v", got, want)
	}
}

func TestSearchParsesSingerAndAlbum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("type"); got != "1" {
			t.Errorf("type = %q, want 1", got)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{
			"song":[],
			"singer":[
				{"mid":"s1","name":"周杰伦","pic":"https://img/s1.jpg","song_num":128},
				{"mid":"s2","name":"方文山","pic":"","song_num":0}
			],
			"album":[
				{"mid":"a1","name":"叶惠美","pic":"https://img/a1.jpg","singer":"周杰伦","time_public":"2003-07-31","song_num":11}
			],
			"songlist":[],
			"total_num":3,
			"nextpage":2
		}}`))
	}))
	defer srv.Close()

	got, err := NewClient(srv.URL).Search("周杰伦", 1, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Singer) != 2 {
		t.Fatalf("singers = %+v", got.Singer)
	}
	if got.Singer[0].Mid != "s1" || got.Singer[0].Name != "周杰伦" || got.Singer[0].SongNum != 128 {
		t.Errorf("singer[0] = %+v", got.Singer[0])
	}
	if len(got.Album) != 1 {
		t.Fatalf("albums = %+v", got.Album)
	}
	al := got.Album[0]
	if al.Mid != "a1" || al.Name != "叶惠美" || al.Singer != "周杰伦" ||
		al.TimePublic != "2003-07-31" || al.SongNum != 11 {
		t.Errorf("album = %+v", al)
	}
	if got.TotalNum != 3 || got.Nextpage != 2 {
		t.Errorf("paging = %d/%d", got.TotalNum, got.Nextpage)
	}
}

func TestLyricRequestsTranslationRomanizationAndQRC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/song/m1/lyric" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("trans") != "1" || q.Get("roma") != "1" || q.Get("qrc") != "1" {
			t.Errorf("歌词参数 = %v，期望 trans/roma/qrc 全为 1", q)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"lyric":"[0,1000]君(0,1000)","trans":"[0,1000]你","roma":"[0,1000]kimi"}}`))
	}))
	defer srv.Close()
	l, err := NewClient(srv.URL).Lyric("m1", true, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if l.Trans != "[0,1000]你" || l.Roma != "[0,1000]kimi" {
		t.Fatalf("双辅助行解析错误：%+v", l)
	}
}

func TestDiscoveryHomeResponses(t *testing.T) {
	wantPeriod := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/recommend/ai-songlist":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"songlists":[{"id":1,"title":"AI"}],"total":9,"hasmore":true}}`))
		case "/top/category":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"groups":[{"id":1,"name":"精选","toplists":[{"id":4,"title":"热歌榜","update_tips":"每日更新","history_supported":true}]}]}}`))
		case "/top/4/detail":
			if got := r.URL.Query().Get("period"); got != wantPeriod {
				t.Errorf("period query = %q，期望 %q", got, wantPeriod)
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"info":{"id":4,"title":"热歌榜","songnum":1,"period":"2026_51","update_type":0,"update_time":"2026-12-17","update_tips":"每周更新","history":{"year":[2026,2025],"sub_period":[[52,51],[52]]}},"songs":[{"mid":"m1","name":"歌"}],"total":1,"hasmore":false}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	ai, err := c.RecommendAISonglists(1, 8)
	if err != nil || len(ai.Songlists) != 1 || !ai.HasMore {
		t.Fatalf("AI 歌单响应错误：%+v %v", ai, err)
	}
	top, err := c.ToplistCategories()
	if err != nil || len(top.Groups) != 1 || top.Groups[0].Toplists[0].ID != 4 {
		t.Fatalf("榜单分类响应错误：%+v %v", top, err)
	}
	wantPeriod = "2026_51"
	d, err := c.ToplistDetail(4, 1, 100, "2026_51")
	if err != nil || len(d.Songs) != 1 || d.Info.Title != "热歌榜" {
		t.Fatalf("榜单详情响应错误：%+v %v", d, err)
	}
	if d.Info.Period != "2026_51" || d.Info.UpdateType != 0 || d.Info.UpdateTime != "2026-12-17" ||
		len(d.Info.History.Year) != 2 || len(d.Info.History.SubPeriod) != 2 || d.Info.History.SubPeriod[0][1] != 51 {
		t.Fatalf("榜单 info 期次/history 解析错误：%+v", d.Info)
	}
	// 空 period 不带 ?period=，由后端取最新一期。
	wantPeriod = ""
	if _, err := c.ToplistDetail(4, 1, 100, ""); err != nil {
		t.Fatalf("空 period 请求失败：%v", err)
	}
}

func TestToplistHistoryUnmarshalShapes(t *testing.T) {
	var nested ToplistHistory
	if err := json.Unmarshal([]byte(`{"year":[2026,2025],"sub_period":[[52,51],[50,49]]}`), &nested); err != nil {
		t.Fatal(err)
	}
	if len(nested.Year) != 2 || len(nested.SubPeriod) != 2 || nested.SubPeriod[1][0] != 50 {
		t.Fatalf("二维 sub_period 解析错误：%+v", nested)
	}
	var flat ToplistHistory
	if err := json.Unmarshal([]byte(`{"year":[2026,2025],"sub_period":[52,50]}`), &flat); err != nil {
		t.Fatal(err)
	}
	if len(flat.SubPeriod) != 2 || flat.SubPeriod[1][0] != 50 {
		t.Fatalf("扁平 sub_period 兼容失败：%+v", flat)
	}
	var empty ToplistHistory
	if err := json.Unmarshal([]byte(`{"year":[],"sub_period":[]}`), &empty); err != nil {
		t.Fatal(err)
	}
	if len(empty.Year) != 0 || len(empty.SubPeriod) != 0 {
		t.Fatalf("空 history 应为空切片：%+v", empty)
	}
}

func TestResolveCloudStreamSendsFileIDAndName(t *testing.T) {
	var got map[string]any
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream/resolve" {
			t.Errorf("path = %q", r.URL.Path)
		}
		query = r.URL.Query().Get("name")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"token":"t","path":"/stream/t","tier":"weiyun","tier_label":"微云文件"}}`))
	}))
	defer srv.Close()

	res, err := NewClient(srv.URL).ResolveCloudStream("cloud:key", "file123", "a b.flac", 120000, "seed")
	if err != nil {
		t.Fatal(err)
	}
	if got["cloud_file_id"] != "file123" || got["mid"] != "cloud:key" {
		t.Fatalf("body = %#v", got)
	}
	if got["cache_seed"] != "seed" {
		t.Fatalf("cache_seed = %#v", got["cache_seed"])
	}
	if query != "a b.flac" {
		t.Fatalf("name query = %q", query)
	}
	if res.Tier != "weiyun" {
		t.Fatalf("tier = %q", res.Tier)
	}
}

func TestCloudLibraryDecodesItems(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cloud/library" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"count":1,"stats":{"total":1,"playable":1,"withCover":1,"withLyric":1,"scraped":1},"scrape":{"running":false},"items":[{"key":"k","fileId":"f","fileName":"x.flac","title":"T","artist":"A","album":"B","hasCover":true,"hasLyric":true,"playable":true,"song":{"mid":"m","interval":180,"type":1,"id":42}}]}}`))
	}))
	defer srv.Close()

	lib, err := NewClient(srv.URL).CloudLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Items) != 1 {
		t.Fatalf("items = %#v", lib.Items)
	}
	it := lib.Items[0]
	if it.Key != "k" || it.FileID != "f" || !it.HasCover || !it.Playable {
		t.Fatalf("item = %+v", it)
	}
	if it.Song == nil || it.Song.Mid != "m" || it.Song.Interval != 180 {
		t.Fatalf("song = %+v", it.Song)
	}
	if lib.Stats.WithLyric != 1 || lib.Stats.Total != 1 {
		t.Fatalf("stats = %+v", lib.Stats)
	}
}

func TestWeiyunAuthPending(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":11510,"msg":"尚未完成微云授权"}`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL).WeiyunAuthPoll()
	if err == nil || !WeiyunAuthPending(err) {
		t.Fatalf("err = %v, pending = %v", err, WeiyunAuthPending(err))
	}
}

// TestSonglistRenameRequest 锁住重命名接口契约：POST /songlist/rename，body 只有
// tid 与 name；响应带回 tid/dirid/name/verified，未确认的结果必须当失败。
func TestSonglistRenameRequest(t *testing.T) {
	var method, path string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true,"tid":88,"dirid":77,"name":"新名字","verified":true}}`))
	}))
	defer srv.Close()

	res, err := NewClient(srv.URL).SonglistRename(88, "新名字")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/songlist/rename" {
		t.Fatalf("rename request = %s %s", method, path)
	}
	if len(got) != 2 || got["tid"] != float64(88) || got["name"] != "新名字" {
		t.Fatalf("rename body = %#v，应只带 tid/name", got)
	}
	if !res.OK || res.ID != 88 || res.DirID != 77 || res.Title != "新名字" || !res.Verified {
		t.Fatalf("rename result = %+v", res)
	}

	for name, resp := range map[string]string{
		"ok=false":       `{"code":0,"msg":"ok","data":{"ok":false,"verified":false}}`,
		"verified=false": `{"code":0,"msg":"ok","data":{"ok":true,"tid":88,"name":"新名字","verified":false}}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(resp))
		}))
		if _, err := NewClient(srv.URL).SonglistRename(88, "新名字"); err == nil {
			t.Fatalf("%s: want error", name)
		}
		srv.Close()
	}
}

// TestSonglistReorderRequest 锁住重排接口契约：POST /songlist/{dirid}/order，
// body 带 tid 与全量 songs（song_type 原样上行，写侧映射交给后端）。
func TestSonglistReorderRequest(t *testing.T) {
	var path string
	var body struct {
		Tid   int64 `json:"tid"`
		Songs []struct {
			SongID   int64 `json:"song_id"`
			SongType int64 `json:"song_type"`
		} `json:"songs"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	}))
	defer srv.Close()

	err := NewClient(srv.URL).SonglistReorder(201, 0, []SonglistReorderSong{
		{SongID: 3, SongType: 1}, {SongID: 2, SongType: 113},
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/songlist/201/order" {
		t.Fatalf("path = %q", path)
	}
	if body.Tid != 0 || len(body.Songs) != 2 {
		t.Fatalf("body = %+v", body)
	}
	if body.Songs[1].SongType != 113 {
		t.Fatalf("song_type must be sent as read-side value: %+v", body.Songs[1])
	}
}

// TestSonglistReorderBackendRejects 后端 ok=false 必须报错。
func TestSonglistReorderBackendRejects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":false}}`))
	}))
	defer srv.Close()

	if err := NewClient(srv.URL).SonglistReorder(9, 77, []SonglistReorderSong{{SongID: 1}}); err == nil {
		t.Fatal("want error when backend returns ok=false")
	}
}

// TestSonglistAddDelSongsSendReadType 锁住增删歌曲的 song_type 契约：
// 请求体必须带读侧 Song.type 原值，写侧枚举转换由 Typhoeus-go 的 SDK 统一完成。
// 在客户端再做一次映射（读侧 -1）会让特殊类型静默失败。
func TestSonglistAddDelSongsSendReadType(t *testing.T) {
	type body struct {
		SongID   int64 `json:"song_id"`
		SongType int64 `json:"song_type"`
		Tid      int64 `json:"tid"`
	}
	var method, path string
	var got body
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if err := c.SonglistAddSong(77, 88, 100, 113); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/songlist/77/songs" {
		t.Fatalf("add request = %s %s", method, path)
	}
	if got.SongID != 100 || got.SongType != 113 || got.Tid != 88 {
		t.Fatalf("add body = %+v，song_type 必须原样上行", got)
	}

	got = body{}
	if err := c.SonglistDelSong(77, 88, 100, 5); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodDelete || path != "/songlist/77/songs" {
		t.Fatalf("del request = %s %s", method, path)
	}
	if got.SongID != 100 || got.SongType != 5 || got.Tid != 88 {
		t.Fatalf("del body = %+v，song_type 必须原样上行", got)
	}
}

// TestSongLikeSendsReadType 锁住收藏接口的 song_type 契约：同样发读侧原值，
// 不再由客户端做 -1。
func TestSongLikeSendsReadType(t *testing.T) {
	var path string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if err := c.SongLike(100, 113, true); err != nil {
		t.Fatal(err)
	}
	if path != "/song/like" || got["song_id"] != float64(100) || got["song_type"] != float64(113) {
		t.Fatalf("like request = %s %+v", path, got)
	}

	got = nil
	if err := c.SongLike(100, 2, false); err != nil {
		t.Fatal(err)
	}
	if path != "/song/unlike" || got["song_type"] != float64(2) {
		t.Fatalf("unlike request = %s %+v", path, got)
	}
}

// TestSongParsesFileMediaMid 锁住 search/歌单列表的上游结构：
// media_mid 在 file 下，与歌曲 mid 不是一回事；漏解析会让高档位取流
// 只剩歌曲 mid 可用，无损被上游回退成 320ogg。
func TestSongParsesFileMediaMid(t *testing.T) {
	const raw = `{"mid":"004GecVY3pnHa3","name":"Take My Soul","interval":301,
		"file":{"media_mid":"003WHNKV1CpO4Y","size_flac":64708982,"size_new":[0,0,0,13058582]}}`
	var s Song
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.File == nil || s.File.MediaMid != "003WHNKV1CpO4Y" {
		t.Fatalf("file.media_mid = %+v, want 003WHNKV1CpO4Y", s.File)
	}
	if got := s.File.AvailableTiers(); len(got) != 2 || got[0] != "320ogg" || got[1] != "flac" {
		t.Fatalf("AvailableTiers() = %v, want [320ogg flac]", got)
	}

	var noFile Song
	if err := json.Unmarshal([]byte(`{"mid":"m"}`), &noFile); err != nil {
		t.Fatal(err)
	}
	if noFile.File != nil {
		t.Fatalf("缺少 file 时应为 nil，实得 %+v", noFile.File)
	}
}

// TestSongMediaMidOf 锁住取流 media_mid 的优先级：file.media_mid 优先，顶层
// media_mid 兜底（上游 Quaver Music 的取链也是这个三级顺序），都没有时留空
// 交给后端退回歌曲 mid。取流路径只认这个方法，不直接读字段。
func TestSongMediaMidOf(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{"file 优先", `{"mid":"m","media_mid":"top","file":{"media_mid":"003WHNKV1CpO4Y"}}`, "003WHNKV1CpO4Y"},
		{"顶层兜底", `{"mid":"m","media_mid":"003WHNKV1CpO4Y"}`, "003WHNKV1CpO4Y"},
		{"file 为空串时回落顶层", `{"mid":"m","media_mid":"003WHNKV1CpO4Y","file":{"media_mid":""}}`, "003WHNKV1CpO4Y"},
		{"都没有", `{"mid":"m"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s Song
			if err := json.Unmarshal([]byte(tc.raw), &s); err != nil {
				t.Fatal(err)
			}
			if got := s.MediaMidOf(); got != tc.want {
				t.Fatalf("MediaMidOf() = %q, want %q", got, tc.want)
			}
		})
	}
}
