package handlers

import (
	"errors"
	"time"

	"expenses-backend/internal/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

const (
	listRoleOwner       = "owner"
	listRoleViewer      = models.ShareRoleViewer
	listRoleContributor = models.ShareRoleContributor
)

type ListAccess struct {
	List *models.ExpenseList
	Role string
}

func (a *ListAccess) IsOwner() bool { return a.Role == listRoleOwner }

func (a *ListAccess) CanAddExpenses() bool {
	return a.Role == listRoleOwner || a.Role == listRoleContributor
}

func (a *ListAccess) CanManageList() bool { return a.IsOwner() }

func (a *ListAccess) CanManageCategories() bool { return a.IsOwner() }

func (a *ListAccess) CanManageShares() bool { return a.IsOwner() }

func (h *Handlers) listAccess(c *fiber.Ctx, listID uint) (*ListAccess, error) {
	var list models.ExpenseList
	if err := h.DB.First(&list, listID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusNotFound, "list not found")
		}
		return nil, fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	uid, ok := clerkUserID(c)
	if !ok {
		return &ListAccess{List: &list, Role: listRoleOwner}, nil
	}
	if list.ClerkUserID != nil && *list.ClerkUserID == uid {
		return &ListAccess{List: &list, Role: listRoleOwner}, nil
	}
	var share models.ListShare
	if err := h.DB.Where("list_id = ? AND sharee_clerk_user_id = ?", listID, uid).First(&share).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusForbidden, "forbidden")
		}
		return nil, fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	role := share.Role
	if role != listRoleViewer && role != listRoleContributor {
		role = listRoleViewer
	}
	return &ListAccess{List: &list, Role: role}, nil
}

func (h *Handlers) requireOwner(c *fiber.Ctx, listID uint) (*ListAccess, error) {
	acc, err := h.listAccess(c, listID)
	if err != nil {
		return nil, err
	}
	if !acc.IsOwner() {
		return nil, fiber.NewError(fiber.StatusForbidden, "owner only")
	}
	return acc, nil
}

func (h *Handlers) canModifyExpense(acc *ListAccess, exp *models.Expense, uid string) bool {
	if acc.IsOwner() {
		return true
	}
	if acc.Role == listRoleContributor && exp.ClerkUserID != nil && *exp.ClerkUserID == uid {
		return true
	}
	return false
}

type expenseListResponse struct {
	ID                  uint      `json:"id"`
	Name                string    `json:"name"`
	Currency            string    `json:"currency"`
	IsFavorite          bool      `json:"isFavorite"`
	CreatedAt           time.Time `json:"createdAt"`
	Role                string    `json:"role"`
	CanAddExpenses      bool      `json:"canAddExpenses"`
	CanManageList       bool      `json:"canManageList"`
	CanManageCategories bool      `json:"canManageCategories"`
	CanManageShares     bool      `json:"canManageShares"`
}

func toListResponse(acc *ListAccess) expenseListResponse {
	l := acc.List
	return expenseListResponse{
		ID:                  l.ID,
		Name:                l.Name,
		Currency:            l.Currency,
		IsFavorite:          l.IsFavorite,
		CreatedAt:           l.CreatedAt,
		Role:                acc.Role,
		CanAddExpenses:      acc.CanAddExpenses(),
		CanManageList:       acc.CanManageList(),
		CanManageCategories: acc.CanManageCategories(),
		CanManageShares:     acc.CanManageShares(),
	}
}

func (h *Handlers) expenseQueryForList(listID uint) *gorm.DB {
	return h.DB.Model(&models.Expense{}).Where("list_id = ?", listID)
}
