#!/usr/bin/env bash
# Installs Spur on a fresh Linux server:
#
#   sudo bash -c "$(curl -fsSL https://get.spur.ws)"
#
# It checks the server, installs Docker if it is missing, asks for the
# domain, writes the settings with fresh secrets and starts everything
# behind HTTPS. Run it again any time: it never touches an existing install.
#
# Piped into bash it can't ask questions (sudo-rs, Ubuntu's sudo since 25.10,
# passes no keystrokes through then), so name the domain. For provisioning:
#
#   curl -fsSL https://get.spur.ws | sudo bash -s -- --domain insights.shop.com --yes
#
# Options (or the environment variables in brackets):
#   --domain NAME     where Spur answers, an A/AAAA record to this server [SPUR_DOMAIN]
#   --version X.Y.Z   a release instead of the latest [SPUR_VERSION]
#   --image NAME      the release image without its tag [SPUR_IMAGE]
#   --dir PATH        where Spur lives, /opt/spur by default [SPUR_DIR]
#   --skip-dns        don't insist that the domain points here (e.g. behind a proxy)
#   [SPUR_HTTP_PORT, SPUR_HTTPS_PORT] other ports than 80 and 443, for a proxy in front
#   --yes             never ask; fail where a question would be needed
set -Eeuo pipefail

SPUR_DIR=${SPUR_DIR:-/opt/spur}
SPUR_IMAGE=${SPUR_IMAGE:-ghcr.io/xreal/spur}
SPUR_DOMAIN=${SPUR_DOMAIN:-}
SPUR_VERSION=${SPUR_VERSION:-}
SPUR_RELEASES=${SPUR_RELEASES:-https://api.github.com/repos/xreal/spur/releases/latest}
SPUR_HTTP_PORT=${SPUR_HTTP_PORT:-80}
SPUR_HTTPS_PORT=${SPUR_HTTPS_PORT:-443}
SKIP_DNS=false
ASSUME_YES=false
INSTALL_COMMAND='sudo bash -c "$(curl -fsSL https://get.spur.ws)"'
DNS_HELP=https://spur.ws/dns

if [[ -t 1 ]]; then
	BOLD=$'\e[1m' DIM=$'\e[2m' RED=$'\e[31m' GREEN=$'\e[32m' YELLOW=$'\e[33m' PURPLE=$'\e[35m' RESET=$'\e[0m'
else
	BOLD='' DIM='' RED='' GREEN='' YELLOW='' PURPLE='' RESET=''
fi

say() { printf '  %s\n' "$*"; }
ok() { printf '  %s✓%s %s\n' "$GREEN" "$RESET" "$*"; }
bad() { printf '  %s✗%s %s\n' "$RED" "$RESET" "$*"; }
warn() { printf '  %s!%s %s\n' "$YELLOW" "$RESET" "$*"; }
die() {
	bad "$*" >&2
	echo >&2
	exit 1
}
# Subshells inherit the trap (set -E); only the installer itself reports.
trap '((BASH_SUBSHELL)) || die "Stopped at line $LINENO. Run the installer again once fixed; it picks up where it stopped."' ERR
[[ -t 1 ]] && trap 'printf "\e[?25h"' EXIT
# Ctrl+C ends the step running in the background too: bash starts background
# jobs ignoring SIGINT, so they would carry on without us.
trap 'printf "\n"; trap "" TERM; kill 0; exit 130' INT

# spin runs a slow step with a spinner and the time it takes, then clears the
# line for the step's own result. The step's output is kept aside and shown
# only when it fails. Called as a condition, bash runs the step without set -e,
# so a step of several commands chains them with &&.
spin() {
	local label=$1 log pid status=0 started=$SECONDS frame=0
	local -a frames=(⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏)
	shift
	log=$(mktemp)
	"$@" >"$log" 2>&1 &
	pid=$!
	if [[ -t 1 ]]; then
		printf '\e[?25l'
		while kill -0 "$pid" 2>/dev/null; do
			printf '\r  %s%s%s %s  %s%s%s' "$PURPLE" "${frames[frame++ % 10]}" "$RESET" "$label" "$DIM" "$(elapsed $((SECONDS - started)))" "$RESET"
			sleep 0.1
		done
		printf '\r\e[K\e[?25h'
	else
		say "$label …"
	fi
	wait "$pid" || status=$?
	((status == 0)) || tail -n 8 "$log" | sed "s/^/    $DIM/; s/\$/$RESET/"
	rm -f "$log"
	return "$status"
}

elapsed() {
	if (($1 < 60)); then printf '%ds' "$1"; else printf '%dm %02ds' $(($1 / 60)) $(($1 % 60)); fi
}

# Questions need a terminal on stdin. Piped into bash, /dev/tty may exist and
# still never see a keystroke, so the installer stops instead of waiting.
can_ask() { [[ $ASSUME_YES == false && -t 0 ]]; }

ask() {
	local prompt=$1 answer
	can_ask || return 1
	read -r -p "  $prompt" answer
	printf '%s' "$answer"
}

confirm() {
	local answer
	answer=$(ask "$1 [y/N] ") || return 1
	[[ $answer =~ ^[Yy] ]]
}

parse() {
	while (($#)); do
		case $1 in
		--domain) SPUR_DOMAIN=${2:?--domain needs a name} && shift ;;
		--version) SPUR_VERSION=${2:?--version needs a version} && shift ;;
		--image) SPUR_IMAGE=${2:?--image needs a name} && shift ;;
		--dir) SPUR_DIR=${2:?--dir needs a path} && shift ;;
		--skip-dns) SKIP_DNS=true ;;
		--yes | -y) ASSUME_YES=true ;;
		-h | --help)
			sed -n '2,24p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'
			exit 0
			;;
		*) die "Unknown option $1. See --help." ;;
		esac
		shift
	done
	SPUR_VERSION=${SPUR_VERSION#v}
}

