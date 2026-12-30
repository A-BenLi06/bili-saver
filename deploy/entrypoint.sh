#!/bin/sh
set -eu
config=/data/config.yaml
if [ "${1:-serve}" = serve ] && [ ! -e "$config" ]; then
    # Preserve the default archive path relative to the configuration file.
    (umask 077; set -C; printf '%s\n' 'data_dir: ./data' > "$config")
fi
exec bili-saver -config "$config" "$@"
