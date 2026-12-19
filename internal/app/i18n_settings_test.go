package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"slices"
	"testing"
)

// English is the default, and an unknown or missing stored language falls
// back to it rather than leaving the interface untranslated.
func TestLanguageDefaultsToEnglish(t *testing.T) {
	want := []i18n.Choice{
		{Code: "en", Name: "English"},
		{Code: "zh-Hans", Name: "简体中文"},
		{Code: "zh-Hant", Name: "繁體中文"},
		{Code: "ja", Name: "日本語"},
		{Code: "ko", Name: "한국어"},
		{Code: "es", Name: "Español"},
		{Code: "fr", Name: "Français"},
	}
	if !slices.Equal(i18n.Choices, want) {
		t.Fatalf("language choices = %#v, want %#v", i18n.Choices, want)
	}
	if got := defaultSettings().Language; got != "en" {
		t.Fatalf("the default language is %q, want en", got)
	}
	for _, code := range []string{"", "not a language", "zh", "en-US"} {
		if got := i18n.Normalize(code); got != "en" {
			t.Fatalf("i18n.Normalize(%q) = %q, want en", code, got)
		}
	}
	for _, choice := range want {
		if got := i18n.Normalize(choice.Code); got != choice.Code {
			t.Errorf("i18n.Normalize(%q) = %q", choice.Code, got)
		}
		if got := i18n.Name(choice.Code); got != choice.Name {
			t.Errorf("i18n.Name(%q) = %q, want %q", choice.Code, got, choice.Name)
		}
	}
	if got := i18n.Name("unknown"); got != "English" {
		t.Fatalf("an unknown language has menu label %q, want English", got)
	}
}

func sortedFormatDirectives(text string) []string {
	directives := formatDirective.FindAllString(text, -1)
	for i, directive := range directives {
		// An argument index changes the order, not the kind of value required.
		directives[i] = argumentIndex.ReplaceAllString(directive, "")
	}
	slices.Sort(directives)
	return directives
}

// Every catalog covers the same English keys as the established Simplified
// Chinese catalog. Format arguments can be reordered, but none can disappear.
func TestTranslationCatalogsAreComplete(t *testing.T) {
	if len(i18n.Translations) != len(i18n.Choices)-1 {
		t.Fatalf("there are %d catalogs for %d languages", len(i18n.Translations), len(i18n.Choices))
	}
	for _, choice := range i18n.Choices[1:] {
		catalog := i18n.Translations[choice.Code]
		if len(catalog) != len(i18n.ZhHans) {
			t.Errorf("%s has %d entries, want %d", choice.Code, len(catalog), len(i18n.ZhHans))
		}
		for english, translation := range catalog {
			if _, ok := i18n.ZhHans[english]; !ok {
				t.Errorf("%s has obsolete key %q", choice.Code, english)
			}
			if translation == "" {
				t.Errorf("%s translates %q to an empty string", choice.Code, english)
			}
			if got, want := sortedFormatDirectives(translation), sortedFormatDirectives(english); !slices.Equal(got, want) {
				t.Errorf("%s format directives for %q = %q, want %q", choice.Code, english, got, want)
			}
		}
		for english := range i18n.ZhHans {
			if _, ok := catalog[english]; !ok {
				t.Errorf("%s is missing %q", choice.Code, english)
			}
		}
		for _, english := range []string{"Settings", "Workspace", "Changes", "History", "Search"} {
			if catalog[english] == "" || catalog[english] == english {
				t.Errorf("%s does not translate %q: %q", choice.Code, english, catalog[english])
			}
		}
	}
}

func TestDetachedCommitCheckoutLabelIsTranslated(t *testing.T) {
	t.Cleanup(func() { currentLanguage = i18n.DefaultLanguage })
	const english = "Checkout to this commit (detached)"
	for _, choice := range i18n.Choices {
		if choice.Code == i18n.DefaultLanguage {
			continue
		}
		t.Run(choice.Code, func(t *testing.T) {
			currentLanguage = choice.Code
			if got, want := tr(english), i18n.Translations[choice.Code][english]; got == english || got != want {
				t.Fatalf("detached checkout label = %q, want translation %q", got, want)
			}
		})
	}
}

// A stored choice in any supported language is applied when settings load.
func TestStoredLanguageAppliesOnLoad(t *testing.T) {
	for _, choice := range i18n.Choices {
		t.Run(choice.Code, func(t *testing.T) {
			t.Cleanup(func() { currentLanguage = i18n.DefaultLanguage })
			dir := t.TempDir()
			if err := saveAppSettings(dir, appSettings{
				Theme:    "System",
				Language: choice.Code,
			}); err != nil {
				t.Fatal(err)
			}
			a := newApp(fakeOpener{})
			a.pathUserData = dir
			a.loadSettings()
			if got := a.settings.Language; got != choice.Code {
				t.Fatalf("the loaded language is %q, want %q", got, choice.Code)
			}
			if got := currentLanguage; got != choice.Code {
				t.Fatalf("the frame language is %q, want %q", got, choice.Code)
			}
		})
	}
}