# Server -------------------------------------------------------------------

check_server() {
	[[ $(id -u) == 0 ]] || die "Run the installer as root: $INSTALL_COMMAND"
	[[ $(uname -s) == Linux ]] || die "Spur installs on Linux servers."

	local name=Linux
	if [[ -r /etc/os-release ]]; then
		# shellcheck disable=SC1091
		name=$(. /etc/os-release && printf '%s' "${PRETTY_NAME:-$NAME}")
	fi
	ok "$name detected"

	case $(uname -m) in
	x86_64 | amd64 | aarch64 | arm64) ;;
	*) die "Spur runs on x86-64 and ARM64 servers, not $(uname -m)." ;;
	esac

	local memory
	memory=$(awk '/MemTotal/ {printf "%.1f", $2 / 1024 / 1024}' /proc/meminfo)
	if awk "BEGIN {exit !($memory < 1.8)}"; then
		die "$memory GB memory is too little; Spur needs 2 GB, and 4 GB for a busy shop."
	elif awk "BEGIN {exit !($memory < 3.5)}"; then
		warn "$memory GB memory: enough to start, 4 GB keeps a busy shop comfortable"
	else
		ok "$memory GB memory available"
	fi

	local free
	free=$(df -Pk "$(existing_parent "$SPUR_DIR")" | awk 'NR==2 {printf "%d", $4 / 1024 / 1024}')
	((free >= 10)) || warn "$free GB disk free; analytics grow, 20 GB or more is a calmer start"
}

existing_parent() {
	local dir=$1
	until [[ -d $dir ]]; do dir=$(dirname "$dir"); done
	printf '%s' "$dir"
}

install_docker() {
	if ! command -v docker >/dev/null; then
		spin "Installing Docker" install_docker_engine ||
			die "Docker didn't install. Install it by hand (docs.docker.com/engine/install) and run this again."
	fi
	docker info >/dev/null 2>&1 || die "Docker is installed but not running. Start it: systemctl start docker"
	ok "Docker $(docker version --format '{{.Server.Version}}') installed"

	docker compose version >/dev/null 2>&1 || die "Docker Compose is missing. Install the docker-compose-plugin package and run this again."
	ok "Docker Compose $(docker compose version --short) installed"
}

