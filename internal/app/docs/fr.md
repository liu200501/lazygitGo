## Points forts

Voici les fonctionnalités à retenir. Les chapitres suivants en donnent le détail.

### L’historique de ces seules lignes

Sélectionnez des lignes dans l’**Éditeur**, faites un clic droit et choisissez **Historique de ces lignes**, ou lancez **Chercher l’historique de lignes** dans la palette de commandes et choisissez un fichier et des lignes, ou collez `path/to/file.go:12-30`. Vous n’obtenez que les commits qui ont modifié ces lignes, chacun avec son changement. C’est plus rapide qu’un blame du fichier entier pour comprendre pourquoi ce code est ainsi.

### Rechercher l’historique d’un fichier

Lancez **Rechercher l’historique d’un fichier** dans la palette de commandes, ou tapez-y `^`, puis choisissez un fichier : tous les commits qui l’ont modifié, chacun avec son diff, y compris avant un renommage.

### Chercher dans le code modifié

**Rechercher dans les changements de code** trouve les commits qui ont ajouté, modifié ou supprimé un morceau de code. Collez une ou plusieurs lignes ; les différences d’espaces sont ignorées sauf demande contraire, et vous pouvez limiter la recherche à un chemin, suivi à travers les renommages.

### Indexer et abandonner ligne par ligne

Cliquez sur les numéros de ligne du diff pour indexer, abandonner ou copier uniquement les lignes choisies. Vous pouvez ainsi faire de deux modifications indépendantes deux commits bien nets.

### Modifier dans le diff

Vous repérez une erreur pendant la relecture ? Corrigez-la directement dans le diff et appuyez sur `Cmd/Ctrl+S`.

### Connaître les conflits avant de fusionner

La boîte de dialogue de fusion indique les fichiers qui seraient en conflit sans modifier l’arbre de travail.

### Commit sur la mauvaise branche

Faites un clic droit sur la branche actuelle et choisissez **Déplacer les commits non poussés vers une nouvelle branche**.

### Annuler ses erreurs

`z` annule, `Z` rétablit. Le **Journal de sécurité** conserve aussi les lignes abandonnées et l’état précédant un reset hard.

### Une palette pour tout

Appuyez sur `Cmd/Ctrl+Shift+P` pour rechercher des commandes, des branches, des commits, des fichiers et des dépôts.

### Patchs sur mesure

Extrayez des fichiers, des blocs ou des lignes de n’importe quel commit antérieur sans réécrire l’historique.

### Alertes en cas de données sensibles ou de fichiers volumineux

Les clés privées, les jetons, les fichiers `.env` ou les fichiers de plus de 10 Mo sont signalés avant le commit.

### Plusieurs choses à la fois

Les **arbres de travail** permettent d’extraire plusieurs branches côte à côte.

### Git et jj

Les dépôts jj sont également pris en charge. Si jj et Git partagent le répertoire de travail, passez de l’un à l’autre depuis la barre de titre.

## Prise en main

lazygitGo est un client Git de bureau : l’historique, les diffs et les conflits sont visuels, et tout reste utilisable au clavier. Git doit être installé.

### Ouvrir un dépôt

| Pour | Faites |
| --- | --- |
| Ouvrir un dépôt local | Sur la page d’accueil, cliquez sur **Choisir un dossier** ou choisissez un dépôt récent |
| Un autre onglet | `Cmd/Ctrl+T` |
| Cloner un dépôt distant | **Cloner le dépôt** sur l’accueil, ou `C` |
| Ouvrir un simple dossier | Ouvrez-le comme un dépôt. L’**Éditeur** vous propose d’**initialiser Git**. Le dépôt n’est créé que si vous acceptez |
| Travailler sur un hôte Linux distant | Sur l’accueil, cliquez sur **SSH ou Docker**, puis choisissez ou modifiez un profil |
| Suivre plusieurs dépôts | **Atelier** sur l’accueil |
| Ouvrir depuis un terminal système | `lazygitgo .` ou `lazygitgo "path/to/repository"` |

L’option **Reprendre mon espace de travail** dans **Paramètres → Comportement** permet de rouvrir au démarrage les dépôts qui étaient ouverts et de retrouver, pour chacun, la dernière page consultée, ses filtres, la sélection et la position de défilement. Cette option est activée par défaut. La taille et le repli des panneaux sont toujours mémorisés.

Sur macOS, si la commande `lazygitgo` manque, lancez **Installer la commande de terminal lazygitGo** depuis la palette de commandes.

### Trois entrées à retenir

1. **Palette de commandes** `Cmd/Ctrl+Shift+P` : presque tout y est.
2. **Menus contextuels** (clavier : `Shift+F10`) : fichiers, commits et branches ont chacun le leur.
3. **Liste des raccourcis** `F1` : complète, avec recherche. `?` se limite à la page courante.

## La fenêtre

### Barre de titre

Le nom du dépôt, la branche et l’état, avec les boutons de la palette de commandes, Récupérer, Pull, Pousser, actualiser, éditeur externe, thème et paramètres. Sans dépôt distant, Pull et Pousser sont désactivés ; ajoutez-en un dans la section des dépôts distants de la page Branches.

### Barre latérale

Elle donne accès à Vue d’ensemble, Éditeur, Modifications, Historique, Graphe, Branches, Stash, Étiquettes, Arbres de travail, Sous-modules, Journal des références, Journal de sécurité, Comparer les références, Pull Request, Tickets et Terminal.

- Les touches `1`–`9` et `0` y mènent.
- Choisissez les pages qui s’affichent dans **Paramètres → Espace de travail → Sections de l’espace de travail**.

### Barre d’état

- À gauche, cliquez sur le badge du dossier pour copier le chemin du dépôt. Survolez un chemin abrégé pour le voir en entier. En cas d’échec, cliquez sur le résumé de l’erreur pour afficher la sortie complète.
- À droite : les ressources et les tâches en cours, puis le terminal, l’activité et la récupération, la configuration de Git, les raccourcis, la documentation (la boussole) et le journal des commandes. Cliquez sur la mémoire affichée pour le détail, mémoire CPU et mémoire GPU à part. **Actualisation de la barre d’état** y vaut **Selon l’activité** (moins de mémoire au repos) ou **En direct**.

Un clic droit sur la barre d’état masque ou rétablit ses boutons.

### Onglets

