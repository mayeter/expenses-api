package handlers

import (
	"strings"

	"expenses-backend/internal/models"

	"github.com/gofiber/fiber/v2"
)

type listShareResponse struct {
	ID            uint   `json:"id"`
	ListID        uint   `json:"listId"`
	ShareeUserID  string `json:"shareeUserId"`
	Role          string `json:"role"`
}

func toShareResponse(s models.ListShare) listShareResponse {
	return listShareResponse{
		ID:           s.ID,
		ListID:       s.ListID,
		ShareeUserID: s.ShareeClerkUserID,
		Role:         s.Role,
	}
}

// ListListShares GET /api/lists/:listId/shares (owner only)
func (h *Handlers) ListListShares(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	var rows []models.ListShare
	if err := h.DB.Where("list_id = ?", listID).Order("id ASC").Find(&rows).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	out := make([]listShareResponse, 0, len(rows))
	for _, s := range rows {
		out = append(out, toShareResponse(s))
	}
	return c.JSON(out)
}

type createListShareBody struct {
	ShareeUserID string `json:"shareeUserId"`
	Role         string `json:"role"`
}

// CreateListShare POST /api/lists/:listId/shares
func (h *Handlers) CreateListShare(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	acc, err := h.requireOwner(c, listID)
	if err != nil {
		return err
	}
	var body createListShareBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	sharee := strings.TrimSpace(body.ShareeUserID)
	if sharee == "" {
		return fiber.NewError(fiber.StatusBadRequest, "shareeUserId required")
	}
	role := strings.TrimSpace(strings.ToLower(body.Role))
	if role != listRoleViewer && role != listRoleContributor {
		return fiber.NewError(fiber.StatusBadRequest, "role must be viewer or contributor")
	}
	ownerUID, _ := clerkUserID(c)
	if sharee == ownerUID {
		return fiber.NewError(fiber.StatusBadRequest, "cannot share with yourself")
	}
	if acc.List.ClerkUserID != nil && sharee == *acc.List.ClerkUserID {
		return fiber.NewError(fiber.StatusBadRequest, "cannot share with list owner")
	}
	// A revoked share is only soft-deleted and would still hit the unique index; clear it first.
	if err := h.DB.Unscoped().
		Where("list_id = ? AND sharee_clerk_user_id = ? AND deleted_at IS NOT NULL", listID, sharee).
		Delete(&models.ListShare{}).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	row := models.ListShare{
		ListID:            listID,
		ShareeClerkUserID: sharee,
		Role:              role,
	}
	if err := h.DB.Create(&row).Error; err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return fiber.NewError(fiber.StatusConflict, "user already has access")
		}
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(toShareResponse(row))
}

type patchListShareBody struct {
	Role *string `json:"role"`
}

// UpdateListShare PATCH /api/lists/:listId/shares/:shareId
func (h *Handlers) UpdateListShare(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	shareID, err := c.ParamsInt("shareId")
	if err != nil || shareID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid shareId")
	}
	var body patchListShareBody
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON")
	}
	if body.Role == nil {
		return fiber.NewError(fiber.StatusBadRequest, "no fields to update")
	}
	role := strings.TrimSpace(strings.ToLower(*body.Role))
	if role != listRoleViewer && role != listRoleContributor {
		return fiber.NewError(fiber.StatusBadRequest, "role must be viewer or contributor")
	}
	res := h.DB.Model(&models.ListShare{}).
		Where("list_id = ? AND id = ?", listID, uint(shareID)).
		Update("role", role)
	if res.Error != nil {
		return fiber.NewError(fiber.StatusInternalServerError, res.Error.Error())
	}
	if res.RowsAffected == 0 {
		return fiber.NewError(fiber.StatusNotFound, "share not found")
	}
	var row models.ListShare
	if err := h.DB.Where("list_id = ? AND id = ?", listID, uint(shareID)).First(&row).Error; err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toShareResponse(row))
}

// DeleteListShare DELETE /api/lists/:listId/shares/:shareId
func (h *Handlers) DeleteListShare(c *fiber.Ctx) error {
	listID, err := parseListID(c)
	if err != nil {
		return err
	}
	if _, err := h.requireOwner(c, listID); err != nil {
		return err
	}
	shareID, err := c.ParamsInt("shareId")
	if err != nil || shareID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid shareId")
	}
	res := h.DB.Where("list_id = ? AND id = ?", listID, uint(shareID)).Delete(&models.ListShare{})
	if res.Error != nil {
		return fiber.NewError(fiber.StatusInternalServerError, res.Error.Error())
	}
	if res.RowsAffected == 0 {
		return fiber.NewError(fiber.StatusNotFound, "share not found")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
