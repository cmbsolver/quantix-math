package main

// @title Quantix Math API
// @version 1.0
// @description This is the Quantix Math API documentation.
// @termsOfService http://swagger.io/terms/

// @contact.name API Support
// @contact.url http://www.swagger.io/support
// @contact.email support@swagger.io

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:3301
// @BasePath /

import (
	"log"
	_ "quantix-math/docs"
	"quantix-math/pkg/db"
	"quantix-math/pkg/documents"
	"quantix-math/pkg/utility/loader"
	"quantix-math/routes" // Import the new routes package

	"github.com/gofiber/contrib/v3/swaggo"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/template/html/v2"
)

func main() {
	// init database
	dbConn, err := db.InitDatabase()
	if err != nil {
		log.Fatalf("Database initialization failed: %v", err)
	}
	if err := db.CloseConnection(dbConn); err != nil {
		log.Fatalf("Database connection close failed: %v", err)
	}
	if err := loader.LoadWords(); err != nil {
		log.Fatalf("Dictionary loading failed: %v", err)
	}
	documentDB, err := db.InitConnection()
	if err != nil {
		log.Fatalf("Document database initialization failed: %v", err)
	}
	documentService, err := documents.NewService(documentDB)
	if err != nil {
		_ = db.CloseConnection(documentDB)
		log.Fatalf("Document service initialization failed: %v", err)
	}
	defer func() {
		if err := db.CloseConnection(documentDB); err != nil {
			log.Printf("Document database close failed: %v", err)
		}
	}()

	// Initialize standard Go html template engine
	engine := html.New("./views", ".templ")

	// Pass the engine to the Fiber app
	app := fiber.New(fiber.Config{
		Views:                        engine,
		ViewsLayout:                  "layouts/main",
		StreamRequestBody:            true,
		DisablePreParseMultipartForm: true,
	})

	// Setup Routes
	registerAssets(app)
	registerSwagger(app)
	routes.RegisterAPIRoutes(app, documentService)
	routes.SetupUIRoutes(app)

	listenErr := app.Listen(":3301")
	if listenErr != nil {
		log.Fatalf("Server failed to start: %v", listenErr)
	}
}

func registerSwagger(app *fiber.App) {
	app.Get("/swagger/*", swaggo.HandlerDefault)
}
