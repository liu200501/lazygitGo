## Points forts

Voici les fonctionnalités à retenir. Les chapitres suivants en donnent le détail.

### L’historique de ces seules lignes

Dans l’**Éditeur**, sélectionnez quelques lignes, faites un clic droit et choisissez **Historique de ces lignes**. Seuls les commits qui les ont modifiées apparaissent, avec le détail des modifications. C’est plus rapide qu’un blame du fichier entier pour comprendre pourquoi ce code est ainsi.

### Indexer et abandonner ligne par ligne

Cliquez sur les numéros de ligne du diff pour indexer, abandonner ou copier uniquement les lignes choisies. Vous pouvez ainsi faire de deux modifications indépendantes deux commits bien nets.

### Modifier dans le diff

Vous repérez une erreur pendant la relecture ? Corrigez-la directement dans le diff et appuyez sur `Cmd/Ctrl+S`.

### Connaître les conflits avant de fusionner

La boîte de dialogue de fusion indique les fichiers qui seraient en conflit sans modifier l’arbre de travail.

### Commit sur la mauvaise branche

Faites un clic droit sur la branche actuelle et choisissez **Déplacer les commits non poussés vers une nouvelle branche**.

### Annuler ses erreurs

`z` annule, `Z` rétablit. Quand le **Journal de sécurité** est activé, les abandons, resets et rebases conservent des points de restauration.

### Une palette pour tout

Appuyez sur `Cmd/Ctrl+Shift+P` pour rechercher des commandes, des branches, des commits, des fichiers et des dépôts.

### Chercher dans le code modifié

**Rechercher dans les changements de code** trouve le commit qui a ajouté ou retiré du code.

### Patchs sur mesure

Extrayez des fichiers, des blocs ou des lignes de n’importe quel commit antérieur sans réécrire l’historique.

### Alertes en cas de données sensibles ou de fichiers volumineux

Les clés privées, les jetons, les fichiers `.env` ou les fichiers de plus de 10 Mo sont signalés avant le commit.

### Plusieurs choses à la fois

Les **arbres de travail** permettent d’extraire plusieurs branches côte à côte ; les **tâches d’agent** en attribuent un à chaque agent de code.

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
| Travailler sur un hôte Linux distant | Sur l’accueil, cliquez sur **Se connecter en SSH**, puis choisissez ou modifiez un profil |
| Suivre plusieurs dépôts | **Vue d’ensemble** sur l’accueil |
| Ouvrir depuis un terminal système | `lazygitGo .` ou `lazygitGo "path/to/repository"` |

Activez **Reprendre mon espace de travail** dans **Paramètres → Comportement** pour retrouver, à la réouverture de chaque dépôt, la dernière page consultée, ses filtres, la sélection et la position de défilement.

Sur macOS, si la commande `lazygitGo` manque, lancez **Installer la commande de terminal lazygitGo** depuis la palette de commandes.

### Trois entrées à retenir

1. **Palette de commandes** `Cmd/Ctrl+Shift+P` : presque tout y est.
2. **Menus contextuels** (clavier : `Shift+F10`) : fichiers, commits et branches ont chacun le leur.
3. **Liste des raccourcis** `F1` : complète, avec recherche. `?` se limite à la page courante.

## La fenêtre

### Barre de titre

Le nom du dépôt, la branche et l’état, avec les boutons de la palette de commandes, Récupérer, Pull, Pousser, actualiser, éditeur externe, thème et paramètres. Sans dépôt distant, Pull et Pousser sont désactivés ; ajoutez-en un dans la section des dépôts distants de la page Branches.

### Barre latérale

Elle donne accès à Vue d’ensemble, Éditeur, Modifications, Historique, Graphe, Branches, Stash, Étiquettes, Arbres de travail, Sous-modules, Journal des références, Comparer les références et Pull Request.

- Les touches `1`–`9` et `0` y mènent.
- Choisissez les pages qui s’affichent dans **Paramètres → Espace de travail → Sections de l’espace de travail**. Les **tâches d’agent** sont masquées par défaut.

### Barre d’état

- À gauche, cliquez sur le badge du dossier pour copier le chemin du dépôt. Survolez un chemin abrégé pour le voir en entier. En cas d’échec, cliquez sur le résumé de l’erreur pour afficher la sortie complète.
- À droite : les ressources et les tâches en cours, puis le terminal, l’activité et la récupération, les réglages de l’hébergement Git, les raccourcis, la documentation (la boussole) et le journal des commandes.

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
| `~` | Dépôts récents |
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

