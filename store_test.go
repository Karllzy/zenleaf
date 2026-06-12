package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenStoreMigratesFeaturedColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "site.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE posts(
		id INTEGER PRIMARY KEY,
		slug TEXT UNIQUE NOT NULL,
		title TEXT NOT NULL,
		summary TEXT NOT NULL DEFAULT '',
		tags TEXT NOT NULL DEFAULT '',
		cover TEXT NOT NULL DEFAULT '',
		body_md TEXT NOT NULL,
		body_html TEXT NOT NULL,
		visibility TEXT NOT NULL DEFAULT 'public',
		published_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()

	var featured int
	if err := store.db.QueryRow(`SELECT featured FROM posts LIMIT 1`).Scan(&featured); err != sql.ErrNoRows {
		t.Fatalf("featured column migration check: got %v, want sql.ErrNoRows", err)
	}
}

func TestListFeaturedPostsPrefersManualThenViews(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()

	posts := []*Post{
		{Slug: "older", Title: "Older", BodyMD: "a", BodyHTML: "a", Visibility: "public", PublishedAt: "2025-01-01"},
		{Slug: "popular", Title: "Popular", BodyMD: "b", BodyHTML: "b", Visibility: "public", PublishedAt: "2025-02-01"},
		{Slug: "selected", Title: "Selected", BodyMD: "c", BodyHTML: "c", Visibility: "public", PublishedAt: "2025-03-01"},
	}
	for _, p := range posts {
		if err := store.UpsertPost(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetFeatured(posts[2].ID, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/blog/older", "/blog/popular", "/blog/popular"} {
		if _, err := store.db.Exec(`INSERT INTO page_views(path, day) VALUES(?, '2026-06-12')`, path); err != nil {
			t.Fatal(err)
		}
	}

	got, err := store.ListFeaturedPosts(3)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"selected", "popular", "older"}
	for i, slug := range want {
		if got[i].Slug != slug {
			t.Fatalf("position %d: got %q, want %q", i, got[i].Slug, slug)
		}
	}
}
