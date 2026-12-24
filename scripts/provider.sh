#!/usr/bin/env bash
set -euo pipefail

# The public source build never needs the release credential.
unset GITHUB_TOKEN GH_TOKEN
if [[ ${1:-} == check && $# == 1 ]]; then
	echo "Use 'mise run check' so hk supplies the lint command." >&2
	exit 2
fi
root=$(git rev-parse --show-toplevel)
cd "${root}"
commit=$(git rev-parse HEAD)
# Hooks export checkout-specific Git variables. Do not apply them to the upstream clone.
unset GIT_DIR GIT_COMMON_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
export LC_ALL=C GOTOOLCHAIN=local GOWORK=off
read -r branch rev <upstream.lock
if [[ ${branch} != main || ! ${rev} =~ ^[a-f0-9]{40}$ ]] || ! cmp -s upstream.lock <(printf 'main %s\n' "${rev}"); then
	echo "Expected upstream.lock to contain main and one full commit SHA." >&2
	exit 1
fi
mkdir -p .cache/provider
if [[ ${CODEQL_BUILD:-} == true ]]; then
	# Keep stable source paths available for the analyzer on the disposable runner.
	tree="${root}/.cache/provider/codeql"
	mkdir "${tree}"
else
	tree=$(mktemp -d "${root}/.cache/provider/provider.XXXXXXXX")
	trap 'rm -rf -- "$tree"' EXIT
fi
cache="${root}/.cache/provider/${rev}.git"
if [[ ! -d ${cache} ]]; then
	# Fetch the pinned object directly so upstream can advance during a build.
	git init -q --bare --initial-branch=pinned "${tree}/cache"
	git -C "${tree}/cache" fetch -q --depth=1 --no-tags https://github.com/integrations/terraform-provider-github.git "${rev}:refs/heads/pinned"
	mv "${tree}/cache" "${cache}"
fi
actual=$(git -C "${cache}" rev-parse --verify "${rev}^{commit}")
[[ ${actual} == "${rev}" ]]
git clone -q --no-checkout "${cache}" "${tree}/source"
cd "${tree}/source"
git checkout -q --detach "${rev}"
actual=$(git rev-parse HEAD)
[[ ${actual} == "${rev}" ]]
for patch in "${root}"/patches/*.patch; do
	git apply --index --whitespace=error "${patch}"
done
shopt -s nullglob
for file in "${root}"/overlay/github/*.go; do
	destination="github/${file##*/}"
	[[ ! -e ${destination} ]]
	cp "${file}" "${destination}"
	git add "${destination}"
done

# Only stable version tags in this distribution's history identify releases.
release_index() {
	local version separator=''
	printf '{"versions":{'
	while IFS= read -r version; do
		[[ ${version} =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || continue
		printf '%s"%s":{}' "${separator}" "${version#v}"
		separator=','
	done
	printf '}}\n'
}

# Match the provider registry layout. Normalize modes and timestamps so the
# same commit and toolchain produce the same archives on clean runners.
package() {
	local version=$1 out=$2
	shift 2
	[[ ${version} =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
	local base="terraform-provider-github_${version}" target exe
	export CGO_ENABLED=0 TZ=UTC
	mkdir "${out}"
	cp "${root}/LICENSE" .
	chmod 0644 LICENSE
	touch -t 200001010000.00 LICENSE
	for target in "$@"; do
		exe="terraform-provider-github_v${version}"
		if [[ ${target} == windows_* ]]; then
			exe+=.exe
		fi
		GOOS="${target%_*}" GOARCH="${target#*_}" go build -mod=readonly -trimpath -buildvcs=false \
			-ldflags "-s -w -X main.version=${version} -X main.commit=${commit}" -o "${exe}" .
		chmod 0755 "${exe}"
		touch -t 200001010000.00 "${exe}"
		zip -q -X -T "${out}/${base}_${target}.zip" "${exe}" LICENSE
	done
	(
		cd "${out}"
		sha256sum "${base}"_*.zip >"${base}_SHA256SUMS"
		sha256sum --check "${base}_SHA256SUMS"
	)
	# semantic-release creates the new tag after prepare.
	{
		git -C "${root}" tag --merged "${commit}" --list 'v*'
		printf 'v%s\n' "${version}"
	} | sort -u | release_index >"${out}/index.json"
}

case ${1:-} in
check)
	shift
	# hk supplies the builtin lint command. HEAD here is the verified upstream commit.
	"$@" --allow-serial-runners --timeout=7m --config "${root}/.golangci.yml" --new-from-rev=HEAD --modules-download-mode=readonly
	;;
test)
	unset TF_ACC
	# Upstream HTTP-date tests use local wall time with a GMT suffix.
	# The same -trimpath as in package lets that build reuse the compiled packages.
	TZ=UTC CGO_ENABLED=0 go test -mod=readonly -trimpath -skip '^TestAcc' -count=1 ./...
	printf '%s\n' v1.0.0 v1.0.0-rc.1 v01.0.0 invalid v1.1.0 | release_index >"${tree}/test-index"
	grep -Fxq '{"versions":{"1.0.0":{},"1.1.0":{}}}' "${tree}/test-index"
	package 0.0.0 "${tree}/sample" linux_amd64
	;;
package)
	mkdir -p "${root}/dist"
	package "$2" "${root}/dist/release" linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64
	;;
*)
	echo "Expected check, test or package" >&2
	exit 2
	;;
esac