Si les changements indexés ressemblent à une clé ou à un jeton, incluent un `.env` ou un fichier de plus de 10 Mo, une confirmation vous est demandée avant le commit.

## Historique et graphe

- **Historique** : les commits de la branche courante, leurs fichiers et diffs.
- **Graphe** : le graphe des branches, pour la branche courante ou toutes les branches.

Les fichiers ouverts restent en onglets au-dessus du diff : un clic affiche un aperçu, un double-clic le conserve. **Mode zen**, le bouton en haut à droite du diff, l’affiche seul dans une grande fenêtre. Désactivez **Paramètres → Comportement → Afficher les onglets au-dessus des diffs** pour gagner de la place.

Filtrez les commits par message, auteur, branche et chemin. Conservez vos critères habituels dans **Filtres enregistrés**. Avec **Rechercher dans les changements de code**, recherchez directement dans le code ajouté ou supprimé.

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

### Bisect

Faites un clic droit sur un commit qui présente le problème et indiquez une révision qui fonctionne. Marquez chaque commit testé **Bon** (`g`), **Mauvais** (`b`) ou **Ignorer** (`k`) ; `R` réinitialise.

Pour automatiser les tests, saisissez une commande dans **Commande de test** et cliquez sur **Exécuter les tests**. Le code de sortie 0 indique un bon commit, 1–124 un mauvais commit et 125 un commit à ignorer. Tout autre code arrête les tests. La commande s’exécute à la racine du dépôt à chaque extraction. N’utilisez que des commandes de confiance.

### Patch sur mesure

`Ctrl+B` sur un commit ou un fichier de l’historique l’ajoute au patch personnalisé. `B` permet de le vérifier ; exportez-le, appliquez-le à l’arbre de travail ou envoyez-le vers un autre arbre de travail. L’historique n’est pas réécrit.

### Comparer deux révisions

Ouvrez **Comparer les références** (ou appuyez sur `W`) et choisissez deux branches, étiquettes ou commits.

### Historique de fichiers et de lignes

Le menu d’un fichier propose l’historique et le blame. Dans l’éditeur, sélectionnez des lignes, faites un clic droit et choisissez **Historique de ces lignes**.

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

La fusion peut être par défaut, en fast-forward seul, avec un commit de fusion ou en squash. Avant de confirmer, la boîte de dialogue indique si un fast-forward est possible et quels fichiers entreraient en conflit (Git 2.38 ou ultérieur).

Le menu contextuel d’une branche propose aussi les actions suivantes.

- Si vous avez effectué un commit sur la mauvaise branche, choisissez **Déplacer les commits non poussés vers une nouvelle branche** sur la branche actuelle.
- **Rebaser sur la dernière version (avec sauvegarde)** sauvegarde la branche actuelle et la rebase sur le dernier commit de sa branche de base.
- **Sauvegarde** crée une copie de la branche sous un autre nom sans changer de branche.

En haut de la liste, **Sélectionner plusieurs branches** permet de supprimer plusieurs branches locales ou distantes à la fois. Avec **Synchroniser la pile de branches**, vous pouvez prévisualiser les mises à jour des branches empilées et les appliquer ensemble. Si une branche amont disparaît, l’option **Supprimer les branches dont la branche amont a disparu** apparaît.

### Dépôts distants

Dans **Branches**, le bouton à côté de **Distant** permet d’ajouter un dépôt distant. Le menu `⋯` permet de récupérer ses modifications, de le modifier, de l’ouvrir ou de le retirer.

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

## Annuler et récupérer

- **Annuler / rétablir** : `z` / `Z` pour la dernière opération Git réversible. Dans un dépôt jj, utilisez **Annuler** et **Rétablir** dans le **Journal des opérations**.
- **Journal des références** : consultez les états antérieurs ; créez une branche, extrayez ou réinitialisez à partir de ceux-ci.
- **Journal de sécurité** : des points de restauration sont créés autour des commits, fusions, abandons, resets, etc., et chacun peut être annulé. Désactivé par défaut ; activez-le dans **Activité et récupération** ou les paramètres.

L’annulation est refusée si le dépôt a changé depuis, afin de ne pas écraser le travail plus récent.

Le **journal des commandes** (`Ctrl+L`) enregistre chaque commande Git et sa sortie. Le **centre d’activité** (`Cmd/Ctrl+Shift+A`) rassemble les commandes, tâches et notifications de tous les dépôts.

