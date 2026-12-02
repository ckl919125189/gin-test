package main

import (
	"errors"
	"sync"
)

// ErrNotFound 表示指定 ID 的用户不存在。
var ErrNotFound = errors.New("user not found")

// User 是用户资源。
type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Age   int    `json:"age"`
}

// UserStore 是一个并发安全的内存存储，不涉及数据库。
type UserStore struct {
	mu     sync.RWMutex
	nextID int64
	users  map[int64]User
}

// NewUserStore 创建一个空的内存存储。
func NewUserStore() *UserStore {
	return &UserStore{
		nextID: 1,
		users:  make(map[int64]User),
	}
}

// List 返回所有用户，按创建顺序（ID 升序）排列。
func (s *UserStore) List() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]User, 0, len(s.users))
	for id := int64(1); id < s.nextID; id++ {
		if u, ok := s.users[id]; ok {
			users = append(users, u)
		}
	}
	return users
}

// Get 按 ID 查询用户，不存在时返回 ErrNotFound。
func (s *UserStore) Get(id int64) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

// Create 新增用户并分配自增 ID。
func (s *UserStore) Create(u User) User {
	s.mu.Lock()
	defer s.mu.Unlock()

	u.ID = s.nextID
	s.nextID++
	s.users[u.ID] = u
	return u
}

// Update 全量更新指定 ID 的用户，不存在时返回 ErrNotFound。
func (s *UserStore) Update(id int64, u User) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return User{}, ErrNotFound
	}
	u.ID = id
	s.users[id] = u
	return u, nil
}

// Delete 删除指定 ID 的用户，不存在时返回 ErrNotFound。
func (s *UserStore) Delete(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return ErrNotFound
	}
	delete(s.users, id)
	return nil
}
