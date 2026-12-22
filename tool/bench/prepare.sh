#!/usr/bin/env bash
# Télécharge ce qu'il faut au banc d'essai, dans bench-data/ (ignoré par
# git) :
#   - le modèle Whisper large-v3 (2,9 Gio), en deux parties ;
#   - le modèle de détection d'activité vocale Silero v6.2.0 (moins de 1 Mo) ;
#     tous deux pris dans la release modeles-1 de notium-bg et vérifiés par
#     leur empreinte SHA-256 ;
#   - la partie « test » du jeu FLEURS en français et en anglais
#     (CC-BY-4.0). Les archives complètes font 2,2 et 1,8 Go ; seuls les
#     fichiers de test sont gardés.
#
# Usage, à la racine du dépôt : tool/bench/prepare.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
data=${BENCH_DATA:-$root/bench-data}
mkdir -p "$data/models"

fetch() { # url fichier
  [ -s "$2" ] && return
  echo "Téléchargement de $(basename "$2")…"
  curl -fL --retry 3 -o "$2.part" "$1"
  mv "$2.part" "$2"
}

modeles=https://github.com/notium/notium-bg/releases/download/modeles-1
model=$data/models/ggml-large-v3.bin
if [ ! -s "$model" ]; then
  fetch "$modeles/ggml-large-v3.bin.partie-1" "$model.partie-1"
  fetch "$modeles/ggml-large-v3.bin.partie-2" "$model.partie-2"
  cat "$model.partie-1" "$model.partie-2" > "$model.part"
  mv "$model.part" "$model"
  rm "$model.partie-1" "$model.partie-2"
fi
echo "64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2  $model" | sha256sum -c -

vad=$data/models/ggml-silero-v6.2.0.bin
fetch "$modeles/ggml-silero-v6.2.0.bin" "$vad"
echo "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987  $vad" | sha256sum -c -

for lang in fr_fr en_us; do
  [ -f "$data/fleurs/$lang/test.tsv" ] && continue
  mkdir -p "$data/fleurs"
  echo "Téléchargement de FLEURS $lang (partie test)…"
  curl -fL --retry 3 "https://storage.googleapis.com/xtreme_translations/FLEURS102/$lang.tar.gz" |
    tar -xz -C "$data/fleurs" --wildcards "$lang/test.tsv" "$lang/audio/test/*"
done

cat <<MSG

Prêt. Exemples :
  go build ./cmd/notium-bench
  ./notium-bench -model $model -vad-model $vad -fleurs $data/fleurs/fr_fr -limit 200 -csv fr.csv
  ./notium-bench -model $model -vad-model $vad -fleurs $data/fleurs/en_us -limit 200 -csv en.csv
MSG
