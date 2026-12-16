#!/bin/sh
set -eu

# Validate APP_VERSION before embedding it into JavaScript; only tag-like characters are allowed.
APP_VERSION="${APP_VERSION:-dev}"
if printf '%s' "$APP_VERSION" | LC_ALL=C grep -q '[^A-Za-z0-9._+-]'; then
  printf '%s\n' 'APP_VERSION contains unsupported characters' >&2
  exit 1
fi

# Escape backslashes and double quotes for safe JS string literal embedding.
escaped_api_url=$(printf '%s' "${API_URL:-}" | sed 's/\\/\\\\/g; s/"/\\"/g')

cat > /usr/share/nginx/html/config.js <<EOF
window.__CONFIG__ = {
  API_URL: "${escaped_api_url}",
  APP_VERSION: "${APP_VERSION}"
};
EOF

exec nginx -g "daemon off;"
