package i18n

func zhHant() map[string]string {
	return mergeStringMaps(zhHantPart1(), zhHantPart12(), zhHantPart123())
}
