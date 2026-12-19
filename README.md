# Notium BG

Notium BG est le compagnon de bureau de [Notium](https://github.com/notium/notium). Il tourne en tâche de fond sur un poste Linux, se synchronise avec le même dépôt de notes que Notium, et transcrit en texte les notes vocales qui y sont enregistrées, en français ou en anglais. Tout est local : aucun service web.

> État : banc d'essai. La chaîne de transcription (lecture Ogg Opus, décodage, whisper.cpp) fonctionne et se mesure avec `notium-bench` ; le service de fond arrive à l'étape suivante.

## Fonctionnement prévu

- Notium BG garde **son propre clone** du dépôt des notes et le synchronise comme un appareil de plus, par la commande `git` du système.
- Il repère les lignes `{{Voice}}(…)` dont l'enregistrement (`.notium_voice/AAAA/MM/JJ/*.ogg`) n'a pas encore de transcription.
- Il transcrit l'enregistrement en local (whisper.cpp, modèle Whisper large-v3, carte graphique par Vulkan si elle est présente).
- Il insère le texte en citation juste sous la ligne `{{Voice}}`, écrit `<nom>.transcript.json` à côté de l'audio, et enregistre les deux dans **un seul commit**.
- Il ne modifie ni ne retire jamais une ligne existante. Une citation corrigée ou effacée par l'utilisateur n'est jamais réécrite.
- Il n'écrit dans une note que si elle n'a pas changé depuis 10 minutes, et toujours sur la dernière version du service distant.

## Prérequis

- Go **1.27** (la version exacte est fixée dans `go.mod`)
- Linux (Ubuntu 26.04 LTS) ; `git`, `cmake`, `gcc`, `g++`
- Pour la carte graphique : `libvulkan-dev`, `glslc` et `spirv-headers` (pilote Mesa d'Ubuntu, pas de ROCm)

Les bibliothèques C (libopus, whisper.cpp) sont compilées depuis les copies sous l'organisation `notium`, aux commits de `tool/deps/deps.lock` :

```sh
tool/deps/build.sh              # processeur seul (ou GPU=vulkan tool/deps/build.sh)
source tool/deps/env.sh         # à refaire dans chaque terminal
```

## Commandes

```sh
go test ./...                 # tous les tests, à lancer avant chaque construction
go vet ./...                  # analyse statique
gofmt -l $(git ls-files '*.go')   # format : aucune sortie attendue
go run ./tool/sbom -check     # SBOM à jour
go build -ldflags "-X main.version=0.1.0" ./cmd/notium-bg
./notium-bg -version
```

## Banc d'essai

`notium-bench` mesure la fidélité d'un modèle : taux d'erreur sur les mots (WER) par langue, détection de la langue, temps de calcul rapporté à la durée d'audio.

```sh
tool/bench/prepare.sh            # modèle large-v3, modèle VAD, FLEURS fr et en (partie test)
go build ./cmd/notium-bench
./notium-bench -model bench-data/models/ggml-large-v3.bin \
  -vad-model bench-data/models/ggml-silero-v6.2.0.bin \
  -fleurs bench-data/fleurs/fr_fr -limit 200 -csv fr.csv
```

Pour vos propres enregistrements : un dossier où chaque `.ogg` (ou `.wav`) a sa transcription corrigée dans un `.txt` du même nom, la langue en fin de nom (`courses_fr.ogg`, `courses_fr.txt`), puis `-dir ce-dossier -max-wer 0.10`. Le rapport et le CSV restent sur le poste.

Le journal est écrit dans `$XDG_STATE_HOME/notium-bg/journal` (par défaut `~/.local/state/notium-bg/journal`) : un fichier par jour, 7 jours, 1 Mo au plus par fichier, jamais de contenu ni de nom de note.

## Organisation du dépôt

| Chemin | Contenu |
|---|---|
| `cmd/notium-bg/` | Point d'entrée de la commande |
| `internal/` | Logique, chaque choix technique derrière une interface |
| `internal/journal/` | Journal local |
| `internal/audio/` | Lecture Ogg Opus et WAV, décodage en 16 kHz mono |
| `internal/transcribe/` | Interface des moteurs, choix de la langue, retrait des phrases inventées |
| `internal/transcribe/whisper/` | Moteur whisper.cpp |
| `internal/wer/`, `internal/bench/` | Mesure de la fidélité |
| `cmd/notium-bench/` | Banc d'essai |
| `tool/deps/` | Compilation des bibliothèques C depuis les copies sous `notium` |
| `tool/sbom/` | Génération et vérification du SBOM |
| `licenses/` | Texte de chaque licence tierce, suivi des droits d'auteur |
| `SBOM.csv` | Dépendances embarquées : nom, version, licence (SPDX) |
| `vendor/` | Copie du code source de toutes les dépendances Go |

## Dépendances

Les dépendances sont choisies avec parcimonie. Pour pouvoir reconstruire Notium BG dans la durée, même si une source disparaît :

1. le code source de chaque dépendance Go est copié dans `vendor/` (`go mod vendor`), et la CI vérifie que la copie est exacte ;
2. chaque dépendance directe est forkée sous l'organisation `notium`, figée sur un commit, et référencée par une directive `replace` dans `go.mod` ;
3. la licence de chaque module est revue puis inscrite dans `tool/sbom/licenses.csv`, et `go run ./tool/sbom` régénère `SBOM.csv`. Une licence non revue arrête la commande.

Les bibliothèques C sont déclarées dans `tool/deps/deps.lock` (dépôt sous `notium`, commit, version, licence) et reprises automatiquement dans le SBOM. Les autres ressources embarquées (modèle de transcription distribué…) vont dans `tool/sbom/extra_resources.csv`.

## Licence

Notium BG est distribué sous licence [CeCILL v2.1](LICENSE).
