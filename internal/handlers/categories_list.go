package handlers

import (
	"errors"
	"strings"

	"expenses-backend/internal/db"
	"expenses-backend/internal/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// ListListCategories GET /api/lists/:listId/categories
func (h *Handlers) ListListCategories(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.listAccess(c, listID); err != nil {
		return err
	}
	var rows []models.ListCategory
	if err := h.DB.Where("list_id = ?", listID).Order("sort_order ASC, id ASC").Find(&rows).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(rows)
}

type createListCategoryBody struct {
	Name string `json:"name"`
}

// CreateListCategory POST /api/lists/:listId/categories
func (h *Handlers) CreateListCategory(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	var body createListCategoryBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name required")
	}
	base := db.Slugify(name)
	slug, err := db.UniqueListCategorySlug(h.DB, listID, base)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	var maxOrder int
	h.DB.Model(&models.ListCategory{}).Where("list_id = ?", listID).Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder)
	row := models.ListCategory{ListID: listID, Name: name, Slug: slug, SortOrder: maxOrder + 10}
	if err := h.DB.Create(&row).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(row)
}

type patchListCategoryBody struct {
	Name *string `json:"name"`
}

// UpdateListCategory PATCH /api/lists/:listId/categories/:categoryId
func (h *Handlers) UpdateListCategory(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	categoryID, err := c.ParamsInt("categoryId")
	if err != nil || categoryID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid categoryId")
	}
	var row models.ListCategory
	if err := h.DB.Where("list_id = ? AND id = ?", listID, uint(categoryID)).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "category not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	var body patchListCategoryBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	if body.Name == nil {
		return fiber.NewError(fiber.StatusBadRequest, "no fields to update")
	}
	name := strings.TrimSpace(*body.Name)
	if name == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name invalid")
	}
	if err := h.DB.Model(&row).Update("name", name).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if err := h.DB.First(&row, row.ID).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(row)
}

// DeleteListCategory DELETE /api/lists/:listId/categories/:categoryId (soft delete; expenses keep the link).
func (h *Handlers) DeleteListCategory(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	categoryID, err := c.ParamsInt("categoryId")
	if err != nil || categoryID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid categoryId")
	}
	res := h.DB.Where("list_id = ? AND id = ?", listID, uint(categoryID)).Delete(&models.ListCategory{})
	if res.Error != nil {
		return fiber.NewError(fiber.StatusInternalServerError, res.Error.Error())
	}
	if res.RowsAffected == 0 {
		return fiber.NewError(fiber.StatusNotFound, "category not found")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
