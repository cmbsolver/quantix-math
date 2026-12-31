package routes

import (
	"github.com/gofiber/fiber/v3"
)

// SetupUIRoutes initializes the views/UI related routes
func SetupUIRoutes(app *fiber.App) {
	// Home Page
	app.Get("/", func(c fiber.Ctx) error {
		return c.Render("index", fiber.Map{
			"Title": "Home",
		})
	})

	// About Page
	app.Get("/about", func(c fiber.Ctx) error {
		return c.Render("about", fiber.Map{
			"Title": "About",
		})
	})

	app.Get("/isitprime", func(c fiber.Ctx) error {
		return c.Render("isitprime", fiber.Map{
			"Title": "Is It Prime?",
		})
	})

	app.Get("/sequences", func(c fiber.Ctx) error {
		return c.Render("sequences", fiber.Map{
			"Title": "Sequence Explorer",
		})
	})

	app.Get("/documents", func(c fiber.Ctx) error {
		return c.Render("documents", fiber.Map{
			"Title": "Document Importer",
		})
	})

	app.Get("/document-reports", func(c fiber.Ctx) error {
		return c.Render("document_reports", fiber.Map{
			"Title": "Document Reports",
		})
	})

	app.Get("/gematria-primus", func(c fiber.Ctx) error {
		return c.Render("gematria_primus", fiber.Map{
			"Title": "Gematria Primus",
		})
	})

	app.Get("/file_to_csv", func(c fiber.Ctx) error {
		return c.Render("file_to_csv", fiber.Map{
			"Title": "File to CSV",
		})
	})

	app.Get("/csv_to_bytes", func(c fiber.Ctx) error {
		return c.Render("csv_to_bytes", fiber.Map{
			"Title": "CSV to Bytes",
		})
	})

	app.Get("/base64_converter", func(c fiber.Ctx) error {
		return c.Render("base64_converter", fiber.Map{
			"Title": "Base64 Converter",
		})
	})

	app.Get("/runecalc", func(c fiber.Ctx) error {
		return c.Render("runecalc", fiber.Map{
			"Title": "Rune Calculator",
		})
	})

	app.Get("/dictionary_words", func(c fiber.Ctx) error {
		return c.Render("dictionary_words", fiber.Map{
			"Title": "Dictionary Words",
		})
	})
	app.Get("/liber-primus", func(c fiber.Ctx) error {
		return c.Render("liber_primus", fiber.Map{
			"Title": "Liber Primus",
		})
	})
	app.Get("/anagram_finder", func(c fiber.Ctx) error {
		return c.Render("anagram_finder", fiber.Map{
			"Title": "Anagram Finder",
		})
	})

	app.Get("/mobius_calculator", func(c fiber.Ctx) error {
		return c.Render("mobius_calculator", fiber.Map{
			"Title": "Möbius Numbers Calculator",
		})
	})

	app.Get("/cipher_analyzer", func(c fiber.Ctx) error {
		return c.Render("cipher_analyzer", fiber.Map{
			"Title": "Cipher Analyzer",
		})
	})

	app.Get("/matsui_analyzer", func(c fiber.Ctx) error {
		return c.Render("matsui_analyzer", fiber.Map{
			"Title": "Matsui Analyzer",
		})
	})
}
