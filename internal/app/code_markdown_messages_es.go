package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

var spanishEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Documento Markdown", "Empieza a escribir…", "Markdown sin formato"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "Fuente", "Mostrar el código fuente Markdown", "Editor", "Volver al editor"
	m.PreparingSource = "Preparando el código fuente Markdown…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d palabras", "%d caracteres", "%d de %d palabras", "%d de %d caracteres"
	m.EmojiList = "Emoji"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "Buscar", "Buscar", "Reemplazar con"
	m.ReplaceOne, m.ReplaceAll = "Reemplazar", "Reemplazar todo"
	m.MatchCase, m.WholeWord, m.UseRegex = "Distinguir mayúsculas y minúsculas", "Palabra completa", "Expresión regular"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "Coincidencia anterior", "Coincidencia siguiente", "Cerrar búsqueda"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "Mostrar reemplazo", "Sin resultados", "Expresión no válida"
	m.MatchCount, m.MatchCountMore = "%d de %d", "%d de %d+"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "Fórmula", "Vista previa de la fórmula", "Fórmula vacía"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "Ir a la nota al pie", "Volver a la referencia", "Tabla de contenido: aún no hay encabezados"
	m.FocusMode, m.TypewriterMode = "Modo de concentración", "Modo máquina de escribir"
	m.GoToHeading, m.SearchHeadings, m.NoMatchingHeadings = "Ir al encabezado", "Buscar encabezados", "No hay encabezados coincidentes"
	m.GoBack, m.GoForward = "Volver", "Avanzar"
	m.PreviewImage, m.PreviousImage, m.NextImage, m.ClosePreview = "Vista previa de la imagen", "Imagen anterior", "Imagen siguiente", "Cerrar vista previa"

	m.Formatting, m.DocumentActions = "Formato", "Acciones del documento"
	m.CopyMarkdown, m.DownloadMarkdown = "Copiar Markdown", "Descargar Markdown"
	m.Undo, m.Redo = "Deshacer", "Rehacer"
	m.ParagraphStyle, m.Body, m.Heading = "Estilo de párrafo", "Cuerpo", "Encabezado %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "Lista", "Lista con viñetas", "Lista numerada", "Lista de tareas"
	m.Blockquote, m.CodeBlock = "Cita", "Bloque de código"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "Negrita", "Cursiva", "Tachado", "Código en línea"
	m.Underline, m.Highlight, m.Link = "Subrayado", "Resaltado", "Enlace"
	m.Superscript, m.Subscript = "Superíndice", "Subíndice"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "Alinear a la izquierda", "Centrar", "Alinear a la derecha", "Justificar"
	m.AddImage, m.Add = "Añadir imagen", "Añadir"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "Alejar", "Nivel de zoom", "Restablecer zoom", "Acercar"
	m.LineHeight = "Interlineado"
	m.FontSize = "Tamaño de fuente"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "Ancho del texto", "Automático", "Restablecer ancho del texto"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "URL", "Aplicar", "Abrir", "Quitar", "Cancelar"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "Convertir en", "Código", "Color de texto y resaltado"
	m.SelectionFormatting = "Formato de la selección"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "Color de resaltado", "Establecer color de resaltado", "Amarillo predeterminado"
	m.TextColor, m.BackgroundColor = "Color del texto", "Color de fondo"
	m.TextColorName, m.BackgroundColorName, m.Default = "Texto %s", "Fondo %s", "Predeterminado"
	m.Colors = mdeditor.ColorNames{Gray: "Gris", Brown: "Marrón", Orange: "Naranja", Yellow: "Amarillo", Green: "Verde",
		Blue: "Azul", Purple: "Morado", Pink: "Rosa", Red: "Rojo"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "Texto sin formato", "Idioma del código: %s", "Cambiar idioma del código"
	m.OtherLanguage, m.CodeLanguage, m.Language = "Otro idioma…", "Idioma del código", "Idioma"

	m.BlockMenu, m.BlockMenuTip = "Menú de bloque y arrastre", "Haz clic para ver las opciones. Mantén pulsado para arrastrar."
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "Color", "Convertir en", "Restablecer formato"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "Duplicar bloque", "Copiar al portapapeles", "Copiar enlace de anclaje"
	m.CopyCode, m.CodeCopied = "Copiar código", "Copiado"
	m.FoldSection, m.UnfoldSection = "Plegar sección", "Desplegar sección"
	m.PlayMedia, m.PauseMedia, m.SeekMedia = "Reproducir", "Pausar", "Posición"
	m.EditDiagram, m.RenderDiagram = "Editar", "Dibujar"
	m.PlaybackSpeed, m.MuteMedia, m.UnmuteMedia, m.VolumeMedia = "Velocidad de reproducción", "Silenciar", "Activar sonido", "Volumen"
	m.FullScreenMedia, m.ExitFullScreen, m.LoopMedia, m.PlayRemoteMedia = "Pantalla completa", "Salir de pantalla completa", "Repetir", "Reproducir desde %s"
	m.Delete, m.InsertBlockBelow = "Eliminar", "Insertar bloque debajo"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "Estilo", "Filtrar…", "Filtrar"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "Tabla de contenido", "Esquema del documento", "Insertar bloque"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "Texto", Description: "Párrafo normal", Keywords: "text plain body texto párrafo cuerpo", Kind: mdeditor.SlashText},
		{Title: "Encabezado 1", Description: "Encabezado de sección grande", Keywords: "h1 title heading encabezado título", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "Encabezado 2", Description: "Encabezado de sección mediano", Keywords: "h2 heading encabezado título", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "Encabezado 3", Description: "Encabezado de sección pequeño", Keywords: "h3 heading encabezado título", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "Lista con viñetas", Description: "Elemento de lista sin orden", Keywords: "bullet unordered list lista viñetas", Kind: mdeditor.SlashBullet},
		{Title: "Lista numerada", Description: "Elemento de lista ordenada", Keywords: "number ordered list lista numerada", Kind: mdeditor.SlashNumbered},
		{Title: "Tarea", Description: "Elemento de lista de tareas", Keywords: "todo check task tarea pendiente", Kind: mdeditor.SlashTask},
		{Title: "Cita", Description: "Bloque de cita", Keywords: "quote cita", Kind: mdeditor.SlashQuote},
		{Title: "Código", Description: "Bloque de código delimitado", Keywords: "code pre monospace código", Kind: mdeditor.SlashCode},
		{Title: "Tabla", Description: "Elige el número de filas y columnas", Keywords: "table tabla", Kind: mdeditor.SlashTable},
		{Title: "Separador", Description: "Línea horizontal", Keywords: "divider rule hr separator separador línea", Kind: mdeditor.SlashRule},
		{Title: "Imagen", Description: "Elige una imagen", Keywords: "image picture photo upload imagen foto subir", Kind: mdeditor.SlashImage},
		{Title: "Aviso", Description: "Nota destacada", Keywords: "callout note alert info aviso nota", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "Matemáticas", Description: "Fórmula en TeX", Keywords: "math equation latex tex formula matemáticas ecuación", Kind: mdeditor.SlashMath},
		{Title: "Nota al pie", Description: "Nota al final del documento", Keywords: "footnote reference nota pie referencia", Kind: mdeditor.SlashFootnote},
		{Title: "Tabla de contenido", Description: "Enlaces a los encabezados", Keywords: "toc contents outline tabla contenido índice", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "Tamaño de la tabla", "Filas", "Columnas"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "Número de filas", "Número de columnas", "Insertar tabla"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "Acciones de la tabla", "Añadir fila encima", "Añadir fila debajo"
	m.AddColumnLeft, m.AddColumnRight = "Añadir columna a la izquierda", "Añadir columna a la derecha"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "Eliminar fila", "Eliminar columna", "Eliminar tabla"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "Alinear columna a la izquierda", "Centrar columna", "Alinear columna a la derecha"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "Alinear imagen a la izquierda", "Centrar imagen", "Alinear imagen a la derecha"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "Tamaño original", "Reemplazar imagen", "Eliminar imagen"
	m.DownloadImage = "Descargar imagen"
	m.ResizeImageLeft, m.ResizeImageRight = "Redimensionar imagen por la izquierda", "Redimensionar imagen por la derecha"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "Añadir imagen", "Añadir %d imágenes", "y %d más"
	m.CopyIntoFolder, m.ImageFolder = "Copiar en la carpeta", "Carpeta de imágenes"
	m.FolderHint, m.FolderCreated = "Relativa a la carpeta del documento. Se crea si no existe.", "Se crea si no existe. Los enlaces del documento siguen siendo relativos."
	m.NameByContent, m.DontAskAgain = "Nombre según el contenido, un archivo por imagen", "No volver a preguntar"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "Configuración", "Listo", "Guardar", "Añadir sin preguntar"
	m.FolderNote = "Para las imágenes que pegues y los archivos que copies a partir de ahora. Los que ya añadiste se quedan donde están."
	m.DocumentImages, m.SearchImages, m.NoImages = "Imágenes de este documento (%d)", "Buscar imágenes", "Aún no hay imágenes"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "Imagen sin nombre", "Mostrar en el documento", "Editar nombre y dirección"
	m.ImageName, m.ImageAddress = "Nombre", "Dirección"
	m.NotAnImage, m.ImagesBusy = "%s no es una imagen", "Las imágenes aún se están añadiendo"
	m.AddFilesDialog, m.CopyDropped = "Añadir %d archivos", "Copiar los archivos arrastrados a la carpeta"
	m.NotMarkdown = "%s no es un archivo Markdown"
	m.ImageTooLarge = "La imagen del portapapeles es demasiado grande"
	m.FilesSkipped = "Se omitieron %d archivos arrastrados que no son imágenes"

	m.LinkPreview, m.CopyLink, m.EditLink, m.RemoveLink = "Vista previa del enlace", "Copiar enlace", "Editar enlace", "Quitar enlace"
	m.NoSuchHeading = "Ningún encabezado tiene esta dirección"
	m.CheckSpelling, m.IgnoreWord, m.LearnWord, m.NoSuggestions = "Revisar la ortografía", "Ignorar", "Añadir al diccionario", "Sin sugerencias"
	m.SortAscending, m.SortDescending = "Orden ascendente", "Orden descendente"
	m.CopyFiles, m.CopyFilesHint = "Copiar", "La copia queda junto al documento y puede moverse o enviarse con él."
	m.LinkFiles, m.LinkFilesHint = "Enlazar", "El documento apunta a los archivos, que deben quedarse donde están."
	m.AddFileDialog, m.AddingFiles = "Añadir archivo", "Añadiendo archivos…"
	m.ReadOnlyFiles, m.FilesInSource = "Este documento es de solo lectura y no se le pueden añadir archivos", "Vuelve al editor para añadir archivos"
	return &m
})
