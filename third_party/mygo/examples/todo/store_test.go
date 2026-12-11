package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRetryAfterSaveFailure(t *testing.T) {
	for _, op := range []string{"add", "toggle", "remove", "clear"} {
		t.Run(op, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			var events []Stats
			path := filepath.Join(dir, "todos.json")
			store, err := openStore(path, func(s Stats) error { events = append(events, s); return nil })
			if err != nil {
				t.Fatal(err)
			}
			first, err := store.Add("first")
			if err != nil {
				t.Fatal(err)
			}
			second, err := store.Add("second")
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Toggle(first.ID); err != nil {
				t.Fatal(err)
			}
			first.Done = true
			before := []Todo{second, first}
			events = nil
			apply := func() (int, error) {
				switch op {
				case "add":
					item, err := store.Add("third")
					return int(item.ID), err
				case "toggle":
					return 0, store.Toggle(first.ID)
				case "remove":
					return 0, store.Remove(first.ID)
				default:
					return store.ClearDone()
				}
			}
			if err := os.Rename(dir, dir+".held"); err != nil {
				t.Fatal(err)
			}
			if result, err := apply(); err == nil || result != 0 {
				t.Fatalf("rejected change returned %d, %v", result, err)
			}
			if !slices.Equal(store.List(FilterAll), before) || store.Stats() != (Stats{Total: 2, Active: 1}) || len(events) != 0 {
				t.Fatalf("rejected change: list %v, stats %v, events %v", store.List(FilterAll), store.Stats(), events)
			}
			if err := os.Rename(dir+".held", dir); err != nil {
				t.Fatal(err)
			}
			checkDisk := func(want []Todo) {
				t.Helper()
				reopened, err := openStore(path, Changed.Broadcast)
				if err != nil {
					t.Fatal(err)
				}
				got := reopened.List(FilterAll)
				if len(got) != len(want) {
					t.Fatalf("reopened %v, want %v", got, want)
				}
				for i, it := range got {
					w := want[i]
					if it.ID != w.ID || it.Title != w.Title || it.Done != w.Done || !it.CreatedAt.Equal(w.CreatedAt) {
						t.Fatalf("reopened item %v, want %v", it, w)
					}
				}
			}
			checkDisk(before)
			result, err := apply()
			if err != nil {
				t.Fatal(err)
			}
			want := []Todo{second}
			switch op {
			case "add":
				if result != 3 {
					t.Fatalf("retried add got ID %d", result)
				}
				third := store.List(FilterAll)[0]
				if third.ID != 3 || third.Title != "third" || third.Done {
					t.Fatalf("retried add: %v", third)
				}
				want = []Todo{third, second, first}
			case "toggle":
				first.Done = false
				want = []Todo{second, first}
			case "clear":
				if result != 1 {
					t.Fatalf("cleared %d", result)
				}
			}
			if !slices.Equal(store.List(FilterAll), want) || !slices.Equal(events, []Stats{store.Stats()}) {
				t.Fatalf("retried change: list %v, events %v", store.List(FilterAll), events)
			}
			checkDisk(want)
		})
	}
}

func TestNotificationErrorAfterSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	notifyErr := errors.New("window unavailable")
	store, err := openStore(path, func(Stats) error { return notifyErr })
	if err != nil {
		t.Fatal(err)
	}
	item, err := store.Add("saved")
	if !errors.Is(err, notifyErr) || !strings.Contains(err.Error(), "todos saved") || item.ID != 1 {
		t.Fatalf("add returned %v, %v", item, err)
	}
	reopened, err := openStore(path, Changed.Broadcast)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Todos{store, reopened} {
		got := s.List(FilterAll)
		if len(got) != 1 || got[0].ID != 1 || got[0].Title != "saved" {
			t.Fatalf("list after notification error: %v", got)
		}
	}
}
