#!/usr/bin/env bash

# Build Browsh from this checkout and install it for the current user. Any version installed
# from a .deb package is removed, so that there's only one `browsh`. Don't run it as root,
# it uses sudo only to remove the package.
function install_local() {
	local bin_dir=${1:-$HOME/.local/bin}
	local target=$bin_dir/browsh

	[ "$(id -u)" -eq 0 ] && _panic "Run this as your normal user, not as root"
	command -v go >/dev/null || PATH=$PATH:/usr/local/go/bin
	command -v go >/dev/null || _panic "Go is needed to build Browsh: https://go.dev/dl"

	_ensure_webextension

	echo "Building Browsh $(browsh_version)..."
	pushd "$PROJECT_ROOT"/interfacer
	CGO_ENABLED=0 go build -o browsh ./cmd/browsh
	mkdir -p "$bin_dir"
	install -m 755 browsh "$target"
	popd
	echo "Installed $target"

	if [ "$(dpkg-query -W -f='${db:Status-Status}' browsh 2>/dev/null)" == "installed" ]; then
		echo "Removing the old browsh package, this needs sudo..."
		sudo apt-get remove -y browsh
	fi

	hash -r
	local found && found=$(command -v browsh || true)
	if [ "$found" != "$target" ]; then
		_panic "'browsh' runs '$found' instead of $target, check your PATH"
	fi
	echo "Done: 'browsh' is now version $(browsh --version 2>&1)"
	echo "Run 'hash -r' in shells that are already open."
}

# The build embeds the signed webextension, which isn't kept in git
function _ensure_webextension() {
	[ -s "$XPI_PATH" ] && return
	local version && version=$(browsh_version)
	local base='https://github.com/browsh-org/browsh/releases/download'
	echo "Downloading the webextension..."
	curl -fL -o "$XPI_PATH.tmp" "$base/v$version/browsh-$version.xpi"
	mv "$XPI_PATH.tmp" "$XPI_PATH"
}
