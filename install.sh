#!/usr/bin/env bash
# Installe ou met à jour Notium BG sur un poste Ubuntu ou Linux Mint, pour
# l'utilisateur courant : paquets nécessaires, bibliothèques C, commande notium-bg, modèles
# de transcription, service utilisateur systemd et entrée du menu des
# applications.
#
# Première installation, ou mise à jour vers la dernière version publiée :
#
#   curl -fsSL https://raw.githubusercontent.com/notium/notium-bg/main/install.sh | bash
#
# Depuis un clone du dépôt, pour installer ce clone tel quel :
#
#   ./install.sh
#
# Notium BG dev, une seconde installation qui tourne à côté de la première
# sur un autre dépôt des notes : ajouter --dev (… | bash -s -- --dev).
#
# Options : ./install.sh --aide
set -euo pipefail

DEPOT_URL=${NOTIUM_BG_DEPOT_URL:-https://github.com/notium/notium-bg.git}

# Modèles téléchargés à l'installation, vérifiés par leur empreinte SHA-256
# Ils viennent de la release modeles-1 de ce dépôt (tool/modeles/publier.sh),
# où Whisper large-v3 est en deux parties : GitHub limite un fichier à 2 Gio.
MODELES_URL=https://github.com/notium/notium-bg/releases/download/modeles-1
MODELE_SHA256=64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2
VAD_SHA256=2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987

data_home=${XDG_DATA_HOME:-$HOME/.local/share}
case $data_home in /*) ;; *) data_home=$HOME/.local/share ;; esac
bin_dir=$HOME/.local/bin
unit_dir=$HOME/.config/systemd/user
# Les modèles servent aux deux éditions (Notium BG et Notium BG dev).
models_dir=$data_home/notium-bg/models
apps_dir=$data_home/applications
icons_dir=$data_home/icons/hicolor

aide() {
  cat <<'AIDE'
Installe ou met à jour Notium BG pour l'utilisateur courant (Ubuntu ou
Linux Mint).

  install.sh [options]

Sans --source, lancé hors d'un clone (par exemple par curl … | bash), le
script garde son propre clone dans ~/.local/share/notium-bg/source et y prend
la dernière version publiée. Relancer la même commande met à jour.

Options :
  --version V        version à installer (v0.4.1, main…) ; par défaut la
                     dernière version publiée
  --source DOSSIER   installe ce clone du dépôt tel quel
  --gpu | --cpu      avec ou sans la carte graphique (Vulkan) ; par défaut,
                     la carte graphique si le poste en a une
  --sans-paquets     n'installe aucun paquet (apt, sudo)
  --sans-tests       ne lance pas les tests avant la construction
  --sans-modeles     ne télécharge pas les modèles de transcription
  --binaire FICHIER  installe cette commande notium-bg déjà construite
  --dev              Notium BG dev : commande notium-bg-dev, service, réglages,
                     dépôt associé et entrée du menu à part, logo bleu ; les
                     deux éditions tournent en même temps. Par défaut, branche
                     main ; les modèles sont partagés avec Notium BG
  --desinstaller     retire tout : commande, service, entrée du menu, clé SSH
                     (~/.ssh/notium_bg), réglages, copie locale des notes et
                     journal ; les modèles aussi, sauf si l'autre édition,
                     encore installée, s'en sert
  --aide             cette aide
AIDE
}

etape() { printf '\n== %s\n' "$*"; }
info() { printf '   %s\n' "$*"; }
erreur() { printf 'Erreur : %s\n' "$*" >&2; exit 1; }

version=
source_dir=
gpu=auto
paquets=1
tests=1
modeles=1
binaire=
desinstaller=0
dev=0
args=("$@")
while [ $# -gt 0 ]; do
  case $1 in
    --version) [ $# -ge 2 ] || erreur "--version attend une valeur"; version=$2; shift ;;
    --version=*) version=${1#*=} ;;
    --source) [ $# -ge 2 ] || erreur "--source attend un dossier"; source_dir=$2; shift ;;
    --source=*) source_dir=${1#*=} ;;
    --gpu) gpu=vulkan ;;
    --cpu) gpu=cpu ;;
    --sans-paquets) paquets=0 ;;
    --sans-tests) tests=0 ;;
    --sans-modeles) modeles=0 ;;
    --binaire) [ $# -ge 2 ] || erreur "--binaire attend un fichier"; binaire=$2; shift ;;
    --binaire=*) binaire=${1#*=} ;;
    --desinstaller) desinstaller=1 ;;
    --dev) dev=1 ;;
    -h | --aide | --help) aide; exit 0 ;;
    *) erreur "option inconnue : $1 (voir --aide)" ;;
  esac
  shift
done

# Tout ce qui distingue Notium BG dev de Notium BG : commande, dossiers,
# service, entrée du menu et icône portent un autre nom.
if [ "$dev" = 1 ]; then
  nom=notium-bg-dev
  autre_nom=notium-bg
  app_id=org.notium.NotiumBGDev
  titre="Notium BG dev"
  edition=dev
else
  nom=notium-bg
  autre_nom=notium-bg-dev
  app_id=org.notium.NotiumBG
  titre="Notium BG"
  edition=
fi
config_dir=$HOME/.config/$nom
state_home=${XDG_STATE_HOME:-$HOME/.local/state}
case $state_home in /*) ;; *) state_home=$HOME/.local/state ;; esac
# Clé SSH réservée à cette édition, sous le nom que lui donne notium-bg
# cle-ssh (internal/sshkey) : ~/.ssh/notium_bg ou ~/.ssh/notium_bg_dev.
cle_ssh=$HOME/.ssh/${nom//-/_}
source_geree=$data_home/$nom/source

# Chemin absolu : un nom seul (« notium-bg ») serait sinon cherché dans le
# PATH au lancement.
if [ -n "$binaire" ]; then
  [ -f "$binaire" ] || erreur "commande introuvable : $binaire"
  binaire=$(cd "$(dirname "$binaire")" && pwd)/$(basename "$binaire")
fi

[ "$(id -u)" != 0 ] || erreur "lancez ce script avec votre compte, sans sudo : le service est propre à l'utilisateur."

# systemctl --user, sans échouer si la session n'a pas de gestionnaire
# systemd (connexion SSH sans session graphique, conteneur…).
systemd_ok() { systemctl --user show-environment > /dev/null 2>&1; }

# Le bureau garde un index des icônes et des applications.
actualiser_menu() {
  command -v gtk-update-icon-cache > /dev/null && gtk-update-icon-cache -q -f -t "$icons_dir" 2> /dev/null || true
  command -v update-desktop-database > /dev/null && update-desktop-database -q "$apps_dir" 2> /dev/null || true
}

desinstaller_tout() {
  etape "Désinstallation de $titre"
  if systemd_ok; then
    systemctl --user disable --now "$nom.service" > /dev/null 2>&1 || true
  fi
  rm -f "$unit_dir/$nom.service" "$bin_dir/$nom" "$apps_dir/$app_id.desktop"
  rm -f "$icons_dir"/*/apps/"$app_id.png" "$icons_dir/scalable/apps/$app_id.svg"
  actualiser_menu
  rm -f "$cle_ssh" "$cle_ssh.pub"
  # Réglages, clone des notes (elles restent dans le dépôt distant), état des
  # transcriptions, journal, clone d'installation, et ce que Fyne garde pour la
  # fenêtre.
  rm -rf "$config_dir" "${state_home:?}/$nom" "$source_geree"
  rm -rf "${XDG_CONFIG_HOME:-$HOME/.config}/fyne/$app_id" "${XDG_CACHE_HOME:-$HOME/.cache}/fyne/$app_id"
  if systemd_ok; then systemctl --user daemon-reload || true; fi
  info "Commande, service, entrée du menu et clé SSH $cle_ssh retirés."
  info "Réglages, copie locale des notes, état des transcriptions et journal supprimés."
  info "Vos notes restent dans le dépôt distant."
  info "Si vous aviez ajouté cette clé à GitHub, retirez-la aussi de votre compte."
  # Les deux éditions partagent les modèles : la dernière retirée les supprime.
  if [ -e "$bin_dir/$autre_nom" ]; then
    info "Modèles gardés pour $autre_nom, encore installé : $models_dir"
  else
    rm -rf "$models_dir"
    info "Modèles de transcription supprimés : $models_dir"
  fi
  rmdir "$data_home/$nom" "$data_home/notium-bg" 2> /dev/null || true
}

