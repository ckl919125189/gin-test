package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MySQLUserStore 通过 sql.DB 连接池实现用户 CRUD。
type MySQLUserStore struct {
	db *sql.DB
}

// NewMySQLUserStore 创建 MySQL 用户仓库。
func NewMySQLUserStore(db *sql.DB) (*MySQLUserStore, error) {
	if db == nil {
		return nil, errors.New("MySQL connection pool is nil")
	}
	return &MySQLUserStore{db: db}, nil
}

func (s *MySQLUserStore) List(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, email, age FROM users ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.Age); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users: %w", err)
	}
	return users, nil
}

func (s *MySQLUserStore) Get(ctx context.Context, id int64) (User, error) {
	var user User
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, name, email, age FROM users WHERE id = ?`,
		id,
	).Scan(&user.ID, &user.Name, &user.Email, &user.Age)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user %d: %w", id, err)
	}
	return user, nil
}

func (s *MySQLUserStore) Create(ctx context.Context, user User) (User, error) {
	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO users (name, email, age) VALUES (?, ?, ?)`,
		user.Name,
		user.Email,
		user.Age,
	)
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("read created user ID: %w", err)
	}
	user.ID = id
	return user, nil
}

func (s *MySQLUserStore) Update(ctx context.Context, id int64, user User) (User, error) {
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE users SET name = ?, email = ?, age = ? WHERE id = ?`,
		user.Name,
		user.Email,
		user.Age,
		id,
	)
	if err != nil {
		return User{}, fmt.Errorf("update user %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return User{}, fmt.Errorf("read updated row count: %w", err)
	}
	if affected == 0 {
		return User{}, ErrNotFound
	}

	user.ID = id
	return user, nil
}

func (s *MySQLUserStore) Delete(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted row count: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