install_docker_engine() {
	curl -fsSL https://get.docker.com | sh || return
	systemctl enable --now docker || true
}

check_ports() {
	local port taken=()
	for port in "$SPUR_HTTP_PORT" "$SPUR_HTTPS_PORT"; do
		if [[ -n $(ss -Hltn "sport = :$port" 2>/dev/null) ]]; then taken+=("$port"); fi
	done
	((${#taken[@]} == 0)) || die "Port ${taken[*]} is in use. Spur's HTTPS needs it; stop the web server holding it (ss -ltnp shows which)."
	ok "Network ports $SPUR_HTTP_PORT and $SPUR_HTTPS_PORT available"
}

# Domain -------------------------------------------------------------------

ask_domain() {
	if [[ -z $SPUR_DOMAIN ]]; then
		can_ask || cannot_ask
		echo
		say "${BOLD}Where should Spur be available?${RESET}"
		say "${DIM}A domain whose A record points at this server, e.g. insights.myshop.com${RESET}"
		echo
		SPUR_DOMAIN=$(ask "Domain: ")
		echo
	fi
	SPUR_DOMAIN=$(tr '[:upper:]' '[:lower:]' <<<"$SPUR_DOMAIN")
	SPUR_DOMAIN=${SPUR_DOMAIN#http*://}
	SPUR_DOMAIN=${SPUR_DOMAIN%%/*}
	[[ $SPUR_DOMAIN =~ ^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$ ]] ||
		die "$SPUR_DOMAIN isn't a domain name. Spur needs one for its HTTPS certificate."
}

cannot_ask() {
	[[ $ASSUME_YES == false ]] || die "Name the domain: --domain insights.myshop.com"
	echo
	say "The installer can't ask questions here: it was piped into bash."
	say "Run it like this to answer them:"
	echo
	say "  ${BOLD}$INSTALL_COMMAND${RESET}"
	echo
	say "Or name the domain up front:"
	echo
	say "  ${BOLD}curl -fsSL https://get.spur.ws | sudo bash -s -- --domain insights.myshop.com${RESET}"
	echo
	exit 1
}

resolve() { { timeout 10 getent ahosts "$1" 2>/dev/null || true; } | awk '{print $1}' | sort -u | tr '\n' ' '; }

check_dns() {
	local resolved
	resolved=$(resolve "$SPUR_DOMAIN")
	if [[ $SKIP_DNS == true ]]; then
		warn "DNS check skipped"
		return
	fi

	local ipv4 mine ip
	ipv4=$(curl -fsS -m 5 https://api.ipify.org 2>/dev/null || true)
	if [[ -z $resolved ]]; then
		bad "$SPUR_DOMAIN doesn't point anywhere yet."
		explain_dns "$ipv4"
		exit 1
	fi

	mine="$(hostname -I 2>/dev/null) $ipv4 $(curl -fsS -m 5 https://api6.ipify.org 2>/dev/null || true)"
	for ip in $resolved; do
		if [[ " $mine " == *" $ip "* ]]; then
			ok "DNS verified ($SPUR_DOMAIN → $ip)"
			return
		fi
	done
	warn "$SPUR_DOMAIN points at ${resolved% }, not at this server."
	explain_dns "$ipv4"
	say "${DIM}Behind Cloudflare, set the record to DNS only (grey cloud): the certificate needs to reach this server.${RESET}"
	echo
	confirm "Continue anyway?" || die "Fix the DNS record and run this again, or pass --skip-dns."
}

# explain_dns says which record to add, at the provider that holds the domain.
explain_dns() {
	local ipv4=${1:-"your server's public IP"} name=@
	[[ $SPUR_DOMAIN == *.*.* ]] && name=${SPUR_DOMAIN%%.*}
	echo
	say "Add this record where your domain's DNS is managed:"
	echo
	say "  Type    ${BOLD}A${RESET}"
	say "  Name    ${BOLD}$name${RESET}   ${DIM}($SPUR_DOMAIN)${RESET}"
	say "  Value   ${BOLD}$ipv4${RESET}   ${DIM}(this server)${RESET}"
	echo
	say "Step by step for Cloudflare, IONOS, STRATO, Hetzner, GoDaddy and Namecheap:"
	say "${BOLD}$DNS_HELP${RESET}"
	echo
	say "Once it's saved, wait a minute and run the installer again."
	echo
}

# Release ------------------------------------------------------------------

resolve_version() {
	if [[ -z $SPUR_VERSION ]]; then
		SPUR_VERSION=$(curl -fsS -m 10 "$SPUR_RELEASES" 2>/dev/null |
			sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n1) || true
		[[ -n $SPUR_VERSION ]] || die "Couldn't look up the latest release. Name one: --version 1.0.0"
	fi
}

download() {
	# An image loaded by hand (docker load, air-gapped servers) is used as it is.
	docker image inspect "$SPUR_IMAGE:$SPUR_VERSION" >/dev/null 2>&1 ||
		spin "Downloading Spur $SPUR_VERSION" docker pull "$SPUR_IMAGE:$SPUR_VERSION" ||
		die "Couldn't download $SPUR_IMAGE:$SPUR_VERSION."
	ok "Downloaded Spur $SPUR_VERSION"

	mkdir -p "$SPUR_DIR"/data/{app,clickhouse,caddy} "$SPUR_DIR"/backups/{app,clickhouse}
	local stage id
	stage=$(mktemp -d)
	id=$(docker create "$SPUR_IMAGE:$SPUR_VERSION")
	docker cp -q "$id:/deploy/." "$stage"
	docker rm "$id" >/dev/null
	install -m 644 "$stage/compose.yaml" "$stage/Caddyfile" "$SPUR_DIR/"
	install -m 755 "$stage/spur" "$SPUR_DIR/spur"
	cp -R "$stage/clickhouse" "$SPUR_DIR/"
	rm -rf "$stage"

	# The app runs as uid 10001 and ClickHouse as 101 inside their images.
	chown -R 10001:10001 "$SPUR_DIR/data/app" "$SPUR_DIR/backups/app"
	chown 101:101 "$SPUR_DIR/backups/clickhouse"
	chmod 700 "$SPUR_DIR/backups"
	ln -sf "$SPUR_DIR/spur" /usr/local/bin/spur
}

write_settings() {
	local key password code
	key="base64:$(head -c 32 /dev/urandom | base64 | tr -d '\n')"
	password=$(random 32)
	code="$(random 4)-$(random 4)-$(random 4)"
	umask 077
	cat >"$SPUR_DIR/.env" <<EOF
# Spur's settings. Kept across updates; compose.yaml next to it is not.

SPUR_DOMAIN=$SPUR_DOMAIN
SPUR_IMAGE=$SPUR_IMAGE
SPUR_VERSION=$SPUR_VERSION
SPUR_RELEASES=$SPUR_RELEASES
SPUR_HTTP_PORT=$SPUR_HTTP_PORT
SPUR_HTTPS_PORT=$SPUR_HTTPS_PORT

# Secrets. APP_KEY encrypts two-factor secrets: losing it locks those
# accounts out, so every backup carries a copy of this file.
APP_KEY=$key
CLICKHOUSE_PASSWORD=$password

# Lets the first visitor of /setup create the admin account.
SETUP_CODE=$code

# Email for invitations, password resets and alerts. Until it is set,
# invitations show a link to copy. Pick one:
MAIL_MAILER=log
MAIL_FROM_ADDRESS=spur@$SPUR_DOMAIN
# MAIL_MAILER=smtp
# MAIL_HOST=smtp.example.com
# MAIL_PORT=587
# MAIL_USERNAME=
# MAIL_PASSWORD=
# MAIL_MAILER=resend
# RESEND_API_KEY=

# How many backups spur backup and spur update keep.
SPUR_BACKUP_KEEP=7
EOF
	umask 022
	ok "Secrets generated"
}

# Upper-case letters and digits without 0/O and 1/I, which read alike. 32
# of them, so each random byte picks one evenly.
random() {
	local alphabet=ABCDEFGHJKLMNPQRSTUVWXYZ23456789 out='' byte
	for byte in $(od -An -N"$1" -tu1 /dev/urandom); do out+=${alphabet:byte%32:1}; done
	printf '%s' "$out"
}

compose() { docker compose --project-directory "$SPUR_DIR" -f "$SPUR_DIR/compose.yaml" "$@"; }

start() {
	spin "Starting ClickHouse" start_clickhouse || die "ClickHouse didn't start. See: spur logs clickhouse"
	ok "ClickHouse initialized"

	spin "Setting up the database" compose up -d || die "The databases couldn't be set up. See: spur logs migrate"
	ok "Database initialized"

	spin "Starting Spur" wait_for_spur || die "Spur didn't become healthy. See: spur logs app, spur logs ingest"
	ok "All services healthy"

	spin "Requesting the HTTPS certificate" wait_https ||
		die "No certificate for $SPUR_DOMAIN yet. Check that ports 80 and 443 are open to the internet, then: spur logs caddy"
	ok "HTTPS certificate issued"
}

start_clickhouse() { compose up -d clickhouse && wait_for clickhouse 120; }

wait_for_spur() { wait_for app 120 && wait_for ingest 60; }

wait_for() {
	local service=$1 deadline=$((SECONDS + $2))
	until [[ $(health "$service") =~ ^(healthy|running)$ ]]; do
		((SECONDS < deadline)) || return 1
		sleep 2
	done
}

health() {
	local id
	id=$(compose ps -aq "$1" | head -n1)
	[[ -n $id ]] && docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$id"
}

# A *.localhost trial install gets a certificate from Caddy's own authority,
# which no system trusts; a real domain gets a publicly trusted one.
wait_https() {
	local deadline=$((SECONDS + 180)) trust=()
	[[ $SPUR_DOMAIN == *.localhost ]] && trust=(-k)
	until curl -fsS -m 10 "${trust[@]}" --resolve "$SPUR_DOMAIN:$SPUR_HTTPS_PORT:127.0.0.1" -o /dev/null "https://$SPUR_DOMAIN:$SPUR_HTTPS_PORT/up" 2>/dev/null; do
		((SECONDS < deadline)) || return 1
		sleep 3
	done
}

already_installed() {
	[[ -f $SPUR_DIR/.env ]] || return 1
	local version
	version=$(sed -n 's/^SPUR_VERSION=//p' "$SPUR_DIR/.env")
	ok "Spur ${version:-?} is already installed in $SPUR_DIR"
	echo
	say "Nothing was changed. To look after it:"
	say "  ${BOLD}spur status${RESET}    what runs and how it is doing"
	say "  ${BOLD}spur update${RESET}    move to the latest version"
	say "  ${BOLD}spur doctor${RESET}    find out what is wrong"
	echo
}

main() {
	parse "$@"
	echo
	say "${PURPLE}◆${RESET} ${BOLD}Spur${RESET}"
	echo
	say "Installing Spur on your server."
	echo

	check_server
	if already_installed; then
		[[ -x $SPUR_DIR/spur ]] && ln -sf "$SPUR_DIR/spur" /usr/local/bin/spur
		exit 0
	fi
	install_docker
	check_ports
	ask_domain
	check_dns
	resolve_version
	download
	write_settings
	start

	local code
	code=$(sed -n 's/^SETUP_CODE=//p' "$SPUR_DIR/.env")
	echo
	say "${BOLD}Spur is ready.${RESET}"
	echo
	say "→ ${BOLD}https://$SPUR_DOMAIN/setup${RESET}"
	echo
	say "Setup code: ${BOLD}$code${RESET}"
	echo
	say "${DIM}Lost it? spur setup-code shows it again. spur help lists the rest.${RESET}"
	echo
}

main "$@"
