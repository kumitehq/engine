# Third-party notices

This repository contains code and bundled font software under different licenses.

## Engine code

The engine source is licensed under the Apache License, Version 2.0. See the repository `LICENSE` file.

## Bundled fonts

The following font files are bundled with the engine and are licensed under the SIL Open Font License, Version 1.1 (OFL-1.1). They are not Apache-2.0.

### Fira Sans

- Files: `ui/assets/src/shared/fonts/fira-sans-latin-400.woff2`, `ui/assets/src/shared/fonts/fira-sans-latin-700.woff2`
- Copyright: Copyright (c) 2012-2015, The Mozilla Foundation and Telefonica S.A.
- Source: https://github.com/google/fonts/tree/main/ofl/firasans
- License: OFL-1.1; full text in `ui/assets/public/licenses/OFL-Fira-Sans.txt`
- Notes: Latin subset. The OFL has no Reserved Font Name for Fira Sans.

### JetBrains Mono

- Files: `ui/assets/src/shared/fonts/jetbrains-mono-latin.woff2`
- Copyright: Copyright 2020 The JetBrains Mono Project Authors (https://github.com/JetBrains/JetBrainsMono)
- Source: https://github.com/JetBrains/JetBrainsMono
- License: OFL-1.1; full text in `ui/assets/public/licenses/OFL-JetBrains-Mono.txt`
- Notes: Latin subset. The OFL has no Reserved Font Name for JetBrains Mono.

## Distribution

The files under `ui/assets/public/licenses/` are copied into the built asset directory and embedded in the Go binary, so release artifacts include the font license texts alongside the fonts. If you redistribute the fonts separately, include the copyright notices and the full OFL text.
