package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type savedKey struct {
	hash      string
	paymentID string
}

type fakeStore struct {
	payments  map[string]Payment
	keys      map[string]savedKey
	createErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{payments: map[string]Payment{}, keys: map[string]savedKey{}}
}

func (f *fakeStore) CreateIdempotent(_ context.Context, key, requestHash string, p *Payment) (bool, error) {
	if f.createErr != nil {
		return false, f.createErr
	}

	mapKey := p.MerchantID + "|" + key
	if saved, ok := f.keys[mapKey]; ok {
		if saved.hash != requestHash {
			return false, ErrIdempotencyKeyReused
		}
		*p = f.payments[saved.paymentID]
		return false, nil
	}

	p.CreatedAt = time.Now().UTC()
	f.payments[p.ID] = *p
	f.keys[mapKey] = savedKey{hash: requestHash, paymentID: p.ID}
	return true, nil
}

func (f *fakeStore) GetByID(_ context.Context, id string) (Payment, error) {
	p, ok := f.payments[id]
	if !ok {
		return Payment{}, ErrNotFound
	}
	return p, nil
}

func newTestServer(s store) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(s, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux
}

func do(mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	return doWithKey(mux, method, path, body, "test-key")
}

func doWithKey(mux http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantError string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, wantStatus, rec.Body)
	}
	var got errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Error != wantError {
		t.Errorf("error = %q, want %q", got.Error, wantError)
	}
}

const validBody = `{"merchant_id":"m1","customer_id":"c1","amount":1000,"currency":"BRL"}`

const validBodyWithDevice = `{"merchant_id":"m1","customer_id":"c1","amount":1000,"currency":"BRL","device_id":"phone-1"}`

func TestCreatePayment_Success(t *testing.T) {
	s := newFakeStore()
	rec := do(newTestServer(s), http.MethodPost, "/v1/payments", validBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body)
	}

	var got Payment
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID == "" || got.Status != StatusPending || got.CreatedAt.IsZero() {
		t.Errorf("unexpected payment: %+v", got)
	}
	if _, ok := s.payments[got.ID]; !ok {
		t.Error("payment was not stored")
	}
	if rec.Header().Get("Idempotent-Replayed") != "" {
		t.Error("new payment must not be marked as replayed")
	}
}

func TestCreatePayment_InvalidRequests(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
		wantFields []string
	}{
		{"malformed json", `{"merchant_id":`, http.StatusBadRequest, "invalid_json", nil},
		{"unknown field", `{"merchant_id":"m1","status":"approved"}`, http.StatusBadRequest, "invalid_json", nil},
		{"wrong body type", `[]`, http.StatusBadRequest, "invalid_json", nil},
		{"wrong field type", `{"amount":"1000"}`, http.StatusUnprocessableEntity, "validation_failed", []string{"amount"}},
		{"decimal amount", `{"amount":10.5}`, http.StatusUnprocessableEntity, "validation_failed", []string{"amount"}},
		{"all fields invalid", `{"currency":"JPY"}`, http.StatusUnprocessableEntity, "validation_failed", []string{"merchant_id", "customer_id", "amount", "currency"}},
		{"device id too long", strings.Replace(validBodyWithDevice, "phone-1", strings.Repeat("a", maxDeviceIDLen+1), 1), http.StatusUnprocessableEntity, "validation_failed", []string{"device_id"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(newTestServer(newFakeStore()), http.MethodPost, "/v1/payments", tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			var got errorResponse
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Error != tt.wantError {
				t.Errorf("error = %q, want %q", got.Error, tt.wantError)
			}
			if len(got.Fields) != len(tt.wantFields) {
				t.Fatalf("fields = %+v, want %v", got.Fields, tt.wantFields)
			}
			for i, f := range tt.wantFields {
				if got.Fields[i].Field != f {
					t.Errorf("fields[%d] = %q, want %q", i, got.Fields[i].Field, f)
				}
			}
		})
	}
}

func TestCreatePayment_StoreError(t *testing.T) {
	s := newFakeStore()
	s.createErr = errors.New("connection reset")

	rec := do(newTestServer(s), http.MethodPost, "/v1/payments", validBody)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "connection reset") {
		t.Error("internal error leaked to the client")
	}
}

func TestGetPayment(t *testing.T) {
	s := newFakeStore()
	s.payments["abc"] = Payment{ID: "abc", Status: StatusPending}
	mux := newTestServer(s)

	if rec := do(mux, http.MethodGet, "/v1/payments/abc", ""); rec.Code != http.StatusOK {
		t.Errorf("existing: status = %d, want 200", rec.Code)
	}
	if rec := do(mux, http.MethodGet, "/v1/payments/missing", ""); rec.Code != http.StatusNotFound {
		t.Errorf("missing: status = %d, want 404", rec.Code)
	}
}

