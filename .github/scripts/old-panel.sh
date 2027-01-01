#!/usr/bin/env bash
# Installs a real Pterodactyl or Pelican with its Wings on a machine to throw
# away, as bench/ does, and makes the keys that docs/install.md asks for. What
# tests/joins needs to know about it goes into a file that only root can read.
#
#   sudo .github/scripts/old-panel.sh pterodactyl|pelican old-panel.json
#
# PTERODACTYL_PANEL, PTERODACTYL_WINGS, PELICAN_PANEL and PELICAN_WINGS choose
# versions, see bench/install-*.sh.
# shellcheck disable=SC2016 # the dollars are PHP's
set -euo pipefail
which=$1 out=$(realpath -m "$2")
export STATE=${STATE:-/var/tmp/old-panel}
mkdir -p "$STATE"
systemctl start docker
"$(dirname "$0")/../../bench/install-$which.sh"

# The keys: one to fill the panel with, and the two that the import gets. They
# are made by the code behind the pages that an administrator uses for it. The
# application key of the import may read everything and nothing else.
case $which in
pterodactyl)
	artisan() { docker compose -f /opt/pterodactyl/compose.yaml exec -T --user nginx panel php artisan "$@"; }
	volumes=/var/lib/pterodactyl/volumes
	if [[ ${PTERODACTYL_PANEL:-} = v1.* ]]; then
		make='$k = app(Pterodactyl\Services\Api\KeyCreationService::class)->setKeyType(2)->handle(["memo" => "import", "user_id" => $u->id, "allowed_ips" => []], $may);'
	else
		make='$k = app(Pterodactyl\Contracts\Api\CreatesApiKeys::class)->create(2, ["memo" => "import", "user_id" => $u->id, "allowed_ips" => []], $may);'
	fi
	php='$u = Pterodactyl\Models\User::where("root_admin", true)->first();
		$app = function (int $level) use ($u) {
			$may = [];
			foreach (Pterodactyl\Services\Acl\Api\AdminAcl::getResourceList() as $r) { $may["r_".$r] = $level; }
			'$make'
			return $k->identifier.decrypt($k->token);
		};
		$t = $u->createToken("import", []);
		$client = $t->accessToken->identifier.$t->plainTextToken;'
	;;
pelican)
	artisan() { docker compose -f /opt/pelican/compose.yml exec -T panel php artisan "$@"; }
	volumes=/var/lib/pelican/volumes
	php='$u = App\Models\User::all()->first(fn ($u) => $u->isRootAdmin());
		$app = function (int $level) use ($u) {
			$k = app(App\Services\Api\KeyCreationService::class)->setKeyType(2)->handle(["memo" => "import", "user_id" => $u->id, "allowed_ips" => [],
				"permissions" => array_fill_keys(App\Models\ApiKey::getPermissionList(), $level)]);
			return $k->identifier.$k->token;
		};
		$t = $u->createToken("import", []);
		$client = $t->accessToken->identifier.$t->plainTextToken;'
	;;
esac
keys=$(artisan tinker --execute="$php"' echo json_encode(["setup_key" => $app(3), "application_key" => $app(1), "client_key" => $client]);' | tail -n 1)
jq -e '.setup_key and .application_key and .client_key' <<<"$keys" >/dev/null || { echo "The keys could not be made." >&2; exit 1; }
(
	umask 077
	jq --argjson keys "$keys" --arg volumes "$volumes" --arg ip "$(hostname -I | awk '{print $1}')" --arg kind "$which" \
		'{kind: $kind, url: (.login | sub("/(auth/)?login$"; "")), ip: $ip, volumes: $volumes, versions: .versions} + $keys' "$STATE/product.json" >"$out"
)
echo "ok: three keys exist"
