package main

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"best-framework/benchlib"
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	db := benchlib.MustDB(benchlib.DBPath("/tmp/bench_gin.db"))
	r := gin.New()
	r.GET("/hello", func(c *gin.Context) { c.Data(200, "application/json", []byte(`{"status":"ok"}`)) })
	r.GET("/img", func(c *gin.Context) { c.File(benchlib.ImgPath) })
	r.GET("/page", func(c *gin.Context) {
		items, err := benchlib.FetchPageItems(db)
		if err != nil {
			c.String(500, "busy")
			return
		}
		html, err := benchlib.RenderPage(items)
		if err != nil {
			c.String(500, "tmpl")
			return
		}
		c.Data(200, "text/html; charset=utf-8", []byte(html))
	})
	r.GET("/users/:id", func(c *gin.Context) {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Param("id")).Scan(&name); err != nil {
			c.String(404, "not found")
			return
		}
		c.JSON(200, gin.H{"name": name})
	})
	r.POST("/users", func(c *gin.Context) {
		var body struct{ Name string }
		c.ShouldBindJSON(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			c.String(500, "busy")
			return
		}
		id, _ := res.LastInsertId()
		c.JSON(200, gin.H{"id": id})
	})
	if err := http.ListenAndServe(benchlib.Addr(":18084"), r); err != nil {
		panic(err)
	}
}
