package main

import (
	"archive/tar"
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testTar(t *testing.T, names ...string) []byte {
	t.Helper()
	var data bytes.Buffer
	w := tar.NewWriter(&data)
	const csv = "id,name,category,price,create_date\n7,\"Desk, Lamp\",Home,34.99,2024-01-30\n"
	for _, name := range names {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(csv))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, csv); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestTarImportAndZipExport(t *testing.T) {
	archive := testTar(t, "readme.txt", "folder/test_data.CSV")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "prices.tar")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(archive); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		contentType string
		data        []byte
	}{
		{"application/x-tar", archive},
		{form.FormDataContentType(), body.Bytes()},
	} {
		t.Run(test.contentType, func(t *testing.T) {
			handler := newRouter(&fakeStore{}, nil)
			req := httptest.NewRequest(http.MethodPost, "/api/v0/prices?type=tar", bytes.NewReader(test.data))
			req.Header.Set("Content-Type", test.contentType)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusOK {
				t.Fatalf("POST %d: %s", res.Code, res.Body)
			}
			res = httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v0/prices", nil))
			items, err := parseZipProducts(res.Body.Bytes())
			want := product{ID: 7, Name: "Desk, Lamp", Category: "Home", Price: "34.99", CreateDate: "2024-01-30"}
			if res.Code != http.StatusOK || err != nil || len(items) != 1 || items[0] != want {
				t.Fatalf("GET %d: %+v, %v", res.Code, items, err)
			}
		})
	}
}

func TestArchiveSelection(t *testing.T) {
	zipData := testZip(t, "folder/data.csv")
	tarData := testTar(t, "data.csv")
	for _, test := range []struct {
		name, query   string
		body          []byte
		status, count int
	}{
		{"default ZIP", "", zipData, 200, 2},
		{"explicit ZIP", "?type=zip", zipData, 200, 2},
		{"TAR needs type", "", tarData, 400, 0},
		{"wrong type", "?type=tar", zipData, 400, 0},
		{"unknown type", "?type=rar", zipData, 400, 0},
		{"ambiguous type", "?type=zip&type=tar", zipData, 400, 0},
		{"missing CSV", "?type=tar", testTar(t, "other.txt"), 400, 0},
		{"two CSVs", "?type=tar", testTar(t, "a.csv", "b.csv"), 400, 0},
		{"truncated TAR", "?type=tar", tarData[:530], 400, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			storage := &fakeStore{}
			req := httptest.NewRequest(http.MethodPost, "/api/v0/prices"+test.query, bytes.NewReader(test.body))
			res := httptest.NewRecorder()
			newRouter(storage, nil).ServeHTTP(res, req)
			if res.Code != test.status || len(storage.items) != test.count {
				t.Fatalf("HTTP %d, saved %d rows", res.Code, len(storage.items))
			}
		})
	}
}