if [ "$desinstaller" = 1 ]; then
  desinstaller_tout
  exit 0
fi

# --- Où prendre le code ------------------------------------------------------

est_un_clone() { [ -f "$1/go.mod" ] && [ -d "$1/cmd/notium-bg" ] && grep -q '^module github.com/notium/notium-bg$' "$1/go.mod"; }

if [ -z "$source_dir" ] && [ -z "$binaire" ]; then
  script_dir=
  if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
    script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
  fi
  if [ -n "$script_dir" ] && est_un_clone "$script_dir" && [ -z "$version" ]; then
    source_dir=$script_dir
  else
    # Clone propre à l'installation : on y prend la version demandée, puis
    # on passe la main au install.sh de cette version.
    command -v git > /dev/null || {
      [ "$paquets" = 1 ] || erreur "git est nécessaire"
      sudo apt-get update -q && sudo apt-get install -y -q git ca-certificates
    }
    etape "Code source de $titre"
    if [ -d "$source_geree/.git" ]; then
      git -C "$source_geree" fetch -q --tags --force --prune origin
    else
      rm -rf "$source_geree"
      mkdir -p "$(dirname "$source_geree")"
      git clone -q "$DEPOT_URL" "$source_geree"
    fi
    # Notium BG dev suit la branche main, sauf --version.
    if [ -z "$version" ] && [ "$dev" = 1 ]; then version=main; fi
    if [ -z "$version" ]; then
      version=$(git -C "$source_geree" tag -l 'v[0-9]*' --sort=-v:refname | head -n 1)
      [ -n "$version" ] || { version=main; info "Aucune version publiée : branche main."; }
    fi
    if git -C "$source_geree" rev-parse -q --verify "refs/tags/$version" > /dev/null; then
      ref=refs/tags/$version
    elif git -C "$source_geree" rev-parse -q --verify "refs/remotes/origin/$version" > /dev/null; then
      ref=refs/remotes/origin/$version
    else
      erreur "version introuvable : $version"
    fi
    git -C "$source_geree" checkout -q -f --detach "$ref"
    git -C "$source_geree" clean -q -fd -e third_party/
    info "Version $version"
    # Le install.sh de la version choisie fait la suite.
    passe=()
    skip=0
    for a in "${args[@]}"; do
      if [ "$skip" = 1 ]; then skip=0; continue; fi
      case $a in
        --version) skip=1 ;;
        --version=*) ;;
        *) passe+=("$a") ;;
      esac
    done
    exec bash "$source_geree/install.sh" --source "$source_geree" ${passe[@]+"${passe[@]}"}
  fi
