## Pour commencer

### Ce qui change par rapport à Git

| Avec Git | Avec jj |
| --- | --- |
| On indexe les fichiers, puis on valide. | Pas d’index. La copie de travail est déjà un changement, noté **@**. |
| Les branches avancent d’elles-mêmes. | Les **signets** n’avancent pas lors d’un commit. Vous devez les déplacer vous-même. |
| Reflog | **Journal des opérations** : chaque opération peut être annulée. |
| Hash du commit | Un **identifiant de changement** qui ne varie pas quand le changement est réécrit. |

L’insigne **Jujutsu-repo** dans la barre de titre indique que jj lit le dépôt. Installez jj au préalable.

### Une séance type

1. Modifiez des fichiers. Ils apparaissent dans **Modifications** ; jj les a déjà enregistrés dans **@**.
2. Écrivez ce que vous faites et cliquez sur **Modifier la description** (`jj describe`).
3. Une fois le travail terminé, cliquez sur **Commit** (`jj commit`). jj crée un changement vide au-dessus de celui que vous venez de terminer.
4. Dans **Historique**, faites un clic droit sur le changement que vous venez de terminer, sous **@**. Choisissez **Déplacer un signet ici**, puis sélectionnez votre signet. Pour en créer un, choisissez **Créer un signet**.
5. Dans **Signets**, faites un clic droit sur le signet, choisissez **Pousser le signet**, puis sélectionnez le dépôt distant.

Vous avez changé d’avis ? Ouvrez le **Journal des opérations** et cliquez sur **Annuler**.

## Travailler sur un changement

### Décrire et valider

**Modifications** montre le changement de la copie de travail. La description peut avoir un corps.

- **Modifier la description** la met à jour sans quitter le changement.
- **Commit** termine le changement et en commence un autre.
- Pour ne valider qu’un seul fichier, faites un clic droit et choisissez **Valider uniquement ce fichier**. Les autres modifications passent au changement suivant.

Si la copie de travail change alors que vous avez un brouillon, choisissez **Utiliser le brouillon pour la modification actuelle** ou **Réinitialiser**.

### Déplacer, séparer ou retirer une partie

Ouvrez le diff d’un fichier, cliquez sur **Sélectionner des modifications** et choisissez un bloc ou quelques lignes :

- **Déplacer** intègre la sélection au changement situé juste en dessous (`jj squash`).
- **Séparer** crée à partir de la sélection un changement distinct avec sa propre description (`jj split`).
- **Abandonner** supprime les modifications sélectionnées. Pour les récupérer, cliquez sur **Annuler** dans le journal des opérations.

Indisponible pour les fichiers renommés ou en conflit, et par SSH.

### Commencer ou modifier un autre changement

Clic droit sur un commit dans **Historique** ou **Graphe** :

- **Créer une modification par-dessus** (`jj new`)
- **Modifier ce changement** en fait la copie de travail (`jj edit`)
- **Modifier la description**
- **Insérer une modification avant** ou **Insérer une modification après** au milieu d’une chaîne

## Réécrire l’historique

### Réécrire le changement

Clic droit sur un commit, puis **Réécrire le changement**. Chaque choix montre ce qu’il touchera avant confirmation.

| Action | Effet |
| --- | --- |
| **Rebaser le changement** | Le déplace sur un autre ; **Déplacer aussi les descendants** emporte ce qui est au-dessus. |
| **Fusionner dans le parent** | L’intègre au changement du dessous. |
| **Scinder le changement** | Le coupe en deux, par fichier. |
| **Restaurer des fichiers du parent** | Remet les fichiers choisis à la version du parent. |
| **Abandonner le changement** | Le supprime ; ses descendants sont rattachés à son parent. |
| **Dupliquer le changement** | Le copie. |
| **Absorber dans les ancêtres** | Porte chaque retouche dans le changement qui a écrit ces lignes en dernier. |
| **Simplifier les parents** | Retire les parents superflus d’une fusion. |

