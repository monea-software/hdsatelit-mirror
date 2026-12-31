#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# The exact sources of the libraries of Ubuntu that the AppImage carries (fallback.sh), as Ubuntu publishes them, in one archive that is offered beside
# it. Runs in the same container:   bash fallback_sources.sh fallback-versions.txt OUTPUT NAME-OF-THE-ARCHIVE
set -e
versions=$(readlink -f "$1") out=$(mkdir -p "$2" && cd "$2" && pwd) name=$3
t=$(mktemp -d); mkdir "$t/$name"; cd "$t/$name"
sed -n 's/^deb \(.*\)/deb-src \1/p' /etc/apt/sources.list >/etc/apt/sources.list.d/sources.list
apt-get update -qq
cut -d' ' -f3,4 "$versions" | sort -u | while read -r p v; do
	apt-get source --download-only -qq "$p=$v" >/dev/null || { echo "no source for $p $v"; exit 1; }
	ls "${p}_"*.dsc >/dev/null
done
cp "$versions" binary-packages.txt          # library package, its version, source package, its version
{
	echo "The sources of the libraries of Ubuntu 22.04 inside HDSatelit-Mirror-*.AppImage (usr/lib/fallback), unchanged, as Ubuntu publishes them."
	echo "The program uses one of them only on a computer that does not have it. binary-packages.txt says which package each one comes from."
	echo "To build one: dpkg-source -x NAME.dsc, then dpkg-buildpackage -us -uc in its folder, on Ubuntu 22.04."
} >README.txt
sha256sum * >"$t/SHA256SUMS"; mv "$t/SHA256SUMS" .
cd "$t"; tar --owner=0 --group=0 --sort=name -cf - "$name" | xz -T4 -3 >"$out/$name.tar.xz"
ls -la "$t/$name" "$out/$name.tar.xz"; sha256sum "$out/$name.tar.xz"; rm -rf "$t"
