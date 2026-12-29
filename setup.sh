#!/bin/sh
set -eu

cd "$(dirname "$0")"
revision=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
export base="https://raw.githubusercontent.com/dkaraush/tinyasr/$revision"

if command -v sha256sum >/dev/null 2>&1; then
  export checksum=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  export checksum=shasum
else
  echo "Install sha256sum or shasum to verify the TinyASR files." >&2
  exit 1
fi

mkdir -p .tinyasr/web .tinyasr/models
cd .tinyasr

# Each worker receives one digest and path. Only publish verified files,
# so an interrupted setup never leaves a partial model in the language list.
xargs -n 2 -P 4 sh -ec '
  digest=$1
  path=$2
  verify() {
    if [ "$checksum" = sha256sum ]; then
      result=$(sha256sum "$1") || return 1
    else
      result=$(shasum -a 256 "$1") || return 1
    fi
    [ "${result%% *}" = "$digest" ]
  }

  if [ -f "$path" ] && verify "$path"; then
    echo "Verified $path"
    exit 0
  fi

  echo "Downloading $path"
  curl -fsSL --retry 4 --connect-timeout 30 "$base/$path" -o "$path.part"
  if ! verify "$path.part"; then
    echo "SHA-256 mismatch for $path" >&2
    exit 1
  fi
  mv "$path.part" "$path"
' fetch < ../models.sha256

echo "TinyASR is ready. Run go run . from the project directory."
