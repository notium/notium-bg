# Notes de version

## 2.0.0

Version majeure : un assistant relie vos notes sans connaître Git, et la fenêtre existe en français et en anglais.

### Mise à jour

Sous Linux, relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

Sous Windows, lancer `notium-bg-2.0.0-windows-setup.exe` par-dessus la version installée.

Les dépôts déjà associés continuent avec la même clé SSH, sans rien refaire. Revenir ensuite à une version antérieure demande d'associer de nouveau les espaces reliés avec l'assistant.

### Changements

- **Assistant de configuration.** Avec GitHub, saisissez un code sur la page de GitHub, choisissez vos espaces, et Notium BG s'occupe du reste : il n'y a plus de clé à copier. L'accès à votre compte n'est jamais écrit sur le disque, et il est oublié ensuite. Notium BG refuse un espace public et ne crée jamais d'espace.
- **Configuration manuelle** pour un autre hébergeur ou un serveur personnel : l'adresse de la page du navigateur suffit, la fenêtre montre l'adresse SSH qu'elle en tire. L'accès est vérifié en lecture et en écriture avant de relier le dépôt.
- **Une clé SSH par espace**, qui n'ouvre que cet espace. Des espaces de plusieurs comptes GitHub se relient sans invitation. Dissocier un espace supprime sa clé du poste, et la fenêtre dit où la retirer chez GitHub.
- **« Reconnecter »** rétablit l'accès à un espace que l'hébergeur refuse, sans toucher aux autres.
- **Un espace encore vide** attend la première note au lieu d'être en échec.
- **Français ou anglais.** La fenêtre suit la langue du système : français s'il est en français, anglais sinon. La langue se choisit aussi dans « Réglages » et change aussitôt.
- **Nouvelles versions annoncées** en bas de la page d'accueil. Une fois par jour, quand la fenêtre est ouverte, Notium BG lit le numéro de la dernière version sur notium.org, sans rien envoyer sur vous ni sur vos notes. « Vérifier les nouvelles versions », dans « Réglages », désactive cette lecture.
- La fenêtre parle d'« espace » plutôt que de « dépôt », sauf en configuration manuelle, et ses menus ont une icône.
- Le nom « Notium » et le logo ne sont plus couverts par la licence CeCILL v2.1. La licence du code ne change pas : voir le README.

## 1.1.0

Version mineure : une nouvelle fenêtre, plus lisible et toujours sombre.

### Mise à jour

Sous Linux, relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

Sous Windows, lancer `notium-bg-1.1.0-windows-setup.exe` par-dessus la version installée.

### Changements

- **Page d'accueil.** La fenêtre s'ouvre sur la transcription en cours, en grand, avec son avancée. Dessous, trois notes vocales au plus : d'abord celles en échec, avec « Réessayer », puis celles qui avancent ou attendent. Quand tout est transcrit, elle le dit et montre les dernières terminées.
- **Erreurs plus claires.** Un dépôt en échec, un service arrêté ou l'absence de dépôt prennent la place principale, avec quoi faire. « Détails » donne la réponse de git. Le bandeau rouge disparaît.
- **Une page par sujet**, dans la même fenêtre : « Tout voir » pour les transcriptions regroupées par état, « Dépôts » et « Réglages ». La clé SSH se copie aussi depuis « Réglages ».
- **Toujours en thème sombre.** Sous Windows, la fenêtre suivait le thème clair du système et s'affichait sur fond blanc. La barre de titre est sombre elle aussi.
- Les dates d'enregistrement sont plus courtes : « 22/12 à 19:00 », avec l'année si ce n'est pas celle en cours.

## 1.0.0

Version majeure : Notium BG suit plusieurs dépôts des notes.

### Mise à jour

Sous Linux, relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

Sous Windows, lancer `notium-bg-1.0.0-windows-setup.exe` par-dessus la version installée.

Le dépôt déjà associé devient le premier de la liste, sans nouveau clonage ni transcription refaite. Revenir ensuite à une version antérieure demande de l'associer de nouveau.

### Changements

- **Plusieurs dépôts des notes.** La fenêtre en montre la liste, avec « Ajouter un dépôt… » et « Dissocier ». Pour changer l'adresse d'un dépôt, le dissocier puis l'ajouter de nouveau. Un dépôt déjà dans la liste est refusé, même si son adresse est écrite autrement.
- **Les dépôts ne se gênent pas.** Un dépôt en échec n'arrête pas les autres, et le bandeau rouge dit lequel. Dissocier un dépôt n'interrompt pas la transcription en cours d'un autre. Un serveur SSH qui ne répond pas est abandonné après 15 secondes.
- **Une transcription à la fois**, la plus ancienne d'abord, tous dépôts confondus. Avec plusieurs dépôts, chaque note vocale nomme le sien, et le journal aussi, sans l'adresse.
- **Une seule clé SSH pour tous les dépôts.** Pour un dépôt d'un autre compte GitHub, y inviter le compte qui a la clé, avec le droit d'écriture : voir « Clé SSH » dans le README. Les « Deploy keys » de GitHub ne conviennent pas à plusieurs dépôts.
- **Dock d'Ubuntu** : Notium BG et Notium BG dev y sont reconnus comme des applications, avec leur logo.
- Un fichier `reglages.json` illisible n'est plus remplacé à l'ajout d'un dépôt, pour ne pas oublier les autres.

## 0.5.0

Version mineure : Notium BG s'installe sous Windows, crée sa propre clé SSH et se désinstalle sans rien laisser.

### Mise à jour

Sous Linux, relancer la commande d'installation : elle prend la dernière version publiée et garde les réglages, les modèles et l'état des transcriptions.

```sh
curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
```

### Changements

- **Notium BG sous Windows 10 et 11.** Un seul fichier, `notium-bg-0.5.0-windows-setup.exe`, installe Notium BG sans droits d'administrateur. Il contient son propre Git et télécharge les modèles de transcription (2,9 Go) la première fois. Le service démarre à chaque ouverture de session. L'installateur n'est pas signé : Windows affiche un avertissement, voir le README.
- **Clé SSH créée à l'installation**, sous Linux et sous Windows : `.ssh/notium_bg`, sans phrase de passe, réservée à Notium BG. Elle est réutilisée si elle existe déjà. La fenêtre la montre au moment d'associer le dépôt, avec « Copier la clé » et « Ouvrir GitHub », et GitHub est reconnu d'office. Vos autres clés continuent de servir.
- **La désinstallation ne laisse rien sur le poste.** Elle supprime aussi les réglages, la copie locale des notes, l'état des transcriptions, le journal, les modèles et la clé SSH. Vos notes restent dans le dépôt distant. Sous Linux, les modèles restent tant que Notium BG ou Notium BG dev est encore installé.
- **« Dissocier » dissocie complètement le dépôt.** Le dépôt n'est plus enregistré que dans `reglages.json`. La variable `NOTIUM_BG_REPO` et l'option `-repo` n'existent plus ; si aucun dépôt n'a été choisi dans la fenêtre, celui de la variable est repris une seule fois.
- **Le délai avant transcription n'est plus que dans `reglages.json`**, réglé depuis la fenêtre. La variable `NOTIUM_BG_CALM` et l'option `-calm` n'existent plus : si vous les utilisiez, choisissez le délai dans la fenêtre.
- Le titre de la fenêtre affiche la version installée.
- Les fins de ligne des notes sont gardées quel que soit le réglage de Git, et un verrou laissé par un Git arrêté net ne bloque plus le service.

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
