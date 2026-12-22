# Notes de version

## 0.4.1

Version corrective : les modèles de transcription ne dépendent plus de Hugging Face.

### Mise à jour

Relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

### Changements

- **Modèles copiés sous notium.** L'installation et le banc d'essai téléchargent Whisper large-v3 et le modèle de détection de la parole dans la release [`modeles-1`](https://github.com/notium/notium-bg/releases/tag/modeles-1) de ce dépôt. Ce sont les mêmes fichiers, avec les mêmes empreintes SHA-256 ; des modèles déjà installés ne sont pas téléchargés de nouveau.
- Whisper large-v3 est téléchargé en deux parties, puis réassemblé. Un téléchargement interrompu reprend où il en était.

## 0.4.0

Version mineure : le délai avant transcription se règle dans la fenêtre de suivi.

### Mise à jour

Relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

### Changements

- **Délai avant transcription.** La fenêtre propose le temps pendant lequel une note doit rester sans modification avant que Notium BG y écrive : 1 minute, 5 minutes ou 10 minutes (par défaut, comme avant). Le choix d'une minute demande une confirmation, car il augmente le risque de conflit avec une note en cours de modification. Le nouveau délai vaut dès le passage suivant, sans redémarrer le service, et il est gardé quand on change de dépôt.
- `NOTIUM_BG_CALM` (réglages avancés) reste prioritaire : la fenêtre affiche alors le délai imposé et bloque le choix.

## 0.3.0

Version mineure : Notium BG dev, une seconde édition qui tourne à côté de Notium BG sur un autre dépôt des notes, et l'installation sous Linux Mint.

### Mise à jour

Relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

### Changements

- **Notium BG dev.** Une seconde édition, `notium-bg-dev`, s'installe à côté de Notium BG (`install.sh --dev`) pour essayer une version en cours de développement sur un autre dépôt des notes. Elle a son propre identifiant (`org.notium.NotiumBGDev`), son logo sur tuile bleue `#007791`, son service, ses réglages et son clone ; seuls les modèles sont partagés. Voir la section « Notium BG dev » du README.
- **Linux Mint.** `install.sh` prend en charge Linux Mint 27 (bureau Cinnamon) en plus d'Ubuntu : il affiche le système trouvé et ne prévient plus que pour les systèmes qui ne sont pas bâtis sur Ubuntu. Linux Mint utilise systemd comme Ubuntu : le service et l'entrée du menu s'installent de la même façon.
- **Nouveau logo pour Notium BG** : tuile violette `#52006f` au lieu de bleue ; le bleu `#007791` passe à Notium BG dev.

## 0.2.0

Version mineure : les erreurs du service se voient enfin dans la fenêtre de suivi.

### Mise à jour

Relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

### Changements

- **Erreurs git signalées dans la fenêtre.** Quand un passage du service échoue sur une commande git (clonage, synchronisation, envoi), un bandeau rouge en haut de la fenêtre le dit, avec la réponse de git, depuis quand le service échoue et quoi faire ; l'en-tête passe à « Service en échec ». Le bandeau disparaît dès qu'un passage réussit. Un envoi impossible met désormais le passage en échec (il passait jusqu'ici pour réussi).
- **Journal plus parlant.** Une erreur git y dit pourquoi, en mots fixes : « git fetch : code 128 (clé SSH refusée ou indisponible) » au lieu de « code 128 » seul.
- **Clé SSH dédiée** : le README explique comment éviter l'agent du trousseau GNOME, qui n'est pas toujours prêt pour le service juste après l'ouverture de session.

## 0.1.0

Première version de Notium BG, le compagnon de bureau de [Notium](https://github.com/notium/notium) (1.1 ou plus récent) : il transcrit en texte, sur un poste Linux et sans aucun service web, les notes vocales enregistrées dans le dépôt des notes.

### Installation et mise à jour

Sur Ubuntu, une seule commande installe Notium BG, et la relancer le met à jour :

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

Elle installe les paquets nécessaires, compile Notium BG depuis le code de cette version (carte graphique par Vulkan si le poste en a une), lance les tests, télécharge les modèles en vérifiant leur empreinte, puis met en place le service utilisateur systemd et l'entrée « Notium BG » du menu. Voir le [README](README.md#installation-ubuntu).

### Ce que fait cette version

- **Transcription des notes vocales.** Chaque ligne `{{Voice}}` dont l'enregistrement n'a pas encore de transcription est transcrite en local (whisper.cpp, modèle Whisper large-v3, français ou anglais), par tronçons d'une trentaine de secondes coupés sur les silences. Après un arrêt, la transcription reprend au tronçon suivant.
- **Écriture prudente dans les notes.** Le texte est inséré en citation sous la ligne `{{Voice}}`, avec `<nom>.transcript.json` à côté de l'audio, dans un seul commit. Notium BG n'écrit que dans une note calme depuis 10 minutes, toujours sur la dernière version du dépôt, et ne réécrit jamais une ligne existante ni une citation corrigée.
- **Service de fond** (systemd, utilisateur) : un passage par minute, priorité basse pour laisser le poste réactif.
- **Fenêtre de suivi** (« Notium BG » dans le menu) : association du dépôt des notes avec vérification de l'accès SSH, transcriptions en cours, en attente (et pourquoi), en échec (relançables) et terminées.
- **Journal local** sans aucun contenu ni nom de note, gardé 7 jours.
- **Banc d'essai** `notium-bench` pour mesurer la fidélité d'un modèle (WER) sur FLEURS ou sur vos propres enregistrements.
- Dépendances copiées dans `vendor/` et forkées sous l'organisation `notium`, figées sur un commit ; SBOM dans `SBOM.csv`.

### Limites connues

- Linux seulement ; le script d'installation vise Ubuntu (26.04 LTS).
- Le service tourne pendant la session de l'utilisateur ; il ne transcrit pas quand personne n'est connecté.
- La clé SSH du dépôt des notes doit servir sans invite (agent SSH de la session, ou clé déclarée dans `~/.ssh/config`).
- Le premier téléchargement du modèle fait 2,9 Go.
