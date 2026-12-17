#!/bin/sh
# Acceptance script for the experimental C ABI.
#
# Builds the C client once and runs the same shared library against both host
# backends: purego (default) and cgo (-tags capi_cgo). The client's sha256 is
# compared before and after each run, so a passing run also says the two
# backends were handed the same binary.
#
#   sh capi/test.sh            # both backends
#   sh capi/test.sh purego     # one backend
#   sh capi/test.sh cgo
set -eu

cd "$(dirname "$0")/.."
root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

which=${1:-both}
case "$which" in both|purego|cgo) ;; *) exit 2 ;; esac
set --
# Windows-native Go and gcc cannot read MSYS's /tmp paths; cygpath -m gives the
# C:/... form both of them accept.
native_path() {
	if command -v cygpath >/dev/null 2>&1; then
		cygpath -m "$1"
	else
		printf '%s\n' "$1"
	fi
}
cc=${CC:-}
case "$(uname -s)" in
Darwin)
	[ -n "$cc" ] || cc=cc
	lib="$work/libviva_client.dylib"
	interact_lib="$work/libviva_interact.dylib"
	identity_lib="$work/libviva_identity.dylib"
	invalidation_lib="$work/libviva_invalidation.dylib"
	overlay_lib="$work/libviva_overlay.dylib"
	actions_lib="$work/libviva_actions.dylib"
	canvas_lib="$work/libviva_canvas.dylib"
	forms_lib="$work/libviva_forms.dylib"
	scroll_lib="$work/libviva_scroll.dylib"
	list_lib="$work/libviva_list.dylib"
	animation_lib="$work/libviva_animation.dylib"
	layout_lib="$work/libviva_layout.dylib"
	tree_lib="$work/libviva_tree.dylib"
	table_lib="$work/libviva_table.dylib"
	set -- -dynamiclib "$@"
	;;
MINGW*|MSYS*|CYGWIN*)
	[ -n "$cc" ] || cc=gcc
	lib="$work/libviva_client.dll"
	interact_lib="$work/libviva_interact.dll"
	identity_lib="$work/libviva_identity.dll"
	invalidation_lib="$work/libviva_invalidation.dll"
	overlay_lib="$work/libviva_overlay.dll"
	actions_lib="$work/libviva_actions.dll"
	canvas_lib="$work/libviva_canvas.dll"
	forms_lib="$work/libviva_forms.dll"
	scroll_lib="$work/libviva_scroll.dll"
	list_lib="$work/libviva_list.dll"
	animation_lib="$work/libviva_animation.dll"
	layout_lib="$work/libviva_layout.dll"
	tree_lib="$work/libviva_tree.dll"
	table_lib="$work/libviva_table.dll"
	set -- -shared "$@"
	;;
*)
	[ -n "$cc" ] || cc=cc
	lib="$work/libviva_client.so"
	interact_lib="$work/libviva_interact.so"
	identity_lib="$work/libviva_identity.so"
	invalidation_lib="$work/libviva_invalidation.so"
	overlay_lib="$work/libviva_overlay.so"
	actions_lib="$work/libviva_actions.so"
	canvas_lib="$work/libviva_canvas.so"
	forms_lib="$work/libviva_forms.so"
	scroll_lib="$work/libviva_scroll.so"
	list_lib="$work/libviva_list.so"
	animation_lib="$work/libviva_animation.so"
	layout_lib="$work/libviva_layout.so"
	tree_lib="$work/libviva_tree.so"
	table_lib="$work/libviva_table.so"
	set -- -shared -fPIC "$@"
	;;
esac
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_client.c")" "$@" -o "$(native_path "$lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_interact_client.c")" "$@" -o "$(native_path "$interact_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_identity_client.c")" "$@" -o "$(native_path "$identity_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_invalidation_client.c")" "$@" -o "$(native_path "$invalidation_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_overlay_client.c")" "$@" -o "$(native_path "$overlay_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_actions_client.c")" "$@" -o "$(native_path "$actions_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_canvas_client.c")" "$@" -o "$(native_path "$canvas_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_forms_client.c")" "$@" -o "$(native_path "$forms_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_scroll_client.c")" "$@" -o "$(native_path "$scroll_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_list_client.c")" "$@" -o "$(native_path "$list_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_animation_client.c")" "$@" -o "$(native_path "$animation_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_layout_client.c")" "$@" -o "$(native_path "$layout_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_tree_client.c")" "$@" -o "$(native_path "$tree_lib")"
"$cc" -O2 -Wall -Wextra -Werror -std=c11 -I "$(native_path "$root/capi")" "$(native_path "$root/capi/testdata/viva_table_client.c")" "$@" -o "$(native_path "$table_lib")"
echo "client: $lib"
echo "interact client: $interact_lib"
echo "identity client: $identity_lib"
echo "invalidation client: $invalidation_lib"
echo "overlay client: $overlay_lib"
echo "actions client: $actions_lib"
echo "canvas client: $canvas_lib"
echo "forms client: $forms_lib"
echo "scroll client: $scroll_lib"
echo "list client: $list_lib"
echo "animation client: $animation_lib"
echo "layout client: $layout_lib"
echo "tree client: $tree_lib"
echo "table client: $table_lib"
sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}
echo "sha256: $(sha256 "$lib")"

