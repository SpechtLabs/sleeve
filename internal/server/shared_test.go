package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/sleeve/internal/store"
)

func TestHistorySaysWhatWasShared(t *testing.T) {
	root := t.TempDir()
	url := startIn(t, root)
	db, err := store.Open(t.Context(), filepath.Join(root, "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	d := &store.Drop{Name: "Pile"}
	if err := db.AddDrop(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	var fs []*store.File
	for i := range 4 {
		fs = append(fs, &store.File{DropID: d.ID, Path: fmt.Sprint(i, ".mp3"), Disk: fmt.Sprint(i)})
	}
	if err := db.AddFiles(t.Context(), fs); err != nil {
		t.Fatal(err)
	}
	if fs, err = db.FilesOf(t.Context(), d.ID); err != nil || len(fs) != 4 {
		t.Fatal(len(fs), err)
	}
	var settled []store.Settled
	for _, f := range fs {
		settled = append(settled, store.Settled{ID: f.ID, State: store.FileShelved})
	}
	for _, c := range []*store.Change{{Kind: "added", Title: "Shared", DropID: d.ID, Settled: settled[:3]}, {Kind: "added", Title: "Not shared", DropID: d.ID, Settled: settled[3:]}, {Kind: "added", Title: "No files"}} {
		if err := db.PlanChange(t.Context(), c); err != nil {
			t.Fatal(err)
		}
		if err := db.FinishChange(t.Context(), c); err != nil {
			t.Fatal(err)
		}
	}
	for i, s := range settled[:3] {
		if err := db.AddShare(t.Context(), &store.Share{FileID: s.ID, SHA256: fmt.Sprint(i), Recording: "r", Due: int64(100 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SettleShares(t.Context(), store.ShareSent, "", settled[0].ID); err != nil {
		t.Fatal(err)
	}

	code, body := ask(t, "GET", url+"/api/history", "")
	var got []struct {
		Title   string          `json:"title"`
		Settled json.RawMessage `json:"settled"`
		Shared  *struct {
			Waiting, Sent int
			Due, SentAt   int64
		} `json:"shared"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK || len(got) != 3 {
		t.Fatalf("%d %v %s", code, err, body)
	}
	for _, c := range got {
		if s := c.Shared; c.Title != "Shared" && s != nil {
			t.Errorf("%s: %+v", c.Title, s)
		} else if c.Title == "Shared" && (s == nil || s.Waiting != 2 || s.Sent != 1 || s.Due != 101 || s.SentAt == 0) {
			t.Errorf("shared: %+v", s)
		}
	}
}
