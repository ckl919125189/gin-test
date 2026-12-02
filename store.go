package main

import (
	"context"
	"errors"
	"sync"
)

// 本文件定义存储接口，并提供供单元测试使用的内存实现。
//
// 生产环境使用 mysql_store.go 中的 MySQL 实现。内存实现不依赖数据库，
// 让 HTTP 测试可以快速、稳定地运行，并通过读写锁演示并发安全访问。

// ErrNotFound 表示指定 ID 的用户不存在。
//
// HTTP 处理器通过该错误把"查无此人"映射为 404 Not Found。
// 使用哨兵错误（sentinel error）便于调用方用 errors.Is 做判断，
// 也方便未来扩展更多错误类型。
var ErrNotFound = errors.New("user not found")

// User 表示一个用户资源，同时也是接口返回的 JSON 结构。
//
// 字段上的 json tag 决定序列化后的键名，例如 ID 会序列化为 "id"。
// 响应中字段的顺序与结构体声明顺序一致，便于阅读。
type User struct {
	ID    int64  `json:"id"`    // 用户唯一标识，由存储层自动分配，客户端不可指定
	Name  string `json:"name"`  // 用户名，创建和更新时必填
	Email string `json:"email"` // 邮箱，创建和更新时必填且需符合邮箱格式
	Age   int    `json:"age"`   // 年龄，取值范围 0–150
}

// UserStore 定义用户 CRUD 所需的存储能力。
type UserStore interface {
	List(context.Context) ([]User, error)
	Get(context.Context, int64) (User, error)
	Create(context.Context, User) (User, error)
	Update(context.Context, int64, User) (User, error)
	Delete(context.Context, int64) error
}

// MemoryUserStore 是并发安全的内存用户存储，主要用于单元测试。
//
// 注意：零值不能直接使用（users map 为 nil，写入会 panic），
// 必须通过 NewMemoryUserStore 创建实例。
type MemoryUserStore struct {
	// mu 是读写锁，保护 users 和 nextID 两个字段：
	//   - 读操作（List/Get）使用 RLock，允许多个查询同时进行；
	//   - 写操作（Create/Update/Delete）使用 Lock，保证同一时刻只有一个写者。
	// 这是典型的"读多写少"场景优化。
	mu sync.RWMutex

	// nextID 是下一个待分配的用户 ID。
	// 它只增不减，因此被删除用户的 ID 不会被复用。
	nextID int64

	// users 保存所有用户，key 为用户 ID，value 为用户值的拷贝。
	// 存放值而不是指针，可以避免外部通过指针修改存储内部数据。
	users map[int64]User
}

// NewMemoryUserStore 创建并返回一个空的内存用户存储。
//
// nextID 初始化为 1，所以第一个创建的用户 ID 为 1。
// make(map[int64]User) 确保 map 已初始化，可以直接写入。
func NewMemoryUserStore() *MemoryUserStore {
	return &MemoryUserStore{
		nextID: 1,
		users:  make(map[int64]User),
	}
}

// List 返回全部用户，并按 ID 升序排列。
//
// 为什么不用 for range 直接遍历 map？因为 Go 的 map 遍历顺序是随机的。
// 这里按 1 到 nextID-1 的顺序读取，保证接口输出稳定，
// 便于前端展示、分页扩展和测试断言。
//
// 读锁 RLock 允许多个查询并发执行，不会互相阻塞。
func (s *MemoryUserStore) List(ctx context.Context) ([]User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// 预分配容量避免切片反复扩容；
	// 即使没有任何用户也返回非 nil 切片，这样 JSON 序列化结果是 [] 而不是 null。
	users := make([]User, 0, len(s.users))
	for id := int64(1); id < s.nextID; id++ {
		// 被删除的 ID 在 map 中不存在，跳过即可；
		// 永不回收的 ID 也保证了顺序扫描的简单性。
		if u, ok := s.users[id]; ok {
			users = append(users, u)
		}
	}
	return users, nil
}

// Get 按 ID 查询用户。
//
// 参数 id 由 HTTP 层保证为正整数。
// 若用户不存在，返回零值 User 和 ErrNotFound；
// 调用方应通过 errors.Is(err, ErrNotFound) 判断，而不是比较字符串。
//
// 使用读锁：多个并发查询可以同时进行。
func (s *MemoryUserStore) Get(ctx context.Context, id int64) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

// Create 新增用户并分配自增 ID。
//
// 传入的 u.ID 会被忽略：ID 只能由存储层分配，防止客户端伪造。
// 返回值为写入存储后的完整用户（包含新分配的 ID），
// 处理器会把它直接作为 201 响应的响应体。
//
// 使用写锁，保证"读取 nextID → 自增 → 写入 map"这一系列操作是原子的，
// 避免并发创建时产生重复 ID。
func (s *MemoryUserStore) Create(ctx context.Context, u User) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	u.ID = s.nextID
	s.nextID++
	s.users[u.ID] = u
	return u, nil
}

// Update 按 ID 全量更新用户信息。
//
// 这里采用"全量替换"语义：请求中未提供的字段会被覆盖为对应类型的零值，
// 而不是只更新请求里出现的字段。如果需要局部更新，应改用 PATCH 语义。
//
// 如果 ID 不存在，返回零值 User 和 ErrNotFound，并且不会创建新用户
// （即 Update 不会退化成 upsert）。
//
// 调用方传入的 u.ID 会被忽略，统一使用路径参数中的 id，
// 防止请求体里的 ID 与 URL 中的 ID 不一致。
func (s *MemoryUserStore) Update(ctx context.Context, id int64, u User) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// 先确认用户存在，再执行覆盖，避免意外新增记录。
	if _, ok := s.users[id]; !ok {
		return User{}, ErrNotFound
	}
	u.ID = id
	s.users[id] = u
	return u, nil
}

// Delete 按 ID 删除用户。
//
// 若用户不存在，返回 ErrNotFound；重复删除同一 ID 会得到同样的错误。
// 删除后 ID 不会被回收，后续创建的用户继续使用新的自增 ID。
//
// 使用写锁，保证"检查存在 → 删除"是原子的。
func (s *MemoryUserStore) Delete(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return ErrNotFound
	}
	delete(s.users, id)
	return nil
}
