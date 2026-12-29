#!/bin/sh
# Build the optional CPU backend from the same revision as setup.sh.
set -eu
cd "$(dirname "$0")"
revision=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
src=.tinyasr/source
if ! command -v cargo >/dev/null; then
  echo "Install a recent stable Rust toolchain with Cargo first." >&2
  exit 1
fi

if [ ! -d "$src/.git" ]; then
  git init -q "$src"
  git -C "$src" remote add origin https://github.com/dkaraush/tinyasr.git
  git -C "$src" config remote.origin.promisor true
  git -C "$src" config remote.origin.partialclonefilter blob:none
  git -C "$src" sparse-checkout set src include
fi
if ! git -C "$src" cat-file -e "$revision^{commit}" 2>/dev/null; then
  git -C "$src" fetch --filter=blob:none --depth=1 origin "$revision"
fi
# Build from a clean export. Never edit the original checkout.
build=.tinyasr/native
mkdir -p "$build"
git -C "$src" checkout --detach "$revision"
git -C "$src" diff --quiet "$revision" -- Cargo.toml include src || {
  echo "Unexpected changes in the TinyASR checkout." >&2
  exit 1
}
cp -R "$src"/Cargo.toml "$src"/LICENSE "$src"/README.md "$src"/include "$src"/src "$build/"

# TinyASR Go changes two scheduling choices in the pinned source.
# Request drafts every four 40 ms frames, keeping adaptive CPU backoff.
# Reserve the wider search for utterance boundaries and Finish.
sed -e 's/const REFRESH: i64 = 5120;/const REFRESH: i64 = 2560; \/\/ TinyASR Go: 160 ms draft interval./' \
    -e 's/if self.opt.low_cpu \&\& !final_pass/if !final_pass/' \
    "$build/src/session.rs" > "$build/session.rs"
grep -q 'const REFRESH: i64 = 2560;' "$build/session.rs"
grep -q 'let beam = if !final_pass' "$build/session.rs"
mv "$build/session.rs" "$build/src/session.rs"
cargo build --manifest-path "$build/Cargo.toml" --target-dir "$build/target" --release --features c-api --offline
echo "Native library ready. Start the server with go run -tags tinyasr_native ."
