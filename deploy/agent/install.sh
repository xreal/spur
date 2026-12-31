#!/usr/bin/env bash
# Installs the agent that tells Spur how this server is doing: CPU, memory,
# disks, network, containers and failed services, once a minute. Add the
# server under Servers & jobs in Spur to get its token (or with
# spur console server:add NAME), unpack a release's spur-agent archive on
# the server and run:
#
#   sudo ./install.sh https://insights.shop.com
#
# It asks for the token, or takes it from SPUR_AGENT_TOKEN. Run it again
# without an address to update the agent; the settings stay.
#
# The agent itself has no rights. Where Docker runs, a second unit asks it
# for the containers' names once a minute, as root: spur-agent-containers.
# Leave it out with --no-container-names and containers go by their IDs.
#
# To remove it: sudo ./install.sh --remove
set -Eeuo pipefail

AGENT=spur-agent
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BINARY=/usr/local/bin/spur-agent
UNITS=/etc/systemd/system
SETTINGS=/etc/spur-agent.env

say() { printf '  %s\n' "$*"; }
die() {
	printf '  ✗ %s\n' "$*" >&2
	exit 1
}

remove() {
	forget_container_names
	systemctl disable --now spur-agent 2>/dev/null || true
	rm -f "$BINARY" "$UNITS/spur-agent.service" "$SETTINGS"
	systemctl daemon-reload
	! has_user || userdel "$AGENT"
	say "✓ The agent is removed. Remove the server under Servers & jobs too, so its token stops working."
}

has_user() { grep -q "^$AGENT:" /etc/passwd; }

forget_container_names() {
	systemctl disable --now spur-agent-containers.timer 2>/dev/null || true
	rm -f "$UNITS"/spur-agent-containers.{service,timer}
	rm -rf /run/spur-agent
}

learn_container_names() {
	install -m 644 "$HERE"/spur-agent-containers.{service,timer} "$UNITS/"
	systemctl daemon-reload
	systemctl enable --quiet --now spur-agent-containers.timer
}

# write_settings keeps the token from other users of this server.
write_settings() {
	local url=${1%/} token=${SPUR_AGENT_TOKEN:-}
	[[ $url == https://* || $url =~ ^http://(localhost|127\.0\.0\.1)(:|$) ]] ||
		die "The address starts with https://, or the token would travel in the clear."
	if [[ -z $token ]]; then
		[[ -t 0 ]] || die "Set SPUR_AGENT_TOKEN to the token Spur showed when you added this server."
		read -r -s -p "  The server's token: " token
		echo
	fi
	[[ $token =~ ^[A-Za-z0-9_]+$ ]] || die "That isn't a server's token."
	(umask 077 && printf 'SPUR_URL=%s\nSPUR_AGENT_TOKEN=%s\n' "$url" "$token" >"$SETTINGS.new")
	mv "$SETTINGS.new" "$SETTINGS"
}

[[ $EUID == 0 ]] || die "Run it as root: sudo $0 $*"
[[ -d /run/systemd/system ]] || die "The agent runs as a systemd service, and this server has no systemd."
CONTAINER_NAMES=true
ADDRESS=
for arg in "$@"; do
	case $arg in
	--remove)
		remove
		exit
		;;
	--no-container-names) CONTAINER_NAMES=false ;;
	-*) die "Unknown option $arg" ;;
	*) ADDRESS=$arg ;;
	esac
done
command -v curl >/dev/null || die "The agent sends its reports with curl. Install it first, e.g. apt install curl"

if [[ -n $ADDRESS ]]; then
	write_settings "$ADDRESS"
elif [[ ! -f $SETTINGS ]]; then
	die "Name Spur's address: sudo $0 https://insights.shop.com"
fi

# Renamed into place, since a running program can't be written over.
install -m 755 "$HERE/spur-agent" "$BINARY.new"
"$BINARY.new" --version >/dev/null || die "This agent doesn't run here. The archive has to match $(uname -m)."
mv "$BINARY.new" "$BINARY"
has_user || useradd --system --user-group --no-create-home --home-dir / --shell /usr/sbin/nologin "$AGENT"
install -m 644 "$HERE/spur-agent.service" "$UNITS/"
if [[ $CONTAINER_NAMES == true ]] && command -v docker >/dev/null; then
	learn_container_names
else
	forget_container_names
	systemctl daemon-reload
fi
systemctl enable --quiet spur-agent
systemctl restart spur-agent

say "✓ The agent runs. Its first minute is in Spur in about a minute, under Servers & jobs."
say "What it says: journalctl -u spur-agent"
