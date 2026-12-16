#!/bin/sh
# Runs the command given as arguments inside a private weston compositor that GTK clients reach
# over Wayland. The clipboard tests need only a compositor and its seat; the input-method fixtures
# in this directory bring their own services.
set -eu
[ "$#" -gt 0 ]
umask 077
task_dir=$(mktemp -d /tmp/viva-wayland-clipboard.XXXXXX)
export XDG_RUNTIME_DIR=$task_dir/runtime
export NO_AT_BRIDGE=1
mkdir -p "$XDG_RUNTIME_DIR"
compositor_pid=
cleanup() {
    if [ -n "$compositor_pid" ]; then
        kill "$compositor_pid" 2>/dev/null || true
        wait "$compositor_pid" 2>/dev/null || true
    fi
    if [ -f "$task_dir/weston.log" ]; then cat "$task_dir/weston.log"; fi
    rm -rf "$task_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' HUP TERM
export WAYLAND_DISPLAY=wayland-vivaclip
weston --backend=x11 --renderer=pixman --socket="$WAYLAND_DISPLAY" --idle-time=0 --no-config --width=800 --height=600 --log="$task_dir/weston.log" > "$task_dir/weston.stdout" 2>&1 &
compositor_pid=$!
attempt=0
while [ ! -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ]; do
    kill -0 "$compositor_pid"
    attempt=$((attempt + 1))
    [ "$attempt" -lt 100 ]
    sleep 0.02
done
export GDK_BACKEND=wayland
"$@"