digest=$(sha256 "$lib")
interact_digest=$(sha256 "$interact_lib")
identity_digest=$(sha256 "$identity_lib")
invalidation_digest=$(sha256 "$invalidation_lib")
overlay_digest=$(sha256 "$overlay_lib")
actions_digest=$(sha256 "$actions_lib")
canvas_digest=$(sha256 "$canvas_lib")
forms_digest=$(sha256 "$forms_lib")
scroll_digest=$(sha256 "$scroll_lib")
list_digest=$(sha256 "$list_lib")
animation_digest=$(sha256 "$animation_lib")
layout_digest=$(sha256 "$layout_lib")
tree_digest=$(sha256 "$tree_lib")
table_digest=$(sha256 "$table_lib")
status=0

echo "--- generated files ---"
go run ./capi/cmd/capigen -root . -check || status=1

run() {
	expect=$1
	name=$2
	shift 2
	echo "--- $name ---"
	VIVA_CAPI_EXPECT_BACKEND="$expect" VIVA_CAPI_CLIENT_LIB="$(native_path "$lib")" VIVA_CAPI_INTERACT_LIB="$(native_path "$interact_lib")" VIVA_CAPI_IDENTITY_LIB="$(native_path "$identity_lib")" VIVA_CAPI_INVALIDATION_LIB="$(native_path "$invalidation_lib")" VIVA_CAPI_OVERLAY_LIB="$(native_path "$overlay_lib")" VIVA_CAPI_ACTIONS_LIB="$(native_path "$actions_lib")" VIVA_CAPI_CANVAS_LIB="$(native_path "$canvas_lib")" VIVA_CAPI_FORMS_LIB="$(native_path "$forms_lib")" VIVA_CAPI_SCROLL_LIB="$(native_path "$scroll_lib")" VIVA_CAPI_LIST_LIB="$(native_path "$list_lib")" VIVA_CAPI_ANIMATION_LIB="$(native_path "$animation_lib")" VIVA_CAPI_LAYOUT_LIB="$(native_path "$layout_lib")" VIVA_CAPI_TREE_LIB="$(native_path "$tree_lib")" VIVA_CAPI_TABLE_LIB="$(native_path "$table_lib")" go test -timeout 90s -count=1 "$@" ./capi/ || status=1
	test "$(sha256 "$lib")" = "$digest" || exit 1
	test "$(sha256 "$interact_lib")" = "$interact_digest" || exit 1
	test "$(sha256 "$identity_lib")" = "$identity_digest" || exit 1
	test "$(sha256 "$invalidation_lib")" = "$invalidation_digest" || exit 1
	test "$(sha256 "$overlay_lib")" = "$overlay_digest" || exit 1
	test "$(sha256 "$actions_lib")" = "$actions_digest" || exit 1
	test "$(sha256 "$canvas_lib")" = "$canvas_digest" || exit 1
	test "$(sha256 "$forms_lib")" = "$forms_digest" || exit 1
	test "$(sha256 "$scroll_lib")" = "$scroll_digest" || exit 1
	test "$(sha256 "$list_lib")" = "$list_digest" || exit 1
	test "$(sha256 "$animation_lib")" = "$animation_digest" || exit 1
	test "$(sha256 "$layout_lib")" = "$layout_digest" || exit 1
	test "$(sha256 "$tree_lib")" = "$tree_digest" || exit 1
	test "$(sha256 "$table_lib")" = "$table_digest" || exit 1
}

if [ "$which" = both ] || [ "$which" = purego ]; then
	run purego "purego (default, one process-level callback)" -v
fi
if [ "$which" = both ] || [ "$which" = cgo ]; then
	run cgo "cgo (-tags capi_cgo, one exported trampoline)" -tags capi_cgo -v
fi

exit $status
