// Package digits converts between Persian, Arabic-Indic and Latin digits.
package digits

import "strings"

var toLatin = strings.NewReplacer(
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4",
	"۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4",
	"٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
)

var toPersian = strings.NewReplacer(
	"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
	"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
)

// ToLatin maps Persian and Arabic-Indic digits to ASCII digits.
func ToLatin(s string) string { return toLatin.Replace(s) }

// ToPersian maps ASCII digits to Persian digits.
func ToPersian(s string) string { return toPersian.Replace(s) }