fi

if [ -n "$source_dir" ]; then
  source_dir=$(cd "$source_dir" && pwd)
  est_un_clone "$source_dir" || erreur "$source_dir n'est pas un clone de notium-bg"
fi

# Fichiers d'installation (service, icônes…) : ceux du clone, ou ceux à côté
# du script avec --binaire.
if [ -n "$source_dir" ]; then
  fichiers=$source_dir
else
  fichiers=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fi
[ -f "$fichiers/packaging/systemd/$nom.service" ] || erreur "fichiers d'installation introuvables dans $fichiers"

# Systèmes prévus : Ubuntu, et les systèmes bâtis sur Ubuntu, Linux Mint en
# tête (ID=linuxmint, ID_LIKE="ubuntu debian"). Linux Mint prend ses paquets
# chez Ubuntu et démarre, lui aussi, avec systemd : le reste du script ne
# change pas. NOTIUM_BG_OS_RELEASE ne sert qu'aux tests.
os_release=${NOTIUM_BG_OS_RELEASE:-/etc/os-release}
if [ -f "$os_release" ]; then
  # Sous-shell : os-release définit VERSION, NAME…, qui ne doivent pas
  # remplacer les variables du script.
  systeme=$(
    # shellcheck disable=SC1090
    . "$os_release"
    case " ${ID:-} ${ID_LIKE:-} " in
      *" ubuntu "*) prevu=1 ;;
      *) prevu=0 ;;
    esac
    printf '%s %s' "$prevu" "${PRETTY_NAME:-${NAME:-inconnu}}"
  )
  info "Système : ${systeme#* }"
  [ "${systeme%% *}" = 1 ] || info "Attention : ce script est prévu pour Ubuntu et Linux Mint ; les paquets peuvent manquer ou porter un autre nom."
