# Language packs and error messages

The preview starts in English. A language pack consists of local JSON files, one per translated module. Switching languages uses the bundled text and keeps windows open. The German sample exercises [CORE-07, CORE-08, UX-01 and UX-03](../requirements.md#project-principles-and-operating-context) for [#10](https://github.com/Florian-Cullmann/runmybox/issues/10). Release coverage remains [open under Q-05](../open-questions.md#scope-and-distribution).

## Contribute a translation

1. Pick a language tag such as `de` or `pt-BR` and use the same spelling in each folder. To offer a new language in the selector, add `<tag>.json` next to [desktop English](../../ui/src/desktop/locales/en.json). Include `languageName` in the language itself, such as `Deutsch`. The selector discovers these files automatically.
2. To translate an existing app, add or edit only its own `locales/<tag>.json`. Compare [Notes in English](../../ui/src/apps/notes/locales/en.json) with [Notes in German](../../ui/src/apps/notes/locales/de.json). Two apps can use the same key with different meanings. There is no shared list of app strings.
3. Keep the keys and translate their plain text values, including accessible names, menu items and confirmations. Preserve placeholders exactly. For example, `Open {name}` becomes `{name} öffnen`. Keep app IDs, action IDs, error codes and user content unchanged.
4. Omit entries you cannot translate yet. Each missing key falls back to English in that module. A missing file uses the module's English dictionary. The [resolver](../../ui/src/i18n.ts) also falls back for blank values, non-text values and mismatched placeholders. Fix those mistakes before submitting.

For a new app, follow the [Notes messages](../../ui/src/apps/notes/messages.ts) and [manifest](../../ui/src/apps/notes/manifest.ts). Read `messages.get(useContext(Language))` during rendering. Refresh registered menu labels and confirmation callbacks when their text changes. Keep translated strings out of saved state.

## Write an error

Start with one short sentence giving the cause and a safe next step. For example, “You only have read access here, so save the file in another folder.” Keep the recovery step visible when technical details are collapsed.

Pass a known error kind to [ErrorNotice](../../ui/src/desktop/ErrorNotice.tsx). Its disclosure shows only a fixed code. Never interpolate an exception, stack trace, request URL, file path, token or server response into a message or its details. Use fictional data in tests.

## Review a change

- Compare the affected keys with the English diff. Update translations when the meaning changes, or remove stale entries so the fallback applies. Remove obsolete keys from every affected pack. Mention any gaps in the pull request.
- Run `npm test -- i18n` to check every dictionary against its module's English keys and placeholders. Run `npm run check` for the full suite and build. The tests allow partial packs. Ask a reader of the language to check meaning, tone and recovery instructions in context.
- Follow the [Safari walkthrough](#safari-walkthrough). Include screenshots of the affected states in both languages and identify what a person checked. Follow the [usual review policy](workflow.md#review-and-merge).

## Safari walkthrough

1. [Start the preview](../../CONTRIBUTING.md#local-ui-quickstart). Open two notes, type different sample text in each and start the stopwatch. Switch from **English** to **Deutsch** and back without reloading. The selector needs no internet connection. Check the titles, menus and close confirmation. Both notes should survive and the timer should keep counting.
2. Open the [denied action example](http://127.0.0.1:5173/?example=denied) in a separate tab and select **Deutsch**. The simulated save writes no file. The message should explain that the folder is read-only and suggest another folder. Expand **Technische Details** to see only `ACCESS_DENIED`. The German sample deliberately omits `simulation`, so **Simulated error** stays in English. The example is available only in the development server.
3. Open **Notizen** and narrow the window. The longer warning about losing text on reload should remain readable alongside or above the character count. Check that the controls remain reachable without horizontal scrolling.

The language pack review used the earlier tiled preview. Compare its Safari screenshots in [English](../images/local-ui-preview.webp) and [German with the simulated error](../images/local-ui-german.webp).
