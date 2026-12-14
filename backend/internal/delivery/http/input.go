package http

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/url"
	"strconv"
	"unicode/utf8"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

func invalidInput(message string) error {
	return &domain.Error{Kind: domain.InvalidInput, Code: "INVALID_INPUT", Message: message}
}

func DecodeJSON(c *gin.Context, target any) error {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return invalidInput("Content-Type must be application/json.")
	}
	decoder := json.NewDecoder(c.Request.Body)
	var body json.RawMessage
	if err := decoder.Decode(&body); err != nil || len(body) == 0 || body[0] != '{' {
		return invalidInput("Body must be a JSON object.")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return invalidInput("Body must contain one JSON object.")
	}
	if !utf8.Valid(body) || checkJSONKeys(json.NewDecoder(bytes.NewReader(body))) != nil {
		return invalidInput("JSON must use valid UTF-8 and contain no duplicate object keys.")
	}
	decoder = json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return invalidInput("Invalid JSON body or unknown fields.")
	}
	return nil
}

func checkJSONKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, structured := token.(json.Delim)
	if !structured {
		return nil
	}
	if delimiter == '{' {
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return invalidInput("Duplicate JSON key.")
			}
			seen[name] = true
			if err := checkJSONKeys(decoder); err != nil {
				return err
			}
		}
	} else {
		for decoder.More() {
			if err := checkJSONKeys(decoder); err != nil {
				return err
			}
		}
	}
	_, err = decoder.Token()
	return err
}

func ParseID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 || id > domain.MaxID {
		return 0, invalidInput("ID must be a positive safe integer.")
	}
	return id, nil
}

type Pagination struct{ Limit, Offset int }

func ParsePagination(query url.Values) (Pagination, error) {
	page := Pagination{Limit: 20}
	for _, field := range []struct {
		name   string
		target *int
	}{{"limit", &page.Limit}, {"offset", &page.Offset}} {
		if values, supplied := query[field.name]; supplied {
			if len(values) != 1 {
				return Pagination{}, invalidInput("Pagination parameters must be single integers.")
			}
			n, err := strconv.Atoi(values[0])
			if err != nil {
				return Pagination{}, invalidInput("Pagination parameters must be integers.")
			}
			*field.target = n
		}
	}
	if page.Limit < 1 || page.Limit > 100 || page.Offset < 0 {
		return Pagination{}, invalidInput("limit must be 1..100 and offset must be nonnegative.")
	}
	return page, nil
}
