package handlers

import (
	"strings"

	"expenses-backend/internal/db"
	"expenses-backend/internal/models"

	"github.com/gofiber/fiber/v2"
)

const defaultExpenseListName = "Personal"

func (h *Handlers) ensureDefaultList(uid string) (*models.ExpenseList, error) {
	var n int64
	if err := h.DB.Model(&models.ExpenseList{}).Where("clerk_user_id = ?", uid).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, nil
	}
	u := uid
	row := models.ExpenseList{Name: defaultExpenseListName, IsFavorite: true, ClerkUserID: &u}
	if err := h.DB.Create(&row).Error; err != nil {
		return nil, err
	}
	if err := db.CloneBlueprintToList(h.DB, row.ID); err != nil {
		return nil, err
	}
	return &row, nil
}

// ListExpenseLists GET /api/lists?scope=mine|shared (shared is empty until sharing ships).
func (h *Handlers) ListExpenseLists(c *fiber.Ctx) error {
	uid, ok := clerkUserID(c)
	if !ok {
		var all []models.ExpenseList
		if err := h.DB.Order("is_favorite DESC, name ASC, id ASC").Find(&all).Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		out := make([]expenseListResponse, 0, len(all))
		for i := range all {
			acc := &ListAccess{List: &all[i], Role: listRoleOwner}
			out = append(out, toListResponse(acc))
		}
		return c.JSON(out)
	}

	if _, err := h.ensureDefaultList(uid); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	scope := strings.TrimSpace(strings.ToLower(c.Query("scope", "mine")))
	if scope == "shared" {
		var shares []models.ListShare
		if err := h.DB.Where("sharee_clerk_user_id = ?", uid).Find(&shares).Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		if len(shares) == 0 {
			return c.JSON([]expenseListResponse{})
		}
		ids := make([]uint, 0, len(shares))
		roleByList := make(map[uint]string, len(shares))
		for _, s := range shares {
			ids = append(ids, s.ListID)
			roleByList[s.ListID] = s.Role
		}
		var lists []models.ExpenseList
		if err := h.DB.Where("id IN ?", ids).Order("name ASC, id ASC").Find(&lists).Error; err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		out := make([]expenseListResponse, 0, len(lists))
		for _, l := range lists {
			role := roleByList[l.ID]
			acc := &ListAccess{List: &l, Role: role}
			if role != listRoleViewer && role != listRoleContributor {
				acc.Role = listRoleViewer
			}
			resp := toListResponse(acc)
			resp.IsFavorite = false
			out = append(out, resp)
		}
		return c.JSON(out)
	}

	var lists []models.ExpenseList
	if err := h.DB.Where("clerk_user_id = ?", uid).Order("is_favorite DESC, name ASC, id ASC").Find(&lists).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	out := make([]expenseListResponse, 0, len(lists))
	for i := range lists {
		acc := &ListAccess{List: &lists[i], Role: listRoleOwner}
		out = append(out, toListResponse(acc))
	}
	return c.JSON(out)
}

type createExpenseListBody struct {
	Name       string `json:"name"`
	Currency   string `json:"currency"`
	IsFavorite bool   `json:"isFavorite"`
}

// CreateExpenseList POST /api/lists
func (h *Handlers) CreateExpenseList(c *fiber.Ctx) error {
	uid, ok := clerkUserID(c)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "clerk context required")
	}
	var body createExpenseListBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name required")
	}
	u := uid
	row := models.ExpenseList{Name: name, Currency: db.NormalizeCurrency(body.Currency), IsFavorite: body.IsFavorite, ClerkUserID: &u}
	if err := h.DB.Create(&row).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if err := db.CloneBlueprintToList(h.DB, row.ID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	acc := &ListAccess{List: &row, Role: listRoleOwner}
	return c.Status(fiber.StatusCreated).JSON(toListResponse(acc))
}

// GetExpenseList GET /api/lists/:listId
func (h *Handlers) GetExpenseList(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	acc, err := h.listAccess(c, listID)
	if err != nil {
		return err
	}
	return c.JSON(toListResponse(acc))
}

type patchExpenseListBody struct {
	Name       *string `json:"name"`
	Currency   *string `json:"currency"`
	IsFavorite *bool   `json:"isFavorite"`
}

// UpdateExpenseList PATCH /api/lists/:listId
func (h *Handlers) UpdateExpenseList(c *fiber.Ctx) error {
	listID, err := c.ParamsInt("listId")
	if err != nil || listID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid listId")
	}
	if _, err := h.requireOwner(c, uint(listID)); err != nil {
		return err
	}
	var body patchExpenseListBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	if body.Name == nil && body.IsFavorite == nil && body.Currency == nil {
		return fiber.NewError(fiber.StatusBadRequest, "no fields to update")
	}
	updates := map[string]interface{}{}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		if n == "" {
			return fiber.NewError(fiber.StatusBadRequest, "name invalid")
		}
		updates["name"] = n
	}
	if body.IsFavorite != nil {
		updates["is_favorite"] = *body.IsFavorite
	}
	if body.Currency != nil {
		updates["currency"] = db.NormalizeCurrency(*body.Currency)
	}
	if err := h.DB.Model(&models.ExpenseList{}).Where("id = ?", uint(listID)).Updates(updates).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	var out models.ExpenseList
	if err := h.DB.First(&out, uint(listID)).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	acc := &ListAccess{List: &out, Role: listRoleOwner}
	return c.JSON(toListResponse(acc))
}

// DeleteExpenseList DELETE /api/lists/:listId (owner only; soft-deletes expenses in the list).
func (h *Handlers) DeleteExpenseList(c *fiber.Ctx) error {
	listID, err := c.ParamsInt("listId")
	if err != nil || listID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid listId")
	}
	if _, err := h.requireOwner(c, uint(listID)); err != nil {
		return err
	}
	tx := h.DB.Begin()
	if err := tx.Model(&models.Expense{}).Where("list_id = ?", uint(listID)).Delete(&models.Expense{}).Error; err != nil {
		tx.Rollback()
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if err := tx.Delete(&models.ExpenseList{}, uint(listID)).Error; err != nil {
		tx.Rollback()
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if err := tx.Commit().Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func parseListID(c *fiber.Ctx) (uint, error) {
	id, err := c.ParamsInt("listId")
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid listId")
	}
	return uint(id), nil
}

