package main

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

const assetRoutePrefix = "/assets"

func registerAssets(app *fiber.App) {
	serveFavicon := func(c fiber.Ctx) error {
		return c.SendFile("./assets/favicon.ico")
	}
	app.Get("/favicon.ico", serveFavicon)
	app.Head("/favicon.ico", serveFavicon)

	assetFS := &fasthttp.FS{
		Root:        "./assets",
		PathRewrite: fasthttp.NewPathPrefixStripper(len(assetRoutePrefix)),
	}
	assetHandler := assetFS.NewRequestHandler()

	app.Use(assetRoutePrefix, func(c fiber.Ctx) error {
		path := c.Path()
		if path != assetRoutePrefix && !strings.HasPrefix(path, assetRoutePrefix+"/") {
			return c.Next()
		}

		assetHandler(c.RequestCtx())
		return nil
	})
}
