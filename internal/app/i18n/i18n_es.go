package i18n

func spanish() map[string]string {
	return mergeStringMaps(spanishPart1(), spanishPart12(), spanishPart123())
}
