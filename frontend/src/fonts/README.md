# Terminal symbols

`terminal-symbols.woff2` has the lines, blocks, arrows and other signs of JetBrains Mono. The
web font of the package `@fontsource-variable/jetbrains-mono` does not have them. Copyright 2020
The JetBrains Mono Project Authors, SIL Open Font License 1.1. The text of the license comes
with that package and is in the notices of each release.

To create this file again, use fonttools 4.69.1 with brotli, and
`fonts/variable/JetBrainsMono[wght].ttf` of
[JetBrains Mono v2.304](https://github.com/JetBrains/JetBrainsMono/tree/v2.304):

```sh
echo '662a196d58f1183bf2d77428b6d5283fe3f45161ab021bea4036bc98e5cac016  JetBrainsMono[wght].ttf' | sha256sum -c
fonttools varLib.instancer 'JetBrainsMono[wght].ttf' wght=400 -o regular.ttf
pyftsubset regular.ttf --unicodes=U+2070-209F,U+2100-2BFF,U+E0A0-E0BF --layout-features= \
  --no-hinting --flavor=woff2 --output-file=terminal-symbols.woff2
```

The new file differs only in the time that is stored in the table `head`.