Un onglet par dépôt. `Cmd/Ctrl+W` le ferme ; `Ctrl+Tab` / `Ctrl+Shift+Tab` permettent de passer de l’un à l’autre.

## Palette de commandes et touches

### Palette de commandes

`Cmd/Ctrl+Shift+P`, saisissez, puis `Enter`. Une commande destructive n’ouvre que sa confirmation. `Ctrl+B` épingle une commande.

Utilisez les préfixes suivants pour modifier la portée de la recherche :

| Préfixe | Recherche |
| --- | --- |
| `>` | Commandes seules |
| `@` | Branches locales et distantes ; Entrée bascule dessus |
| `#` | Commits par message, hash, auteur, branche, chemin, ex. `#fix by:alice branch:main` |
| `/` | Fichiers modifiés et fichiers indexés par l’éditeur |
| `^` | Fichiers, pour ouvrir leur historique |
| `%` | Pull requests chargées sur la page Pull Request |
| `~` | Dépôts récents |
| `,` | Paramètres, par nom |
| `!` | Commande shell exécutée à la racine du dépôt |

### Touches générales

| Touches | Action |
| --- | --- |
| `p` / `P` | Pull / Pousser |
| `z` / `Z` | Annuler / rétablir (dépôts Git) |
| `F5` | Actualiser |
| `j` / `k` ou flèches | Se déplacer dans une liste |
| `/` | Chercher dans la liste |
| `Tab` / `F6` | Passer d’un contrôle / panneau à l’autre |
| `;` | Affiche une lettre sur chaque bouton et panneau ; appuyez dessus pour y placer le focus. `;1` barre latérale, `;2` liste, `;3` détails, `;4` contenu, `;5` barre d’outils. `Ctrl+;` fonctionne pendant la saisie |
| `Enter` / `Y` | Répondre à une question. Si du travail peut être perdu, `Y` confirme ; `Enter` reste sur Annuler |
| `t` | Dans un diff : alterner entre indexé et non indexé |
| `Ctrl+,` | Paramètres |
| `Ctrl+L` | Journal des commandes |
| `:` | Commande ponctuelle |
| `Esc` | Fermer ou revenir |

Une majuscule signifie **Shift + lettre**. Les touches suivent le panneau actif. Modifiables dans **Paramètres → Commandes** et la liste des raccourcis.

## Faire des commits

Ouvrez **Modifications** : fichiers indexés et non indexés, avec le diff à côté.

### Le parcours de base

1. `Space` indexe ou désindexe le fichier choisi, `a` indexe tout.
2. `c` ouvre le formulaire.
3. `Ctrl+Enter` valide ; `A` amende le dernier commit avec ce qui est indexé.
4. `P` pousse.

### Seulement certaines lignes

Cliquez sur les numéros de ligne dans le diff (Shift pour une plage), puis **Indexer**. Ou appuyez sur `m` pour **Sélectionner des modifications** et travaillez bloc par bloc ou ligne par ligne : indexez, abandonnez (avec confirmation) ou copiez sous forme de patch.

### Modifier dans le diff

Cliquez dans le code de la nouvelle version d’un diff non indexé et saisissez votre texte. `Cmd/Ctrl+S` enregistre, `Esc` quitte l’édition.

### Autres actions

| Touches | Action |
| --- | --- |
| `d` | Abandonner les modifications du fichier |
| `s` | Mettre dans le stash |
| `i` / `I` | Ajouter à `.gitignore` / exclure localement |
| `b` | Blame |
| `e` | Ouvrir dans l’éditeur intégré |
| `y` / `Y` | Copier le chemin relatif / absolu |
| `r` / `R` | Marquer relu / suivant non relu |
| `Alt+J` / `Alt+K` | Fichier modifié suivant / précédent |
| `Ctrl+I` / `M` | Appliquer un fichier de patch / un patch au format mbox |

Cocher plusieurs fichiers affiche la barre d’actions groupées.

Le menu `⋯` de Modifications regroupe le reste : **Commit**, **Stash**, **Patchs et téléchargements**, **Nettoyer et abandonner** et **Sections et fichiers**.

Si les changements indexés ressemblent à une clé ou à un jeton, incluent un `.env` ou un fichier de plus de 10 Mo, une confirmation vous est demandée avant le commit.

### Le bon nom et le bon e-mail

Dans **Réglages → Identités Git**, donnez à un dossier (`~/work`) ou à un serveur (`gitlab.com`, `gitlab.com/team`) son nom, son e-mail et sa clé de signature. Une fois les modifications vérifiées, les règles sont enregistrées dans votre propre configuration Git : le terminal les suit aussi. Les règles par serveur demandent Git 2.36 ou plus récent. Les clés SSH ne sont pas modifiées.

Cliquez sur votre nom au bas de la barre latérale pour voir avec quelle identité ce dépôt commite et pourquoi, ou pour en choisir une autre pour lui seul. Si l’e-mail ne convient pas au serveur du dépôt, un avis au-dessus du message de commit propose la bonne.

### Absorber les modifications indexées

Un commit précédent contient une erreur ? Indexez la correction, puis choisissez **Absorber les modifications indexées** dans **⋯ → Commit** ou dans la palette de commandes. L’aperçu montre le commit qui a touché en dernier les lignes de chaque bloc ; vous pouvez l’envoyer vers un commit plus récent ou le laisser indexé. Seuls les commits non poussés sont proposés, sauf si vous cochez **Inclure les commits poussés (nécessite un push forcé)**. Les fichiers sur disque ne changent pas et l’opération peut être annulée.

### Répartir les modifications en plusieurs commits

Vous avez fait plusieurs choses à la fois ? Choisissez **Répartir en plusieurs commits** dans **⋯ → Commit** ou dans la palette de commandes. Les fichiers sont regroupés selon leur nom et ce qui a déjà été validé ensemble. Déplacez des fichiers entre les commits, fusionnez-les, réordonnez-les ou laissez-en de côté, écrivez les messages, puis créez-les tous d’un coup. Si quelque chose est indexé, seul cela est réparti. Un fichier va toujours en entier dans un seul commit.

### Replier un diff par fonction

Le bouton **Replier les diffs par fonction**, au-dessus d’un diff, affiche chaque fonction modifiée sur une ligne avec son nom et ses lignes ajoutées et supprimées. Cliquez dessus pour lire ses modifications. Les langages courants sont pris en charge ; les modifications hors d’une fonction restent visibles.

## Historique et graphe

