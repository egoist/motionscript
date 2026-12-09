#!/bin/sh
set -eu

REPO="egoist/motionscript"
BINARY="mos"
VERSION="${MOS_VERSION:-latest}"

if [ -n "${MOS_INSTALL_DIR:-}" ]; then
  INSTALL_DIR="$MOS_INSTALL_DIR"
elif [ "$(id -u)" -eq 0 ]; then
  INSTALL_DIR="/usr/local/bin"
else
  INSTALL_DIR="${HOME}/.local/bin"
fi

say() {
  printf '%s\n' "$*"
}

err() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

detect_os() {
  os="$(uname -s)"
  case "$os" in
    Darwin) printf 'darwin' ;;
    Linux)  printf 'linux' ;;
    *)      err "unsupported operating system: $os" ;;
  esac
}

detect_arch() {
  os="$1"
  arch="$(uname -m)"
  # On Apple Silicon running under Rosetta 2, prefer native arm64 binary.
  if [ "$os" = "darwin" ] && [ "$arch" = "x86_64" ]; then
    if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = "1" ]; then
      arch="arm64"
    fi
  fi
  case "$arch" in
    x86_64|amd64)  printf 'amd64' ;;
    arm64|aarch64) printf 'arm64' ;;
    *)             err "unsupported architecture: $arch" ;;
  esac
}

download() {
  url="$1"
  out="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 "$url" -o "$out"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$out" "$url"
  else
    err "curl or wget is required to download ${BINARY}"
  fi
}

sha256_file() {
  file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file" | awk '{print $1}'
  else
    printf ''
  fi
}

main() {
  os="$(detect_os)"
  arch="$(detect_arch "$os")"
  archive="${BINARY}_${os}_${arch}.tar.gz"

  if [ "$VERSION" = "latest" ]; then
    base_url="https://github.com/${REPO}/releases/latest/download"
  else
    case "$VERSION" in
      v*) tag="$VERSION" ;;
      *)  tag="v${VERSION}" ;;
    esac
    base_url="https://github.com/${REPO}/releases/download/${tag}"
  fi

  tmpdir="$(mktemp -d 2>/dev/null || mktemp -d -t mos)"
  trap 'rm -rf "$tmpdir"' EXIT INT TERM

  say "Downloading ${BINARY} (${os}/${arch}, ${VERSION})..."
  download "${base_url}/${archive}" "${tmpdir}/${archive}"

  if download "${base_url}/checksums.txt" "${tmpdir}/checksums.txt" 2>/dev/null; then
    expected="$(awk -v f="$archive" '$2 == f {print $1}' "${tmpdir}/checksums.txt")"
    actual="$(sha256_file "${tmpdir}/${archive}")"
    if [ -n "$expected" ] && [ -n "$actual" ]; then
      if [ "$expected" != "$actual" ]; then
        err "checksum mismatch for ${archive} (expected ${expected}, got ${actual})"
      fi
    fi
  fi

  tar -xzf "${tmpdir}/${archive}" -C "$tmpdir"
  [ -f "${tmpdir}/${BINARY}" ] || err "binary '${BINARY}' not found in archive"

  mkdir -p "$INSTALL_DIR"
  install_path="${INSTALL_DIR}/${BINARY}"
  mv "${tmpdir}/${BINARY}" "$install_path"
  chmod 0755 "$install_path"

  installed_ver="$("$install_path" version 2>/dev/null || echo "$BINARY")"
  say "Installed ${installed_ver} to ${install_path}"

  case ":${PATH}:" in
    *":${INSTALL_DIR}:"*) ;;
    *)
      say ""
      say "Add ${INSTALL_DIR} to your PATH:"
      shell_name="$(basename "${SHELL:-sh}")"
      case "$shell_name" in
        zsh)  say "  echo 'export PATH=\"${INSTALL_DIR}:\$PATH\"' >> ~/.zshrc && source ~/.zshrc" ;;
        bash) say "  echo 'export PATH=\"${INSTALL_DIR}:\$PATH\"' >> ~/.bashrc && source ~/.bashrc" ;;
        fish) say "  fish_add_path ${INSTALL_DIR}" ;;
        *)    say "  export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
      esac
      ;;
  esac
}

main "$@"
