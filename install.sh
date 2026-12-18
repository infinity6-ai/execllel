#!/bin/sh
set -e

# execllel installer script
# Usage:
#   curl -sSL https://raw.githubusercontent.com/infinity6-ai/execllel/main/install.sh | bash
#   curl -sSL https://raw.githubusercontent.com/infinity6-ai/execllel/main/install.sh | CHANNEL=edge bash

REPO="infinity6-ai/execllel"
DEFAULT_RELEASES_URL="https://github.com/${REPO}/releases"
CHANNEL="${CHANNEL:-latest}"

# Color codes
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  BOLD="\033[1m"
  GREEN="\033[32m"
  CYAN="\033[36m"
  RED="\033[31m"
  RESET="\033[0m"
else
  BOLD=""
  GREEN=""
  CYAN=""
  RED=""
  RESET=""
fi

info() {
  printf "${CYAN}==>${RESET} ${BOLD}%s${RESET}\n" "$1"
}

success() {
  printf "${GREEN}==>${RESET} ${BOLD}%s${RESET}\n" "$1"
}

error() {
  printf "${RED}error:${RESET} %s\n" "$1" >&2
  exit 1
}

# Detect OS
OS="$(uname -s)"
case "$OS" in
  Linux*)  OS="linux" ;;
  Darwin*) OS="darwin" ;;
  MINGW*|MSYS*|CYGWIN*) OS="windows" ;;
  *) error "Unsupported operating system: $OS" ;;
esac

# Detect Architecture
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) error "Unsupported architecture: $ARCH" ;;
esac

BINARY_NAME="execllel"
if [ "$OS" = "windows" ]; then
  BINARY_NAME="execllel.exe"
fi

PACKAGE_NAME="execllel-${OS}-${ARCH}"
if [ "$OS" = "windows" ]; then
  PACKAGE_NAME="${PACKAGE_NAME}.exe"
fi
ARCHIVE_NAME="${PACKAGE_NAME}.tar.gz"

if [ -n "${EXECLLEL_UPDATE_URL:-}" ]; then
  DOWNLOAD_URL="${EXECLLEL_UPDATE_URL}/${CHANNEL}/${ARCHIVE_NAME}"
elif [ "$CHANNEL" = "latest" ] || [ -z "$CHANNEL" ]; then
  DOWNLOAD_URL="${DEFAULT_RELEASES_URL}/latest/download/${ARCHIVE_NAME}"
elif [ "$CHANNEL" = "edge" ]; then
  DOWNLOAD_URL="${DEFAULT_RELEASES_URL}/download/edge/${ARCHIVE_NAME}"
else
  tag="$CHANNEL"
  case "$tag" in
    v*) ;;
    *) tag="v${tag}" ;;
  esac
  DOWNLOAD_URL="${DEFAULT_RELEASES_URL}/download/${tag}/${ARCHIVE_NAME}"
fi

info "Detected platform: ${OS}/${ARCH} (channel: ${CHANNEL})"
info "Downloading ${DOWNLOAD_URL}..."

TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t 'execllel-install')"
trap 'rm -rf "$TMP_DIR"' EXIT

if command -v curl >/dev/null 2>&1; then
  curl -sSL --fail "$DOWNLOAD_URL" -o "$TMP_DIR/$ARCHIVE_NAME" || error "Failed to download $DOWNLOAD_URL"
elif command -v wget >/dev/null 2>&1; then
  wget -q "$DOWNLOAD_URL" -O "$TMP_DIR/$ARCHIVE_NAME" || error "Failed to download $DOWNLOAD_URL"
else
  error "Neither curl nor wget found. Please install curl or wget."
fi

# Extract archive
tar -xzf "$TMP_DIR/$ARCHIVE_NAME" -C "$TMP_DIR" || error "Failed to extract $ARCHIVE_NAME"

# Determine target install directory
if [ -n "${BIN_DIR:-}" ]; then
  TARGET_DIR="$BIN_DIR"
  mkdir -p "$TARGET_DIR" 2>/dev/null || true
elif [ -w "/usr/local/bin" ]; then
  TARGET_DIR="/usr/local/bin"
elif [ -d "$HOME/.local/bin" ] || mkdir -p "$HOME/.local/bin" 2>/dev/null; then
  TARGET_DIR="$HOME/.local/bin"
else
  TARGET_DIR="/usr/local/bin"
fi

TARGET_FILE="$TARGET_DIR/$BINARY_NAME"

# Move executable into place (with sudo if target directory is not writable)
if [ -w "$TARGET_DIR" ]; then
  mv "$TMP_DIR/$BINARY_NAME" "$TARGET_FILE"
  chmod +x "$TARGET_FILE"
else
  info "Target directory $TARGET_DIR requires elevated privileges. Using sudo..."
  sudo mv "$TMP_DIR/$BINARY_NAME" "$TARGET_FILE"
  sudo chmod +x "$TARGET_FILE"
fi

INSTALLED_VER="$("$TARGET_FILE" version 2>/dev/null || echo "$CHANNEL")"
success "Successfully installed execllel ${INSTALLED_VER} to ${TARGET_FILE}"

# Check if TARGET_DIR is in PATH
case ":$PATH:" in
  *":$TARGET_DIR:"*) ;;
  *)
    printf "\n${CYAN}Notice:${RESET} %s is not in your PATH.\n" "$TARGET_DIR"
    printf "Add it to your shell configuration file (e.g. ~/.bashrc or ~/.zshrc):\n"
    printf "  export PATH=\"%s:\$PATH\"\n" "$TARGET_DIR"
    ;;
esac

# Shell autocompletion tip
printf "\n${CYAN}Shell autocompletion:${RESET}\n"
CURRENT_SHELL="$(basename "${SHELL:-bash}")"
case "$CURRENT_SHELL" in
  zsh)
    printf "  To enable tab completion, add to ~/.zshrc:\n"
    printf "    source <(%s completion zsh)\n" "$BINARY_NAME"
    ;;
  fish)
    printf "  To enable tab completion, run:\n"
    printf "    %s completion fish > ~/.config/fish/completions/%s.fish\n" "$BINARY_NAME" "$BINARY_NAME"
    ;;
  *)
    printf "  To enable tab completion, add to ~/.bashrc:\n"
    printf "    source <(%s completion bash)\n" "$BINARY_NAME"
    ;;
esac
printf "  Run '%s completion --help' for other shells.\n\n" "$BINARY_NAME"
