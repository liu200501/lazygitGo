package i18n

func french() map[string]string {
	return mergeStringMaps(frenchPart1(), frenchPart12(), frenchPart123())
}
