#!/bin/sh
# Install cyall from GitHub Releases on macOS or Linux.
#
#   curl -fsSL https://github.com/DrewAPicture/cyall-cli/releases/latest/download/install.sh | sh
#
# Settings (environment variables):
#   CYALL_VERSION      version to install, such as 1.2.3 or v1.2.3 (default: latest)
#   CYALL_INSTALL_DIR  where to put the binary (default: /usr/local/bin if
#                      writable, else ~/.local/bin)
#
# The download is checked against the release's checksums.txt before
# anything is installed.
set -eu

repo="DrewAPicture/cyall-cli"

fail() {
	echo "cyall install: $*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "$1 is required"
}

# Everything runs from main, called on the last line, so a download cut
# short by `curl | sh` runs nothing.
main() {
	need uname
	need tar
	if command -v curl >/dev/null 2>&1; then
		fetch() { curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"; }
	elif command -v wget >/dev/null 2>&1; then
		fetch() { wget -q --https-only -O "$2" "$1"; }
	else
		fail "curl or wget is required"
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		sha256() { sha256sum "$1" | cut -d ' ' -f 1; }
	elif command -v shasum >/dev/null 2>&1; then
		sha256() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
	else
		fail "sha256sum or shasum is required to check the download"
	fi

	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "unsupported OS $(uname -s); on Windows, download the zip from https://github.com/$repo/releases" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "unsupported CPU $(uname -m)" ;;
	esac

	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT INT TERM

	version="${CYALL_VERSION:-}"
	if [ -n "$version" ]; then
		version="${version#v}"
		case "$version" in
		*[!0-9A-Za-z.-]*) fail "invalid version '$version'" ;;
		esac
		base="https://github.com/$repo/releases/download/v$version"
	else
		base="https://github.com/$repo/releases/latest/download"
	fi

	fetch "$base/checksums.txt" "$tmp/checksums.txt" || fail "couldn't download $base/checksums.txt"
	# Archives are named cyall_<version>_<os>_<arch>.tar.gz; checksums.txt
	# lists each one, which also tells us the latest version.
	archive="$(awk -v s="_${os}_${arch}.tar.gz" '$2 ~ /^cyall_/ && substr($2, length($2) - length(s) + 1) == s { print $2; exit }' "$tmp/checksums.txt")"
	[ -n "$archive" ] || fail "no cyall build for $os/$arch in this release"
	version="${archive#cyall_}"
	version="${version%_"${os}"_"${arch}".tar.gz}"
	case "$version" in
	*[!0-9A-Za-z.-]* | "") fail "unexpected archive name $archive" ;;
	esac

	echo "Downloading cyall $version for $os/$arch..."
	fetch "$base/$archive" "$tmp/$archive" || fail "couldn't download $base/$archive"

	want="$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")"
	[ -n "$want" ] || fail "$archive isn't listed in checksums.txt"
	got="$(sha256 "$tmp/$archive")"
	[ "$got" = "$want" ] || fail "checksum mismatch for $archive (expected $want, got $got)"

	tar -xzf "$tmp/$archive" -C "$tmp" cyall || fail "couldn't unpack $archive"

	dir="${CYALL_INSTALL_DIR:-}"
	if [ -z "$dir" ]; then
		if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
			dir=/usr/local/bin
		else
			dir="$HOME/.local/bin"
		fi
	fi
	mkdir -p "$dir" || fail "couldn't create $dir"
	# Install through a temporary name so a running cyall is never half-written.
	if ! { cp "$tmp/cyall" "$dir/.cyall.new" && chmod 755 "$dir/.cyall.new" && mv -f "$dir/.cyall.new" "$dir/cyall"; }; then
		rm -f "$dir/.cyall.new"
		fail "couldn't write to $dir (set CYALL_INSTALL_DIR to a folder you can write to)"
	fi

	echo "Installed cyall $version to $dir/cyall"
	case ":$PATH:" in
	*":$dir:"*) ;;
	*) echo "Note: $dir isn't on your PATH. Add it, for example: export PATH=\"$dir:\$PATH\"" ;;
	esac
}

main "$@"
