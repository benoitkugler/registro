package utils

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"mime/multipart"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/labstack/echo/v5"
	"github.com/lib/pq"
	"golang.org/x/text/runes"
	"golang.org/x/text/unicode/norm"
)

var (
	letterRunes  = []rune("azertyuiopqsdfghjklmwxcvbn0123456789AZERTYUIOPQSDFGHJKLMWXCVBN")
	specialRunes = []rune(" é @ ! ?&èïab ")
)

func RandString(n int, specialChars bool) string {
	b := make([]rune, n)
	props := letterRunes
	if specialChars {
		props = append(props, specialRunes...)
	}
	maxLength := len(props)
	for i := range b {
		b[i] = props[rand.Intn(maxLength)]
	}
	return string(b)
}

func RemoveAccents(b []byte) []byte {
	b = norm.NFD.Bytes(b)
	b = runes.Remove(runes.In(unicode.Mn)).Bytes(b) // accents
	b = norm.NFC.Bytes(b)
	return b
}

// RandPassword returns a [a-z0-9] password
// with n chars.
func RandPassword(n int) string { return RandString(n, false) }

// RandColor returns a random hex color (#RRGGBB)
func RandColor() string {
	color := rand.Intn(0xFFFFFF + 1)
	return fmt.Sprintf("#%06X", color)
}

// ParseInt parse [v] to an int
func ParseInt[T interface{ ~int64 | int }](v string) (T, error) {
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid ID parameter %s : %s", v, err)
	}
	return T(id), nil
}

// QueryParamInt parse the query param `name` to an int
func QueryParamInt[T interface{ ~int64 | int }](c *echo.Context, name string) (T, error) {
	return ParseInt[T](c.QueryParam(name))
}

func QueryParamBool(c *echo.Context, name string) bool {
	value := c.QueryParam(name)
	return value != ""
}

// FormValueInt calls c.FormValue(name) and parse it as int
func FormValueInt[T interface{ ~int64 | int }](c *echo.Context, name string) (T, error) {
	return ParseInt[T](c.FormValue(name))
}

// FormValueJSON calls c.FormValue(name) and parse its JSON
func FormValueJSON(c *echo.Context, name string, out any) error {
	content := c.FormValue(name)
	return json.Unmarshal([]byte(content), out)
}

// FormFiles returns the files at [name]. It is detected by gomacro.
func FormFiles(form *multipart.Form, name string) []*multipart.FileHeader {
	return form.File[name]
}

// SQLError wraps [*pq.Error] errors only
func SQLError(err error) error {
	if err == sql.ErrNoRows {
		//lint:ignore ST1005 Erreur utilisateur
		return fmt.Errorf("La requête SQL a échoué : %s", err)
	}
	if errPq, ok := err.(*pq.Error); ok {
		//lint:ignore ST1005 Erreur utilisateur
		return fmt.Errorf("La requête SQL (table %s) a échoué : %s", errPq.Table, errPq)
	}
	return err
}

// InTx démarre une transaction, execute [fn] et
// COMMIT. En cas d'erreur, la transaction est ROLLBACK,
// et l'erreur renvoyé est passée à [SQLError]
func InTx(db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return SQLError(err)
	}
	err = fn(tx)
	if err != nil {
		_ = tx.Rollback()
		return SQLError(err)
	}
	err = tx.Commit()
	if err != nil {
		return SQLError(err)
	}
	return nil
}

type QueryParam struct{ k, v string }

func QP(key, value string) QueryParam { return QueryParam{key, value} }

func QPInt[T ~uint8 | ~int | ~int64](key string, value T) QueryParam {
	return QP(key, fmt.Sprintf("%d", value))
}

// BuildUrl returns http(s)://<host>/<path>?<params>
func BuildUrl(host, path string, params ...QueryParam) string {
	pm := url.Values{}
	for _, v := range params {
		pm.Add(v.k, v.v)
	}
	u := url.URL{
		Host:     host,
		Scheme:   "https",
		Path:     path,
		RawQuery: pm.Encode(),
	}
	if strings.HasPrefix(host, "localhost") {
		u.Scheme = "http"
	}
	return u.String()
}

// AttachementHeader returns a Content-Disposition
// header, properly escaping the given [filemane].
func AttachementHeader(filename string) string {
	escapedFilename := url.QueryEscape(strings.ReplaceAll(filename, " ", "_"))
	return fmt.Sprintf(`attachment; filename=%s`, escapedFilename)
}

type Set[T comparable] map[T]struct{}

func NewSet[T comparable](values ...T) Set[T] {
	out := make(Set[T], len(values))
	for _, v := range values {
		out.Add(v)
	}
	return out
}

func (s Set[T]) Has(key T) bool { _, ok := s[key]; return ok }

func (s Set[T]) Add(key T) { s[key] = struct{}{} }

func (s Set[T]) AddAll(keys []T) {
	for _, key := range keys {
		s.Add(key)
	}
}

func (s Set[T]) Delete(key T) { delete(s, key) }

func (s Set[T]) Keys() []T { return MapKeys(s) }

func MapValues[K comparable, V any](m map[K]V) []V {
	out := make([]V, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func MapKeys[K comparable, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func MapKeysSorted[K cmp.Ordered, V any](m map[K]V) []K {
	out := MapKeys(m)
	slices.Sort(out)
	return out
}
