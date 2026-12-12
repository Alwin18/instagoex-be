package validator

import (
	"reflect"
	"regexp"
	"strings"

	"insta-go/internal/shared/constants"
	apperr "insta-go/internal/shared/errors"

	"github.com/go-playground/validator/v10"
)

var usernameRegex = regexp.MustCompile(`^[a-z0-9._]{3,30}$`)

// Validator wraps go-playground/validator with project-specific rules and Indonesian field messages.
type Validator struct {
	v *validator.Validate
}

// New initializes a Validator with JSON tag naming and custom username validation.
func New() (*Validator, error) {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return fld.Name
		}
		return name
	})

	if err := v.RegisterValidation("username", validateUsername); err != nil {
		return nil, err
	}
	return &Validator{v: v}, nil
}

func validateUsername(fl validator.FieldLevel) bool {
	u := strings.ToLower(strings.TrimSpace(fl.Field().String()))
	if !usernameRegex.MatchString(u) {
		return false
	}
	return !constants.IsReservedUsername(u)
}

// Struct validates a DTO and converts errors into *apperr.AppError.
func (val *Validator) Struct(s any) error {
	err := val.v.Struct(s)
	if err == nil {
		return nil
	}

	verrs, ok := err.(validator.ValidationErrors)
	if !ok {
		return apperr.Validation("Data tidak valid", nil)
	}

	fields := make(map[string][]string, len(verrs))
	for _, fe := range verrs {
		field := fe.Field()
		fields[field] = append(fields[field], messageForTag(fe))
	}
	return apperr.Validation("Validasi gagal, periksa kembali input Anda", fields)
}

func messageForTag(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "Wajib diisi"
	case "email":
		return "Format email tidak valid"
	case "min":
		return "Minimal " + fe.Param() + " karakter"
	case "max":
		return "Maksimal " + fe.Param() + " karakter"
	case "username":
		return "Username 3–30 karakter (huruf kecil, angka, titik, atau garis bawah) dan tidak boleh kata terlarang"
	default:
		return "Nilai tidak valid"
	}
}