- **Historique** : les commits de la branche courante, leurs fichiers et diffs.
- **Graphe** : le graphe des branches, pour la branche courante ou toutes les branches.

Les fichiers ouverts restent en onglets au-dessus du diff : un clic affiche un aperçu, un double-clic le conserve. **Mode zen**, le bouton en haut à droite du diff, l’affiche seul dans une grande fenêtre. Désactivez **Paramètres → Comportement → Afficher les onglets au-dessus des diffs** pour gagner de la place.

Les types de commit, comme `feat:` et `fix:`, s’affichent en étiquettes colorées. Si votre équipe rédige ses titres à sa façon, ajoutez vos étiquettes dans **Paramètres → Comportement → Étiquettes de commit personnalisées → Gérer les étiquettes de commit** : indiquez le début des titres, comme `MR!`, saisissez l’étiquette et choisissez sa couleur. Vous pouvez aussi y modifier le début, le texte et la couleur des types reconnus. Chaque étiquette peut être activée ou désactivée séparément.

Filtrez les commits par message, auteur, branche et chemin. Conservez vos critères habituels dans **Filtres enregistrés**. Avec **Rechercher dans les changements de code**, recherchez directement dans le code ajouté ou supprimé.

**Rechercher dans les changements de code** ignore les espaces par défaut (désactivez **Ignorer les espaces** pour une correspondance exacte), accepte plusieurs lignes collées et, avec un chemin, suit le fichier à travers les renommages. Les fichiers UTF-16 et aux anciens encodages sont aussi examinés. Une liste de commits filtrée garde au plus 100 000 lignes. Au-delà, **Charger les plus récents** et **Revenir aux plus récents** apparaissent.

### Réécrire l’historique

Choisissez un commit puis une touche, ou son menu. Tout est confirmé.

| Touches | Action |
| --- | --- |
| `r` | Reformuler |
| `e` | S’arrêter sur ce commit, modifier, puis **Continuer** |
| `s` / `f` | Squash / fixup dans le commit plus ancien |
| `F` / `S` | Créer un fixup / appliquer |
| `d` | Supprimer |
| `Ctrl+J` / `Ctrl+K` | Réordonner |
| `t` | Annuler |
| `C` puis `V` | Copier les commits, puis cherry-pick sur la branche cible |
| `n` / `T` | Branche / étiquette ici |
| `Space` | Extraire ce commit |
| `y` | Copier le hash |

Sélectionnez-en plusieurs avec les cases ou `Ctrl+Space`, puis **Actions groupées**. La réécriture exige des commits consécutifs de la branche courante.


**Changer les dates** : dans le menu contextuel, ou dans **Actions groupées** pour une série. Décalez les dates d'une durée (`+2h`, `-1d 3h`), fixez une heure, ou répartissez la série avec un intervalle fixe. Vous choisissez la date d'auteur, la date de commit ou les deux. Avant tout changement, vous voyez ce que cela touche : les commits au-dessus reçoivent de nouveaux hachages, une branche déjà publiée demande un force push, les tags et les autres branches restent sur les anciens commits, et les signatures sont perdues.
### Bisect

Faites un clic droit sur un commit qui présente le problème et indiquez une révision qui fonctionne. Marquez chaque commit testé **Bon** (`g`), **Mauvais** (`b`) ou **Ignorer** (`k`) ; `R` réinitialise.

Pour automatiser les tests, saisissez une commande dans **Commande de test** et cliquez sur **Exécuter les tests**. Le code de sortie 0 indique un bon commit, 1–124 un mauvais commit et 125 un commit à ignorer. Tout autre code arrête les tests. La commande s’exécute à la racine du dépôt à chaque extraction. N’utilisez que des commandes de confiance.

### Patch sur mesure

`Ctrl+B` sur un commit ou un fichier de l’historique l’ajoute au patch personnalisé. `B` permet de le vérifier ; exportez-le, appliquez-le à l’arbre de travail ou envoyez-le vers un autre arbre de travail. L’historique n’est pas réécrit.

### Comparer deux révisions

Ouvrez **Comparer les références** (ou appuyez sur `W`) et choisissez deux branches, étiquettes ou commits.

Les champs proposent les dernières références utilisées et trouvent les commits par titre. **Arbre de travail** compare les fichiers tels qu’ils sont, modifications non validées comprises. Le bouton en forme d’œil marque un fichier comme revu jusqu’à ce qu’il change. **Déjà repris** signale un commit dont l’autre côté a déjà la modification. Le bouton de filtre au-dessus des commits cherche dans un côté par message, auteur, chemin et date.

### Historique de fichiers et de lignes

Le menu d’un fichier propose l’historique et le blame. Dans l’éditeur, sélectionnez des lignes, faites un clic droit et choisissez **Historique de ces lignes**.

**Historique de la fonction**, dans le menu contextuel de l’éditeur, montre les commits qui ont modifié la fonction autour du curseur, sans sélectionner de lignes. Dans un historique de lignes, **Avant déplacement** signale un commit qui a modifié le code avant qu’il soit déplacé ou copié ici, et **Peut-être lié** un commit auquel blame n’attribue qu’une ou deux lignes. Blame ignore les commits listés dans `.git-blame-ignore-revs`.

## Branches, dépôts distants et étiquettes

### Branches

| Touches | Action |
| --- | --- |
| `Space` | Basculer |
| `n` | Nouvelle branche |
| `M` | Fusionner dans la courante |
| `r` | Rebaser la courante dessus |
| `f` / `F` | Fast-forward / extraction forcée |
| `R` | Renommer |
| `d` | Supprimer |
| `u` | Annuler le suivi de la branche amont |
| `Shift+G` | Ouvrir sa pull request dans le navigateur |

**Nouvelle branche** permet de choisir la branche de départ, puis bascule sur la nouvelle. Décochez **Basculer sur la nouvelle branche** pour la créer en restant sur la branche actuelle.

La fusion peut être par défaut, en fast-forward seul, avec un commit de fusion ou en squash. Avant de confirmer, la boîte de dialogue indique si un fast-forward est possible et quels fichiers entreraient en conflit (Git 2.38 ou ultérieur).

Le menu contextuel d’une branche propose aussi les actions suivantes.

- Si vous avez effectué un commit sur la mauvaise branche, choisissez **Déplacer les commits non poussés vers une nouvelle branche** sur la branche actuelle.
- **Rebaser sur la dernière version (avec sauvegarde)** sauvegarde la branche actuelle et la rebase sur le dernier commit de sa branche de base.
- **Sauvegarde** crée une copie de la branche sous un autre nom sans changer de branche.

