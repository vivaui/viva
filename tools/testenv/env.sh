# Source this file for Linux desktop targets configured in local.sh (git-ignored).
here=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
if [ -f "$here/local.sh" ]; then . "$here/local.sh"; fi
VIVA_LINUX_ENV=${VIVA_LINUX_ENV:-}
# The desktop's display and X authority file. The current machine runs GNOME on
# X at :0 and needs no authority file; an older Xvnc machine used :1 and
# /home/user/.Xauthority.
VIVA_LINUX_DISPLAY=${VIVA_LINUX_DISPLAY:-:0}
VIVA_LINUX_XAUTHORITY=${VIVA_LINUX_XAUTHORITY:-}
# The session's runtime directory (PulseAudio and the session bus live in it).
VIVA_LINUX_RUNTIME_DIR=${VIVA_LINUX_RUNTIME_DIR:-/run/user/1000}
export VIVA_LINUX_ENV VIVA_LINUX_DISPLAY VIVA_LINUX_XAUTHORITY VIVA_LINUX_RUNTIME_DIR
# Keep a developer proxy out of the way when the environment is on the LAN.
export no_proxy="${no_proxy:-},localhost,127.0.0.1"

testenv_select() {
	local prefix setting
	case "${1:-}" in
	linux) prefix=VIVA_LINUX ;;
	kylin) prefix=VIVA_KYLIN ;;
	uos) prefix=VIVA_UOS ;;
	*) echo 'choose a test environment: linux, kylin or uos' >&2; return 2 ;;
	esac
	setting=${prefix}_ENV
	testenv_url=${!setting:-}
	if [ -z "$testenv_url" ]; then
		echo "set $setting, or put it in tools/testenv/local.sh" >&2
		return 2
	fi
	setting=${prefix}_GOARCH
	testenv_arch=${!setting:-amd64}
	setting=${prefix}_DISPLAY
	testenv_display=${!setting:-:0}
	setting=${prefix}_XAUTHORITY
	testenv_xauthority=${!setting:-}
	setting=${prefix}_RUNTIME_DIR
	testenv_runtime_dir=${!setting:-/run/user/1000}
	setting=${prefix}_XMODIFIERS
	testenv_xmodifiers=${!setting:-}
	setting=${prefix}_GTK_IM_MODULE
	testenv_gtk_im_module=${!setting:-}
	# Route the configured private endpoint directly, even with a developer proxy.
	local host=${testenv_url#*://}
	host=${host%%/*}
	host=${host%:*}
	export no_proxy="$no_proxy,$host"
}

# Write shell commands that attach a test to the selected desktop session.
testenv_desktop_setup() {
	printf 'export DISPLAY=%q XDG_RUNTIME_DIR=%q\n' "$testenv_display" "$testenv_runtime_dir"
	if [ -n "$testenv_xauthority" ]; then printf 'export XAUTHORITY=%q\n' "$testenv_xauthority"; fi
	if [ -n "$testenv_xmodifiers" ]; then printf 'export XMODIFIERS=%q\n' "$testenv_xmodifiers"; fi
	if [ -n "$testenv_gtk_im_module" ]; then printf 'export GTK_IM_MODULE=%q\n' "$testenv_gtk_im_module"; fi
	cat <<'SH'
if [ -S "$XDG_RUNTIME_DIR/bus" ]; then
	export DBUS_SESSION_BUS_ADDRESS="unix:path=$XDG_RUNTIME_DIR/bus"
elif pid=$(pgrep -u "$(id -u)" 'gnome-shell|plasmashell' | head -1) && [ -r "/proc/$pid/environ" ]; then
	bus=$(tr '\0' '\n' < "/proc/$pid/environ" | sed -n 's/^DBUS_SESSION_BUS_ADDRESS=//p')
	if [ -n "$bus" ]; then export DBUS_SESSION_BUS_ADDRESS="$bus"; fi
fi
SH
	if [ "$testenv_arch" = amd64 ]; then
		cat <<'SH'
if [ -f /tmp/viva-vulkan/lvp-local.json ]; then
	export VK_ICD_FILENAMES=/tmp/viva-vulkan/lvp-local.json LD_LIBRARY_PATH=/tmp/viva-vulkan/root/usr/lib/x86_64-linux-gnu
fi
SH
	fi
}