## Pull requests

GitHub, GitLab, Bitbucket et Gitea / Forgejo, serveurs auto-hébergés compris.

1. Dans **Paramètres de l’hébergeur Git** (barre d’état), indiquez le serveur, le projet et le jeton. Les jetons sont conservés dans le trousseau du système. GitHub et GitLab peuvent réutiliser votre connexion `gh` / `glab`.
2. Ouvrez **Pull Request** dans la barre latérale pour filtrer les requêtes et lire leurs discussions, diffs et vérifications.
3. `Shift+G` sur une branche ouvre sa pull request dans le navigateur.

Dans l’application, il s’agit surtout de lecture et de relecture.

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
- **Mettre le document en forme** dans le menu ; `Cmd/Ctrl+Alt+C` copie une référence de ligne.

### Recherche dans le projet

`Cmd/Ctrl+Shift+F` dans l’éditeur, avec les filtres casse, mot entier, expression régulière et dossiers. Les dépôts locaux sont indexés par Zoekt par défaut ; désactivez cette indexation ou excluez des dossiers dans **Paramètres → Éditeur**.

## Terminal et SSH

### Terminal

`` Ctrl+` `` ou le bouton de la barre d’état. Ancrez-le en bas, à gauche, à droite ou en haut ; utilisez les onglets et les divisions ; `Ctrl+F` recherche à l’intérieur. Les shells continuent de tourner lorsqu’il est masqué.

### Espaces SSH

Ajoutez un profil avec **Se connecter en SSH** sur l’accueil : ssh-agent, clé privée ou mot de passe. Git, fichiers, recherche et terminaux s’exécutent sur l’hôte distant. Une nouvelle clé d’hôte doit être confirmée.

## Tâches d’agent

Un arbre de travail par agent de code.

1. Affichez **Tâches d’agent** dans **Paramètres → Espace de travail → Sections de l’espace de travail**.
2. `n` crée une tâche, `r` la lance ou la reprend, `o` ouvre son arbre de travail.
3. Relisez les changements dans l’application.

Une CLI et une RPC locales sont disponibles pour l’automatisation.

## Vue d’ensemble

### Le dépôt

La première page de la barre latérale répond à la question « qu’y a-t-il à faire ? » : éléments en attente, état de l’arbre de travail, contributeurs, carte de chaleur des commits, modifications de code et santé des branches (fusionnées, obsolètes, très en retard).

### Plusieurs dépôts

Sur l’accueil, **Vue d’ensemble** affiche ensemble les commits récents de plusieurs dépôts. Elle ne fait que lire : rien n’est modifié ni récupéré.

## Paramètres

`Ctrl+,` ou le bouton de la barre de titre.

| Page | Contenu |
| --- | --- |
| Apparence | Thème, couleur d’accentuation, langue de l’interface, fond d’accueil |
| Typographie | Polices, tailles, espacement, rayon |
| Comportement | Affichage des diffs, récupération en arrière-plan, raccourcis |
| Éditeur | Intégré ou externe |
| LSP | Serveurs de langage |
| Espace de travail | Pages et leur ordre, boutons de la barre d’outils, position du terminal, page de démarrage |
| Cache | Index de recherche et avatars |
| Commandes | Commandes personnelles |
| Profils SSH | Connexions |
| Mises à jour | Version et mises à jour |

Les **commandes personnalisées** remplacent `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` et d’autres variables, et peuvent avoir des raccourcis.

Si un très gros dépôt est lent, lancez **Optimiser les performances du dépôt** depuis la palette de commandes.

## Questions fréquentes

**Pourquoi une action a-t-elle échoué ?** Cliquez sur la ligne rouge dans la barre d’état, ou ouvrez le journal des commandes avec `Ctrl+L`.

**Un raccourci ne répond pas ?** Vérifiez qu’aucun champ de texte n’a le focus, appuyez sur `?` pour voir les touches du panneau, et vérifiez que les raccourcis sont activés dans les paramètres.

**Une page ou un bouton a disparu ?** Restaurez-les dans **Paramètres → Espace de travail** ; pour les boutons de la barre d’état, utilisez aussi le clic droit.

**La page Pull Request demande une configuration ?** Ce n’est pas une panne : configurez un compte d’hébergement Git.

**macOS dit que l’application est endommagée ?** Elle n’est pas encore notarisée. Placez-la dans Applications puis **Ouvrir quand même** dans **Réglages Système → Confidentialité et sécurité**.
