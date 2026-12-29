# Languages and models

The pinned TinyASR release contains **38 speech models** with **94 distinct recognition codes**. Some languages have separate codes for scripts or dialects. For example, use `zh-Hans` for simplified Chinese and `zh-Hant` for traditional Chinese.

Pass an exact code to `engine.NewSession(code)` or to the `lang` query parameter on `/ws`. In an SDK application, use `engine.Languages()` to list the codes available in your installation.

The server prefers `en-ru-uk.tzf.gz` for English and the dedicated Persian and Bengali models for `fa` and `bn`. Use `-model` or `asr.Config.ModelPath` to select a specific file. Paths are relative to the working directory.

| Languages | Recognition codes | File in `.tinyasr/models/` |
| --- | --- | --- |
| Amharic | `am` | `am.tzf.gz` |
| Arabic | `ar`, `ar-EG`, `ar-Levantine`, `ar-Gulf`, `ar-IQ`, `ar-MA`, `ar-DZ`, `ar-TN`, `ar-LY`, `ar-SD`, `ar-YE`, `ar-MR` | `ar.tzf.gz` |
| Bangla | `bn` | `bn.tzf.gz` |
| Belarusian | `be` | `be.tzf.gz` |
| Bulgarian, Serbian, Croatian, Bosnian, Slovenian, Macedonian | `bg`, `sr`, `sr_latn`, `hr`, `bs`, `sl`, `mk` | `bg-sr-hr-bs-sl-mk.tzf.gz` |
| Burmese | `my` | `my.tzf.gz` |
| Cantonese | `yue` | `yue.tzf.gz` |
| Chinese | `zh-Hans`, `zh-Hant` | `zh.tzf.gz` |
| Dutch, Swedish, Norwegian, Danish, Icelandic, Afrikaans | `nl`, `sv`, `no-Bokmål`, `no-Nynorsk`, `da`, `is`, `af` | `nl-sv-no-da-is-af.tzf.gz` |
| English, Khmer | `en`, `km` | `en-km.tzf.gz` |
| English, Persian | `en`, `fa` | `en-fa.tzf.gz` |
| English, Russian, Ukrainian | `en`, `ru`, `uk` | `en-ru-uk.tzf.gz` |
| English, Spanish, Italian, Portuguese | `en`, `es`, `it`, `pt` | `en-es-it-pt.tzf.gz` |
| English, Uzbek | `en`, `uz-Latn`, `uz-Latin-Russian`, `uz-Cyrl` | `uz.tzf.gz` |
| French, German | `fr`, `de` | `fr-de.tzf.gz` |
| Georgian, Armenian | `ka`, `hy` | `ka-hy.tzf.gz` |
| Greek | `el` | `el.tzf.gz` |
| Gujarati, Bangla, Punjabi, Sinhala, Odia, Assamese | `gu`, `bn`, `pa`, `si`, `or`, `as` | `gu-bn-pa-si-or-as.tzf.gz` |
| Hebrew | `he` | `he.tzf.gz` |
| Hindi, Marathi, Urdu | `hi`, `hi-Deva`, `mr`, `mr-Deva`, `ur` | `hi-mr-ur.tzf.gz` |
| Hungarian, Finnish, Estonian | `hu`, `fi`, `et` | `hu-fi-et.tzf.gz` |
| Indonesian, Malay | `id`, `ms` | `id-ms.tzf.gz` |
| Japanese | `ja`, `ja-Hira`, `ja-Kana` | `ja.tzf.gz` |
| Kazakh, Kyrgyz | `kk`, `ky` | `kk-ky.tzf.gz` |
| Korean | `ko` | `ko.tzf.gz` |
| Kurdish | `ku-Kurmanji`, `ku-Sorani` | `ku.tzf.gz` |
| Lithuanian, Latvian | `lt`, `lv` | `lt-lv.tzf.gz` |
| Mongolian | `mn` | `mn.tzf.gz` |
| Persian | `fa` | `fa.tzf.gz` |
| Polish, Czech, Slovak | `pl`, `cs`, `sk` | `pl-cs-sk.tzf.gz` |
| Romanian, Albanian | `ro`, `sq` | `ro-sq.tzf.gz` |
| Tajik | `tg` | `tg.tzf.gz` |
| Tamil, Telugu, Kannada, Malayalam | `ta`, `te`, `kn`, `ml` | `ta-te-kn-ml.tzf.gz` |
| Tatar, Bashkir | `tt`, `ba` | `tt-ba.tzf.gz` |
| Thai, Lao | `th`, `lo` | `th-lo.tzf.gz` |
| Turkish, Azerbaijani | `tr`, `az` | `tr-az.tzf.gz` |
| Turkmen | `tk` | `tk.tzf.gz` |
| Vietnamese | `vi` | `vi.tzf.gz` |

The remaining downloads are `silero_vad.onnx.gz` for voice activity detection, `tinylid.bin.gz` for language identification and `tinypar.tpar.gz` for paragraph formatting. The SDK uses Silero VAD. The latter two files are installed but unused.
