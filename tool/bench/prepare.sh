#!/usr/bin/env bash
# Télécharge ce qu'il faut au banc d'essai, dans bench-data/ (ignoré par
# git) :
#   - le modèle Whisper large-v3 (2,9 Gio), vérifié par son empreinte SHA-1
#     publiée par whisper.cpp (models/README.md) ;
#   - le modèle de détection d'activité vocale Silero v6.2.0 (moins de 1 Mo) ;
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

model=$data/models/ggml-large-v3.bin
fetch https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3.bin "$model"
echo "ad82bf6a9043ceed055076d0fd39f5f186ff8062  $model" | sha1sum -c -

vad=$data/models/ggml-silero-v6.2.0.bin
fetch https://huggingface.co/ggml-org/whisper-vad/resolve/main/ggml-silero-v6.2.0.bin "$vad"
echo "Empreinte du modèle VAD (à figer dans la conception) :"
sha256sum "$vad"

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
