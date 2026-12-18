# Steam depot preparation (no upload)

The Last Receipt remains an English offline single-player Linux x86-64 game.
The runtime does not use Steam APIs, require an account, start a backend or send
telemetry. Players can launch the extracted Linux package without Steam.
USD 4 is the target price, not a configured storefront price. The 45–75 minute
first-clear target includes reading and ordinary retries, not a human measurement.

The credential-free templates live in `packaging/steam/`:

- `app_build.vdf.in`: AppBuild, description, Preview=1, content/output roots and
  a reference to a separate depot configuration. No SetLive field.
- `depot_build.vdf.in`: DepotBuild with recursive file mapping into the depot root.

They follow the primary SteamPipe build configuration documentation:
`https://partner.steamgames.com/doc/sdk/uploading` (Creating SteamPipe Build Config
Files / Advanced Build Scripts). Preview is the documented logs/manifest-only
setting. No SteamCMD command, login, credential, upload job, publication or
storefront change is part of this repository's packaging path. Even a Steam
preview is not run here; templates are inert and are not a Steam qualification.

## Prepare locally

1. Produce a verified **release** archive as described in docs/release.md.
   Development-proxy packages must not be used as a final-media release.
2. Extract it into a clean staging directory outside the checkout. Use the
   extracted directory containing `launch.sh`, not the tarball, as CONTENT_ROOT.
   Verify SHA256SUMS there. Do not mix source files, credentials, saves or other
   builds into that directory: the recursive mapping deliberately selects it all.
3. Copy the two `.vdf.in` files into a separate local scripts directory, removing
   `.in`. Replace `@APP_ID@` and `@DEPOT_ID@` with the real assigned numeric IDs,
   never sample IDs. No assigned IDs are known or invented here.
4. Replace `@CONTENT_ROOT@` and `@BUILD_OUTPUT@` with absolute local paths. Keep
   build output separate from content. Resolve every placeholder in your local
   copies and leave Preview=1; the app's depot filename is `depot_build.vdf`.
5. For a future separately authorized Steamworks setup, select Linux x86-64 and
   English and configure the executable launch option as `launch.sh`, without a
   leading slash or dot. Content is installed beside it. The package launcher
   supplies its own asset mode. Steam app/depot ownership and installation settings
   require the appropriate partner access and remain unconfigured/unverified.

This task neither authorizes nor automates the later account, upload or publish
operations. Keep credentials and SDK caches outside the source and staging tree.
No Steam SDK or Steam client is needed to build or play the standalone package.
Read-only release content verification must pass before any future distribution
work. The combined candidate has no evidenced release verification, production
archive or Steam preview execution; see `docs/qualification.md`. A successful
synthetic package test or development-proxy archive cannot authorize publication.
