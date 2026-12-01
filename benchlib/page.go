package benchlib

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// PageItem mirrors the axum /page list (id, title, done stripe).
type PageItem struct {
	ID    int64
	Title string
	Done  bool
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// FetchPageItems reads 100 rows like axum /page (done striped by id).
func FetchPageItems(db *sql.DB) ([]PageItem, error) {
	rows, err := db.Query(`SELECT id, name FROM users ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PageItem, 0, 100)
	for rows.Next() {
		var it PageItem
		if err := rows.Scan(&it.ID, &it.Title); err != nil {
			return nil, err
		}
		it.Done = it.ID%2 == 0
		items = append(items, it)
	}
	return items, rows.Err()
}

// RenderPage renders the 100-item list with templ (same shape as axum /page).
func RenderPage(items []PageItem) (string, error) {
	var sb strings.Builder
	if err := TodoPage(items).Render(context.Background(), &sb); err != nil {
		return "", err
	}
	return sb.String(), nil
}
