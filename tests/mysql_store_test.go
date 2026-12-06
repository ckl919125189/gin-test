package tests

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"gin-test/internal/app"
)

const (
	listUsersSQL  = `SELECT id, name, email, age FROM users ORDER BY id`
	getUserSQL    = `SELECT id, name, email, age FROM users WHERE id = ?`
	createUserSQL = `INSERT INTO users (name, email, age) VALUES (?, ?, ?)`
	updateUserSQL = `UPDATE users SET name = ?, email = ?, age = ? WHERE id = ?`
	deleteUserSQL = `DELETE FROM users WHERE id = ?`
)

var _ app.UserStore = (*app.MySQLUserStore)(nil)

func newMySQLStoreTest(t *testing.T) (*app.MySQLUserStore, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sql mock: %v", err)
	}
	t.Cleanup(func() {
		// sqlmock treats Close as unexpected unless explicitly configured; the
		// query expectations have already been verified by each test.
		_ = db.Close()
	})

	store, err := app.NewMySQLUserStore(db)
	if err != nil {
		t.Fatalf("create MySQL user store: %v", err)
	}
	return store, mock
}

func requireSQLExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet SQL expectations: %v", err)
	}
}

func userRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "name", "email", "age"})
}

func TestNewMySQLUserStoreRejectsNilDB(t *testing.T) {
	store, err := app.NewMySQLUserStore(nil)
	if err == nil {
		t.Fatal("NewMySQLUserStore(nil) error = nil, want error")
	}
	if store != nil {
		t.Errorf("NewMySQLUserStore(nil) = %+v, want nil", store)
	}
}

