package main

import (
	"github.com/labstack/echo/v4"

	"best-framework/benchlib"
)

func main() {
	db := benchlib.MustDB(benchlib.DBPath("/tmp/bench_echo.db"))
	e := echo.New()
	e.HideBanner = true
	e.GET("/hello", func(c echo.Context) error {
		return c.JSONBlob(200, []byte(`{"status":"ok"}`))
	})
	e.GET("/img", func(c echo.Context) error { return c.File(benchlib.ImgPath) })
	e.GET("/page", func(c echo.Context) error {
		items, err := benchlib.FetchPageItems(db)
		if err != nil {
			return c.String(500, "busy")
		}
		html, err := benchlib.RenderPage(items)
		if err != nil {
			return c.String(500, "tmpl")
		}
		return c.HTML(200, html)
	})
	e.GET("/users/:id", func(c echo.Context) error {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Param("id")).Scan(&name); err != nil {
			return c.String(404, "not found")
		}
		return c.JSON(200, map[string]string{"name": name})
	})
	e.POST("/users", func(c echo.Context) error {
		var body struct{ Name string }
		c.Bind(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			return c.String(500, "busy")
		}
		id, _ := res.LastInsertId()
		return c.JSON(200, map[string]int64{"id": id})
	})
	e.Logger.Fatal(e.Start(benchlib.Addr(":18083")))
}
