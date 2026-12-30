package i18n

// The names of the newer background effects.
func addBackdropsWords(all catalogSet) {
	addMissing(all, map[string][6]string{
		"Sky lanterns":       {"孔明灯", "天燈", "天灯", "Farolillos voladores", "Lanternes célestes", "풍등"},
		"Ink landscape":      {"水墨山水", "水墨山水", "水墨山水", "Paisaje a la tinta", "Paysage à l’encre", "수묵산수"},
		"Medieval country":   {"中世纪领地", "中世紀領地", "中世の領地", "Comarca medieval", "Contrée médiévale", "중세 영지"},
		"Boats on the water": {"江上船只数量", "江上船隻數量", "水上の船の数", "Barcas en el agua", "Barques sur l’eau", "물 위의 배 수"},
		"How many there are, 0 for none; from two on, one is a ferry": {"一共有几条船，0 为没有；两条以上时，其中一条是载客的渡船", "一共有幾條船，0 為沒有；兩條以上時，其中一條是載客的渡船", "船の総数で、0 ならなし。2 隻以上なら 1 隻は渡し船です",
			"Cuántas hay en total, 0 para ninguna; a partir de dos, una es un transbordador", "Combien il y en a en tout, 0 pour aucune ; à partir de deux, l’une est un bac", "전체 배의 수이며, 0이면 없습니다. 두 척부터 한 척은 나룻배입니다"},
	})
}

func init() { register(addBackdropsWords) }
