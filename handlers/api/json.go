package api

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"unicode"

	"go.laravel.com/web"
)

// JSON answers with value in the API's style: every object key in
// snake_case. The figures are the same structs the screens read, whose
// keys are camelCase for the UI, so the API renames them on the way out
// instead of keeping a second copy of every type.
func JSON(value any) *web.Response {
	body, err := Marshal(value)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(jsontext.Value(body))
}

// Marshal encodes value with snake_case keys, keeping their order.
func Marshal(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	decoder := jsontext.NewDecoder(bytes.NewReader(raw))
	var out bytes.Buffer
	encoder := jsontext.NewEncoder(&out)
	for {
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			return bytes.TrimSpace(out.Bytes()), nil
		}
		if err != nil {
			return nil, err
		}
		// Inside an object, an odd count of read tokens means a key was just read...
		if kind, length := decoder.StackIndex(decoder.StackDepth()); kind == '{' && length%2 == 1 {
			token = jsontext.String(snake(token.String()))
		}
		if err := encoder.WriteToken(token); err != nil {
			return nil, err
		}
	}
}

func snake(key string) string {
	var out strings.Builder
	for i, r := range key {
		if unicode.IsUpper(r) {
			if i > 0 {
				out.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		out.WriteRune(r)
	}

	return out.String()
}