func TestCreatePayment_IdempotencyKeyLength(t *testing.T) {
	tests := []struct {
		name       string
		key        string
		wantStatus int
	}{
		{"missing", "", http.StatusBadRequest},
		{"at the limit", strings.Repeat("a", maxIdempotencyKeyLen), http.StatusCreated},
		{"over the limit", strings.Repeat("a", maxIdempotencyKeyLen+1), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFakeStore()
			rec := doWithKey(newTestServer(s), http.MethodPost, "/v1/payments", validBody, tt.key)

			if tt.wantStatus == http.StatusBadRequest {
				assertError(t, rec, http.StatusBadRequest, "invalid_idempotency_key")
				if len(s.payments) != 0 {
					t.Error("payment must not be stored")
				}
				return
			}
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCreatePayment_Replay(t *testing.T) {
	tests := []struct {
		name      string
		retryBody string
	}{
		{"same body", validBody},
		{"same content, different formatting", `{ "currency": "BRL", "amount": 1000, "customer_id": "c1", "merchant_id": "m1" }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFakeStore()
			mux := newTestServer(s)

			first := do(mux, http.MethodPost, "/v1/payments", validBody)
			retry := do(mux, http.MethodPost, "/v1/payments", tt.retryBody)

			if first.Code != http.StatusCreated || retry.Code != http.StatusCreated {
				t.Fatalf("status = %d and %d, want 201", first.Code, retry.Code)
			}
			if first.Body.String() != retry.Body.String() {
				t.Errorf("retry = %s, want %s", retry.Body, first.Body)
			}
			if retry.Header().Get("Idempotent-Replayed") != "true" {
				t.Error("missing Idempotent-Replayed header")
			}
			if len(s.payments) != 1 {
				t.Errorf("stored %d payments, want 1", len(s.payments))
			}
		})
	}
}

func TestCreatePayment_DifferentKeysCreateDifferentPayments(t *testing.T) {
	s := newFakeStore()
	mux := newTestServer(s)

	for _, key := range []string{"key-1", "key-2"} {
		rec := doWithKey(mux, http.MethodPost, "/v1/payments", validBody, key)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: status = %d, want 201", key, rec.Code)
		}
	}
	if len(s.payments) != 2 {
		t.Errorf("stored %d payments, want 2", len(s.payments))
	}
}

func TestCreatePayment_KeyReusedWithDifferentBody(t *testing.T) {
	s := newFakeStore()
	mux := newTestServer(s)

	if rec := do(mux, http.MethodPost, "/v1/payments", validBody); rec.Code != http.StatusCreated {
		t.Fatalf("first: status = %d, want 201", rec.Code)
	}

	otherBody := strings.Replace(validBody, "1000", "9999", 1)
	rec := do(mux, http.MethodPost, "/v1/payments", otherBody)

	assertError(t, rec, http.StatusConflict, "idempotency_key_reused")
	if len(s.payments) != 1 {
		t.Errorf("stored %d payments, want 1", len(s.payments))
	}
}

func TestCreatePayment_InvalidRequestDoesNotConsumeKey(t *testing.T) {
	mux := newTestServer(newFakeStore())

	invalidBody := strings.Replace(validBody, "1000", "0", 1)
	assertError(t, do(mux, http.MethodPost, "/v1/payments", invalidBody), http.StatusUnprocessableEntity, "validation_failed")

	if rec := do(mux, http.MethodPost, "/v1/payments", validBody); rec.Code != http.StatusCreated {
		t.Errorf("corrected request: status = %d, want 201", rec.Code)
	}
}

func TestCreatePayment_DeviceID(t *testing.T) {
	s := newFakeStore()
	rec := do(newTestServer(s), http.MethodPost, "/v1/payments", validBodyWithDevice)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body)
	}

	var got Payment
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.DeviceID != "phone-1" {
		t.Errorf("response device id = %q, want phone-1", got.DeviceID)
	}
	if stored := s.payments[got.ID].DeviceID; stored != "phone-1" {
		t.Errorf("stored device id = %q, want phone-1", stored)
	}
}

func TestCreatePayment_KeyReusedWithDifferentDevice(t *testing.T) {
	mux := newTestServer(newFakeStore())

	if rec := do(mux, http.MethodPost, "/v1/payments", validBodyWithDevice); rec.Code != http.StatusCreated {
		t.Fatalf("first: status = %d, want 201", rec.Code)
	}

	otherDevice := strings.Replace(validBodyWithDevice, "phone-1", "phone-2", 1)
	assertError(t, do(mux, http.MethodPost, "/v1/payments", otherDevice), http.StatusConflict, "idempotency_key_reused")
}

// The hash was computed before device_id existed. If it changes, retries of
// payments created by an older version are rejected with a 409.
func TestHashRequest_StableWithoutDevice(t *testing.T) {
	const want = "66c05d34d9b6d4ccb6a65dd5cfff8dab249cbe72a6c9318ec736d9d0c7238cbd"

	got, err := hashRequest(createPaymentRequest{MerchantID: "m1", CustomerID: "c1", Amount: 1000, Currency: "BRL"})
	if err != nil {
		t.Fatalf("hashRequest: %v", err)
	}
	if got != want {
		t.Errorf("hash = %s, want %s", got, want)
	}
}
