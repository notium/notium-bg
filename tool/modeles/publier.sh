#!/usr/bin/env bash
# Copie les modèles de transcription dans une release du dépôt notium-bg,
# pour ne plus dépendre de Hugging Face : téléchargement aux commits figés
# ci-dessous, contrôle des empreintes SHA-256, puis publication.
#
# Lancé par .github/workflows/modeles.yml, à la demande seulement (Actions →
# « Publier les modèles » → Run workflow). Une release GitHub limite chaque
# fichier à 2 Gio : Whisper large-v3 (2,9 Gio) est coupé en deux parties, à
# remettre bout à bout avec cat.
#
# Usage :
#   tool/modeles/publier.sh --preparer DOSSIER   prépare les fichiers, sans rien publier
#   tool/modeles/publier.sh --publier DOSSIER    prépare, puis crée la release (gh, GH_TOKEN)
set -euo pipefail

# Une release publiée ne change plus : pour d'autres modèles, augmenter le
# numéro. Le nom ne commence pas par « v » suivi d'un chiffre, réservé aux
# versions de Notium BG.
TAG=modeles-1

HF=https://huggingface.co
# fichier, adresse (commit figé), empreinte SHA-256
MODELES=(
  "ggml-large-v3.bin $HF/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-large-v3.bin 64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2"
  "ggml-silero-v6.2.0.bin $HF/ggml-org/whisper-vad/resolve/9ffd54a1e1ee413ddf265af9913beaf518d1639b/ggml-silero-v6.2.0.bin 2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987"
)
TAILLE_PARTIE=2000M # moins de 2 Gio

erreur() { printf 'Erreur : %s\n' "$*" >&2; exit 1; }

[ $# = 2 ] || erreur "usage : publier.sh --preparer|--publier DOSSIER"
action=$1
case $action in --preparer | --publier) ;; *) erreur "action inconnue : $action" ;; esac
racine=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$2"
dossier=$(cd "$2" && pwd)
[ -z "$(ls -A "$dossier")" ] || erreur "$dossier n'est pas vide"

if [ "$action" = --publier ]; then
  : "${GITHUB_REPOSITORY:?dépôt où publier, par exemple notium/notium-bg}"
  : "${GITHUB_SHA:?commit que la release désigne}"
  if gh release view "$TAG" --repo "$GITHUB_REPOSITORY" > /dev/null 2>&1; then
    erreur "la release $TAG existe déjà"
  fi
fi

cd "$dossier"
for modele in "${MODELES[@]}"; do
  read -r fichier url attendu <<< "$modele"
  echo "Téléchargement de $fichier…"
  curl -fsSL --retry 3 -o "$fichier" "$url"
  echo "$attendu  $fichier" | sha256sum -c - || erreur "empreinte inattendue pour $fichier"
  echo "$attendu  $fichier" >> SHA256SUMS
done

# ggml-large-v3.bin.partie-1, .partie-2…
split -b "$TAILLE_PARTIE" -a 1 --numeric-suffixes=1 ggml-large-v3.bin ggml-large-v3.bin.partie-
attendu=$(awk '$2 == "ggml-large-v3.bin" { print $1 }' SHA256SUMS)
[ "$(cat ggml-large-v3.bin.partie-* | sha256sum | cut -d' ' -f1)" = "$attendu" ] ||
  erreur "les parties ne redonnent pas ggml-large-v3.bin"
rm ggml-large-v3.bin
sha256sum ggml-large-v3.bin.partie-* >> SHA256SUMS
# La licence MIT demande de joindre son texte et les droits d'auteur.
cp "$racine/licenses/MIT.txt" LICENCE-MIT.txt
ls -l

[ "$action" = --publier ] || exit 0

notes=$(mktemp)
trap 'rm -f "$notes"' EXIT
cat > "$notes" <<'NOTES'
Modèles de transcription utilisés par Notium BG, copiés sans modification. Ce n'est pas une version de Notium BG.

- Whisper large-v3 (OpenAI), au format ggml, depuis `ggerganov/whisper.cpp` sur Hugging Face, en deux parties : `cat ggml-large-v3.bin.partie-* > ggml-large-v3.bin`
- Silero VAD v6.2.0 (Silero Team), au format ggml, depuis `ggml-org/whisper-vad` sur Hugging Face

Empreintes dans `SHA256SUMS`. Licence MIT, texte et droits d'auteur dans `LICENCE-MIT.txt`.
NOTES
# Brouillon d'abord : la release n'est visible qu'une fois complète.
gh release create "$TAG" --repo "$GITHUB_REPOSITORY" --target "$GITHUB_SHA" \
  --draft --prerelease --title "Modèles de transcription 1" --notes-file "$notes" ./*
gh release edit "$TAG" --repo "$GITHUB_REPOSITORY" --draft=false
