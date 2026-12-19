// Package i18n holds the app's translated strings: every localized
// catalog of the interface text, and the lookup that finds one. The app
// keeps the language a frame is drawn in and asks with Tr.
package i18n

import (
	"fmt"
)

// Choice is one entry of the language menu: the code the settings
// store, and the name the menu shows in that language.
type Choice struct {
	Code string
	Name string
}

// DefaultLanguage is the language the app starts in. The settings modal
// changes it, and the choice is stored with the other preferences.
const DefaultLanguage = "en"

// Choices are the languages the app supports, in menu order.
var Choices = []Choice{
	{Code: "en", Name: "English"},
	{Code: "zh-Hans", Name: "简体中文"},
	{Code: "zh-Hant", Name: "繁體中文"},
	{Code: "ja", Name: "日本語"},
	{Code: "ko", Name: "한국어"},
	{Code: "es", Name: "Español"},
	{Code: "fr", Name: "Français"},
}

// Normalize maps a stored code to a supported language, falling back to
// English so a damaged or older settings file still starts.
func Normalize(code string) string {
	for _, choice := range Choices {
		if choice.Code == code {
			return code
		}
	}
	return DefaultLanguage
}

// Name is the menu label of a stored language code.
func Name(code string) string {
	for _, choice := range Choices {
		if choice.Code == code {
			return choice.Name
		}
	}
	return Choices[0].Name
}

// Tr translates an English UI string into lang. English is the identity,
// and a string with no translation stays as written, so a missing entry
// never blanks a label. Add each new literal to every catalog in the
// same change; the source-coverage test rejects omissions. Use Trf for
// dynamic values instead of constructing translation keys at runtime.
func Tr(text, lang string) string {
	if lang == "" || lang == "en" {
		return text
	}
	if translated, ok := Translations[lang][text]; ok {
		return translated
	}
	return text
}

// Trf translates a format string before filling it, so the translated
// text can order the values its own way.
func Trf(lang, format string, args ...any) string {
	return fmt.Sprintf(Tr(format, lang), args...)
}

// Translations holds every localized catalog, keyed by language code and
// the English string the code writes. The English catalog is the code
// itself.
var Translations = map[string]map[string]string{
	"zh-Hans": ZhHans,
	"zh-Hant": zhHant,
	"ja":      japanese,
	"ko":      korean,
	"es":      spanish,
	"fr":      french,
}

var ZhHans = mergeStringMaps(zhHansPart1, zhHansPart2, zhHansPart3)

func mergeStringMaps(parts ...map[string]string) map[string]string {
	merged := make(map[string]string)
	for _, part := range parts {
		for english, translated := range part {
			merged[english] = translated
		}
	}
	return merged
}
