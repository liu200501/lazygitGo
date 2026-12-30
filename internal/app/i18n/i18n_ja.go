package i18n

func japanese() map[string]string {
	return mergeStringMaps(japanesePart1(), japanesePart12(), japanesePart123())
}
