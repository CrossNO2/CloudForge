package sync

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

// MaxUploadSizeBytes limits uploaded CSV/XLSX spreadsheets to 10 MiB.
const MaxUploadSizeBytes = 10 << 20

var (
	// ErrInvalidSpreadsheet indicates malformed, empty, or unsupported spreadsheet files.
	ErrInvalidSpreadsheet = errors.New("invalid spreadsheet")
	// ErrFileTooLarge indicates an uploaded spreadsheet exceeded MaxUploadSizeBytes.
	ErrFileTooLarge = errors.New("spreadsheet exceeds maximum upload size")
)

// ParsedRow represents a single non-empty data row extracted from a spreadsheet.
type ParsedRow struct {
	RowNumber int               `json:"row_number"`
	Values    map[string]string `json:"values"`
}

// ParsedFile contains normalized header names, rows, and SHA-256 digest for an uploaded file.
type ParsedFile struct {
	FileName       string
	SourceType     string
	ChecksumSHA256 string
	Headers        []string
	Rows           []ParsedRow
}

// ParseSpreadsheet reads a CSV or XLSX stream up to MaxUploadSizeBytes and returns structured rows.
func ParseSpreadsheet(fileName string, r io.Reader) (*ParsedFile, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: empty reader", ErrInvalidSpreadsheet)
	}

	limited := io.LimitReader(r, MaxUploadSizeBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read spreadsheet: %w", err)
	}
	if int64(len(data)) > MaxUploadSizeBytes {
		return nil, ErrFileTooLarge
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: file is empty", ErrInvalidSpreadsheet)
	}

	sum := sha256.Sum256(data)
	checksum := hex.EncodeToString(sum[:])

	cleanName := filepath.Base(strings.TrimSpace(fileName))
	if cleanName == "" || cleanName == "." {
		cleanName = "upload"
	}

	ext := strings.ToLower(filepath.Ext(cleanName))
	switch ext {
	case ".csv":
		return parseCSV(cleanName, checksum, data)
	case ".xlsx":
		return parseXLSX(cleanName, checksum, data)
	default:
		return nil, fmt.Errorf("%w: unsupported file extension %q (expected .csv or .xlsx)", ErrInvalidSpreadsheet, ext)
	}
}

func parseCSV(fileName, checksum string, data []byte) (*ParsedFile, error) {
	// Strip UTF-8 BOM if exported from Excel on Windows.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	rawRows, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: parse csv: %v", ErrInvalidSpreadsheet, err)
	}
	return buildParsedFile(fileName, "CSV", checksum, rawRows)
}

func parseXLSX(fileName, checksum string, data []byte) (*ParsedFile, error) {
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: open xlsx: %v", ErrInvalidSpreadsheet, err)
	}
	defer func() {
		_ = book.Close()
	}()

	sheets := book.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("%w: workbook contains no sheets", ErrInvalidSpreadsheet)
	}

	rawRows, err := book.GetRows(sheets[0])
	if err != nil {
		return nil, fmt.Errorf("%w: read xlsx sheet: %v", ErrInvalidSpreadsheet, err)
	}
	return buildParsedFile(fileName, "EXCEL", checksum, rawRows)
}

func buildParsedFile(fileName, sourceType, checksum string, rawRows [][]string) (*ParsedFile, error) {
	if len(rawRows) == 0 {
		return nil, fmt.Errorf("%w: missing header row", ErrInvalidSpreadsheet)
	}

	headerRow := rawRows[0]
	seenHeaders := make(map[string]struct{}, len(headerRow))
	headers := make([]string, 0, len(headerRow))
	headerIdx := make([]int, 0, len(headerRow))

	for i, cell := range headerRow {
		trimmed := strings.TrimSpace(cell)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seenHeaders[key]; dup {
			return nil, fmt.Errorf("%w: duplicate header column %q", ErrInvalidSpreadsheet, trimmed)
		}
		seenHeaders[key] = struct{}{}
		headers = append(headers, trimmed)
		headerIdx = append(headerIdx, i)
	}

	if len(headers) == 0 {
		return nil, fmt.Errorf("%w: header row contains no non-empty columns", ErrInvalidSpreadsheet)
	}

	rows := make([]ParsedRow, 0, max(0, len(rawRows)-1))
	for i := 1; i < len(rawRows); i++ {
		raw := rawRows[i]
		values := make(map[string]string, len(headers))
		nonEmpty := false
		for pos, colIdx := range headerIdx {
			var val string
			if colIdx < len(raw) {
				val = strings.TrimSpace(raw[colIdx])
			}
			if val != "" {
				nonEmpty = true
			}
			values[headers[pos]] = val
		}
		if !nonEmpty {
			continue
		}
		rows = append(rows, ParsedRow{
			RowNumber: i + 1,
			Values:    values,
		})
	}

	return &ParsedFile{
		FileName:       fileName,
		SourceType:     sourceType,
		ChecksumSHA256: checksum,
		Headers:        headers,
		Rows:           rows,
	}, nil
}
