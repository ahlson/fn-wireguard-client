#!/bin/sh
# wg-easy 15.5.0 registers iptables/ip6tables as the legacy backend.
# Some ARM fnOS kernels do not provide ip_tables/iptable_nat, so wg-quick
# fails while installing NAT rules and deletes wg0. The image already
# contains the nft backend; select it before starting wg-easy.
set -eu

switch_backend() {
    name="$1"
    nft_binary="/usr/sbin/${name}-nft"

    if [ ! -x "$nft_binary" ]; then
        echo "ERROR: ${nft_binary} not found; cannot select nftables backend" >&2
        return 1
    fi

    if command -v update-alternatives >/dev/null 2>&1; then
        update-alternatives --install "/usr/sbin/${name}" "$name" "$nft_binary" 20 \
            --slave "/usr/sbin/${name}-restore" "${name}-restore" "/usr/sbin/${name}-nft-restore" \
            --slave "/usr/sbin/${name}-save" "${name}-save" "/usr/sbin/${name}-nft-save"
        update-alternatives --set "$name" "$nft_binary"
    else
        # Alpine's iptables packages provide xtables-nft-multi; argv[0]
        # selects iptables/ip6tables and save/restore behaviour.
        ln -sf /usr/sbin/xtables-nft-multi "/usr/sbin/${name}"
        ln -sf /usr/sbin/xtables-nft-multi "/usr/sbin/${name}-restore"
        ln -sf /usr/sbin/xtables-nft-multi "/usr/sbin/${name}-save"
    fi
}

switch_backend iptables
switch_backend ip6tables

# Fail clearly instead of letting wg-quick fail later if the backend did
# not actually switch.
for name in iptables ip6tables; do
    version="$($name -V 2>&1)"
    echo "${name}: ${version}"
    case "$version" in
        *nf_tables*) ;;
        *)
            echo "ERROR: ${name} is not using the nf_tables backend" >&2
            exit 1
            ;;
    esac
done

if [ "$#" -eq 0 ]; then
    set -- /usr/bin/dumb-init node server/index.mjs
fi

exec "$@"
