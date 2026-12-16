# Google sign-in and vault ownership

## Configure Google

1. Create a project in [Google Cloud Console](https://console.cloud.google.com/).
2. Open Google Auth Platform. Configure Branding and Audience for a web application.
   For a personal Google account, use an External audience; add your account as a
   test user if required by the console. This app requests only openid, email, profile.
3. In Clients, create an OAuth client of type Web application.
4. Add the exact authorized redirect URI:
   - Current local deployment: `http://localhost:8090/api/auth/google/callback`.
   - HTTPS deployment: `https://YOUR_HOST/api/auth/google/callback`.
5. Configure the server environment locally. Never paste the client secret into chat:

   ```dotenv
   VAULTDECK_API_PORT=8090
   APP_URL=http://localhost:8090
   WEB_ORIGIN=http://localhost:3000
   GOOGLE_CLIENT_ID=YOUR_CLIENT_ID
   GOOGLE_CLIENT_SECRET=YOUR_CLIENT_SECRET
   AUTH_ALLOWED_EMAILS=YOUR_GOOGLE_EMAIL
   ```

   APP_URL is the canonical browser origin, without a path or trailing slash. For
   access from other devices use an HTTPS hostname they can reach and register its
   callback URI with Google. HTTP LAN addresses are intentionally rejected.
   Keep the existing DATABASE_URL and LLM configuration.

6. Back up PostgreSQL before upgrading. The account migration is forward-only and
   revokes old plugin tokens. Schedule a brief maintenance window for the upgrade.
7. Build and start the server:

   ```sh
   make up
   ```

   Use the same Compose profiles/database configuration as the existing deployment.
   A fresh installation using the bundled database can use `make up-db`.
8. Visit APP_URL and choose Continue with Google. Only verified addresses listed in
   AUTH_ALLOWED_EMAILS can sign in. New accounts initially contain no legacy data.

Google reference: [OpenID Connect](https://developers.google.com/identity/openid-connect/openid-connect).

## Transfer existing content to your account

After signing in, visit `/api/auth/me` in the same browser and copy `user.id`.
It is an account UUID, not the Google subject or email. Do not copy the CSRF token.

Run the following locally, substituting that account UUID:

```sh
docker compose -f deploy/compose.yaml run --rm --no-deps --entrypoint /vaultdeck-admin server -claim-legacy-for=YOUR_ACCOUNT_UUID
```

The command transfers decks and vaults from the reserved legacy owner in one
transaction. Notes, cards, schedules, and review history keep their IDs. Existing
personal preferences are copied only if the target account has no settings row.
If duplicate deck names conflict, the transaction rolls back; rename the target's
conflicting decks before retrying. Running the command again is safe.

Refresh the browser. Create new plugin tokens in Settings and replace the old token
in each vault's plugin settings. Preserve the existing vault key. No notes need to
be reassigned manually after ownership transfer.

## Daily operation

- Web/PWA: sign in with Google. Logout revokes only that browser session.
- Plugin: server URL plus an account-owned token. Tokens cannot authenticate web APIs.
- Vaults: list connected vaults, edit readable names, and open linked decks. Renaming
  does not change the UUID. Plugin handshakes preserve explicitly edited names.
- Multiple machines: copies of the same vault use the same vault key. Independent
  vaults use different keys. Copying plugin data also copies its token.
- Exports: format version 2 includes only the signed-in account's content and preferences.
  Database backups remain the full-deployment backup and rollback mechanism.

The application has no password store, subscription system, or per-user LLM key store.
The LLM key remains in the server environment. Private APIs stay locked when Google
sign-in is unconfigured. The server does not contact Google to validate each existing
local session.

## Verification

Run Go vet, race-enabled database integration tests, frontend tests, and plugin tests:

```sh
docker compose --env-file /dev/null --profile test run --rm go-test
docker compose --env-file /dev/null --profile test run --rm web-test
docker compose --env-file /dev/null --profile test run --rm plugin-test
```

Tests use an isolated test database and controlled identity provider. Real Google
sign-in must also be exercised after client credentials and redirect URIs are set.
The test PostgreSQL service can be stopped afterward with:

```sh
docker compose --env-file /dev/null --profile test stop test-postgres
```