Le **Journal d’évolution** liste les versions précédentes. Les changements immuables ne se réécrivent pas.

### Paralléliser

Sélectionnez plusieurs commits puis **Actions groupées → Paralléliser** pour en faire des frères plutôt qu’une chaîne.

### Annuler et revenir en arrière

Le **Journal des opérations** remplace le reflog. Sélectionnez une ligne pour voir le dépôt à ce moment-là.

- **Annuler** et **Rétablir** parcourent les dernières opérations.
- Clic droit sur une opération, **Annuler cette opération** : seul son effet est défait.
- **Restaurer le dépôt à ce point** ramène tout à cet instant.

## Signets et partage

### Récupérer le travail des autres

Cliquez sur **Récupérer** (`jj git fetch`). Sur un signet distant, clic droit : **Suivre le signet** ou **Ne plus suivre le signet**.

### Déplacer et pousser un signet

- Sur un commit : **Créer un signet** ou **Déplacer un signet ici**.
- Sur un signet : **Avancer le signet vers @** ou **Déplacer le signet vers @**. Juste après avoir cliqué sur **Commit**, **@** désigne un changement vide sans description que jj ne poussera pas. Choisissez **Déplacer un signet ici** sur le changement que vous venez de terminer.
- Pour publier : clic droit, **Pousser le signet**, puis le dépôt distant. La boîte de dialogue affiche d’abord le résultat de la simulation ; vérifiez les commits ajoutés ou retirés.

Un signet en conflit propose **Choisir la cible du signet**.

### Supprimer ou oublier

- **Supprimer le signet** supprime aussi le signet distant suivi au prochain envoi.
- **Oublier le signet** ne le retire qu’en local.
- **Renommer le signet** change son nom.

## Conflits

### Résoudre un changement en conflit

jj enregistre les conflits dans le changement sans s’arrêter : vous pouvez continuer et les résoudre plus tard. Les fichiers en conflit sont signalés dans **Modifications**. Un clic droit permet de modifier les marqueurs, de garder un côté ou de lancer l’outil de fusion défini dans `ui.merge-editor`.

## Espaces de travail et fichiers

### Espaces de travail

L’insigne **Jujutsu-repo** ouvre un menu : **Ajouter un espace de travail**, **Ouvrir dans un nouvel onglet**, **Oublier l’espace de travail** (les fichiers restent sur le disque). Si un autre espace de travail a réécrit votre changement, choisissez **Actualiser la copie de travail périmée**.

### Fichiers

- L’option **Chemins partiels**, dans le menu de l’insigne, choisit ce que conserve la copie de travail.
- **Ne plus suivre** sur un fichier modifié fonctionne pour les fichiers correspondant à une règle d’exclusion.
- **Suivre le fichier** sur un fichier ignoré dans l’**Éditeur** lance son suivi.
- Le message **Avertissement de jj** indique que jj a ignoré un fichier, par exemple un nouveau fichier très volumineux. Le commit peut réussir sans inclure ce fichier.

## Git et jj ensemble

### Passer de l’un à l’autre

Dans un dépôt avec `.jj` et `.git`, choisissez **Ouvrir avec Git** dans le menu de l’insigne ; l’insigne devient **Git-repo**, qui permet de revenir à jj. jj laisse HEAD détaché : extrayez une branche avant de valider avec Git, et résolvez dans jj les conflits de jj. Un dépôt avec seulement `.jj` utilise toujours jj.

### Activer jj dans un dépôt Git

Exécutez **Configurer jj ici** dans la palette de commandes ou cochez **Configurer jj à côté de Git** dans le formulaire de clonage.

### Ce qui diffère

**Stash**, **Arbres de travail**, **Sous-modules** et **Pull Request** sont masqués, et les écritures Git sur les branches et l’index sont désactivées. Les étiquettes restent utilisables. Par SSH, seuls les dépôts qui ont aussi `.git` s’ouvrent avec jj. **Diagnostic jj**, dans le menu de l’insigne, montre la version et les réglages sur lesquels l’application s’appuie.
