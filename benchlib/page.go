package benchlib

import (
	"database/sql"
	"html/template"
	"strings"
)

// PageItem mirrors the axum /page list (id, title, done stripe).
type PageItem struct {
	ID    int64
	Title string
	Done  bool
}

var pageTmpl = template.Must(template.New("page").Parse(
	`<!DOCTYPE html><html><body><ul class="flex flex-col gap-2">{{range .}}<li class="flex gap-2 items-center border bg-white p-2">{{if .Done}}<s class="flex-1">{{.Title}}</s>{{else}}<span class="flex-1">{{.Title}}</span>{{end}}<form method="POST" action="/todos/{{.ID}}/toggle"><button class="border px-2">ok</button></form><button class="border px-2" hx-post="/todos/{{.ID}}/delete" hx-swap="none">x</button></li>{{end}}</ul></body></html>`))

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

// RenderPage renders the 100-item list to HTML (same shape as axum /page).
func RenderPage(items []PageItem) (string, error) {
	var sb strings.Builder
	if err := pageTmpl.Execute(&sb, items); err != nil {
		return "", err
	}
	return sb.String(), nil
}