En haut de la liste, **Sélectionner plusieurs branches** permet de supprimer plusieurs branches locales ou distantes à la fois. Avec **Synchroniser la pile de branches**, vous pouvez prévisualiser les mises à jour des branches empilées et les appliquer ensemble. Si une branche amont disparaît, l’option **Supprimer les branches dont la branche amont a disparu** apparaît.

Quand le dépôt distant a des commits que vous n’avez pas, la fenêtre de push propose **Comparer les anciennes et nouvelles versions** : ce qu’un push forcé ferait à chaque commit distant.

### Dépôts distants

Dans **Branches**, le bouton à côté de **Distant** permet d’ajouter un dépôt distant. Le menu `⋯` permet de récupérer ses modifications, de le modifier, de l’ouvrir ou de le retirer.

Si le dépôt n’a pas encore de dépôt distant, le bouton **Récupérer** devient rouge ; cliquez pour en ajouter un.

Sur une branche distante, appuyez sur `Space` et confirmez pour passer en mode HEAD détachée. Pour une branche locale, utilisez **Récupérer la branche et basculer dessus** dans son menu. Appuyez sur `u` pour définir cette branche distante comme branche amont.

L’application récupère les modifications en arrière-plan lorsqu’elle est inactive ; réglez l’intervalle et l’élagage dans **Paramètres → Comportement**.

### Étiquettes

`n` crée, `d` supprime, `P` pousse l’étiquette choisie, `A` les pousse toutes. Sélection multiple possible.

## Stash, arbres de travail et sous-modules

### Stash

`s` dans Modifications. Sur la page **Stash** : `Space` applique, `g` applique et retire (pop), `d` supprime, `r` renomme.

### Arbres de travail

Plusieurs extractions d’un dépôt pour mener des branches de front.

`n` nouvel arbre, `Space` ouvrir, `e` éditeur externe, `t` terminal, `m` déplacer, `l` verrouiller, `r` réparer, `p` élaguer, `d` retirer, `Shift+D` forcer la suppression (confirmée séparément ; vérifiez le chemin et les modifications non commitées).

**Envoyer le fichier vers l’arbre de travail** copie un changement vers un autre arbre de travail. Les conflits sont vérifiés avant toute écriture.

**Nouvel arbre de travail** demande un dossier, un point de départ et, au besoin, une nouvelle branche. Il peut aussi :

- **Déplacer** ou **Copier** les modifications non validées de l’arbre actuel dans le nouveau. Si elles ne s’appliquent pas là-bas, elles restent où elles sont.
- **Copier les fichiers ignorés** comme `.env`, un motif par ligne. Rien n’est écrasé.
- **Exécuter une commande** comme `npm install` dans un terminal du nouvel arbre.

Les motifs et la commande sont mémorisés pour le dépôt, et **Ouvrir dans un nouvel arbre** sur une branche les utilise aussi. Les extractions temporaires ou détachées, les dossiers partiels, le verrouillage et le reste sont dans **Options avancées**.

**Fusionner dans la branche actuelle** apporte le travail validé de l’arbre dans la branche extraite ici.

**Supprimer** peut aussi supprimer la branche. Il indique d’abord si des commits ni fusionnés ni poussés seraient perdus.

La page d’un arbre montre ses modifications non validées, son avance ou son retard et sa taille sur disque ; **Comparer** le confronte à l’arbre actuel, modifications non validées comprises.

### Sous-modules

`n` ajoute, `u` met à jour, `d` supprime.

## Résoudre les conflits

En cas de conflit lors d’une fusion, d’un rebase ou d’un cherry-pick :

1. Ouvrez le fichier en conflit dans **Modifications**.
2. Pour chaque bloc, conservez la version actuelle, la version entrante ou les deux, comparez avec la base ou modifiez le résultat.
3. Indexez les fichiers résolus.
4. **Continuer**, ou **Abandonner**.

| Touches | Action |
| --- | --- |
| `F7` / `Shift+F7` | Conflit suivant / précédent |
| `Alt+1` / `Alt+2` | Conserver l’actuel / l’ancêtre |
| `Alt+3` / `Alt+4` | Conserver l’entrant / les deux |
| `Alt+Z` | Annuler le dernier choix |

Choisissez le mode icônes, libellés ou guidé dans **Paramètres → Comportement**.

**Mémoriser les résolutions de conflits…**, dans le menu `⋯` de Modifications, est le rerere de Git : une fois activé, un même conflit est résolu comme la fois précédente, par exemple lors d’un rebase répété. Vérifiez le fichier et marquez-le résolu, ou choisissez **Réafficher le conflit**.

## Annuler et récupérer

- **Annuler / rétablir** : `z` / `Z` pour la dernière opération Git réversible. Dans un dépôt jj, utilisez **Annuler** et **Rétablir** dans le **Journal des opérations**.
- **Journal des références** : consultez les états antérieurs ; créez une branche, extrayez ou réinitialisez à partir de ceux-ci.
- **Journal de sécurité** : enregistre des étapes que l’on peut annuler. Le niveau par défaut, **Essentiel**, couvre l’indexation, les lignes abandonnées, les resets hard et les actions continuer, ignorer ou abandonner. **Complet** crée aussi un point de restauration avant la plupart des autres actions, ce qui peut être lent dans un grand dépôt. Changez de niveau sur sa page ou dans les paramètres.

La page **Journal de sécurité** réunit opérations, points de contrôle et fichiers enregistrés sur une même chronologie, avec recherche et filtre. **Créer un point de contrôle** enregistre tout le travail en cours sans le modifier.

Choisissez une entrée pour voir ce moment avant de restaurer quoi que ce soit : la branche, ce qui était indexé et les différences de chaque fichier avec maintenant. Vous pouvez tout annuler, récupérer seulement certains fichiers ou y créer une branche. Les fichiers fonctionnent comme dans un commit : déplacez le séparateur, cherchez ou filtrez la liste et gardez-en plusieurs ouverts dans des onglets.

L’annulation est refusée si le dépôt a changé depuis, afin de ne pas écraser le travail plus récent.

Le **journal des commandes** (`Ctrl+L`) enregistre chaque commande Git et sa sortie. Le **centre d’activité** (`Cmd/Ctrl+Shift+A`) rassemble les commandes, tâches et notifications de tous les dépôts.

