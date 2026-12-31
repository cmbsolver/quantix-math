package api

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"strconv"

	"quantix-math/pkg/documents"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

func RegisterDocumentRoutes(group fiber.Router, service *documents.Service) {
	group.Delete("/documents", func(c fiber.Ctx) error {
		if err := service.Reset(); err != nil {
			status, message := documentResetErrorResponse(err)
			return c.Status(status).JSON(fiber.Map{"error": message})
		}
		return c.SendStatus(fiber.StatusNoContent)
	})

	group.Post("/documents/imports", func(c fiber.Ctx) error {
		mediaType, params, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
		if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Choose a .zip, .tar.gz, or .tgz archive."})
		}
		multipartReader := multipart.NewReader(c.RequestCtx().RequestBodyStream(), params["boundary"])
		var job documents.ImportJob
		foundArchive := false
		for {
			part, nextErr := multipartReader.NextPart()
			if errors.Is(nextErr, io.EOF) {
				break
			}
			if nextErr != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Unable to read the uploaded archive."})
			}
			if part.FormName() == "archive" && part.FileName() != "" {
				foundArchive = true
				job, err = service.SubmitReader(part.FileName(), part)
				part.Close()
				for {
					extraPart, drainErr := multipartReader.NextPart()
					if drainErr != nil {
						break
					}
					if _, drainErr = io.Copy(io.Discard, extraPart); drainErr != nil {
						extraPart.Close()
						break
					}
					extraPart.Close()
				}
				break
			}
			if _, err := io.Copy(io.Discard, part); err != nil {
				part.Close()
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Unable to read the uploaded archive."})
			}
			part.Close()
		}
		if !foundArchive {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Choose a .zip, .tar.gz, or .tgz archive."})
		}
		if err != nil {
			status := fiber.StatusBadRequest
			if errors.Is(err, documents.ErrImportCapacity) {
				status = fiber.StatusServiceUnavailable
			}
			return c.Status(status).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusAccepted).JSON(job)
	})

	group.Get("/documents/imports", func(c fiber.Ctx) error {
		jobs, err := service.ListJobs()
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to load import history."})
		}
		return c.JSON(jobs)
	})

	group.Get("/documents/imports/:id", func(c fiber.Ctx) error {
		id, err := parseDocumentID(c.Params("id"))
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Import id must be a positive integer."})
		}
		job, err := service.GetJob(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Import not found."})
		}
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to load import status."})
		}
		return c.JSON(job)
	})

	group.Get("/documents/imports/:id/documents", func(c fiber.Ctx) error {
		id, err := parseDocumentID(c.Params("id"))
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Import id must be a positive integer."})
		}
		if _, err := service.GetJob(id); errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Import not found."})
		} else if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to load import documents."})
		}
		documents, err := service.ListDocumentSummaries(id)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to load import documents."})
		}
		return c.JSON(documents)
	})

	group.Get("/documents/report", func(c fiber.Ctx) error {
		queries := c.Queries()
		filter := documents.ReportFilter{Representation: queries["representation"]}
		if value, exists := queries["documentId"]; exists {
			id, err := parseDocumentID(value)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Document id must be a positive integer."})
			}
			filter.DocumentID = &id
		}
		var err error
		filter.MinLength, err = parseOptionalReportLength(queries, "minLength")
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Minimum length must be a nonnegative integer."})
		}
		filter.MaxLength, err = parseOptionalReportLength(queries, "maxLength")
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Maximum length must be a nonnegative integer."})
		}
		report, err := service.Report(filter)
		if errors.Is(err, documents.ErrInvalidReportFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to generate document report."})
		}
		return c.JSON(report)
	})

	group.Get("/documents/:id", func(c fiber.Ctx) error {
		id, err := parseDocumentID(c.Params("id"))
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Document id must be a positive integer."})
		}
		document, err := service.GetDocument(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Document not found."})
		}
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Unable to load document."})
		}
		return c.JSON(document)
	})
}

func documentResetErrorResponse(err error) (int, string) {
	if errors.Is(err, documents.ErrImportsActive) {
		return fiber.StatusConflict, err.Error()
	}
	if errors.Is(err, documents.ErrResetCompaction) {
		return fiber.StatusInternalServerError, "Document tables were reset, but database compaction failed. Retry reset to reclaim the space."
	}
	return fiber.StatusInternalServerError, "Unable to reset document tables."
}

func parseOptionalReportLength(queries map[string]string, name string) (*int64, error) {
	value, exists := queries[name]
	if !exists {
		return nil, nil
	}
	length, err := strconv.ParseInt(value, 10, 64)
	if err != nil || length < 0 {
		return nil, errors.New("invalid report length")
	}
	return &length, nil
}

func parseDocumentID(value string) (uint, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil || id == 0 {
		return 0, errors.New("invalid id")
	}
	return uint(id), nil
}
