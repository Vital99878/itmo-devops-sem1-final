package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// A small ZIP can expand to a much larger CSV.
const maxCSVBytes = 64 << 20

var csvHeader = []string{"id", "name", "category", "price", "create_date"}

func parseZipProducts(data []byte) ([]product, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open ZIP: %w", err)
	}

	var csvFile *zip.File
	for _, file := range reader.File {
		if !file.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(file.Name), ".csv") {
			continue
		}
		if csvFile != nil {
			return nil, fmt.Errorf("ZIP contains multiple CSV files")
		}
		csvFile = file
	}
	if csvFile == nil {
		return nil, fmt.Errorf("ZIP does not contain a CSV file")
	}
	if csvFile.UncompressedSize64 > maxCSVBytes {
		return nil, fmt.Errorf("CSV too large")
	}

	input, err := csvFile.Open()
	if err != nil {
		return nil, fmt.Errorf("open CSV: %w", err)
	}
	defer input.Close()
	return parseCSVProducts(input)
}

func parseTarProducts(data []byte) ([]product, error) {
	reader := tar.NewReader(bytes.NewReader(data))
	var products []product
	for {
		entry, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read TAR: %w", err)
		}
		if entry.Typeflag != tar.TypeReg || !strings.EqualFold(filepath.Ext(entry.Name), ".csv") {
			continue
		}
		if products != nil {
			return nil, fmt.Errorf("TAR contains multiple CSV files")
		}
		if entry.Size > maxCSVBytes {
			return nil, fmt.Errorf("CSV too large")
		}
		// Read the current member before Next advances to the following header.
		products, err = parseCSVProducts(reader)
		if err != nil {
			return nil, err
		}
	}
	if products == nil {
		return nil, fmt.Errorf("TAR does not contain a CSV file")
	}
	return products, nil
}

func parseCSVProducts(input io.Reader) ([]product, error) {
	limited := &io.LimitedReader{R: input, N: maxCSVBytes + 1}
	readerCSV := csv.NewReader(limited)
	readerCSV.FieldsPerRecord = -1
	header, err := readerCSV.Read()
	if err != nil {
		return nil, fmt.Errorf("read CSV header: %w", err)
	}

	indices := make(map[string]int, len(header))
	for index, name := range header {
		indices[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))] = index
	}
	for _, field := range csvHeader {
		if _, ok := indices[field]; !ok {
			return nil, fmt.Errorf("CSV header is missing %q", field)
		}
	}

	products := make([]product, 0)
	for line := 2; ; line++ {
		values, err := readerCSV.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read CSV row %d: %w", line, err)
		}
		field := func(name string) (string, error) {
			index := indices[name]
			if index >= len(values) {
				return "", fmt.Errorf("row %d does not contain %q", line, name)
			}
			return values[index], nil
		}

		idText, err := field("id")
		if err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("row %d: invalid id: %w", line, err)
		}
		name, err := field("name")
		if err != nil {
			return nil, err
		}
		category, err := field("category")
		if err != nil {
			return nil, err
		}
		price, err := field("price")
		if err != nil {
			return nil, err
		}
		created, err := field("create_date")
		if err != nil {
			return nil, err
		}
		products = append(products, product{ID: id, Name: name, Category: category, Price: price, CreateDate: created})
	}
	if limited.N == 0 {
		return nil, fmt.Errorf("CSV too large")
	}
	return products, nil
}

func buildZipProducts(products []product) ([]byte, error) {
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	file, err := archive.Create("data.csv")
	if err != nil {
		return nil, fmt.Errorf("create CSV in ZIP: %w", err)
	}

	writer := csv.NewWriter(file)
	if err := writer.Write(csvHeader); err != nil {
		return nil, fmt.Errorf("write CSV header: %w", err)
	}
	for _, item := range products {
		record := []string{strconv.FormatInt(item.ID, 10), item.Name, item.Category, item.Price, item.CreateDate}
		if err := writer.Write(record); err != nil {
			return nil, fmt.Errorf("write CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("flush CSV: %w", err)
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("finish ZIP: %w", err)
	}
	return output.Bytes(), nil
}