## Pull requests

GitHub, GitLab, Bitbucket et Gitea / Forgejo, serveurs auto-hébergés compris.

1. Dans **Configuration de Git** (barre d’état), cliquez sur **Ajouter un serveur** sous **Hébergement Git** et indiquez le serveur, le projet et le jeton. Les jetons sont conservés dans le trousseau du système. GitHub et GitLab peuvent réutiliser votre connexion `gh` / `glab`.
2. Ouvrez **Pull Request** dans la barre latérale pour filtrer les requêtes et lire leurs discussions, diffs et vérifications. Cliquez sur une vérification pour lire son journal de CI, ou relancez celles qui ont échoué.
3. `Shift+G` sur une branche ouvre sa pull request dans le navigateur.

**Agir.** Sur GitHub, GitLab, Gitea / Forgejo, Bitbucket et Gerrit, vous pouvez commenter, répondre, approuver, fusionner, fermer, rouvrir et marquer une demande comme prête. Vous pouvez aussi choisir les relecteurs, modifier le titre et la description, et mettre la branche à jour depuis sa cible.

**Relire.** Dans **Modifications**, appuyez sur `+` à côté d’une ligne, ou faites glisser sur les numéros pour en choisir plusieurs, puis écrivez. **Ajouter à la relecture** garde le commentaire jusqu’à **Terminer la relecture**, qui les envoie avec votre verdict : commenter, approuver ou demander des modifications. **Suggérer une modification** place les lignes dans le commentaire pour que vous les réécriviez ; toute personne pouvant écrire sur la branche la valide avec **Appliquer la suggestion** (sur Bitbucket Cloud, sur sa page web). Votre verdict peut être retiré.

**Fichiers.** Collez ou déposez des images et des fichiers dans tout commentaire ou description. GitHub accepte les images et les vidéos ; Gerrit et Bitbucket Cloud n’acceptent rien.

**Nouvelle pull request.** La fenêtre montre ce qui entre dans la demande, pousse la branche si besoin, remplit le modèle du projet et propose un fork si vous ne pouvez pas pousser. Sur Gerrit, poussez plutôt pour relecture.

**Le code.** **Utiliser le code de cette demande** l’extrait, l’ouvre dans un nouveau worktree ou la compare avec sa cible, forks compris. Depuis **Branches** et **Comparer les références**, vous accédez à la demande d’une branche ou en créez une.

Le jeton doit avoir un droit d’écriture : `repo` sur GitHub, `api` sur GitLab, `write:repository` et `write:issue` sur Gitea / Forgejo, et l’écriture sur les pull requests et le dépôt sur Bitbucket. Avec un jeton en lecture seule, ou dans un dépôt archivé, la page explique pourquoi elle ne peut pas écrire.

## Jujutsu (jj)

Les dépôts `.jj` seuls comme les dépôts colocalisés avec `.git` fonctionnent. Installez jj au préalable.

### Basculer entre jj et Git

Le badge **Jujutsu-repo** dans la barre de titre indique que jj est actif. Si Git et jj partagent le même répertoire de travail, choisissez **Ouvrir avec Git** dans le menu du badge. Cliquez ensuite sur **Git-repo** pour revenir à jj. Ce choix est mémorisé pour chaque dépôt. Les dépôts qui ne contiennent que `.jj` utilisent toujours jj.

### Au quotidien

- **Modifications** affiche le commit de la copie de travail `@`. Il n’y a pas d’index. **Modifier la description** change la description, **Commit** termine le changement et en commence un nouveau.
- Au-dessus du diff, **Sélectionner des modifications** permet de déplacer des blocs ou des lignes vers le changement parent, d’en faire un changement distinct ou de les abandonner.
- Dans le menu d’un commit, **Réécrire le changement** propose notamment de rebaser, fusionner, scinder, abandonner, dupliquer et absorber.
- **Signets** remplace Branches et **Journal des opérations** remplace Reflog. Le journal permet d’annuler et de rétablir des opérations.
- Pour publier, créez ou déplacez un signet, choisissez **Pousser le signet**, vérifiez le résultat de la simulation et confirmez l’envoi.

Le menu du badge permet aussi de gérer les espaces de travail, les chemins partiels et les diagnostics de jj. Pour ajouter jj à un dépôt Git, lancez **Configurer jj ici** depuis la palette de commandes.

## Éditeur et recherche

### Éditeur

- `Cmd/Ctrl+P` ouverture rapide, `Cmd/Ctrl+S` enregistrer, `Cmd/Ctrl+W` fermer l’onglet.
- Coloration syntaxique, serveurs de langage (**Paramètres → LSP**), blame, aperçu et édition Markdown.
- Clic droit dans l’arbre pour créer, renommer, supprimer ; glissez pour déplacer.
- Renommer ou déplacer un fichier dans l’arbre met à jour les imports qui le désignent, si un serveur de langage en cours d’exécution le prend en charge.
- L’**enregistrement automatique** enregistre un fichier modifié 3 secondes après la dernière frappe. Désactivez-le ou changez le délai dans **Paramètres → Éditeur**.
- **Formater à l’enregistrement** et **Organiser les imports à l’enregistrement** (**Paramètres → Éditeur**, désactivés au départ) mettent en ordre le fichier que vous enregistrez avec `Cmd/Ctrl+S`. L’enregistrement automatique laisse le texte tel que vous l’avez saisi.
- Choisir une complétion ajoute aussi l’import dont elle a besoin, et **Correction rapide** (clic droit) exécute les commandes propres au serveur de langage, s’il en propose.
- Un clic droit sur un symbole propose **Aller à l’implémentation**, **Aller à la définition du type**, **Rechercher des références** et **Afficher la hiérarchie des appels** (qui l’appelle, et ce qu’il appelle). `Ctrl+Shift+T` trouve par son nom un symbole de n’importe quel fichier. Les raccourcis se changent dans les paramètres.
- Le `.editorconfig` du projet est respecté : indentation et largeur de tabulation pendant la saisie, fins de ligne, espaces en fin de ligne et saut de ligne final à l’enregistrement avec `Cmd/Ctrl+S`.
- Les serveurs de langage (**Paramètres → LSP**) incluent Java (nécessite Java 25), Kotlin (nécessite Java 17), Swift (fourni avec la chaîne d’outils Swift) et Dart (fourni avec le SDK Dart).
- **Mettre le document en forme** dans le menu ; `Cmd/Ctrl+Alt+C` copie une référence de ligne.

