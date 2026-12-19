package app

import (
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

var frenchEditorMessages = sync.OnceValue(func() *mdeditor.Messages {
	m := mdeditor.DefaultMessages()
	m.Document, m.Placeholder, m.RawMarkdown = "Document Markdown", "Commencez à écrire…", "Markdown brut"
	m.Source, m.SourceTip, m.EditorButton, m.EditorTip = "Source", "Afficher la source Markdown", "Éditeur", "Revenir à l’éditeur"
	m.PreparingSource = "Préparation de la source Markdown…"
	m.Words, m.Characters, m.WordsOf, m.CharactersOf = "%d mots", "%d caractères", "%d / %d mots", "%d / %d caractères"
	m.EmojiList = "Émojis"
	m.Find, m.FindPlaceholder, m.ReplacePlaceholder = "Rechercher", "Rechercher", "Remplacer par"
	m.ReplaceOne, m.ReplaceAll = "Remplacer", "Tout remplacer"
	m.MatchCase, m.WholeWord, m.UseRegex = "Respecter la casse", "Mot entier", "Expression régulière"
	m.PreviousMatch, m.NextMatch, m.CloseFind = "Occurrence précédente", "Occurrence suivante", "Fermer la recherche"
	m.ToggleReplace, m.NoMatches, m.InvalidRegex = "Afficher le remplacement", "Aucun résultat", "Expression invalide"
	m.MatchCount, m.MatchCountMore = "%d sur %d", "%d sur %d+"
	m.Formula, m.FormulaPreview, m.EmptyFormula = "Formule", "Aperçu de la formule", "Formule vide"
	m.GoToFootnote, m.GoToReference, m.NoHeadings = "Aller à la note de bas de page", "Retour à la référence", "Table des matières : aucun titre pour le moment"

	m.Formatting, m.DocumentActions = "Mise en forme", "Actions sur le document"
	m.CopyMarkdown, m.DownloadMarkdown = "Copier le Markdown", "Télécharger le Markdown"
	m.Undo, m.Redo = "Annuler", "Rétablir"
	m.ParagraphStyle, m.Body, m.Heading = "Style de paragraphe", "Corps du texte", "Titre %d"
	m.List, m.BulletList, m.NumberedList, m.TaskList = "Liste", "Liste à puces", "Liste numérotée", "Liste de tâches"
	m.Blockquote, m.CodeBlock = "Citation", "Bloc de code"
	m.Bold, m.Italic, m.Strikethrough, m.InlineCode = "Gras", "Italique", "Barré", "Code en ligne"
	m.Underline, m.Highlight, m.Link = "Souligné", "Surlignage", "Lien"
	m.Superscript, m.Subscript = "Exposant", "Indice"
	m.AlignLeft, m.AlignCenter, m.AlignRight, m.Justify = "Aligner à gauche", "Centrer", "Aligner à droite", "Justifier"
	m.AddImage, m.Add = "Ajouter une image", "Ajouter"
	m.ZoomOut, m.ZoomLevel, m.ResetZoom, m.ZoomIn = "Zoom arrière", "Niveau de zoom", "Réinitialiser le zoom", "Zoom avant"
	m.LineHeight, m.DecreaseLineHeight, m.IncreaseLineHeight = "Hauteur de ligne", "Réduire la hauteur de ligne", "Augmenter la hauteur de ligne"
	m.FontSize, m.DecreaseFontSize, m.IncreaseFontSize = "Taille de police", "Réduire la taille de police", "Augmenter la taille de police"
	m.ContentWidth, m.ContentWidthDefault, m.ResetContentWidth = "Largeur du texte", "Auto", "Rétablir la largeur de texte par défaut"

	m.LinkURL, m.Apply, m.Open, m.Remove, m.Cancel = "URL", "Appliquer", "Ouvrir", "Retirer", "Annuler"

	m.TurnInto, m.CodeInline, m.TextAndHighlight = "Convertir en", "Code", "Couleur du texte et du surlignage"
	m.SelectionFormatting = "Mise en forme de la sélection"
	m.HighlightColor, m.SetHighlightColor, m.DefaultYellow = "Couleur de surlignage", "Définir la couleur de surlignage", "Jaune par défaut"
	m.TextColor, m.BackgroundColor = "Couleur du texte", "Couleur d’arrière-plan"
	m.TextColorName, m.BackgroundColorName, m.Default = "Texte %s", "Arrière-plan %s", "Par défaut"
	m.Colors = mdeditor.ColorNames{Gray: "Gris", Brown: "Marron", Orange: "Orange", Yellow: "Jaune", Green: "Vert",
		Blue: "Bleu", Purple: "Violet", Pink: "Rose", Red: "Rouge"}

	m.PlainText, m.CodeLanguageOf, m.ChangeCodeLanguage = "Texte brut", "Langage du code : %s", "Changer le langage du code"
	m.OtherLanguage, m.CodeLanguage, m.Language = "Autre langage…", "Langage du code", "Langage"

	m.BlockMenu, m.BlockMenuTip = "Menu du bloc et déplacement", "Cliquez pour afficher les options. Maintenez le bouton enfoncé pour faire glisser."
	m.BlockColor, m.BlockTurnInto, m.ResetFormatting = "Couleur", "Convertir en", "Effacer la mise en forme"
	m.DuplicateNode, m.CopyToClipboard, m.CopyAnchorLink = "Dupliquer le bloc", "Copier dans le presse-papiers", "Copier le lien d’ancrage"
	m.Delete, m.InsertBlockBelow = "Supprimer", "Insérer un bloc en dessous"
	m.SlashStyle, m.SlashFilterHint, m.SlashFilter = "Style", "Filtrer…", "Filtrer"
	m.TableOfContents, m.DocumentOutline, m.InsertBlock = "Table des matières", "Plan du document", "Insérer un bloc"
	m.Blocks = []mdeditor.SlashItem{
		{Title: "Texte", Description: "Paragraphe ordinaire", Keywords: "text plain body texte paragraphe corps", Kind: mdeditor.SlashText},
		{Title: "Titre 1", Description: "Grand titre de section", Keywords: "h1 title heading titre", Kind: mdeditor.SlashHeading, Level: 1},
		{Title: "Titre 2", Description: "Titre de section moyen", Keywords: "h2 heading titre", Kind: mdeditor.SlashHeading, Level: 2},
		{Title: "Titre 3", Description: "Petit titre de section", Keywords: "h3 heading titre", Kind: mdeditor.SlashHeading, Level: 3},
		{Title: "Liste à puces", Description: "Élément de liste non ordonnée", Keywords: "bullet unordered liste puces", Kind: mdeditor.SlashBullet},
		{Title: "Liste numérotée", Description: "Élément de liste ordonnée", Keywords: "number ordered liste numérotée numéro", Kind: mdeditor.SlashNumbered},
		{Title: "Tâche", Description: "Élément de liste de tâches", Keywords: "todo check task tâche liste", Kind: mdeditor.SlashTask},
		{Title: "Citation", Description: "Bloc de citation", Keywords: "quote citation", Kind: mdeditor.SlashQuote},
		{Title: "Code", Description: "Bloc de code délimité", Keywords: "code pre monospace programmation", Kind: mdeditor.SlashCode},
		{Title: "Tableau", Description: "Choisir le nombre de lignes et de colonnes", Keywords: "table tableau", Kind: mdeditor.SlashTable},
		{Title: "Séparateur", Description: "Ligne horizontale de séparation", Keywords: "divider rule hr separator séparateur ligne", Kind: mdeditor.SlashRule},
		{Title: "Image", Description: "Choisir une image", Keywords: "image picture photo upload téléverser", Kind: mdeditor.SlashImage},
		{Title: "Encadré", Description: "Note mise en évidence", Keywords: "callout note alert info encadré remarque", Kind: mdeditor.SlashCallout, Callout: "NOTE"},
		{Title: "Maths", Description: "Formule en TeX", Keywords: "math equation latex tex formula maths équation formule", Kind: mdeditor.SlashMath},
		{Title: "Note de bas de page", Description: "Note à la fin du document", Keywords: "footnote reference note bas de page", Kind: mdeditor.SlashFootnote},
		{Title: "Table des matières", Description: "Liens vers les titres", Keywords: "toc contents outline index table matières sommaire plan", Kind: mdeditor.SlashContents},
	}

	m.TableSize, m.Rows, m.Columns = "Taille du tableau", "Lignes", "Colonnes"
	m.NumberOfRows, m.NumberOfColumns, m.InsertTable = "Nombre de lignes", "Nombre de colonnes", "Insérer un tableau"
	m.TableActions, m.AddRowAbove, m.AddRowBelow = "Actions sur le tableau", "Ajouter une ligne au-dessus", "Ajouter une ligne en dessous"
	m.AddColumnLeft, m.AddColumnRight = "Ajouter une colonne à gauche", "Ajouter une colonne à droite"
	m.DeleteRow, m.DeleteColumn, m.DeleteTable = "Supprimer la ligne", "Supprimer la colonne", "Supprimer le tableau"
	m.AlignColumnLeft, m.AlignColumnCenter, m.AlignColumnRight = "Aligner la colonne à gauche", "Centrer la colonne", "Aligner la colonne à droite"

	m.AlignImageLeft, m.AlignImageCenter, m.AlignImageRight = "Aligner l’image à gauche", "Centrer l’image", "Aligner l’image à droite"
	m.OriginalSize, m.ReplaceImage, m.DeleteImage = "Taille d’origine", "Remplacer l’image", "Supprimer l’image"
	m.DownloadImage = "Télécharger l’image"
	m.ResizeImageLeft, m.ResizeImageRight = "Redimensionner l’image par la gauche", "Redimensionner l’image par la droite"

	m.AddImageDialog, m.AddImagesDialog, m.AndMore = "Ajouter une image", "Ajouter %d images", "et %d de plus"
	m.CopyIntoFolder, m.ImageFolder = "Copier dans le dossier", "Dossier d’images"
	m.FolderHint, m.FolderCreated = "Relatif au dossier du document. Créé s’il n’existe pas.", "Créé s’il n’existe pas. Les liens du document restent relatifs."
	m.NameByContent, m.DontAskAgain = "Nommer d’après le contenu, avec un seul fichier par image", "Ne plus demander"
	m.Settings, m.Done, m.Save, m.AddWithoutAsking = "Paramètres", "Terminé", "Enregistrer", "Ajouter sans demander"
	m.FolderNote = "Utilisé pour les images collées et les fichiers copiés à partir de maintenant. Les éléments déjà ajoutés restent à leur emplacement actuel."
	m.DocumentImages, m.SearchImages, m.NoImages = "Images du document (%d)", "Rechercher des images", "Aucune image pour le moment"
	m.UnnamedImage, m.ShowInDocument, m.EditImage = "Image sans nom", "Afficher dans le document", "Modifier le nom et l’adresse"
	m.ImageName, m.ImageAddress = "Nom", "Adresse"
	m.NotAnImage, m.ImagesBusy = "%s n’est pas une image", "Les images sont encore en cours d’ajout"
	m.AddFilesDialog, m.CopyDropped = "Ajouter %d fichiers", "Copier les fichiers déposés dans le dossier"
	m.NotMarkdown = "%s n’est pas un fichier Markdown"
	m.ImageTooLarge = "L’image du presse-papiers est trop volumineuse"
	m.FilesSkipped = "%d fichiers déposés ne sont pas des images et ont été ignorés"
	return &m
})
