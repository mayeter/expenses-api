package db

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"expenses-backend/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Connect(dsn string) (*gorm.DB, error) {
	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}
	return gdb, nil
}

func Migrate(gdb *gorm.DB) error {
	if err := gdb.AutoMigrate(
		&models.CategoryBlueprint{},
		&models.ListCategory{},
		&models.ExpenseList{},
		&models.ListShare{},
		&models.Expense{},
	); err != nil {
		return err
	}
	return RunDataMigrations(gdb)
}

var defaultBlueprints = []models.CategoryBlueprint{
	{Name: "Groceries", Slug: "market", SortOrder: 10},
	{Name: "Transport", Slug: "ulasim", SortOrder: 20},
	{Name: "Bills", Slug: "faturalar", SortOrder: 30},
	{Name: "Food & drink", Slug: "yeme-icme", SortOrder: 40},
	{Name: "Entertainment", Slug: "eglence", SortOrder: 50},
	{Name: "Health", Slug: "saglik", SortOrder: 60},
	{Name: "Other", Slug: "diger", SortOrder: 999},
}

// SeedCategories seeds blueprint rows (kept name for main.go).
func SeedCategories(gdb *gorm.DB) error {
	return seedBlueprints(gdb)
}

func seedBlueprints(gdb *gorm.DB) error {
	var n int64
	if err := gdb.Model(&models.CategoryBlueprint{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if gdb.Migrator().HasTable("categories") {
		type legacy struct {
			Name      string
			Slug      string
			SortOrder int
		}
		var rows []legacy
		if err := gdb.Table("categories").Order("sort_order ASC, id ASC").Find(&rows).Error; err == nil && len(rows) > 0 {
			for _, r := range rows {
				bp := models.CategoryBlueprint{Name: r.Name, Slug: r.Slug, SortOrder: r.SortOrder}
				if err := gdb.Create(&bp).Error; err != nil {
					return fmt.Errorf("migrate blueprint %s: %w", r.Slug, err)
				}
			}
			return nil
		}
	}
	for _, c := range defaultBlueprints {
		if err := gdb.Create(&c).Error; err != nil {
			return fmt.Errorf("seed blueprint %s: %w", c.Slug, err)
		}
	}
	return nil
}

func RunDataMigrations(gdb *gorm.DB) error {
	if err := seedBlueprints(gdb); err != nil {
		return err
	}
	if err := ensureListCurrencies(gdb); err != nil {
		return err
	}
	if err := ensureListCategoriesForAllLists(gdb); err != nil {
		return err
	}
	return remapExpenseCategoryIDs(gdb)
}

func ensureListCurrencies(gdb *gorm.DB) error {
	return gdb.Model(&models.ExpenseList{}).
		Where("currency = '' OR currency IS NULL").
		Update("currency", "TRY").Error
}

func ensureListCategoriesForAllLists(gdb *gorm.DB) error {
	var lists []models.ExpenseList
	if err := gdb.Find(&lists).Error; err != nil {
		return err
	}
	for _, list := range lists {
		var n int64
		if err := gdb.Model(&models.ListCategory{}).Where("list_id = ?", list.ID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			if err := CloneBlueprintToList(gdb, list.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func CloneBlueprintToList(gdb *gorm.DB, listID uint) error {
	var bps []models.CategoryBlueprint
	if err := gdb.Order("sort_order ASC, id ASC").Find(&bps).Error; err != nil {
		return err
	}
	for _, bp := range bps {
		lc := models.ListCategory{
			ListID:    listID,
			Name:      bp.Name,
			Slug:      bp.Slug,
			SortOrder: bp.SortOrder,
		}
		if err := gdb.Create(&lc).Error; err != nil {
			return fmt.Errorf("clone category %s to list %d: %w", bp.Slug, listID, err)
		}
	}
	return nil
}

type legacyCategory struct {
	ID        uint
	Slug      string
}

func remapExpenseCategoryIDs(gdb *gorm.DB) error {
	var expenses []models.Expense
	if err := gdb.Where("list_id IS NOT NULL").Find(&expenses).Error; err != nil {
		return err
	}
	hasLegacy := gdb.Migrator().HasTable("categories")
	for _, e := range expenses {
		if e.ListID == nil {
			continue
		}
		var owned models.ListCategory
		err := gdb.Where("list_id = ? AND id = ?", *e.ListID, e.CategoryID).First(&owned).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		slug := ""
		if hasLegacy {
			var leg legacyCategory
			if err := gdb.Table("categories").Where("id = ?", e.CategoryID).First(&leg).Error; err == nil {
				slug = leg.Slug
			}
		}
		if slug == "" {
			var bp models.CategoryBlueprint
			if err := gdb.First(&bp, e.CategoryID).Error; err == nil {
				slug = bp.Slug
			}
		}
		if slug == "" {
			continue
		}
		var lc models.ListCategory
		if err := gdb.Where("list_id = ? AND slug = ?", *e.ListID, slug).First(&lc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}
		if err := gdb.Model(&models.Expense{}).Where("id = ?", e.ID).Update("category_id", lc.ID).Error; err != nil {
			return err
		}
	}
	return nil
}

func GetListCategoryByID(gdb *gorm.DB, listID, categoryID uint) (*models.ListCategory, error) {
	var c models.ListCategory
	if err := gdb.Where("list_id = ? AND id = ?", listID, categoryID).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

var slugSanitize = regexp.MustCompile(`[^a-z0-9]+`)

func Slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugSanitize.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "category"
	}
	return s
}

func UniqueListCategorySlug(gdb *gorm.DB, listID uint, base string) (string, error) {
	slug := base
	for i := 0; i < 100; i++ {
		var n int64
		// Unscoped: soft-deleted categories still occupy their slug in the unique index.
		q := gdb.Unscoped().Model(&models.ListCategory{}).Where("list_id = ? AND slug = ?", listID, slug)
		if err := q.Count(&n).Error; err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i+2)
	}
	return "", fmt.Errorf("could not allocate unique slug for %q", base)
}

func NormalizeCurrency(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	switch c {
	case "TRY", "USD", "EUR", "GBP":
		return c
	default:
		return "TRY"
	}
}
