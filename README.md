# Notium BG

Notium BG est le compagnon de bureau de [Notium](https://github.com/notium/notium). Il tourne en tâche de fond sur un poste Linux ou Windows, se synchronise avec le même dépôt de notes que Notium, et transcrit en texte les notes vocales qui y sont enregistrées, en français ou en anglais. Tout est local : aucun service web.

> Version 2.0 : service de fond pour un ou plusieurs espaces de notes, reliés par un assistant de configuration, et fenêtre de suivi en français et en anglais, qui montre la transcription en cours, signale les erreurs du service, règle le délai avant transcription et annonce les nouvelles versions ; édition Notium BG dev ; installation sous Ubuntu, Linux Mint ou Windows. Notes de version : [CHANGELOG.md](CHANGELOG.md).

## Installation (Ubuntu ou Linux Mint)

Une seule commande installe Notium BG pour votre compte, puis le met à jour quand on la relance :

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

Le script :

1. installe les paquets qui manquent (`apt`) (il demande alors le mot de passe pour `sudo`) ;
2. prend la dernière version publiée dans son propre clone du dépôt (`~/.local/share/notium-bg/source`) ;
3. compile libopus et whisper.cpp, avec la carte graphique (Vulkan) si le poste en a une, lance les tests, puis construit `notium-bg` ; rien n'est installé si un test échoue ;
4. télécharge les modèles (Whisper large-v3, 2,9 Go, et le modèle de détection de la parole) et vérifie leur empreinte SHA-256 ;
5. installe la commande dans `~/.local/bin`, crée sa [clé SSH](#clé-ssh), installe le service utilisateur systemd et l'entrée « Notium BG » du menu des applications, puis démarre ou redémarre le service.

Une mise à jour garde les réglages, les dépôts associés, les modèles et l'état des transcriptions. Ensuite, ouvrez « Notium BG » (touche Super) pour [relier vos notes](#relier-vos-notes).

Le script est prévu pour Ubuntu 26.04 LTS et pour Linux Mint 27 (bureau Cinnamon, sur la base d'Ubuntu 26.04) : Linux Mint prend ses paquets chez Ubuntu et démarre lui aussi avec systemd, si bien que l'installation, le service utilisateur et l'entrée du menu sont les mêmes ; sous Cinnamon, la touche Super ouvre le menu, où « Notium BG » se trouve dans Accessoires. Le script affiche le système trouvé et prévient s'il ne s'agit ni d'Ubuntu ni d'un système bâti dessus.

Depuis un clone du dépôt, `./install.sh` installe ce clone tel quel. Options utiles (`./install.sh --aide` pour toutes) : `--version v2.0.0` pour une version précise, `--cpu` pour se passer de la carte graphique, `--desinstaller` pour tout retirer du poste : commande, service, entrée du menu, clé SSH, réglages, copie locale des notes, état des transcriptions, journal et modèles (sauf si l'autre édition, Notium BG ou [Notium BG dev](#notium-bg-dev), est encore installée et s'en sert). Vos notes restent dans le dépôt distant.

## Installation (Windows 10 ou 11)

1. Téléchargez `notium-bg-X.Y.Z-windows-setup.exe` dans la version la plus récente des [versions publiées](https://github.com/notium/notium-bg/releases), puis lancez-le. Il n'est pas signé : Windows affiche « Windows a protégé votre ordinateur » ; choisissez « Informations complémentaires », puis « Exécuter quand même ».
2. L'installateur ne demande pas de droits d'administrateur. Il installe Notium BG pour votre compte, avec son propre [Git pour Windows](https://gitforwindows.org) (un Git déjà installé n'est ni utilisé ni modifié), puis télécharge les modèles de transcription (2,9 Go) et vérifie leur empreinte SHA-256. Prévoyez 7 Go libres pendant l'installation.
3. Le service démarre aussitôt, puis à chaque ouverture de session, sans fenêtre. Ouvrez « Notium BG » dans le menu Démarrer pour [relier vos notes](#relier-vos-notes).

Il faut un processeur 64 bits avec les instructions AVX2 (la plupart depuis 2013). La carte graphique sert si son pilote prend en charge Vulkan ; sinon la transcription utilise le processeur, bien plus lentement.

Mise à jour : lancez l'installateur de la nouvelle version ; les réglages, les modèles et l'état des transcriptions sont gardés. Désinstallation : Paramètres → Applications ; rien ne reste sur le poste (clé SSH, réglages, copie locale des notes, état des transcriptions, journal et modèles sont supprimés) ; vos notes restent dans le dépôt distant.

Différences avec Linux :

- Réglages, clone des notes, état, journal et modèles sont tous dans `%LOCALAPPDATA%\notium-bg`. Les réglages avancés `NOTIUM_BG_…` se définissent comme variables d'environnement de l'utilisateur, et valent à la prochaine ouverture de session.
- Si le service est arrêté, la fenêtre propose un bouton « Démarrer ». Il n'est pas relancé tout seul après une panne, seulement à la prochaine ouverture de session.
- Une note ou un dossier dont le nom est interdit par Windows (`:`, `?`, `"`…) empêche la récupération du dépôt.
- Notium BG dev n'a pas d'installateur pour Windows.

## Relier vos notes

Activez d'abord la synchronisation dans Notium. Ouvrez ensuite Notium BG : son assistant relie vos notes en trois étapes, sans connaître Git.

- **Avec GitHub** (conseillé) : saisissez sur GitHub le code affiché, acceptez, puis choisissez vos espaces. Celui que Notium a créé, `notium-notes`, est coché d'avance. Notium BG vérifie que chaque espace choisi est privé et contient des notes Notium (ou est vide), y dépose sa clé, puis oublie l'accès à votre compte : il n'est jamais écrit sur le disque. Il ne crée jamais d'espace.
- **Configuration manuelle** : pour un autre hébergeur ou un serveur personnel. Collez l'adresse du dépôt, même celle de la page dans votre navigateur : la fenêtre montre l'adresse SSH qu'elle utilisera.

« Ajouter un espace… », dans la page « Espaces », relie les suivants, y compris d'un autre compte GitHub. Un espace encore vide attend votre première note. Si l'hébergeur refuse un jour l'accès à un espace, « Reconnecter » le rétablit sans toucher aux autres. « Dissocier » supprime du poste la copie des notes, l'état des transcriptions et la clé de cet espace, et indique où retirer la clé chez GitHub ; vos notes restent en ligne.

## Nouvelles versions

Une fois par jour, quand la fenêtre est ouverte, Notium BG lit le numéro de la dernière version sur notium.org, sans rien envoyer sur vous ni sur vos notes. Une version plus récente est annoncée en bas de la page d'accueil. « Vérifier les nouvelles versions », dans « Réglages », désactive cette vérification. Le service et Notium BG dev ne la font jamais.

## Clé SSH

L'installation crée une clé SSH réservée à Notium BG, sans phrase de passe : `.ssh/notium_bg`, dans votre dossier personnel (`notium_bg_dev` pour Notium BG dev). Si elle existe déjà, elle est réutilisée : une mise à jour ne demande pas de l'ajouter de nouveau à GitHub. La désinstallation la supprime du poste ; retirez-la aussi de votre compte GitHub si vous l'y aviez ajoutée.

Sous Linux, `~/.local/bin/notium-bg cle-ssh` l'affiche.

Avec l'[assistant](#relier-vos-notes) et GitHub, vous n'avez aucune clé à copier : Notium BG crée **une clé par espace**, dans `~/.local/state/notium-bg/ssh/espaces` (`%LOCALAPPDATA%\notium-bg\ssh\espaces` sous Windows), et la dépose lui-même comme « Deploy key » avec le droit d'écriture, sous le nom « Notium BG, *votre ordinateur* ». Elle n'ouvre que cet espace. Pour cet espace, aucune autre clé du poste n'est essayée, même dans l'agent SSH, et votre `.ssh/config` n'est ni lu ni modifié. Dissocier l'espace supprime sa clé du poste ; la désinstallation les supprime toutes.

La clé commune de l'installation sert aux dépôts **configurés à la main** : la configuration manuelle l'essaie d'abord, avec vos autres clés, votre agent SSH et votre `.ssh/config`, alias compris. Si le dépôt ne s'ouvre pas en écriture, elle crée une clé pour ce dépôt et montre où l'ajouter. La page « Réglages » donne la clé commune à copier. Les dépôts associés avant l'assistant continuent avec elle, sans rien refaire.

GitHub est reconnu d'office. Pour un autre serveur, une clé propre à un dépôt retient l'identité du serveur à la première connexion, puis refuse qu'elle change ; avec la clé commune, connectez-vous-y une fois (`ssh -T git@serveur`) et répondez « yes » après avoir vérifié son empreinte.

## Notium BG dev

Notium BG dev est une seconde installation, pour essayer une version en cours de développement sur un **autre dépôt des notes**, pendant que Notium BG continue sur le vrai. Les deux tournent en même temps et ne partagent rien, sauf les modèles de transcription :

| | Notium BG | Notium BG dev |
|---|---|---|
| Commande | `notium-bg` | `notium-bg-dev` |
| Identifiant (bureau, Fyne) | `org.notium.NotiumBG` | `org.notium.NotiumBGDev` |
| Entrée du menu, logo | « Notium BG », tuile violette `#52006f` | « Notium BG dev », tuile bleue `#007791` |
| Service systemd | `notium-bg.service` | `notium-bg-dev.service` |
| Réglages, dépôts associés | `~/.config/notium-bg/` | `~/.config/notium-bg-dev/` |
| Clone des notes, état, journal | `~/.local/state/notium-bg/` | `~/.local/state/notium-bg-dev/` |
| Clé SSH commune | `~/.ssh/notium_bg` | `~/.ssh/notium_bg_dev` |
| Modèles | `~/.local/share/notium-bg/models/` | les mêmes |

Installation et mise à jour, par défaut depuis la branche `main` :

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash -s -- --dev
```

`--version <branche ou version>` installe une autre branche ; depuis un clone, `./install.sh --dev` installe ce clone tel quel ; `./install.sh --dev --desinstaller` retire Notium BG dev sans toucher à Notium BG. Ouvrez ensuite « Notium BG dev » pour lui associer son dépôt : surtout pas celui de Notium BG, sinon les deux services transcriraient les mêmes notes.

L'édition se choisit à la construction : `go build -ldflags "-X main.edition=dev" -o notium-bg-dev ./cmd/notium-bg`. `install.sh` refuse d'installer une commande de l'autre édition. Avec la carte graphique, chaque service charge son propre exemplaire du modèle (environ 3 Go de mémoire vidéo chacun pendant une transcription).

## Fonctionnement

- Notium BG suit **un ou plusieurs dépôts des notes**. Il garde **son propre clone** de chacun, avec tout son historique, et le synchronise comme un appareil de plus, par la commande `git` du système.
- Il repère les lignes `{{Voice}}(…)` dont l'enregistrement (`.notium_voice/AAAA/MM/JJ/*.ogg`) n'a pas encore de transcription.
- Il transcrit un enregistrement à la fois, le plus ancien d'abord, tous dépôts confondus. La panne d'un dépôt n'arrête pas les autres.
- La transcription se fait en local (whisper.cpp, modèle Whisper large-v3, carte graphique par Vulkan si elle est présente).
- Il insère le texte en citation juste sous la ligne `{{Voice}}`, écrit `<nom>.transcript.json` à côté de l'audio, et enregistre les deux dans **un seul commit**.
- Il ne modifie ni ne retire jamais une ligne existante. Une citation corrigée ou effacée par l'utilisateur n'est jamais réécrite.
- Il n'écrit dans une note que si elle n'a pas changé depuis 10 minutes (réglable dans la fenêtre : 1, 5 ou 10 minutes), et toujours sur la dernière version du service distant. Si l'envoi est refusé parce qu'un autre appareil a envoyé entre-temps, il abandonne son commit et recommence sur la nouvelle version, sans fusion.
- La transcription avance par tronçons d'une trentaine de secondes, coupés sur les silences et gardés dans l'état local : après un arrêt, elle reprend au tronçon suivant.

## Prérequis

- Go **1.27** (la version exacte est fixée dans `go.mod`)
- Linux (Ubuntu 26.04 LTS ou Linux Mint 27) ; `git`, `cmake`, `gcc`, `g++`
- Pour la carte graphique : `libvulkan-dev`, `glslc` et `spirv-headers` (pilote Mesa d'Ubuntu, pas de ROCm)
- Pour la fenêtre de suivi (Fyne) : `libgl1-mesa-dev libx11-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev libxxf86vm-dev libwayland-dev libxkbcommon-dev`

Les bibliothèques C (libopus, whisper.cpp) sont compilées depuis les copies sous l'organisation `notium`, aux commits de `tool/deps/deps.lock` :

```sh
tool/deps/build.sh              # processeur seul (ou GPU=vulkan tool/deps/build.sh)
source tool/deps/env.sh         # à refaire dans chaque terminal
```

## Commandes

```sh
go test ./...                 # tous les tests, à lancer avant chaque construction
go vet ./...                  # analyse statique
gofmt -l $(git ls-files '*.go' ':!vendor')   # format : aucune sortie attendue
go run ./tool/sbom -check     # SBOM à jour
go build -ldflags "-X main.version=2.0.0" ./cmd/notium-bg
./notium-bg -version
```

## Installation à la main

Ce que fait `install.sh`, étape par étape :

```sh
go build -tags vulkan -o ~/.local/bin/notium-bg ./cmd/notium-bg   # sans -tags vulkan : processeur seul
mkdir -p ~/.local/share/notium-bg/models
cp bench-data/models/ggml-large-v3.bin bench-data/models/ggml-silero-v6.2.0.bin ~/.local/share/notium-bg/models/
mkdir -p ~/.config/notium-bg ~/.config/systemd/user
cp packaging/systemd/notium-bg.env.exemple ~/.config/notium-bg/notium-bg.env   # facultatif : réglages avancés
cp packaging/systemd/notium-bg.service ~/.config/systemd/user/
~/.local/bin/notium-bg cle-ssh   # crée la clé SSH et l'affiche
systemctl --user daemon-reload
systemctl --user enable --now notium-bg
```

Pour Windows, `notium-bg.exe` se construit sous Linux (Ubuntu 24.04), avec `g++-mingw-w64-x86-64-posix`, `glslc`, `spirv-headers` et `libvulkan-dev` ; [« Windows »](.github/workflows/windows.yml) fait ensuite l'installateur avec Inno Setup, l'essaie sur une machine Windows et l'ajoute à chaque version publiée :

```sh
CIBLE=windows tool/deps/build.sh
tool/windows/build.sh 2.0.0       # dist/windows/notium-bg.exe
```

Pour trouver la fenêtre de suivi dans les applications d'Ubuntu ou de Linux Mint (touche Super, puis « Notium BG ») :

```sh
mkdir -p ~/.local/share/applications
for s in 16 24 32 48 64 128 256 512; do
  install -D -m 644 packaging/icons/org.notium.NotiumBG_$s.png ~/.local/share/icons/hicolor/${s}x${s}/apps/org.notium.NotiumBG.png
done
install -D -m 644 packaging/icons/org.notium.NotiumBG.svg ~/.local/share/icons/hicolor/scalable/apps/org.notium.NotiumBG.svg
sed "s|^Exec=.*|Exec=$HOME/.local/bin/notium-bg fenetre|" packaging/org.notium.NotiumBG.desktop \
  > ~/.local/share/applications/org.notium.NotiumBG.desktop
gtk-update-icon-cache -f -t ~/.local/share/icons/hicolor 2>/dev/null; true
```

L'icône est le logo de Notium, repris de `logos/linux/` du dépôt `notium` (toutes les tailles, et la version vectorielle), sur un fond violet `#52006f` au lieu du gris de Notium (Notium BG dev : fond bleu `#007791`, la couleur d'accent de Notium). La fenêtre (`notium-bg fenetre`), toujours en thème sombre, s'ouvre sur une page d'accueil : la transcription en cours en grand, ou ce qui l'empêche (dépôt en échec, service arrêté), puis les notes vocales qui attendent ou ont échoué. « Espaces », « Réglages » et « Tout voir » ouvrent les autres pages ; « Journal » ouvre le dossier du journal. La page « Espaces » liste les [espaces reliés](#relier-vos-notes), avec le compte GitHub ou l'adresse de chacun. L'assistant vérifie l'accès, en lecture et en écriture, avant de les enregistrer dans `~/.config/notium-bg/reglages.json`, le seul endroit où ils sont enregistrés, et le service les clone aussitôt, ou dès la fin de la transcription en cours ; un espace déjà relié est refusé. « Dissocier » arrête le travail en cours sur cet espace ; ce qui y a été envoyé reste, et les autres ne sont pas touchés. La page « Réglages » commence par la langue de la fenêtre, français ou anglais, appliquée aussitôt et enregistrée dans `reglages.json` (`language`). Sans choix, la fenêtre suit la langue du système : français s'il est en français, anglais pour toute autre langue. Le journal et les commandes du terminal restent en français. La page règle aussi le délai sans modification avant d'écrire dans une note, commun à tous les dépôts : 10 minutes par défaut, 5 minutes, ou 1 minute après confirmation, car le risque de conflit avec une note en cours de modification augmente. Le nouveau délai vaut dès le passage suivant ; il n'est enregistré que dans `reglages.json`. « Tout voir » montre les transcriptions regroupées par état (en cours et à venir, en échec, terminées, abandonnées), et pourquoi une tâche attend ; avec plusieurs dépôts, chaque ligne nomme le sien. Une tâche en échec peut y être relancée, comme depuis l'accueil. Le titre de la fenêtre donne la version installée. La fermer n'arrête pas le service.

`notium-bg run -once` fait un seul passage au premier plan, pratique pour un premier essai. `notium-bg taches` affiche l'état des transcriptions (à faire, en cours, en attente d'une note calme, terminée, en échec, abandonnée).

L'ancienne variable `NOTIUM_BG_REPO` (jusqu'à la 0.4.1) n'est plus un réglage : si aucun dépôt n'a encore été ajouté ni dissocié depuis la fenêtre, le service la reprend une seule fois dans `reglages.json`, puis l'ignore.

Chaque dépôt a son dossier dans `~/.local/state/notium-bg/depots`, avec un clone propre à Notium BG et l'état de ses transcriptions. Celui d'une version 0.5.0 ou antérieure y est déplacé au premier démarrage, sans nouveau clonage. Le service se sert de la [clé SSH](#clé-ssh) de l'espace, sinon de celle de l'installation ou d'une autre qui marche sans invite ; en cas d'échec, la page d'accueil l'affiche en rouge, et « Détails » donne la réponse de git, et `notium-bg run -once` l'écrit.

Le journal (`~/.local/state/notium-bg/journal`) indique le dépôt de chaque événement par son nom court, tiré de l'adresse (`mes-notes`), jamais par l'adresse complète.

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

## Synchronisation des forks

Chaque lundi, [« Synchroniser les forks »](.github/workflows/forks.yml) lit les versions publiées par la source de chaque fork de Notium et de Notium BG ([`tool/forks/forks.tsv`](tool/forks/forks.tsv)) et envoie dans le fork le tag de la plus haute version **stable, vue depuis au moins 10 jours**. L'âge se compte depuis la première observation, notée dans la branche `forks-releve`, car la date d'un commit ou d'un tag peut être falsifiée. Avec un passage par semaine, une version arrive donc au bout de 14 jours environ.

- Une version retirée par sa source pendant ce délai n'est jamais prise.
- Un tag déplacé repart à zéro et fait échouer l'exécution ; un tag déjà présent dans un fork n'est jamais remplacé.
- Les branches des forks ne changent pas, et les versions utilisées non plus : une issue annonce les versions apportées, à adopter ou non.
- `opus` et `whisper.cpp` sont figés sur des commits postérieurs à leur dernière version stable (1.6.1 et 1.9.6) : seule une version suivante sera prise (colonne « après » de `forks.tsv`).
- La source de `git2dart` n'étiquette plus ses versions : ce fork reste suivi à la main.

L'envoi demande le secret `FORKS_TOKEN` : un [jeton à portée limitée](https://github.com/settings/personal-access-tokens/new) donnant accès aux seuls forks, avec les droits « Contents » et « Workflows » en écriture. Sans lui, les versions sont seulement relevées. Les GitHub Actions doivent rester désactivées dans les forks, sinon un tag reçu pourrait y lancer les workflows de la source.

## Organisation du dépôt

| Chemin | Contenu |
|---|---|
| `cmd/notium-bg/` | Point d'entrée de la commande ; `edition.go` : Notium BG ou Notium BG dev |
| `internal/` | Logique, chaque choix technique derrière une interface |
| `internal/journal/` | Journal local |
| `internal/audio/` | Lecture Ogg Opus et WAV, décodage en 16 kHz mono |
| `internal/transcribe/` | Interface des moteurs, choix de la langue, retrait des phrases inventées |
| `internal/transcribe/whisper/` | Moteur whisper.cpp |
| `internal/gitrepo/` | Clone propre, synchronisation, commit et envoi par la commande `git` |
| `internal/voicenotes/` | Lignes `{{Voice}}`, insertion de la citation, fichier `.transcript.json` |
| `internal/chunk/`, `internal/tasks/` | Découpage en tronçons, état local des tâches et reprise |
| `internal/service/` | Boucle du service : note calme, commit unique, envoi refusé |
| `internal/gui/` | Fenêtre de suivi (Fyne) |
| `internal/sshkey/` | Clé SSH réservée à Notium BG (`notium-bg cle-ssh`), et une clé par espace |
| `internal/github/` | Dialogue avec GitHub pour l'assistant : code, espaces, clés |
| `internal/instance/` | Verrou : un seul service par dossier |
| `install.sh` | Installation et mise à jour sur Ubuntu et Linux Mint |
| `packaging/windows/` | Installateur Windows (Inno Setup), icône et manifeste de `notium-bg.exe` |
| `tool/windows/` | Construction pour Windows, tests et essai de l'installateur |
| `packaging/` | Service utilisateur systemd, exemple de réglages, entrée du menu des applications ; tests de `install.sh` |
| `internal/wer/`, `internal/bench/` | Mesure de la fidélité |
| `cmd/notium-bench/` | Banc d'essai |
| `tool/deps/` | Compilation des bibliothèques C depuis les copies sous `notium` |
| `tool/sbom/` | Génération et vérification du SBOM |
| `tool/forks/` | Synchronisation hebdomadaire des forks avec leur source |
| `licenses/` | Texte de chaque licence tierce, suivi des droits d'auteur |
| `SBOM.csv` | Dépendances embarquées : nom, version, licence (SPDX) |
| `vendor/` | Copie du code source de toutes les dépendances Go |
| `AGENTS.md` | Consignes pour les assistants de code (`CLAUDE.md` l'importe) |

## Dépendances

Les dépendances sont choisies avec parcimonie. Pour pouvoir reconstruire Notium BG dans la durée, même si une source disparaît :

1. le code source de chaque dépendance Go est copié dans `vendor/` (`go mod vendor`), et la CI vérifie que la copie est exacte ;
2. chaque dépendance directe est forkée sous l'organisation `notium`, figée sur un commit, et référencée par une directive `replace` dans `go.mod` ;
3. la licence de chaque module est revue puis inscrite dans `tool/sbom/licenses.csv`, et `go run ./tool/sbom` régénère `SBOM.csv`. Une licence non revue arrête la commande.

Les bibliothèques C sont déclarées dans `tool/deps/deps.lock` (dépôt sous `notium`, commit, version, licence) et reprises automatiquement dans le SBOM. Les autres ressources embarquées (modèle de transcription distribué…) vont dans `tool/sbom/extra_resources.csv`.

L'installateur Windows embarque Git pour Windows (édition MinGit, sans Git Credential Manager), pris dans sa release officielle par `tool/windows/build.sh`, qui en vérifie l'empreinte. Il n'est pas modifié ; ses sources sont indiquées dans `licenses/README.md`.

Les modèles de transcription sont copiés dans la release [`modeles-1`](https://github.com/notium/notium-bg/releases/tag/modeles-1) de ce dépôt, où `install.sh` et `tool/bench/prepare.sh` les prennent. `tool/modeles/publier.sh`, lancé à la main sur GitHub (Actions, « Publier les modèles »), fait cette copie depuis Hugging Face.

## Licence

Notium BG est distribué sous licence [CeCILL v2.1](LICENSE).

**Le nom « Notium » et le logo (la vague, sous toutes ses formes et couleurs) ne sont pas couverts par cette licence : tous droits réservés.** Ils peuvent servir à désigner Notium BG, par exemple dans un article, et être redistribués avec une copie non modifiée du logiciel. Une version modifiée doit porter un autre nom et un autre logo.

*The name “Notium” and the logo (the wave, in all its forms and colors) are not covered by the CeCILL license: all rights reserved. They may be used to refer to Notium BG and redistributed with unmodified copies of the software. Modified versions must use another name and another logo.*