fi

if [ "$gpu" = auto ]; then
  gpu=cpu
  if compgen -G '/dev/dri/renderD*' > /dev/null; then gpu=vulkan; fi
fi

# --- Paquets ----------------------------------------------------------------

go_suffisant() { # go ≥ 1.21 sait télécharger la version fixée dans go.mod
  command -v go > /dev/null || return 1
  local v
  v=$(go env GOVERSION 2> /dev/null) || return 1
  v=${v#go}
  local maj=${v%%.*} reste=${v#*.}
  local min=${reste%%[!0-9]*}
  [ "${maj:-0}" -gt 1 ] || { [ "${maj:-0}" -eq 1 ] && [ "${min:-0}" -ge 21 ]; }
}

if [ "$paquets" = 1 ] && [ -z "$binaire" ]; then
  etape "Paquets du système (apt)"
  voulus=(git ca-certificates curl cmake build-essential pkg-config
    libgl1-mesa-dev libx11-dev libxcursor-dev libxrandr-dev libxinerama-dev
    libxi-dev libxxf86vm-dev libwayland-dev libxkbcommon-dev)
  [ "$gpu" = vulkan ] && voulus+=(libvulkan-dev glslc spirv-headers mesa-vulkan-drivers)
  go_suffisant || voulus+=(golang-go)
  manquants=()
  for p in "${voulus[@]}"; do
    [ "$(dpkg-query -W -f='${Status}' "$p" 2> /dev/null || true)" = "install ok installed" ] || manquants+=("$p")
  done
  if [ ${#manquants[@]} -gt 0 ]; then
    info "À installer (sudo) : ${manquants[*]}"
    sudo apt-get update -q
    sudo apt-get install -y -q --no-install-recommends "${manquants[@]}"
  else
    info "Déjà installés."
  fi
elif [ "$modeles" = 1 ]; then
  command -v curl > /dev/null || erreur "curl est nécessaire pour télécharger les modèles"
fi

# --- Construction ------------------------------------------------------------

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [ -z "$binaire" ]; then
  go_suffisant || erreur "Go 1.21 ou plus récent est nécessaire (paquet golang-go)"
  # La version exacte de Go (go.mod) est téléchargée au besoin, même si le
  # paquet golang-go d'Ubuntu (et de Linux Mint) fixe GOTOOLCHAIN=local.
  export GOTOOLCHAIN=auto
  cd "$source_dir"

  etape "Bibliothèques C (libopus, whisper.cpp) — $([ "$gpu" = vulkan ] && echo "carte graphique, Vulkan" || echo "processeur seul")"
  info "Compilation : quelques minutes la première fois."
  if [ "$gpu" = vulkan ]; then GPU=vulkan tool/deps/build.sh; else GPU='' tool/deps/build.sh; fi
  # shellcheck disable=SC1091
  source tool/deps/env.sh

  if [ "$tests" = 1 ]; then
    etape "Tests"
    go test ./... > "$tmp/tests.log" 2>&1 || {
      cat "$tmp/tests.log" >&2
      erreur "les tests ont échoué : rien n'a été installé (--sans-tests pour passer outre)"
    }
    info "Tous les tests passent."
  fi

  etape "Construction de $nom"
  # Seules les étiquettes de version comptent, pas celle des modèles (modeles-1).
  v=$(git describe --tags --match 'v[0-9]*' --always --dirty 2> /dev/null || echo dev)
  v=${v#v}
  go build -trimpath -ldflags "-X main.version=$v -X main.edition=$edition" -o "$tmp/$nom" ./cmd/notium-bg
  binaire=$tmp/$nom
fi
[ -x "$binaire" ] || erreur "commande introuvable ou non exécutable : $binaire"
nouvelle=$("$binaire" -version) || erreur "$binaire ne démarre pas"
# Une commande de l'autre édition partagerait les dossiers de celle-ci.
case $nouvelle in
  "$nom "*) ;;
  *) erreur "$binaire est « ${nouvelle%% *} », pas $nom$([ "$dev" = 1 ] && echo " (construire avec -ldflags \"-X main.edition=dev\")" || echo " (retirer --dev ?)")" ;;
esac
info "$nouvelle"

# --- Modèles -------------------------------------------------------------------

# Télécharge un modèle, en une ou plusieurs parties mises bout à bout. Un
# téléchargement interrompu reprend où il en était, partie par partie.
telecharger() { # fichier empreinte adresse…
  local dest=$1 attendu=$2 url partie obtenu
  local parties=()
  shift 2
  if [ -s "$dest" ]; then
    info "$(basename "$dest") : déjà présent."
    return
  fi
  info "Téléchargement de $(basename "$dest")…"
  for url in "$@"; do
    partie=$(dirname "$dest")/.${url##*/}
    if [ ! -s "$partie" ]; then
      curl -fL --retry 3 --continue-at - --progress-bar -o "$partie.part" "$url"
      mv "$partie.part" "$partie"
    fi
    parties+=("$partie")
  done
  # Les parties suivantes s'ajoutent à la première : pas de seconde copie
  # complète sur le disque.
  mv "${parties[0]}" "$dest.part"
  for partie in "${parties[@]:1}"; do
    cat "$partie" >> "$dest.part"
    rm -f "$partie"
  done
  obtenu=$(sha256sum "$dest.part" | cut -d' ' -f1)
  if [ "$obtenu" != "$attendu" ]; then
    rm -f "$dest.part"
    erreur "empreinte inattendue pour $(basename "$dest") ($obtenu)"
  fi
  mv "$dest.part" "$dest"
}

if [ "$modeles" = 1 ]; then
  etape "Modèles de transcription ($models_dir)"
  mkdir -p "$models_dir"
  telecharger "$models_dir/ggml-silero-v6.2.0.bin" "$VAD_SHA256" "$MODELES_URL/ggml-silero-v6.2.0.bin"
  if [ ! -s "$models_dir/ggml-large-v3.bin" ]; then info "Whisper large-v3 : 2,9 Go, cela peut prendre un moment."; fi
  telecharger "$models_dir/ggml-large-v3.bin" "$MODELE_SHA256" \
    "$MODELES_URL/ggml-large-v3.bin.partie-1" "$MODELES_URL/ggml-large-v3.bin.partie-2"
fi

# --- Installation ------------------------------------------------------------

etape "Installation"
mkdir -p "$bin_dir" "$config_dir" "$unit_dir" "$apps_dir"
ancienne=
[ -x "$bin_dir/$nom" ] && ancienne=$("$bin_dir/$nom" -version 2> /dev/null || true)
# Remplacement d'un seul coup : le service en cours garde l'ancienne commande
# jusqu'à son redémarrage.
install -m 755 "$binaire" "$bin_dir/.$nom.nouveau"
mv -f "$bin_dir/.$nom.nouveau" "$bin_dir/$nom"
info "Commande : $bin_dir/$nom"

install -m 644 "$fichiers/packaging/systemd/$nom.service" "$unit_dir/$nom.service"
if [ ! -e "$config_dir/$nom.env" ]; then
  # Exemple commun aux deux éditions : seuls les chemins changent.
  sed -e "s|Réglages de Notium BG,|Réglages de $titre,|" \
    -e "s|\.config/notium-bg/|.config/$nom/|g" -e "s|/notium-bg\.env|/$nom.env|" -e "s|(notium-bg fenetre)|($nom fenetre)|" \
    -e "s|^#NOTIUM_BG_STATE=/chemin/notium-bg\$|#NOTIUM_BG_STATE=/chemin/$nom|" \
    "$fichiers/packaging/systemd/notium-bg.env.exemple" > "$tmp/$nom.env"
  install -m 600 "$tmp/$nom.env" "$config_dir/$nom.env"
  info "Réglages avancés : $config_dir/$nom.env"
else
  info "Réglages avancés gardés : $config_dir/$nom.env"
fi

for s in 16 24 32 48 64 128 256 512; do
  install -D -m 644 "$fichiers/packaging/icons/${app_id}_$s.png" "$icons_dir/${s}x${s}/apps/$app_id.png"
done
install -D -m 644 "$fichiers/packaging/icons/$app_id.svg" "$icons_dir/scalable/apps/$app_id.svg"
sed "s|^Exec=.*|Exec=$bin_dir/$nom fenetre|" "$fichiers/packaging/$app_id.desktop" \
  > "$apps_dir/$app_id.desktop"
actualiser_menu
info "Entrée du menu : « $titre »"

# Avant le service, qui s'en sert dès son démarrage. Une clé existante est
# réutilisée. Sans clé, le service se sert de celles de l'utilisateur : un
# échec ici n'arrête donc pas l'installation. Les versions jusqu'à la 0.4.1 ne
# connaissent pas cette commande et n'affichent rien.
etape "Clé SSH"
cle_publique=$("$bin_dir/$nom" cle-ssh) || cle_publique=
case $cle_publique in
  ssh-*)
    info "Clé de $titre : $cle_ssh"
    info "Pour l'afficher de nouveau : $bin_dir/$nom cle-ssh"
    ;;
  *)
    cle_publique=
    info "Pas de clé réservée à $titre : il utilisera vos clés SSH."
    ;;
esac

etape "Service"
if systemd_ok; then
  systemctl --user daemon-reload
  systemctl --user enable "$nom.service" > /dev/null 2>&1
  if systemctl --user is-active --quiet "$nom.service"; then
    systemctl --user restart "$nom.service"
    info "Service redémarré sur la nouvelle version."
  else
    systemctl --user start "$nom.service"
    info "Service démarré ; il démarrera aussi à chaque ouverture de session."
  fi
else
  info "Pas de systemd utilisateur dans cette session : service installé mais pas démarré."
  info "Depuis une session de bureau : systemctl --user enable --now $nom"
fi

etape "Terminé"
if [ -n "$ancienne" ] && [ "$ancienne" != "$nouvelle" ]; then
  info "Mise à jour : $ancienne → $nouvelle"
else
  info "$nouvelle installé."
fi
case ":$PATH:" in
  *":$bin_dir:"*) ;;
  *) info "Ajoutez $bin_dir à votre PATH (ou ouvrez une nouvelle session) pour lancer $nom directement." ;;