### Écrire en Markdown

Ouvrez l’aperçu d’un fichier Markdown et choisissez **Modifier dans l’aperçu Markdown** pour y écrire comme dans un document.

- **Lier un fichier :** tapez `[[` et choisissez l’un des fichiers Markdown du dépôt. Un clic sur le lien l’ouvre. GitHub n’affiche les `[[liens]]` comme liens que dans les wikis.
- **Nommer une personne ou un jour :** tapez `@`. Un auteur dont le compte GitHub n’est pas connu est écrit sans le `@`.
- **Orthographe :** désactivée au départ. Activez **Vérifier l’orthographe** avec l’engrenage de la barre de l’éditeur, ou **Paramètres → Éditeur → Vérifier l’orthographe en Markdown**, et les mots mal orthographiés sont signalés avec les dictionnaires du système ; un clic droit propose des corrections.
- **Exporter en HTML**, dans la barre de l’aperçu, enregistre le document, modifications non enregistrées comprises, en un seul fichier avec ses images locales. Les images hors du dépôt ou d’un dépôt distant ne sont pas incluses.
- **Listes :** un élément est déplacé, copié et supprimé avec ce qu’il contient. `Tab` et `Shift+Tab`, ou un glissement latéral, changent son niveau.
- **Images et fichiers :** déposez-les ou collez-les, plusieurs à la fois, et choisissez de les copier à côté du document ou de les lier là où ils sont.
- **Les tableaux** se trient par colonne depuis le menu du tableau. Laissez le pointeur sur un lien pour voir sa véritable adresse.
- L’aperçu Markdown dessine les diagrammes Mermaid, lit les vidéos et les sons liés par un chemin relatif, replie les sections et permet de choisir la taille de police et la hauteur de ligne.

### Recherche dans le projet

`Cmd/Ctrl+Shift+F` dans l’éditeur, avec les filtres casse, mot entier, expression régulière et dossiers. La recherche utilise Flit, le moteur d’index intégré, qui indexe automatiquement chaque dépôt local. Excluez des dossiers dans **Paramètres → Éditeur**. Les espaces SSH sont aussi indexés : l’index reste sur cet ordinateur et rien n’est installé sur l’hôte.

## Terminal et SSH

### Terminal

`` Ctrl+` `` ou le bouton de la barre d’état. Ancrez-le en bas, à gauche, à droite ou en haut ; utilisez les onglets et les divisions ; `Cmd+F` / `Ctrl+Shift+F` recherche à l’intérieur. Les shells continuent de tourner lorsqu’il est masqué.

Sur la page **Terminaux**, `Cmd+1`–`9` / `Ctrl+1`–`9` mène à un onglet et `Ctrl+1`–`9` / `Alt+1`–`9` à un espace de travail (macOS / autres). Un sous-agent figure sous l’agent qui l’a lancé ; cliquez dessus pour voir son terminal par-dessus la page. La flèche à côté de **+** lance un agent de code dans un nouvel onglet. Épinglez un agent, par l’épingle de sa ligne ou un clic droit, pour le garder en haut. `Cmd`/`Ctrl`+clic sur l’ID d’un terminal dans le texte affiche ce terminal.

Sous macOS, `Cmd+←` / `Cmd+→` va au début ou à la fin de la ligne, `Option+←` / `Option+→` se déplace d’un mot, `Cmd+⌫` efface jusqu’au début et `Option+⌫` un mot. **Paramètres → Terminal → Touche Option** indique si Option est Alt pour les programmes.

### Espaces SSH

Ajoutez un profil avec **SSH ou Docker** sur l’accueil : ssh-agent, clé privée ou mot de passe. Git, fichiers et terminaux s’exécutent sur l’hôte distant. Une nouvelle clé d’hôte doit être confirmée.

Vous pouvez aussi saisir une adresse sur l’accueil : `ssh://user@host/path`, `docker://container/path`, `podman://container/path` ou, sous Windows, `wsl://Ubuntu/path`. La commande `lazygitgo` accepte les mêmes. Pour un hôte sans profil enregistré, le formulaire s’ouvre prérempli.

Un serveur Git privé que seule la machine distante peut joindre fonctionne aussi. Ouvrez **Configuration de Git**, passez à cette machine et choisissez, sous **Hébergement Git**, **Ma configuration enregistrée, depuis cette machine**. Chaque dépôt garde son choix. Les conteneurs et WSL ont la même page.

Un badge SSH portant le nom du profil, à côté du nom du dépôt, indique que vous travaillez sur un hôte distant.

Les serveurs de langage s’y exécutent aussi, par la même connexion, dans les espaces SSH comme dans les conteneurs. lazygitGo les cherche dans le `PATH` de votre shell sur l’hôte ; s’il en manque un, **Télécharger** l’installe dans `~/.local/share/lazygitGo` sur l’hôte. Ceux de Go, npm, Python, Ruby et .NET ont besoin de cet outil sur l’hôte. Les autres sont téléchargés par cet ordinateur, puis envoyés.

### Dépôts dans WSL

Sous Windows, ouvrez un dossier par `\\wsl.localhost\...` comme un dossier local. Git s’exécute alors dans cette distribution, avec son identité, sa signature, ses clés SSH, son gestionnaire d’identifiants et ses hooks. Si c’est lent, l’application propose de l’ouvrir en SSH vers WSL.

## Vue d’ensemble

### Le dépôt

C’est la page sur laquelle un dépôt s’ouvre par défaut. Ses cartes montrent les contributeurs, un an d’activité des commits, les langages, l’arbre de travail, les derniers commits, l’état des branches (fusionnées, obsolètes, très en retard), l’écart d’une branche avec son amont et l’activité récente.

### Plusieurs dépôts

Sur l’accueil, **Atelier** liste vos dépôts avec leurs arbres de travail et leurs branches ; sa **Chronologie** réunit leurs commits récents. Rien n’est récupéré depuis les dépôts distants.

## Hooks

Un hook est une vérification que l'application lance **avant** un push, un commit ou la suppression d'une branche, pour repérer une erreur tant qu'elle est encore facile à corriger. Ils se trouvent dans **Paramètres → Hooks**.

