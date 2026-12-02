package main

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestUserStoreCreateAndGet(t *testing.T) {
	s := NewUserStore()

	created := s.Create(User{Name: "Alice", Email: "alice@example.com", Age: 30})
	if created.ID != 1 {
		t.Fatalf("first created ID = %d, want 1", created.ID)
	}

	got, err := s.Get(created.ID)
	if err != nil {
		t.Fatalf("Get(%d) returned error: %v", created.ID, err)
	}
	if got != created {
		t.Errorf("Get(%d) = %+v, want %+v", created.ID, got, created)
	}
}

func TestUserStoreGetNotFound(t *testing.T) {
	s := NewUserStore()

	if _, err := s.Get(42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(42) error = %v, want ErrNotFound", err)
	}
}

func TestUserStoreListOrderedByID(t *testing.T) {
	s := NewUserStore()
	if got := s.List(); len(got) != 0 {
		t.Fatalf("empty store List() = %v, want empty", got)
	}

	first := s.Create(User{Name: "Alice", Email: "alice@example.com", Age: 30})
	second := s.Create(User{Name: "Bob", Email: "bob@example.com", Age: 25})

	users := s.List()
	if len(users) != 2 {
		t.Fatalf("List() length = %d, want 2", len(users))
	}
	if users[0] != first || users[1] != second {
		t.Errorf("List() = %+v, want [%+v %+v]", users, first, second)
	}
}

func TestUserStoreUpdate(t *testing.T) {
	s := NewUserStore()
	created := s.Create(User{Name: "Alice", Email: "alice@example.com", Age: 30})

	updated, err := s.Update(created.ID, User{Name: "Alice Smith", Email: "alice.smith@example.com", Age: 31})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if updated.ID != created.ID {
		t.Errorf("updated ID = %d, want %d", updated.ID, created.ID)
	}

	got, err := s.Get(created.ID)
	if err != nil {
		t.Fatalf("Get after Update returned error: %v", err)
	}
	if got != updated {
		t.Errorf("stored user = %+v, want %+v", got, updated)
	}
}

func TestUserStoreUpdateNotFound(t *testing.T) {
	s := NewUserStore()

	if _, err := s.Update(99, User{Name: "Ghost"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update(99) error = %v, want ErrNotFound", err)
	}
	if got := s.List(); len(got) != 0 {
		t.Errorf("Update on missing ID should not create a user, got %v", got)
	}
}

func TestUserStoreDelete(t *testing.T) {
	s := NewUserStore()
	created := s.Create(User{Name: "Alice", Email: "alice@example.com", Age: 30})

	if err := s.Delete(created.ID); err != nil {
		t.Fatalf("Delete(%d) returned error: %v", created.ID, err)
	}
	if _, err := s.Get(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after Delete error = %v, want ErrNotFound", err)
	}
	if err := s.Delete(created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Delete error = %v, want ErrNotFound", err)
	}
}

func TestUserStoreIDsAreNotReused(t *testing.T) {
	s := NewUserStore()
	first := s.Create(User{Name: "Alice"})
	if err := s.Delete(first.ID); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	second := s.Create(User{Name: "Bob"})
	if second.ID == first.ID {
		t.Errorf("reused deleted ID %d, want a new ID", first.ID)
	}
}

func TestUserStoreConcurrentCreate(t *testing.T) {
	const n = 100
	s := NewUserStore()

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.Create(User{Name: fmt.Sprintf("user-%d", i), Age: i})
		}(i)
	}
	wg.Wait()

	users := s.List()
	if len(users) != n {
		t.Fatalf("List() length = %d, want %d", len(users), n)
	}
	seen := make(map[int64]bool, n)
	for _, u := range users {
		if seen[u.ID] {
			t.Fatalf("duplicate ID %d", u.ID)
		}
		seen[u.ID] = true
	}
}
