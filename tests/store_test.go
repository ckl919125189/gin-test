package tests

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"gin-test/internal/app"
)

// 本文件是存储层的单元测试。
//
// 这些测试不涉及 HTTP，直接调用 UserStore 的方法，
// 验证增删改查、错误返回、ID 分配和并发安全等核心行为。
// 建议使用 `go test ./... -race` 运行，以同时检测数据竞争。

// TestUserStoreCreateAndGet 验证"创建后能按 ID 查回"的基本闭环。
// 同时检查第一个用户的 ID 是否为 1（自增 ID 的初始值）。
func TestUserStoreCreateAndGet(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()

	// 创建一个用户，存储层应忽略传入的零值 ID 并分配 1。
	created, err := s.Create(ctx, app.User{Name: "Alice", Email: "alice@example.com", Age: 30})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.ID != 1 {
		t.Fatalf("first created ID = %d, want 1", created.ID)
	}

	// 按分配到的 ID 查询，结果应与创建返回值完全一致。
	got, err := s.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get(%d) returned error: %v", created.ID, err)
	}
	if got != created {
		t.Errorf("Get(%d) = %+v, want %+v", created.ID, got, created)
	}
}

// TestUserStoreGetNotFound 验证查询不存在的用户时返回 ErrNotFound。
// 这里使用 errors.Is 而不是直接比较，符合哨兵错误的推荐用法。
func TestUserStoreGetNotFound(t *testing.T) {
	s := app.NewMemoryUserStore()

	if _, err := s.Get(context.Background(), 42); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("Get(42) error = %v, want ErrNotFound", err)
	}
}

// TestUserStoreListOrderedByID 验证列表接口的两个关键约定：
//  1. 空存储返回空列表（长度为 0）；
//  2. 有数据时按 ID 升序返回，顺序稳定。
func TestUserStoreListOrderedByID(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()
	if got, err := s.List(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty store List() = %v, want empty", got)
	}

	// 连续创建两个用户，后创建的 ID 应更大。
	first, err := s.Create(ctx, app.User{Name: "Alice", Email: "alice@example.com", Age: 30})
	if err != nil {
		t.Fatalf("create first user: %v", err)
	}
	second, err := s.Create(ctx, app.User{Name: "Bob", Email: "bob@example.com", Age: 25})
	if err != nil {
		t.Fatalf("create second user: %v", err)
	}

	users, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("List() length = %d, want 2", len(users))
	}
	// 断言顺序为 [first, second]，而不是 map 的随机顺序。
	if users[0] != first || users[1] != second {
		t.Errorf("List() = %+v, want [%+v %+v]", users, first, second)
	}
}

// TestUserStoreUpdate 验证更新会真正覆盖存储中的数据，
// 并且返回值的 ID 始终为路径中指定的 ID。
func TestUserStoreUpdate(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()
	created, err := s.Create(ctx, app.User{Name: "Alice", Email: "alice@example.com", Age: 30})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	updated, err := s.Update(ctx, created.ID, app.User{Name: "Alice Smith", Email: "alice.smith@example.com", Age: 31})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if updated.ID != created.ID {
		t.Errorf("updated ID = %d, want %d", updated.ID, created.ID)
	}

	// 再次查询，确认存储中保存的确实是更新后的值，而不只是返回值被修改。
	got, err := s.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get after Update returned error: %v", err)
	}
	if got != updated {
		t.Errorf("stored user = %+v, want %+v", got, updated)
	}
}

// TestUserStoreUpdateNotFound 验证 Update 不存在的 ID 时：
//  1. 返回 ErrNotFound；
//  2. 不会退化成"插入"操作，存储仍为空。
func TestUserStoreUpdateNotFound(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()

	if _, err := s.Update(ctx, 99, app.User{Name: "Ghost"}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("Update(99) error = %v, want ErrNotFound", err)
	}
	if got, err := s.List(ctx); err != nil || len(got) != 0 {
		t.Errorf("Update on missing ID should not create a user, got %v", got)
	}
}

// TestUserStoreDelete 验证删除行为：
//  1. 首次删除成功返回 nil；
//  2. 删除后查询返回 ErrNotFound；
//  3. 重复删除同一 ID 仍然返回 ErrNotFound（幂等地报告不存在）。
func TestUserStoreDelete(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()
	created, err := s.Create(ctx, app.User{Name: "Alice", Email: "alice@example.com", Age: 30})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if err := s.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete(%d) returned error: %v", created.ID, err)
	}
	if _, err := s.Get(ctx, created.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("Get after Delete error = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, created.ID); !errors.Is(err, app.ErrNotFound) {
		t.Errorf("second Delete error = %v, want ErrNotFound", err)
	}
}

// TestUserStoreIDsAreNotReused 验证 ID 单调递增、删除后不复用。
// 这样可以避免"删除旧用户后又创建新用户，旧链接意外指向新用户"的问题。
func TestUserStoreIDsAreNotReused(t *testing.T) {
	s := app.NewMemoryUserStore()
	ctx := context.Background()
	first, err := s.Create(ctx, app.User{Name: "Alice"})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if err := s.Delete(ctx, first.ID); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	second, err := s.Create(ctx, app.User{Name: "Bob"})
	if err != nil {
		t.Fatalf("create second user: %v", err)
	}
	if second.ID == first.ID {
		t.Errorf("reused deleted ID %d, want a new ID", first.ID)
	}
}

// TestUserStoreConcurrentCreate 验证并发创建时的安全性：
//   - 所有创建操作都成功写入（数量正确）；
//   - 没有重复 ID（写锁保证了 nextID 自增的原子性）。
//
// 该测试配合 -race 参数运行效果最佳：
//
//	go test -race ./...
func TestUserStoreConcurrentCreate(t *testing.T) {
	const n = 100
	s := app.NewMemoryUserStore()

	// 启动 n 个 goroutine 并发创建用户，用 WaitGroup 等待全部完成。
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := s.Create(context.Background(), app.User{Name: fmt.Sprintf("user-%d", i), Age: i}); err != nil {
				t.Errorf("Create returned error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	users, err := s.List(context.Background())
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(users) != n {
		t.Fatalf("List() length = %d, want %d", len(users), n)
	}

	// 用 map 检测重复 ID：一旦出现重复，说明 ID 分配存在竞争问题。
	seen := make(map[int64]bool, n)
	for _, u := range users {
		if seen[u.ID] {
			t.Fatalf("duplicate ID %d", u.ID)
		}
		seen[u.ID] = true
	}
}
