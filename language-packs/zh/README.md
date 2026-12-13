# Simplified Chinese language pack for filex

A community-maintained Simplified Chinese (`zh`) language pack for [filex](https://github.com/BRF-Tech/filex). The distribution repository is [chengjie/filex-lang-zh](https://github.com/chengjie/filex-lang-zh). This is not an official BRF Tech translation.

Version **0.2.11** covers all **7,976 applicable strings** in filex **v0.67.0** with the filexnas extensions. Complete coverage, syntax, placeholder and plural validation pass with zero errors and warnings. Published as [v0.2.11](https://github.com/chengjie/filex-lang-zh/releases/tag/v0.2.11) on 2026-12-13. Compared with public version 0.2.8, it adds 725 strings, updates 14 and removes four. [Store submission #119](https://apps.filex.sh/submissions/119) passed installation checks with 100% coverage on filex 0.67.0 and 99% on 0.68.2. Human review is pending. The package contains translations only: no WASM, executable code, permissions, settings or runtime dependencies.

## Public version reset

The public release series starts at **0.1.0**, using the same `filexnas-lang-zh` ID and the translations maintained previously as 1.5.3. Existing 1.x installations may need to uninstall the old language pack and explicitly install 0.1.0; normal update checks may not offer a lower version. Historical tags are retained. Future public updates increment the 0.x series.

## Installation and upgrades

In the admin panel, open **Plugins → Apps → Install → Files**, select `filex-app.json`, review the preview and install it. Select Chinese in your account's language settings. The public repository distributes the same manifest at its root. GitHub installation requires a published tag; repository publication alone does not mean the pack is listed in the app store.

To upgrade an existing installation, use the app's upgrade action and upload the new manifest. Retain the stable app ID `filexnas-lang-zh` and use a higher package version for translation updates. No server rebuild or restart is required. Disabling or uninstalling the pack falls back to another available language; saved language preferences remain intact.

When upgrading from a filexnas version with built-in Chinese, install this pack separately.

## Compatibility and scope

- `ui_locales.zh` covers the file explorer, web administration, server messages and notifications. It also includes filexnas-specific screens such as manual groups and organization synchronization.
- Saved `zh-CN` and `zh-Hans` preferences and Chinese browser preferences use the upstream language matching mechanism. This pack provides Simplified Chinese, not a separate Traditional Chinese translation.
- Stock filex can install this pack; unknown filexnas-only keys are ignored.
- The coverage figure applies to the stated baseline only. Missing keys in later releases fall back to English. Do not fill untranslated entries with English merely to claim full coverage. Brand names, protocols, programming languages, units and formatting-only templates may retain their original values.
- Chinese uses the CLDR `other` plural category. Preserve placeholders, link syntax and code identifiers, and remove invalid `_one` variants.
- The desktop file explorer uses the server-installed pack. Native tray menus, dialogs and menus require separate desktop localization. Native notifications display the title and body already localized by the server; do not maintain a duplicate client notification catalogue.
- Third-party app menus, including Office editor and draw.io, are outside this pack's scope.

## Maintenance and validation

The sole translation source is this directory's `filex-app.json`. Export reviewed copies to the distribution repository. Do not reintroduce Chinese copies in `web/src/locales`, `packages/core/src/locales` or the backend's built-in catalogue. The language pack does not change layout, business logic or default language settings.

Run these commands from the repository root.

```sh
node scripts/i18n-validate.mjs language-packs/zh/filex-app.json --src .
# Require full coverage and check placeholders and plural rules.
node scripts/i18n-validate.mjs language-packs/zh/filex-app.json --src . --complete --plurals
node scripts/i18n-validate.mjs language-packs/zh/filex-app.json --src . --missing
```

An independent maintenance repository can use the upstream template validator and a catalogue exported from the target release. Follow the language-pack workflow in `docs/PLUGIN-KIT.md`; copying host application code is unnecessary.

After each upstream merge, review added, removed and changed keys, repair syntax and placeholders, complete required translations and increment the package version. Recalculate coverage against the current catalogue.

Report translation issues in the public repository with the filex version, screen and suggested wording. Do not include private documents, credentials or unredacted production screenshots. Automated checks and representative UI checks do not constitute independent human review of every phrase.

## License

MIT. Retain upstream notices and include this directory's `LICENSE` when distributing the pack separately.
