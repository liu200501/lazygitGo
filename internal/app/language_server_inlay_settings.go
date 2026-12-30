package app

import "strings"

// goInlayHints turns on the hints gopls leaves off by default. The settings
// switch for inlay hints in the editor still hides them all.
func goInlayHints() map[string]any {
	return map[string]any{
		"parameterNames":         true,
		"assignVariableTypes":    true,
		"rangeVariableTypes":     true,
		"compositeLiteralFields": true,
		"constantValues":         true,
		"functionTypeParameters": true,
	}
}

func typeScriptInlayHints() map[string]any {
	enabled := map[string]any{"enabled": true}
	return map[string]any{
		"parameterNames":           map[string]any{"enabled": "all", "suppressWhenArgumentMatchesName": true},
		"parameterTypes":           enabled,
		"variableTypes":            map[string]any{"enabled": true, "suppressWhenTypeMatchesName": true},
		"propertyDeclarationTypes": enabled,
		"functionLikeReturnTypes":  enabled,
		"enumMemberValues":         enabled,
	}
}

// languageServerConfiguration is what a server is told when it asks for its
// configuration: inlay hints on for each language whose server has them off
// or unset until asked.
func languageServerConfiguration(id string) map[string]any {
	switch id {
	case "go":
		return map[string]any{"gopls": map[string]any{"hints": goInlayHints()}}
	case "typescript", "vue":
		hints := map[string]any{"inlayHints": typeScriptInlayHints()}
		return map[string]any{"typescript": hints, "javascript": hints}
	case "prisma":
		// Prisma reads its settings without a look whether there are any.
		return map[string]any{"prisma": map[string]any{}}
	case "eslint":
		return eslintLanguageServerSettings()
	case "lua":
		return map[string]any{"Lua": map[string]any{"hint": map[string]any{
			"enable": true, "setType": true, "paramName": "All", "paramType": true, "arrayIndex": "Disable", "await": true,
		}}}
	case "basedpyright":
		analysis := map[string]any{"inlayHints": map[string]any{
			"variableTypes": true, "callArgumentNames": true, "functionReturnTypes": true, "genericTypes": false,
		}}
		return map[string]any{"basedpyright": map[string]any{"analysis": analysis}, "python": map[string]any{"analysis": analysis}}
	}
	return nil
}

// languageServerSettingsSection finds a dotted section such as
// "python.analysis" in settings, or nil when there is none.
func languageServerSettingsSection(settings map[string]any, section string) any {
	if len(settings) == 0 {
		return nil
	}
	if section == "" {
		return settings
	}
	var current any = settings
	for _, part := range strings.Split(section, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		if current, ok = object[part]; !ok {
			return nil
		}
	}
	return current
}

// eslintLanguageServerSettings are the settings of the ESLint server, which has
// no defaults of its own and checks nothing without them: they are those of its
// VS Code extension, but for formatting and fixing on save, which are ours.
func eslintLanguageServerSettings() map[string]any {
	return map[string]any{
		"validate": "on", "run": "onType", "quiet": false, "format": false, "onIgnoredFiles": "off",
		"rulesCustomizations": []any{}, "nodePath": nil, "experimental": map[string]any{},
		"problems": map[string]any{"shortenToSingleLine": false},
		// A project of several packages has a config beside each.
		"workingDirectory": map[string]any{"mode": "location"},
		"codeAction": map[string]any{
			"disableRuleComment": map[string]any{"enable": true, "location": "separateLine"},
			"showDocumentation":  map[string]any{"enable": true},
		},
		"codeActionOnSave": map[string]any{"enable": false, "mode": "all"},
	}
}