Les hooks vérifient ce qui est fait dans cette application. Les push et commits faits avec `git` en ligne de commande ne sont vérifiés que si vous installez les hooks Git (plus bas). **Exécuter les hooks** les désactive tous d'un coup sans les supprimer.

### Quand ils s'exécutent et ce qu'ils font

| Étape | Ce qu'ils lisent |
| --- | --- |
| Avant un push | Les commits à envoyer, leurs changements, la branche et le dépôt distant |
| Avant un commit | Les changements indexés et le message que vous validez |
| Avant la suppression d'une branche | Le nom de la branche et les commits qu'aucun dépôt distant n'a |

Quand un hook trouve quelque chose, sa **gravité** décide de la suite :

- **Notifier** : affiche ce qui a été trouvé et laisse l'action se poursuivre.
- **Demander d'abord** : retient l'action jusqu'à votre confirmation.
- **Bloquer** : arrête l'action tant que le hook n'est pas désactivé ou que la cause n'a pas disparu.

Un hook peut être limité à certaines branches ou à certains dépôts distants avec des globs comme `release/*`.

### Ajouter un hook

Choisissez **Ajouter un hook**, puis une vérification intégrée pour l'étape, ou **Vos propres règles** pour partir de zéro. Les vérifications intégrées couvrent notamment : auteurs et co-auteurs d'un push, commits sous une autre adresse e-mail, branches protégées (`main`, `master`, `release/*` par défaut), commits inachevés (`wip`, `fixup!`, `do not push`), format du message, trop de commits, dépôt distant en avance, secrets et fichiers de clés, marqueurs de conflit, restes de débogage, fichiers interdits, fichiers et changements volumineux, HEAD détaché et travail non publié sur une branche sur le point d'être supprimée.

Chaque préréglage a quelques champs, comme les motifs de branche ou la taille de fichier maximale. Sous le formulaire, un hook n'est qu'une liste de **règles** : un préréglage peut donc être modifié plus loin.

### Écrire ses propres règles

Une règle lit une partie du push ou du commit et teste chaque élément lu avec un seul moyen de correspondance :

| Correspondance | À utiliser pour |
| --- | --- |
| Regex | Trouver un motif n'importe où dans le texte |
| Glob | Faire correspondre des chemins ou des noms ; `*` traverse les dossiers, `?` est un caractère |
| Mots | Trouver des mots, sans tenir compte de la casse |
| Expression | Tester des faits comme `total > 20 && !newBranch` ou `size > 5 * MB` |
| Commande | Lancer votre propre commande shell à la racine du dépôt |

Ce qu'une règle peut lire : objets, corps ou messages entiers des commits, e-mails de l'auteur et du committer, la branche et la branche distante, votre e-mail Git, lignes ajoutées, chemins des fichiers modifiés, ou personnes. **Non** signale ce qui ne correspond *pas* : « chaque objet doit correspondre » s'écrit donc avec une regex et **Non**. Une règle peut avoir son propre message (`{count}` est le nombre de correspondances) et sa propre gravité.

Les clés, les jetons et les fichiers à ne pas committer sont cherchés dans **chaque commit** d'un push, car le dépôt distant garde un commit même si un suivant l'annule. Vos propres règles peuvent faire de même en lisant `history-lines` ou `history-paths`. Quand les changements sont trop volumineux pour être lus en entier, le hook le signale et demande au lieu de laisser passer.

Une règle **Commande** s'exécute à la racine du dépôt. Le code de sortie 0 réussit ; tout autre code, ou un dépassement du temps, utilise la gravité du hook. Elle reçoit les faits dans des variables `LAZYGITGO_*` et en JSON sur l'entrée standard (commits avec leurs messages, fichiers modifiés et lignes ajoutées compris), et elle est arrêtée au bout de 30 secondes sauf si vous fixez une durée (600 au plus).

L'onglet **JSON** montre tout le hook sous forme de texte, à modifier ou à coller. Il n'est appliqué que s'il est valide.

### Les exécuter aussi dans Git

Git a ses propres hooks, qui s'exécutent à chaque `git commit` et `git push`, quel que soit celui qui les tape : vous, un script ou un agent. **Hooks Git**, sur la page Hooks, y installe les hooks de lazygitGo, dans ce dépôt, pour que ces commandes soient vérifiées aussi. Rien n'est écrit avant votre confirmation, et la fenêtre liste ce qui passe dans Git et ce qui reste derrière.

- Un push est vérifié par le `pre-push` de Git, et un commit par `commit-msg`, qui voit à la fois le message et les changements indexés.
- Chaque hook a ses propres boutons **Installer dans Git** et **Retirer de Git**, et une étiquette : **Dans Git**, **Certains dans Git**, **Peut fonctionner dans Git** (pas encore installé) ou **App seulement**. Git n'a pas de hook pour supprimer une branche, donc ces hooks ne fonctionnent que dans lazygitGo. Le panneau compte seulement les hooks de lazygitGo qui sont dans Git ; les autres fichiers de hook ne sont pas signalés.
- Après l'écriture des fichiers, lazygitGo lance chacun comme le ferait Git. Si un fichier n'atteint pas l'application, il est retiré et vous en êtes informé.
- Les commits et pushs faits dans lazygitGo sont jugés par l'application elle-même, donc Git ne demande pas deux fois. Les exécutions en ligne de commande apparaissent dans l'onglet **Hooks** du journal des commandes sous *Commit Git* et *Push Git*.
- Un hook qui ne fait que demander a besoin de quelqu'un au terminal pour répondre ; sans personne, il arrête le commit ou le push. Définissez `LAZYGITGO_HOOKS=allow-warnings` pour laisser passer ces hooks.
- Les commits faits pendant un rebase, une fusion ou un cherry-pick, et les pushs de tags ou de suppressions, ne sont pas vérifiés. `--no-verify` saute les hooks, comme tout hook Git : protégez aussi les branches importantes côté serveur.
- lazygitGo ne remplace jamais un fichier de hook écrit par quelqu'un d'autre, et n'écrit pas là où pointe `core.hooksPath`. Si lazygitGo est déplacé ou supprimé, les fichiers ne font rien tant que vous ne réinstallez pas. Ils ne valent que pour les dépôts locaux, pas pour les espaces SSH.

### Tester, partager et écrire avec une IA

