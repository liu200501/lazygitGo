package i18n

// Descriptions of the Java, Kotlin, Swift and Dart language servers.
func jvmLanguageServerTranslations() map[string]map[string]string {
	return map[string]map[string]string{
		"zh-Hans": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Java 补全、导航、重构和诊断；需要 Java 25",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Kotlin 补全、导航和诊断；需要 Java 17",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Swift 补全、导航和诊断；随 Swift 工具链提供",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Dart 和 Flutter 补全、导航和诊断；随 Dart SDK 提供",
		},
		"zh-Hant": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Java 補全、導覽、重構和診斷；需要 Java 25",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Kotlin 補全、導覽和診斷；需要 Java 17",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Swift 補全、導覽和診斷；隨 Swift 工具鏈提供",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Dart 和 Flutter 補全、導覽和診斷；隨 Dart SDK 提供",
		},
		"ja": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Java の補完、ナビゲーション、リファクタリング、診断。Java 25 が必要です",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Kotlin の補完、ナビゲーション、診断。Java 17 が必要です",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Swift の補完、ナビゲーション、診断。Swift ツールチェーンに含まれます",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Dart と Flutter の補完、ナビゲーション、診断。Dart SDK に含まれます",
		},
		"ko": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Java 자동 완성, 탐색, 리팩터링, 진단. Java 25가 필요합니다",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Kotlin 자동 완성, 탐색, 진단. Java 17이 필요합니다",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Swift 자동 완성, 탐색, 진단. Swift 툴체인에 포함되어 있습니다",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Dart 및 Flutter 자동 완성, 탐색, 진단. Dart SDK에 포함되어 있습니다",
		},
		"es": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Autocompletado, navegación, refactorización y diagnósticos de Java; requiere Java 25",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Autocompletado, navegación y diagnósticos de Kotlin; requiere Java 17",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Autocompletado, navegación y diagnósticos de Swift; incluido en la cadena de herramientas de Swift",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Autocompletado, navegación y diagnósticos de Dart y Flutter; incluido en el SDK de Dart",
		},
		"fr": {
			"Java completion, navigation, refactoring, and diagnostics; requires Java 25":          "Complétion, navigation, refactorisation et diagnostics Java ; nécessite Java 25",
			"Kotlin completion, navigation, and diagnostics; requires Java 17":                     "Complétion, navigation et diagnostics Kotlin ; nécessite Java 17",
			"Swift completion, navigation, and diagnostics; included with the Swift toolchain":     "Complétion, navigation et diagnostics Swift ; inclus dans la chaîne d’outils Swift",
			"Dart and Flutter completion, navigation, and diagnostics; included with the Dart SDK": "Complétion, navigation et diagnostics Dart et Flutter ; inclus dans le SDK Dart",
		},
	}
}

func addJvmLanguageServersWords(all catalogSet) {
	for language, additions := range jvmLanguageServerTranslations() {
		catalog := all[language]
		for english, translated := range additions {
			catalog[english] = translated
		}
	}
}

func init() { register(addJvmLanguageServersWords) }
