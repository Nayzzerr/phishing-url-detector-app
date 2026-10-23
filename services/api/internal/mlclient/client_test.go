package mlclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/checks"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/mlclient"
	"github.com/Nayzzerr/phishing-url-detector-app/services/api/internal/requestid"
)

const verdictJSON = `{"url":"http://paypa1.com","host":"paypa1.com","score":0.98,"is_phishing":true,
"threshold":0.7,"model_version":"1.0.0","reasons":["слова-приманки = 1"],"indicators":null,"component_scores":{}}`

func newClient(t *testing.T, handler http.HandlerFunc) *mlclient.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := mlclient.New(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestClassifySuccess(t *testing.T) {
	var gotRequestID string
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/predict" {
			t.Errorf("неожиданный запрос %s %s", r.Method, r.URL.Path)
		}
		gotRequestID = r.Header.Get(requestid.Header)
		_, _ = w.Write([]byte(verdictJSON))
	})
	ctx := requestid.With(context.Background(), "req-1")
	verdict, err := client.Classify(ctx, "http://paypa1.com")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if !verdict.IsPhishing || verdict.Host != "paypa1.com" || verdict.Score != 0.98 {
		t.Fatalf("неверный вердикт: %+v", verdict)
	}
	if verdict.Indicators == nil {
		t.Fatal("null в ответе должен превращаться в пустой список")
	}
	if gotRequestID != "req-1" {
		t.Fatalf("идентификатор запроса не передан: %q", gotRequestID)
	}
}

func TestClassifyInvalidURL(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"title":"Адрес нельзя оценить","detail":"в адресе нет имени хоста"}`))
	})
	_, err := client.Classify(context.Background(), "http://")
	var invalid *checks.InvalidURLError
	if !errors.As(err, &invalid) || invalid.Reason != "в адресе нет имени хоста" {
		t.Fatalf("ожидалась InvalidURLError с причиной от модели, получено %v", err)
	}
}

func TestClassifyRetriesTransientErrors(t *testing.T) {
	var calls atomic.Int32
	client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(verdictJSON))
	})
	if _, err := client.Classify(context.Background(), "paypa1.com"); err != nil {
		t.Fatalf("после двух сбоев третья попытка должна пройти: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("ожидалось 3 попытки, было %d", calls.Load())
	}
}

func TestClassifyDoesNotRetryInternalError(t *testing.T) {
	var calls atomic.Int32
	client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := client.Classify(context.Background(), "paypa1.com")
	if !errors.Is(err, checks.ErrClassifierUnavailable) {
		t.Fatalf("ожидалась ErrClassifierUnavailable, получено %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("ошибку 500 повторять не нужно, попыток: %d", calls.Load())
	}
}

func TestClassifyRejectsMalformedResponse(t *testing.T) {
	cases := map[string]string{
		"не JSON":           `<html>`,
		"оценка вне [0, 1]": `{"host":"a.com","score":7}`,
		"без хоста":         `{"score":0.5}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			client := newClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
			if _, err := client.Classify(context.Background(), "a.com"); !errors.Is(err, checks.ErrClassifierUnavailable) {
				t.Fatalf("ожидалась ErrClassifierUnavailable, получено %v", err)
			}
		})
	}
}

func TestClassifyTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	t.Cleanup(server.Close)
	client, _ := mlclient.New(server.URL, 50*time.Millisecond)
	started := time.Now()
	_, err := client.Classify(context.Background(), "a.com")
	if !errors.Is(err, checks.ErrClassifierUnavailable) {
		t.Fatalf("ожидалась ErrClassifierUnavailable, получено %v", err)
	}
	if time.Since(started) > 900*time.Millisecond {
		t.Fatal("таймаут попытки не сработал")
	}
}

func TestModelInfo(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name":"phishdet-model","version":"1.0.0","threshold":0.7,"metrics":{"test_pr_auc":0.92}}`))
	})
	info, err := client.ModelInfo(context.Background())
	if err != nil || info.Version != "1.0.0" || info.Metrics["test_pr_auc"] != 0.92 {
		t.Fatalf("неверный ответ: %+v, %v", info, err)
	}
}
