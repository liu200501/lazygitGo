package i18n

// Explanations the branch and tag forms give for a name Git would refuse.
func refNameTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"The name cannot be @.":                                            "名称不能是 @。",
			"The name cannot start with a dash.":                               "名称不能以短横线开头。",
			"The name cannot start or end with a slash, or hold two in a row.": "名称不能以斜杠开头或结尾，也不能连续出现两个斜杠。",
			"The name cannot end with a dot or .lock.":                         "名称不能以点或 .lock 结尾。",
			"The name cannot contain .. or @{.":                                "名称不能包含 .. 或 @{。",
			"No part of the name can start with a dot.":                        "名称的各段不能以点开头。",
			"The name cannot contain spaces or any of ~ ^ : ? * [ \\.":         "名称不能包含空格或 ~ ^ : ? * [ \\ 中的任何字符。",
		},
		"zh-Hant": {
			"The name cannot be @.":                                            "名稱不能是 @。",
			"The name cannot start with a dash.":                               "名稱不能以短橫線開頭。",
			"The name cannot start or end with a slash, or hold two in a row.": "名稱不能以斜線開頭或結尾，也不能連續出現兩個斜線。",
			"The name cannot end with a dot or .lock.":                         "名稱不能以點或 .lock 結尾。",
			"The name cannot contain .. or @{.":                                "名稱不能包含 .. 或 @{。",
			"No part of the name can start with a dot.":                        "名稱的各段不能以點開頭。",
			"The name cannot contain spaces or any of ~ ^ : ? * [ \\.":         "名稱不能包含空格或 ~ ^ : ? * [ \\ 中的任何字元。",
		},
		"ja": {
			"The name cannot be @.":                                            "名前を @ にすることはできません。",
			"The name cannot start with a dash.":                               "名前はダッシュで始められません。",
			"The name cannot start or end with a slash, or hold two in a row.": "名前はスラッシュで始めたり終えたりできず、連続させることもできません。",
			"The name cannot end with a dot or .lock.":                         "名前はドットまたは .lock で終えられません。",
			"The name cannot contain .. or @{.":                                "名前に .. や @{ を含めることはできません。",
			"No part of the name can start with a dot.":                        "名前の各部分はドットで始められません。",
			"The name cannot contain spaces or any of ~ ^ : ? * [ \\.":         "名前にスペースや ~ ^ : ? * [ \\ は使えません。",
		},
		"es": {
			"The name cannot be @.":                                            "El nombre no puede ser @.",
			"The name cannot start with a dash.":                               "El nombre no puede empezar con un guion.",
			"The name cannot start or end with a slash, or hold two in a row.": "El nombre no puede empezar ni terminar con una barra, ni tener dos seguidas.",
			"The name cannot end with a dot or .lock.":                         "El nombre no puede terminar en punto ni en .lock.",
			"The name cannot contain .. or @{.":                                "El nombre no puede contener .. ni @{.",
			"No part of the name can start with a dot.":                        "Ninguna parte del nombre puede empezar con un punto.",
			"The name cannot contain spaces or any of ~ ^ : ? * [ \\.":         "El nombre no puede contener espacios ni ~ ^ : ? * [ \\.",
		},
		"fr": {
			"The name cannot be @.":                                            "Le nom ne peut pas être @.",
			"The name cannot start with a dash.":                               "Le nom ne peut pas commencer par un tiret.",
			"The name cannot start or end with a slash, or hold two in a row.": "Le nom ne peut pas commencer ni finir par une barre oblique, ni en contenir deux d’affilée.",
			"The name cannot end with a dot or .lock.":                         "Le nom ne peut pas finir par un point ou .lock.",
			"The name cannot contain .. or @{.":                                "Le nom ne peut pas contenir .. ni @{.",
			"No part of the name can start with a dot.":                        "Aucune partie du nom ne peut commencer par un point.",
			"The name cannot contain spaces or any of ~ ^ : ? * [ \\.":         "Le nom ne peut pas contenir d’espace ni ~ ^ : ? * [ \\.",
		},
	}
}

func addRefNameWords(all catalogSet) {
	for language, additions := range refNameTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addRefNameWords) }