func TestMySQLUserStoreList(t *testing.T) {
	t.Run("returns users", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(listUsersSQL)).WillReturnRows(
			userRows().
				AddRow(1, "Alice", "alice@example.com", 30).
				AddRow(2, "Bob", "bob@example.com", 25),
		)

		got, err := store.List(context.Background())
		if err != nil {
			t.Fatalf("List returned error: %v", err)
		}

		want := []app.User{
			{ID: 1, Name: "Alice", Email: "alice@example.com", Age: 30},
			{ID: 2, Name: "Bob", Email: "bob@example.com", Age: 25},
		}
		if len(got) != len(want) {
			t.Fatalf("List returned %d users, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("List()[%d] = %+v, want %+v", i, got[i], want[i])
			}
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns empty non-nil slice", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(listUsersSQL)).WillReturnRows(userRows())

		got, err := store.List(context.Background())
		if err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		if got == nil {
			t.Fatal("List returned nil, want empty slice")
		}
		if len(got) != 0 {
			t.Errorf("List returned %v, want empty slice", got)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns query error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		queryErr := errors.New("query failed")
		mock.ExpectQuery(regexp.QuoteMeta(listUsersSQL)).WillReturnError(queryErr)

		_, err := store.List(context.Background())
		if !errors.Is(err, queryErr) {
			t.Fatalf("List error = %v, want wrapped %v", err, queryErr)
		}
		if !strings.Contains(err.Error(), "list users") {
			t.Errorf("List error = %q, want operation context", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns scan error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(listUsersSQL)).WillReturnRows(
			userRows().AddRow("invalid-id", "Alice", "alice@example.com", 30),
		)

		_, err := store.List(context.Background())
		if err == nil || !strings.Contains(err.Error(), "scan user") {
			t.Fatalf("List error = %v, want scan error", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns row iteration error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		rowErr := errors.New("row iteration failed")
		mock.ExpectQuery(regexp.QuoteMeta(listUsersSQL)).WillReturnRows(
			userRows().
				AddRow(1, "Alice", "alice@example.com", 30).
				RowError(0, rowErr),
		)

		_, err := store.List(context.Background())
		if !errors.Is(err, rowErr) {
			t.Fatalf("List error = %v, want wrapped %v", err, rowErr)
		}
		if !strings.Contains(err.Error(), "iterate users") {
			t.Errorf("List error = %q, want operation context", err)
		}
		requireSQLExpectations(t, mock)
	})
}

func TestMySQLUserStoreGet(t *testing.T) {
	t.Run("returns user", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(getUserSQL)).
			WithArgs(int64(42)).
			WillReturnRows(userRows().AddRow(42, "Alice", "alice@example.com", 30))

		got, err := store.Get(context.Background(), 42)
		if err != nil {
			t.Fatalf("Get returned error: %v", err)
		}
		want := app.User{ID: 42, Name: "Alice", Email: "alice@example.com", Age: 30}
		if got != want {
			t.Errorf("Get = %+v, want %+v", got, want)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns ErrNotFound", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(getUserSQL)).
			WithArgs(int64(99)).
			WillReturnRows(userRows())

		_, err := store.Get(context.Background(), 99)
		if !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("Get error = %v, want ErrNotFound", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns query error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		queryErr := errors.New("query failed")
		mock.ExpectQuery(regexp.QuoteMeta(getUserSQL)).
			WithArgs(int64(42)).
			WillReturnError(queryErr)

		_, err := store.Get(context.Background(), 42)
		if !errors.Is(err, queryErr) {
			t.Fatalf("Get error = %v, want wrapped %v", err, queryErr)
		}
		if !strings.Contains(err.Error(), "get user 42") {
			t.Errorf("Get error = %q, want user ID context", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns scan error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectQuery(regexp.QuoteMeta(getUserSQL)).
			WithArgs(int64(42)).
			WillReturnRows(userRows().AddRow(42, "Alice", "alice@example.com", "invalid-age"))

		_, err := store.Get(context.Background(), 42)
		if err == nil || !strings.Contains(err.Error(), "get user 42") {
			t.Fatalf("Get error = %v, want wrapped scan error", err)
		}
		requireSQLExpectations(t, mock)
	})
}

func TestMySQLUserStoreCreate(t *testing.T) {
	t.Run("returns created user with database ID", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectExec(regexp.QuoteMeta(createUserSQL)).
			WithArgs("Alice", "alice@example.com", 30).
			WillReturnResult(sqlmock.NewResult(42, 1))

		got, err := store.Create(context.Background(), app.User{
			Name:  "Alice",
			Email: "alice@example.com",
			Age:   30,
		})
		if err != nil {
			t.Fatalf("Create returned error: %v", err)
		}
		want := app.User{ID: 42, Name: "Alice", Email: "alice@example.com", Age: 30}
		if got != want {
			t.Errorf("Create = %+v, want %+v", got, want)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns insert error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		insertErr := errors.New("insert failed")
		mock.ExpectExec(regexp.QuoteMeta(createUserSQL)).
			WithArgs("Alice", "alice@example.com", 30).
			WillReturnError(insertErr)

		_, err := store.Create(context.Background(), app.User{
			Name:  "Alice",
			Email: "alice@example.com",
			Age:   30,
		})
		if !errors.Is(err, insertErr) {
			t.Fatalf("Create error = %v, want wrapped %v", err, insertErr)
		}
		if !strings.Contains(err.Error(), "create user") {
			t.Errorf("Create error = %q, want operation context", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns LastInsertId error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		idErr := errors.New("last insert ID unavailable")
		mock.ExpectExec(regexp.QuoteMeta(createUserSQL)).
			WithArgs("Alice", "alice@example.com", 30).
			WillReturnResult(sqlmock.NewErrorResult(idErr))

		_, err := store.Create(context.Background(), app.User{
			Name:  "Alice",
			Email: "alice@example.com",
			Age:   30,
		})
		if !errors.Is(err, idErr) {
			t.Fatalf("Create error = %v, want wrapped %v", err, idErr)
		}
		if !strings.Contains(err.Error(), "read created user ID") {
			t.Errorf("Create error = %q, want ID operation context", err)
		}
		requireSQLExpectations(t, mock)
	})
}

func TestMySQLUserStoreUpdate(t *testing.T) {
	testUser := app.User{Name: "Alice Smith", Email: "alice.smith@example.com", Age: 31}

	t.Run("updates existing user", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectExec(regexp.QuoteMeta(updateUserSQL)).
			WithArgs("Alice Smith", "alice.smith@example.com", 31, int64(42)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		got, err := store.Update(context.Background(), 42, testUser)
		if err != nil {
			t.Fatalf("Update returned error: %v", err)
		}
		want := testUser
		want.ID = 42
		if got != want {
			t.Errorf("Update = %+v, want %+v", got, want)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns ErrNotFound when no row matches", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectExec(regexp.QuoteMeta(updateUserSQL)).
			WithArgs("Alice Smith", "alice.smith@example.com", 31, int64(99)).
			WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := store.Update(context.Background(), 99, testUser)
		if !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("Update error = %v, want ErrNotFound", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns update error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		updateErr := errors.New("update failed")
		mock.ExpectExec(regexp.QuoteMeta(updateUserSQL)).
			WithArgs("Alice Smith", "alice.smith@example.com", 31, int64(42)).
			WillReturnError(updateErr)

		_, err := store.Update(context.Background(), 42, testUser)
		if !errors.Is(err, updateErr) {
			t.Fatalf("Update error = %v, want wrapped %v", err, updateErr)
		}
		if !strings.Contains(err.Error(), "update user 42") {
			t.Errorf("Update error = %q, want user ID context", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns RowsAffected error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		rowsErr := errors.New("affected rows unavailable")
		mock.ExpectExec(regexp.QuoteMeta(updateUserSQL)).
			WithArgs("Alice Smith", "alice.smith@example.com", 31, int64(42)).
			WillReturnResult(sqlmock.NewErrorResult(rowsErr))

		_, err := store.Update(context.Background(), 42, testUser)
		if !errors.Is(err, rowsErr) {
			t.Fatalf("Update error = %v, want wrapped %v", err, rowsErr)
		}
		if !strings.Contains(err.Error(), "read updated row count") {
			t.Errorf("Update error = %q, want row count context", err)
		}
		requireSQLExpectations(t, mock)
	})
}

func TestMySQLUserStoreDelete(t *testing.T) {
	t.Run("deletes existing user", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectExec(regexp.QuoteMeta(deleteUserSQL)).
			WithArgs(int64(42)).
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := store.Delete(context.Background(), 42); err != nil {
			t.Fatalf("Delete returned error: %v", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns ErrNotFound when no row matches", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		mock.ExpectExec(regexp.QuoteMeta(deleteUserSQL)).
			WithArgs(int64(99)).
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := store.Delete(context.Background(), 99)
		if !errors.Is(err, app.ErrNotFound) {
			t.Fatalf("Delete error = %v, want ErrNotFound", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns delete error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		deleteErr := errors.New("delete failed")
		mock.ExpectExec(regexp.QuoteMeta(deleteUserSQL)).
			WithArgs(int64(42)).
			WillReturnError(deleteErr)

		err := store.Delete(context.Background(), 42)
		if !errors.Is(err, deleteErr) {
			t.Fatalf("Delete error = %v, want wrapped %v", err, deleteErr)
		}
		if !strings.Contains(err.Error(), "delete user 42") {
			t.Errorf("Delete error = %q, want user ID context", err)
		}
		requireSQLExpectations(t, mock)
	})

	t.Run("returns RowsAffected error", func(t *testing.T) {
		store, mock := newMySQLStoreTest(t)
		rowsErr := errors.New("affected rows unavailable")
		mock.ExpectExec(regexp.QuoteMeta(deleteUserSQL)).
			WithArgs(int64(42)).
			WillReturnResult(sqlmock.NewErrorResult(rowsErr))

		err := store.Delete(context.Background(), 42)
		if !errors.Is(err, rowsErr) {
			t.Fatalf("Delete error = %v, want wrapped %v", err, rowsErr)
		}
		if !strings.Contains(err.Error(), "read deleted row count") {
			t.Errorf("Delete error = %q, want row count context", err)
		}
		requireSQLExpectations(t, mock)
	})
}