- **Tester les hooks** exécute les hooks activés sur la branche extraite et montre ce qu'ils diraient.
- **Copier les hooks** et **Importer des hooks** déplacent des hooks d'un ordinateur à l'autre en JSON. Les hooks importés sont d'abord vérifiés, puis ajoutés.
- **Copier le prompt IA** copie un prompt qui apprend à une IA tous les champs, cibles et exemples. Ajoutez ce que vous voulez vérifier, puis collez le JSON de l'IA dans **Importer des hooks**.
- **Réinitialiser les hooks** revient aux hooks intégrés et retire ceux que vous avez ajoutés.

Ce que chaque hook a fait (réussi, trouvé, demandé, bloqué) figure dans le journal des commandes, sous **Hooks**.

## Paramètres

`Ctrl+,` ou le bouton de la barre de titre.

| Page | Contenu |
| --- | --- |
| Apparence | Thème, couleur d’accentuation, langue de l’interface, fond d’accueil |
| Typographie | Polices, tailles, espacement, rayon |
| Comportement | Affichage des diffs, récupération en arrière-plan, raccourcis |
| Éditeur | Intégré ou externe, enregistrement automatique |
| LSP | Serveurs de langage |
| Espace de travail | Pages et leur ordre, boutons de la barre d’outils, position du terminal, page de démarrage |
| Cache | Index de recherche et avatars |
| Commandes | Commandes personnelles |
| Identités Git | Noms et e-mails par dossier ou serveur |
| Profils SSH | Connexions |
| Hooks | Vérifications avant push, commits et suppressions de branche |
| Mises à jour | Version et mises à jour |

Les **commandes personnalisées** remplacent `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` et d’autres variables, et peuvent avoir des raccourcis.

Si un très gros dépôt est lent, lancez **Optimiser les performances du dépôt** depuis la palette de commandes.

**Bilan de santé du dépôt**, sur la carte Arbre de travail de la **Vue d’ensemble** et dans la palette de commandes, indique la place prise par l’historique, ses fichiers volumineux, les commits absents de tout dépôt distant, les arbres de travail sans dossier, les branches dont la branche distante a été supprimée et les vieux stashes. Rien n’est modifié ; chaque ligne mène à la page qui s’en occupe.

### Créer et tester son propre effet d’arrière-plan

**Paramètres → Apparence → Effet d’arrière-plan → Personnaliser** ouvre l’éditeur. Collez le code d’un effet, ou cliquez sur **Voir l’invite pour l’IA**, ajoutez à la fin ce que vous voulez, donnez-la à un assistant et collez toute sa réponse. Le code est vérifié dès que vous arrêtez d’écrire.

Testez-le dans l’aperçu avant de le garder :

1. **Les deux thèmes** : passez de **Clair** à **Sombre**. Les couleurs qui brillent la nuit sont souvent trop pâles le jour.
2. **Le temps** : **+10 s** et **+1 min** avancent pour voir la suite. Le nombre dans le coin est le `Time` que voit votre code.
3. **Vitesse et quantité** : essayez le minimum et le maximum, car on peut les régler ensuite dans les paramètres.
4. **La netteté** : la ligne sous **Il fonctionne** dit à quel point il sera net dans votre fenêtre. L’aperçu est plus petit, donc un effet lourd y paraît plus net.
5. **Toute la fenêtre** : le bouton à côté de **Sombre** montre l’effet en plein écran ; `Escape` ramène au dialogue. Puis cliquez sur **Enregistrer et utiliser** et regardez l’Accueil. Le crayon à côté de l’effet ramène au code.

**Beaucoup de choses dans une image** : mettez tout ce qui ne bouge jamais, comme le sol, les maisons et les arbres, dans `func Still(pos vec2) vec4`. Elle est dessinée une fois et gardée, et peut donc demander bien plus de travail. `Effect` ne dessine par-dessus que ce qui bouge. `Still` ne peut pas utiliser `Time`.

**Deux sortes de code** : un shader calcule la couleur de chaque pixel, pour la lumière, les nuages et l’eau. Un dessin, qui commence par `import "draw"`, peint des formes, des personnages et des images en Go ordinaire, pour des paysages, des bâtiments et des gens qui ont une histoire. Au-dessus du prompt, vous choisissez lequel demander.

**Partir d’un grand exemple** : avec un éditeur vide, appuyez sur **Contrée médiévale**. Vous recevez l’effet de l’application en entier, dans un seul fichier qui dessine exactement la même chose, à modifier à votre guise.

**Est-ce sûr ?** Le code tourne dans un bac à sable : il ne peut que dessiner et calculer, pas lire de fichiers, utiliser le réseau ni lancer quoi que ce soit. Son temps et sa mémoire sont limités pour chaque image, et il est d’abord essayé dans un processus à part. Celui qui dépasse une limite est désactivé, et l’application continue.

| Message | Que faire |
| --- | --- |
| Une ligne est marquée | Corrigez-la, ou copiez l’invite de correction et envoyez-la à l’assistant |
| L’effet paraît flou | Déplacez ce qui ne bouge pas dans `Still`, ou utilisez **Copier une invite pour le rendre plus net** |
| La compilation a pris trop de temps | Cliquez sur **Réessayer** si l’ordinateur était occupé ; sinon, utilisez moins de boucles et des listes plus courtes |
| Clignotements | Ralentissez les changements de lumière. Un clignotement rapide peut provoquer des crises |

## Questions fréquentes

**Pourquoi une action a-t-elle échoué ?** Cliquez sur la ligne rouge dans la barre d’état, ou ouvrez le journal des commandes avec `Ctrl+L`.

**Un raccourci ne répond pas ?** Vérifiez qu’aucun champ de texte n’a le focus, appuyez sur `?` pour voir les touches du panneau, et vérifiez que les raccourcis sont activés dans les paramètres.

**Une page ou un bouton a disparu ?** Restaurez-les dans **Paramètres → Espace de travail** ; pour les boutons de la barre d’état, utilisez aussi le clic droit.

**La page Pull Request demande une configuration ?** Ce n’est pas une panne : configurez un compte d’hébergement Git.

**L’application a planté ou affiche un problème inattendu ?** Choisissez **Paramètres → Mises à jour → Exporter le diagnostic**, ou lancez-le depuis la palette de commandes. Un fichier texte réunit les journaux de plantage et les versions. Rien n’est envoyé : relisez-le, puis joignez-le à un ticket.

**macOS dit que l’application est endommagée ?** Elle n’est pas encore notarisée. Placez-la dans Applications puis **Ouvrir quand même** dans **Réglages Système → Confidentialité et sécurité**.
