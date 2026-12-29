package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/wybo/backend/internal/config"
	"github.com/wybo/backend/internal/model"
	"github.com/wybo/backend/internal/service"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(1, 1, color.RGBA{R: 37, G: 99, B: 235, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func multipartUploadReq(t *testing.T, url, contact, filename string, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if contact != "" {
		_ = w.WriteField("contact", contact)
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = part.Write(payload)
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestTicketImageUploadAuthAndValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "ticket.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	uploadDir := filepath.Join(dir, "uploads")
	cfg := &config.Config{
		JWT:    config.JWTConfig{Secret: "ticket-upload-test-secret-key-123456"},
		Upload: config.UploadConfig{Dir: uploadDir, MaxSize: 5 * 1024 * 1024},
	}
	svc := service.New(db, cfg, zap.NewNop())
	h := New(svc, cfg, zap.NewNop())

	cat, err := svc.CreateCategory("Tools", 0)
	if err != nil {
		t.Fatalf("create cat: %v", err)
	}
	cost := int64(500)
	prod := &model.Product{CategoryID: cat.ID, Name: "Test Item", PriceCents: 1000, CostCents: &cost, DeliveryMode: model.DeliveryManual, Enabled: true}
	if err := svc.CreateProduct(prod); err != nil {
		t.Fatalf("create prod: %v", err)
	}
	order, err := svc.CreateOrder(service.CreateOrderReq{ProductID: prod.ID, Quantity: 1, Contact: "real@example.com", Email: "real@example.com"})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	r := gin.New()
	r.POST("/orders/:orderNo/tickets/upload", h.CustomerUploadTicketImage)
	r.POST("/admin/tickets/upload", h.AdminUploadTicketImage)

	pngBytes := makeTinyPNG(t)

	decode := func(b []byte) (int, map[string]string) {
		var out struct {
			Code int               `json:"code"`
			Data map[string]string `json:"data"`
		}
		_ = json.Unmarshal(b, &out)
		return out.Code, out.Data
	}

	// 1. Wrong contact rejected with code 403
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, multipartUploadReq(t, "/orders/"+order.OrderNo+"/tickets/upload", "wrong@example.com", "shot.png", pngBytes))
	if code, _ := decode(rec.Body.Bytes()); code != http.StatusForbidden {
		t.Fatalf("expected code 403 for wrong contact, got %d body=%s", code, rec.Body.String())
	}

	// 2. Disguised non-image rejected with code 400
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, multipartUploadReq(t, "/orders/"+order.OrderNo+"/tickets/upload", "real@example.com", "evil.png", []byte("<script>alert(1)</script>")))
	if code, _ := decode(rec2.Body.Bytes()); code != http.StatusBadRequest {
		t.Fatalf("expected code 400 for fake png, got %d body=%s", code, rec2.Body.String())
	}

	// 3. Valid customer PNG upload succeeds and writes file to uploadDir
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, multipartUploadReq(t, "/orders/"+order.OrderNo+"/tickets/upload", "real@example.com", "shot.png", pngBytes))
	code3, data3 := decode(rec3.Body.Bytes())
	if rec3.Code != http.StatusOK || code3 != 0 {
		t.Fatalf("expected code 0 for valid customer upload, got http=%d code=%d body=%s", rec3.Code, code3, rec3.Body.String())
	}
	url := data3["url"]
	if !strings.HasPrefix(url, "/uploads/ticket-") || !strings.HasSuffix(url, ".png") {
		t.Fatalf("unexpected upload url: %q", url)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, filepath.Base(url))); err != nil {
		t.Fatalf("uploaded file missing on disk: %v", err)
	}

	// 4. Valid admin upload succeeds
	rec4 := httptest.NewRecorder()
	r.ServeHTTP(rec4, multipartUploadReq(t, "/admin/tickets/upload", "", "guide.png", pngBytes))
	if code4, data4 := decode(rec4.Body.Bytes()); rec4.Code != http.StatusOK || code4 != 0 || !strings.HasPrefix(data4["url"], "/uploads/ticket-") {
		t.Fatalf("expected valid admin upload, got http=%d code=%d body=%s", rec4.Code, code4, rec4.Body.String())
	}
}
