# AGENTS.md : Notium BG

Consignes pour tout assistant de code (Qwen Code, Claude Code…) qui travaille dans ce dépôt. Elles sont valables pour toutes les tâches.

- **Les documents de conception sont privés** : ils sont dans le dépôt privé [notium-docs](https://github.com/notium/notium-docs), dossier `notium-bg-docs/`, alors que ce dépôt-ci est public. Ne jamais y recopier leur contenu, y compris dans une pull request. Sur le poste de Bertrand, `notium-docs` est cloné à côté de ce dépôt : `../notium-docs/notium-bg-docs/`. Sans accès à `notium-docs`, demander à Bertrand le document utile. Ne pas recréer de dossier `docs/` ici.
- État du projet et travaux ouverts : `PASSATION.md`, dans `notium-bg-docs/`. À lire au début d'une reprise.
- Règles de fonctionnement et critères d'acceptation `CA-BG-…` : `CONCEPTION.md`, au même endroit. À lire avant de toucher à `internal/service`, `internal/voicenotes`, `internal/gitrepo` ou `internal/transcribe`.
- Installation et utilisation : [README.md](README.md).

## Le projet en bref

Notium BG est un service pour Linux et Windows, écrit en Go. Il clone le dépôt Git des notes de [Notium](https://github.com/notium/notium), transcrit en local les notes vocales (whisper.cpp, français ou anglais), puis ajoute le texte en citation dans la note, par un commit. Une fenêtre Fyne montre l'état des transcriptions.

## Travailler avec Bertrand

- Bertrand est product manager : il décide du fonctionnel, pas du détail technique. Répondre **en français**, avec des phrases simples, le résultat d'abord.
- Code, commentaires, commits et documentation sont **en français**. Les textes de la fenêtre sont **en français et en anglais**, côte à côte dans `l.T("…", "…")` ; un texte que le service écrit pour la fenêtre reste en français et se traduit dans `internal/gui/service_text.go`. Les identifiants Go sont en anglais.
- Quand une demande est ambiguë et change le comportement vu par l'utilisateur, poser la question avec des options et une recommandation. Sinon, choisir et le dire.
- Dire franchement ce qui n'a pas été vérifié. Ne jamais écrire qu'un test passe sans l'avoir lancé.

## Règles à ne jamais enfreindre

1. **Ne rien perdre dans les notes.** Notium BG ajoute des lignes ; il n'en modifie ni n'en retire aucune (CA-BG-3).
2. **Ne jamais réécrire une citation** que l'utilisateur a corrigée ou effacée. Si `<nom>.transcript.json` existe, l'enregistrement n'est plus transcrit (CA-BG-2).
3. **Ne jamais fusionner soi-même** un contenu d'utilisateur. Envoi refusé : abandonner le commit local et recommencer sur la dernière version distante (CA-BG-6).
4. **Vie privée.** Le journal ne contient jamais de texte transcrit, de contenu ni de nom de note (CA-BG-9). Une erreur passe par `journal.DescribeError`. La sortie de git (`gitrepo.Error.Output`) s'affiche dans la fenêtre ou le terminal, jamais dans le journal.
5. **Tout reste local.** Aucun service web de transcription, aucun envoi de diagnostic.
6. **Fidélité.** Ne pas reformuler ni « nettoyer » une transcription avec un modèle de langue.
7. **Ne pas utiliser le vrai dépôt des notes** pour un essai. Les tests créent des dépôts temporaires avec `internal/gitrepo/gittest`.
8. **Pas de code copié** d'un autre projet sans licence compatible CeCILL v2.1, revue et tracée dans le SBOM.

## Préparer l'environnement

```sh
sudo apt install git cmake gcc g++ libgl1-mesa-dev libx11-dev libxcursor-dev libxrandr-dev \
  libxinerama-dev libxi-dev libxxf86vm-dev libwayland-dev libxkbcommon-dev
tool/deps/build.sh          # libopus et whisper.cpp, environ une minute ; à refaire si deps.lock change
```

Go : la version exacte est dans `go.mod` ; un Go plus ancien (1.21 ou plus) la télécharge avec `export GOTOOLCHAIN=auto`. Pour la carte graphique, ajouter `libvulkan-dev glslc spirv-headers` et lancer `GPU=vulkan tool/deps/build.sh`.

## Commandes

Chaque nouveau terminal commence par `source tool/deps/env.sh`, sinon la compilation cgo échoue (`opus.h` ou `whisper.h` introuvable).

```sh
source tool/deps/env.sh
go test ./internal/service -run TestCABG4 -v     # un seul test
go build ./cmd/notium-bg && ./notium-bg -version # construire
```

Avant de pousser, **tout** doit passer :

```sh
source tool/deps/env.sh
gofmt -l $(git ls-files '*.go' ':!vendor')   # aucune sortie attendue
go vet ./...                                 # quelques minutes la première fois
go test ./...
go run ./tool/sbom -check
```

## Où se trouve quoi

| Besoin | Fichier |
|---|---|
| Boucle du service, note calme, commit, envoi | `internal/service/service.go` |
| Un passage : réglages, clone, changement de dépôt, état pour la fenêtre | `internal/runner/runner.go` |
| Lignes `{{Voice}}`, insertion de la citation | `internal/voicenotes/voicenotes.go` |
| Format de `<nom>.transcript.json` | `internal/voicenotes/transcript.go` |
| Dialogue avec GitHub pour l'assistant : code, espaces, clés | `internal/github/github.go` |
| Clé SSH commune, et une clé par espace | `internal/sshkey/sshkey.go` |
| Adresse collée à la main, convertie en adresse SSH | `internal/repos/address.go` |
| Commandes git et causes d'erreur en clair | `internal/gitrepo/gitrepo.go` |
| État local des tâches, reprise, relance | `internal/tasks/tasks.go` |
| Choix de la langue, phrases inventées par Whisper | `internal/transcribe/transcribe.go` |
| Appel à whisper.cpp (cgo) | `internal/transcribe/whisper/whisper.go` |
| Décodage Ogg Opus et WAV | `internal/audio/` |
| Fenêtre : données (`model.go`), rafraîchissement (`view.go`), accueil (`home.go`), autres pages (`pages.go`), espaces (`repo.go`), assistant de configuration (`setup.go` pour le déroulement, `setup_page.go` pour les écrans), délai avant transcription (`calm.go`), texte des erreurs (`failure.go`), langue (`lang.go`), textes du service en anglais (`service_text.go`), thème sombre (`theme.go`) | `internal/gui/` |
| Annonce des nouvelles versions, par la fenêtre seulement | `internal/updates/updates.go`, `internal/gui/update.go` ; fichier lu : dépôt `notium-web` |
| Réglages écrits par la fenêtre, état écrit par le service | `internal/settings/settings.go` |
| Options de la commande, variables `NOTIUM_BG_…` | `cmd/notium-bg/service.go` |
| Différences entre Notium BG et Notium BG dev | `cmd/notium-bg/edition.go` |
| Synchronisation hebdomadaire des forks | `tool/forks/` |
| Construction, installateur et essai sous Windows | `tool/windows/`, `packaging/windows/`, `.github/workflows/windows.yml` |
| Ce qui change selon le système | `platform_*.go`, `command_*.go`, `lock_*.go`, `busy_*.go` |
| Installation, et ses tests | `install.sh`, `packaging/install_test.go` |

L'interface graphique reste séparée de la logique, et chaque choix technique (moteur, dépôt Git…) reste derrière une interface Go.

## Tests

- **Chaque bug signalé reçoit un test de non-régression**, qui échoue avant la correction et passe après. Son nom mentionne le bug et sa date de signalement, avec un commentaire au-dessus :

  ```go
  // Bug signalé le 19/12/2026 : une erreur git ne se voyait que dans le
  // journal.
  func TestBug20261219PushFailureFailsThePass(t *testing.T) {
  ```

- Chaque critère `CA-BG-…` de la conception est couvert par un test qui le cite (`TestCABG4…`).
- Un test ne dépend ni de l'heure ni du jour d'exécution : injecter `Now`.
- Ne jamais supprimer, ignorer ni affaiblir un test pour faire passer la suite.

## Dépendances

Les limiter au strict nécessaire. Pour une nouvelle dépendance directe :

1. **S'arrêter et prévenir Bertrand**, avec le lien du dépôt source : il doit créer le fork sous l'organisation `notium`. Attendre le nom qu'il donne ; ne jamais le deviner, un fork peut porter un autre nom que sa source.
2. Figer le fork sur un commit, avec une directive `replace` dans `go.mod`, puis lancer `go mod tidy` et `go mod vendor`.
3. Revoir la licence, l'inscrire dans `tool/sbom/licenses.csv`, ajouter son texte dans `licenses/`, puis lancer `go run ./tool/sbom`.
4. Ajouter le fork à `tool/forks/forks.tsv`, pour qu'il soit synchronisé chaque semaine (`.github/workflows/forks.yml`).

**Versions stables et d'au moins 10 jours** (règle de Bertrand du 22/12/2026, valable aussi pour Notium). Toujours prendre une version stable publiée depuis au moins 10 jours, jamais une préversion ni un commit de la branche de développement, au cas où un compte compromis publierait une version malveillante. La date d'un commit ou d'un tag peut être falsifiée : se fier à la date d'un registre (pub.dev) ou au relevé de `tool/forks` (branche `forks-releve`). Exception décidée par Bertrand le 22/12/2026 : opus et whisper.cpp restent sur leurs commits actuels, postérieurs à 1.6.1 et 1.9.6, jusqu'à la prochaine version stable d'au moins 10 jours.

Ne jamais modifier `vendor/` à la main : la CI vérifie que c'est la copie exacte des dépendances. Changer un commit de `tool/deps/deps.lock` (libopus, whisper.cpp) est une décision explicite, avec SBOM et `licenses/` à jour dans le même commit.

## Git et livraison

- Travailler sur une branche, puis ouvrir une pull request vers `main`. Ne pas pousser sur `main`. Bertrand fusionne, ou donne son accord pour le faire.
- Les versions (tag et release GitHub) sont publiées par Bertrand, ou à sa demande explicite. La préparation est décrite dans `PASSATION.md` (privé).
- `git add` fichier par fichier, jamais `git add -A` ni `git add .`.
- Ne jamais versionner de document privé, de clé, de modèle, d'enregistrement ni de note. `docs/` reste ignoré par Git, par sécurité.
- Quand un comportement change, mettre à jour le README dans la même pull request, et proposer à Bertrand la mise à jour de `CONCEPTION.md` et de `PASSATION.md` dans `notium-docs`, jamais ici.
- **Guide du mainteneur à jour** : `howto-notium-bg.md`, dans `notium-bg-docs/` (dépôt privé `notium-docs`). Toute modification qui change ce qu'il décrit (libellés, logos, police, thème, workflows, commandes, publication, secrets, dépendances, modèles…) le met à jour en même temps, par une pull request dans `notium-docs`. Sans accès à ce dépôt, dire à Bertrand ce qui est à changer. Règle demandée par Bertrand le 29/12/2026.

## Pièges connus

- Ce dépôt utilise des empreintes Git **SHA-256** : `actions/checkout` ne sait pas récupérer un commit par son empreinte, d'où le clone direct dans la CI. Garder cette étape.
- Une recherche dans tout le dépôt ramène `vendor/` (environ 2 000 fichiers) et `third_party/` : les exclure (`git grep motif -- ':!vendor'`).
- Le format `{{Voice}}` et `.transcript.json` est partagé avec Notium (`lib/core/notes/note_voices.dart`). Un changement ici en demande un là-bas.
- `install.sh` est lancé par `curl … | bash` depuis `main` : une erreur fusionnée touche aussitôt les installations. Lancer `go test ./packaging` après chaque modification.
- Tout nom ou dossier ajouté doit être différent pour Notium BG dev (voir `edition.go` et le début de `install.sh`), sauf les modèles, partagés.
- Sous Windows, un fichier ouvert refuse d'être remplacé : écrire et lire les fichiers partagés avec la fenêtre par `internal/atomicfile`.
- La première construction pour Windows prend une vingtaine de minutes (`go-gl`, très lent avec mingw-w64) ; les suivantes, quelques secondes.
- La détection de la parole garde une marge de 300 ms : à 30 ms, le premier mot des phrases disparaissait.