esac
info "État du service : systemctl --user status $nom"
info "Mise à jour : relancer la même commande d'installation."
if [ ! -s "$config_dir/reglages.json" ]; then
  if [ -n "$cle_publique" ]; then
    etape "Il reste trois étapes"
    info "1. Copiez la clé SSH de $titre : toute la ligne ci-dessous"
    info "   (triple clic dessus, puis Ctrl+Maj+C)."
    # Sans retrait, pour que le triple clic ne prenne que la clé.
    printf '\n%s\n\n' "$cle_publique"
    info "2. Ajoutez-la à votre compte GitHub : ouvrez https://github.com/settings/ssh/new,"
    info "   collez-la dans « Key », puis « Add SSH key »."
    info "3. Associez maintenant le dépôt des notes : touche Super, puis « $titre »"
    info "   (ou $bin_dir/$nom fenetre)."
    info "La fenêtre montre aussi la clé, avec les boutons « Copier la clé » et « Ouvrir GitHub »."
  else
    info "Associez maintenant le dépôt des notes : touche Super, puis « $titre »"
    info "(ou $bin_dir/$nom fenetre)."
  fi
  [ "$dev" = 0 ] || info "Choisissez un autre dépôt que celui de Notium BG : les deux éditions écriraient sinon dans les mêmes notes."
fi
