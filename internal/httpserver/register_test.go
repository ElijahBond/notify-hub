package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"notifyhub/internal/app"
	"notifyhub/internal/configs"
	"notifyhub/internal/postgres"
	"notifyhub/internal/user"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
)

func TestConcurrentRegister(t *testing.T) {
	err := godotenv.Load("../configs/.env")
	if err != nil {
		t.Log(err)
	}

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("db url is empty")
	}

	// db connection
	ctxDb, cancelCtxDb := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancelCtxDb()

	pool, err := postgres.ConnectDB(ctxDb, url)
	if err != nil {
		t.Fatal(err.Error())
	}

	t.Cleanup(pool.Close)

	//
	e := echo.New()
	svc := app.NewServices(pool, configs.Config{})
	RegisterRoutes(e, configs.Config{}, svc)
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)

	t.Log(srv.URL)

	//
	email := fmt.Sprintf("test%v@test.com", time.Now().UnixNano())
	u := user.RegisterRequest{Name: "test", Email: email, Password: "test"}
	b, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}

	//
	requests := 10
	start := make(chan struct{})
	var ready, done sync.WaitGroup

	ready.Add(requests)
	done.Add(requests)

	client := srv.Client()

	var successCount, conflictCount atomic.Int64

	for i := 0; i < requests; i++ {
		go func(i int) {
			defer done.Done()

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/register", bytes.NewReader(b))
			if err != nil {
				t.Error(i, err)
				ready.Done()
				return
			}
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)

			ready.Done()
			<-start

			resp, err := client.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusCreated {
				successCount.Add(1)
				return
			}

			if resp.StatusCode == http.StatusConflict {
				conflictCount.Add(1)
				return
			}

			t.Errorf("%d: %v", i, resp.StatusCode)
		}(i)
	}

	ready.Wait()
	close(start)
	done.Wait()

	if successCount.Load() != 1 || conflictCount.Load() != int64(requests-1) {
		t.Errorf("unexpected result, success:%v, conflict:%v", successCount.Load(), conflictCount.Load())
	}

	sql := `SELECT COUNT(*) from users WHERE email=$1;`
	var count int
	err = pool.QueryRow(t.Context(), sql, email).Scan(&count)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		sql := `DELETE from users WHERE email=$1;`
		_, err := pool.Exec(ctx, sql, email)
		if err != nil {
			t.Error("delete user error")
		}
	})

	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("unexpected row amount, expected:1, current:%d", count)
	}

}
