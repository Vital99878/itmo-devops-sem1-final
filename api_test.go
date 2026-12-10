package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeStore struct {
	items []product
}

func (s *fakeStore) importProducts(_ context.Context, items []product) (importStats, error) {
	s.items = append(s.items, items...)
	return importStats{
		TotalItems: len(items), TotalCategories: 2, TotalPrice: json.Number("929.98"),
	}, nil
}
func (s *fakeStore) listProducts(_ context.Context) ([]product, error) { return s.items, nil }

func testZip(t *testing.T, name string) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	file, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(file, "id,name,category,price,create_date\n1,iPhone 13,Electronics,799.99,2024-01-01\n2,Python Book,Books,129.99,2024-01-02\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestParseZip(t *testing.T) {
	products, err := parseZipProducts(testZip(t, "test_data.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 || products[0].Name != "iPhone 13" || products[0].Price != "799.99" {
		t.Fatalf("unexpected data: %+v", products)
	}
}

func TestPostAndGet(t *testing.T) {
	storage := &fakeStore{}
	handler := newRouter(storage, nil)

	var body bytes.Buffer
	multipartWriter := multipart.NewWriter(&body)
	file, err := multipartWriter.CreateFormFile("file", "upload.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write(testZip(t, "test_data.csv"))
	if err := multipartWriter.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v0/prices", &body)
	request.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST failed: %d %s", response.Code, response.Body.String())
	}
	var stats importStats
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.TotalItems != 2 || stats.TotalCategories != 2 || string(stats.TotalPrice) != "929.98" {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	getRequest := httptest.NewRequest(http.MethodGet, "/api/v0/prices", nil)
	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, getRequest)
	if getResponse.Code != http.StatusOK || getResponse.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("GET failed: %d %s", getResponse.Code, getResponse.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(getResponse.Body.Bytes()), int64(getResponse.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != 1 || archive.File[0].Name != "data.csv" {
		t.Fatalf("unexpected ZIP entries: %+v", archive.File)
	}
	csvFile, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer csvFile.Close()
	records, err := csv.NewReader(csvFile).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 || records[1][1] != "iPhone 13" {
		t.Fatalf("unexpected exported CSV: %+v", records)
	}
}

func TestRawUpload(t *testing.T) {
	storage := &fakeStore{}
	handler := newRouter(storage, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v0/prices", bytes.NewReader(testZip(t, "data.csv")))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || len(storage.items) != 2 {
		t.Fatalf("raw upload failed: status=%d, items=%d", response.Code, len(storage.items))
	}
}

func TestRejectInvalidZip(t *testing.T) {
	handler := newRouter(&fakeStore{}, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v0/prices", bytes.NewBufferString("not a ZIP"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.Code)
	}
}
