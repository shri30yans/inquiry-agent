package contacts

import (
	"crypto/sha256"
	"encoding/csv"
	"io"
	"strings"
)

func parseContactCSV(body []byte) ([]Input, []ImportRowError, [32]byte, error) {
	hash := sha256.Sum256(body)
	r := csv.NewReader(strings.NewReader(string(body)))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, nil, hash, invalid("CSV header is required")
	}
	columns := map[string]int{}
	for i, name := range header {
		columns[strings.TrimSpace(strings.ToLower(name))] = i
	}
	for _, name := range []string{"display_name", "company", "email", "phone", "notes"} {
		if _, ok := columns[name]; !ok {
			return nil, nil, hash, invalid("CSV must include display_name, company, email, phone, and notes columns")
		}
	}
	var inputs []Input
	var rowErrors []ImportRowError
	for row := 2; ; row++ {
		record, readErr := r.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			rowErrors = append(rowErrors, ImportRowError{Row: row, Error: "malformed CSV row"})
			if readErr == io.ErrUnexpectedEOF {
				break
			}
			continue
		}
		value := func(key string) string {
			i := columns[key]
			if i >= len(record) {
				return ""
			}
			return record[i]
		}
		input := Input{DisplayName: value("display_name"), Company: value("company"), Email: value("email"), Phone: value("phone"), Notes: value("notes")}
		if err := Normalize(&input, true); err != nil {
			rowErrors = append(rowErrors, ImportRowError{Row: row, Error: err.Error()})
			continue
		}
		input.csvRow = row
		inputs = append(inputs, input)
	}
	return inputs, rowErrors, hash, nil
}
