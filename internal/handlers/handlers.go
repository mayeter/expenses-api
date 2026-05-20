package handlers

import (
	"strings"
	"time"

	"expenses-backend/internal/db"
	"expenses-backend/internal/middleware"
	"expenses-backend/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"gorm.io/gorm"
)

type Handlers struct {
	DB *gorm.DB
}

func Register(app *fiber.App, gdb *gorm.DB, allowedOrigins, internalSecret string) {
	h := &Handlers{DB: gdb}

	parts := strings.Split(allowedOrigins, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	origins := strings.Join(parts, ",")
	app.Use(cors.New(cors.Config{
		AllowOrigins:     origins,
		AllowMethods:     "GET,POST,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin, Content-Type, Accept, X-Internal-Secret, X-Clerk-User-Id",
		AllowCredentials: origins != "*" && origins != "",
	}))

	app.Get("/health", h.Health)
	api := app.Group("/api")
	api.Use(middleware.InternalAuth(internalSecret))
	api.Get("/lists/:listId/shares", h.ListListShares)
	api.Post("/lists/:listId/shares", h.CreateListShare)
	api.Patch("/lists/:listId/shares/:shareId", h.UpdateListShare)
	api.Delete("/lists/:listId/shares/:shareId", h.DeleteListShare)
	api.Get("/lists/:listId/categories", h.ListListCategories)
	api.Post("/lists/:listId/categories", h.CreateListCategory)
	api.Patch("/lists/:listId/categories/:categoryId", h.UpdateListCategory)
	api.Delete("/lists/:listId/categories/:categoryId", h.DeleteListCategory)
	api.Get("/lists/:listId", h.GetExpenseList)
	api.Get("/lists/:listId/expenses", h.ListExpensesInList)
	api.Post("/lists/:listId/expenses", h.CreateExpenseInList)
	api.Patch("/lists/:listId/expenses/:id", h.UpdateExpenseInList)
	api.Delete("/lists/:listId/expenses/:id", h.DeleteExpenseInList)
	api.Patch("/lists/:listId", h.UpdateExpenseList)
	api.Delete("/lists/:listId", h.DeleteExpenseList)
	api.Get("/lists", h.ListExpenseLists)
	api.Post("/lists", h.CreateExpenseList)
}

func (h *Handlers) Health(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

type expenseResponse struct {
	ID              uint           `json:"id"`
	UserID     *uint          `json:"userId,omitempty"`
	CategoryID uint           `json:"categoryId"`
	Category   categoryBrief  `json:"category,omitempty"`
	Amount     float64        `json:"amount"`
	Currency   string         `json:"currency"`
	Note       string         `json:"note"`
	OccurredAt time.Time      `json:"occurredAt"`
	CreatedAt       time.Time      `json:"createdAt"`
	CreatedByUserID string         `json:"createdByUserId,omitempty"`
	AddedByMe       bool           `json:"addedByMe"`
}

type categoryBrief struct {
	ID      uint   `json:"id"`
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	Deleted bool   `json:"deleted,omitempty"`
}

func toExpenseResponse(e models.Expense, listCurrency string, viewerUID string) expenseResponse {
	cur := listCurrency
	if cur == "" {
		cur = "TRY"
	}
	out := expenseResponse{
		ID:         e.ID,
		UserID:     e.UserID,
		CategoryID: e.CategoryID,
		Amount:     float64(e.AmountMinor) / 100,
		Currency:   cur,
		Note:       e.Note,
		OccurredAt: e.OccurredAt,
		CreatedAt:  e.CreatedAt,
		AddedByMe:  false,
	}
	if e.ClerkUserID != nil {
		out.CreatedByUserID = *e.ClerkUserID
		if viewerUID != "" {
			out.AddedByMe = *e.ClerkUserID == viewerUID
		}
	}
	if e.Category.ID != 0 {
		brief := categoryBrief{ID: e.Category.ID, Name: e.Category.Name, Slug: e.Category.Slug}
		if e.Category.DeletedAt.Valid {
			brief.Deleted = true
		}
		out.Category = brief
	}
	return out
}

func (h *Handlers) listCurrency(listID uint) string {
	var list models.ExpenseList
	if err := h.DB.Select("currency").First(&list, listID).Error; err != nil {
		return "TRY"
	}
	return db.NormalizeCurrency(list.Currency)
}

func preloadExpenseCategory(db *gorm.DB) *gorm.DB {
	return db.Unscoped()
}

func clerkUserID(c *fiber.Ctx) (string, bool) {
	v := c.Locals(middleware.CtxClerkUserID)
	if v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok && s != ""
}

type createExpenseBody struct {
	Amount      float64 `json:"amount"`
	CategoryID  uint    `json:"categoryId"`
	Note        string  `json:"note"`
	OccurredAt  string  `json:"occurredAt"`
}

type updateExpenseBody struct {
	Amount     *float64 `json:"amount"`
	CategoryID *uint    `json:"categoryId"`
	Note       *string  `json:"note"`
	OccurredAt *string  `json:"occurredAt"`
}
