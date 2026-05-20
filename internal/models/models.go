package models

import (
	"time"

	"gorm.io/gorm"
)

// ExpenseList is a user-owned expense sheet (multi-list MVP).
type ExpenseList struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	ClerkUserID *string        `gorm:"size:191;index;not null" json:"-"`
	Name        string         `gorm:"size:128;not null" json:"name"`
	Currency    string         `gorm:"size:3;not null;default:TRY" json:"currency"`
	IsFavorite  bool           `gorm:"not null;default:false" json:"isFavorite"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// CategoryBlueprint is the global template copied into each new list.
type CategoryBlueprint struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:128;not null" json:"name"`
	Slug      string    `gorm:"size:64;uniqueIndex;not null" json:"slug"`
	SortOrder int       `gorm:"not null;default:0" json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ListCategory is a per-list category row (from blueprint and/or user-defined).
type ListCategory struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	ListID    uint           `gorm:"index;not null;uniqueIndex:idx_list_category_slug" json:"listId"`
	Name      string         `gorm:"size:128;not null" json:"name"`
	Slug      string         `gorm:"size:64;not null;uniqueIndex:idx_list_category_slug" json:"slug"`
	SortOrder int            `gorm:"not null;default:0" json:"sortOrder"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type Expense struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	ListID      *uint          `gorm:"index" json:"listId,omitempty"`
	UserID      *uint          `gorm:"index" json:"-"`
	ClerkUserID *string        `gorm:"size:191;index" json:"-"`
	CategoryID  uint           `gorm:"index;not null" json:"categoryId"`
	Category    ListCategory   `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	AmountMinor int64          `gorm:"not null" json:"-"`
	Note        string         `gorm:"size:512" json:"note"`
	OccurredAt  time.Time      `gorm:"index;not null" json:"occurredAt"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// List share roles (API values).
const (
	ShareRoleViewer      = "viewer"
	ShareRoleContributor = "contributor"
)

// ListShare grants another Clerk user access to an expense list.
type ListShare struct {
	ID                uint           `gorm:"primaryKey" json:"id"`
	ListID            uint           `gorm:"index;not null;uniqueIndex:idx_list_share_user" json:"listId"`
	ShareeClerkUserID string         `gorm:"size:191;not null;uniqueIndex:idx_list_share_user" json:"shareeUserId"`
	Role              string         `gorm:"size:16;not null" json:"role"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}
