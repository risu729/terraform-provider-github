#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "${root}"
# Hooks export checkout-specific Git variables. Do not apply them to the upstream clone.
unset GIT_DIR GIT_COMMON_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
export LC_ALL=C GOTOOLCHAIN=local GOWORK=off
read -r tag rev <upstream.lock
[[ ${tag} =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && ${rev} =~ ^[a-f0-9]{40}$ ]]
mkdir -p work
if [[ ${CODEQL_BUILD:-} == true ]]; then
	# Keep stable source paths available for the analyzer on the disposable runner.
	tree="${root}/work/codeql"
	mkdir "${tree}"
else
	tree=$(mktemp -d "${root}/work/provider.XXXXXXXX")
	trap 'rm -rf -- "$tree"' EXIT
fi
cache="${root}/work/${rev}.git"
if [[ ! -d ${cache} ]]; then
	git init -q --bare "${tree}/cache"
	git -C "${tree}/cache" fetch -q --depth=1 https://github.com/integrations/terraform-provider-github.git "refs/tags/${tag}:refs/tags/${tag}"
	# A tag may point at a tag object rather than the commit itself.
	actual=$(git -C "${tree}/cache" rev-parse "${tag}^{commit}")
	[[ ${actual} == "${rev}" ]]
	mv "${tree}/cache" "${cache}"
fi
actual=$(git -C "${cache}" rev-parse --verify "refs/tags/${tag}^{commit}")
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

case ${1:-} in
fix)
	files=("${root}"/overlay/github/*.go)
	if ((${#files[@]})); then
		golangci-lint fmt --config "${root}/.golangci.yml" "${files[@]}"
	fi
	;;
check)
	golangci-lint config verify --config "${root}/.golangci.yml"
	golangci-lint run --allow-serial-runners --timeout=7m --config "${root}/.golangci.yml" --new-from-rev=HEAD --modules-download-mode=readonly ./...
	;;
test)
	unset TF_ACC GITHUB_TOKEN GH_TOKEN
	CGO_ENABLED=0 go test -mod=readonly -skip '^TestAcc' -count=1 ./...
	go build -mod=readonly -o "${tree}/provider" .
	;;
*)
	echo "Expected check, fix or test" >&2
	exit 2
	;;
esac
