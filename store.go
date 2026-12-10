package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type product struct {
	ID         int64
	Name       string
	Category   string
	Price      string
	CreateDate string
}

type importStats struct {
	TotalItems      int         `json:"total_items"`
	TotalCategories int         `json:"total_categories"`
	TotalPrice      json.Number `json:"total_price"`
}

// store makes the HTTP layer independent from how data is stored.
type store interface {
	importProducts(context.Context, []product) (importStats, error)
	listProducts(context.Context) ([]product, error)
}

type postgresStore struct {
	db *sql.DB
}

func (s *postgresStore) importProducts(ctx context.Context, products []product) (importStats, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return importStats{}, fmt.Errorf("start transaction: %w", err)
	}
	defer tx.Rollback()

	for _, item := range products {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO prices (id, name, category, price, create_date)
			VALUES ($1, $2, $3, $4::numeric, $5::date)
		`, item.ID, item.Name, item.Category, item.Price, item.CreateDate)
		if err != nil {
			return importStats{}, fmt.Errorf("insert product %d: %w", item.ID, err)
		}
	}

	stats := importStats{TotalItems: len(products)}
	var sumAsText string
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT category), COALESCE(SUM(price), 0)::text
		FROM prices
	`).Scan(&stats.TotalCategories, &sumAsText)
	if err != nil {
		return importStats{}, fmt.Errorf("read statistics: %w", err)
	}
	stats.TotalPrice = json.Number(sumAsText)

	if err := tx.Commit(); err != nil {
		return importStats{}, fmt.Errorf("commit import: %w", err)
	}
	return stats, nil
}

func (s *postgresStore) listProducts(ctx context.Context) ([]product, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, category, price::text, create_date::text
		FROM prices
		ORDER BY entry_id
	`)
	if err != nil {
		return nil, fmt.Errorf("select products: %w", err)
	}
	defer rows.Close()

	products := make([]product, 0)
	for rows.Next() {
		var item product
		if err := rows.Scan(&item.ID, &item.Name, &item.Category, &item.Price, &item.CreateDate); err != nil {
			return nil, fmt.Errorf("read product: %w", err)
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}
