package main

import (
	"log"

	"github.com/gofiber/fiber/v2"

	"best-framework/benchlib"
)

func main() {
	db := benchlib.MustDB(benchlib.DBPath("/tmp/bench_fiber.db"))
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/hello", func(c *fiber.Ctx) error {
		return c.SendString(`{"status":"ok"}`)
	})
	app.Get("/img", func(c *fiber.Ctx) error { return c.SendFile(benchlib.ImgPath) })
	app.Get("/page", func(c *fiber.Ctx) error {
		items, err := benchlib.FetchPageItems(db)
		if err != nil {
			return c.Status(500).SendString("busy")
		}
		html, err := benchlib.RenderPage(items)
		if err != nil {
			return c.Status(500).SendString("tmpl")
		}
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.SendString(html)
	})
	app.Get("/users/:id", func(c *fiber.Ctx) error {
		var name string
		if err := db.QueryRow(`SELECT name FROM users WHERE id=?`, c.Params("id")).Scan(&name); err != nil {
			return c.Status(404).SendString("not found")
		}
		return c.JSON(fiber.Map{"name": name})
	})
	app.Post("/users", func(c *fiber.Ctx) error {
		var body struct{ Name string }
		c.BodyParser(&body)
		if body.Name == "" {
			body.Name = "anon"
		}
		res, err := db.Exec(`INSERT INTO users(name) VALUES(?)`, body.Name)
		if err != nil {
			return c.Status(500).SendString("busy")
		}
		id, _ := res.LastInsertId()
		return c.JSON(fiber.Map{"id": id})
	})
	addr := benchlib.Addr(":18085")
	log.Printf("fiber listening %s", addr)
	log.Fatal(app.Listen(addr))
}
