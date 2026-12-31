# Changelog

## [0.38.2](https://github.com/limrun-inc/go-sdk/compare/v0.38.1...v0.38.2) (2026-12-31)


### Bug Fixes

* keep the earlier file when a download fails, and sync edits made during the first sync ([#181](https://github.com/limrun-inc/go-sdk/issues/181)) ([2fd9e5f](https://github.com/limrun-inc/go-sdk/commit/2fd9e5f1e1c36f7cad8a795f08f76e7b1a043933))


### Documentation

* link to the current TypeScript examples ([#184](https://github.com/limrun-inc/go-sdk/issues/184)) ([389a9e9](https://github.com/limrun-inc/go-sdk/commit/389a9e92b00eee2bd5811ddc87a3d8aa454c5418))
* point at the TypeScript SDK's new folder ([#182](https://github.com/limrun-inc/go-sdk/issues/182)) ([7e29beb](https://github.com/limrun-inc/go-sdk/commit/7e29beb8f86b1cdd9ca49ac405b32713c500448c))

## [0.38.1](https://github.com/limrun-inc/go-sdk/compare/v0.38.0...v0.38.1) (2026-12-30)


### Bug Fixes

* **tunnel:** send bye before closing the control connection ([#179](https://github.com/limrun-inc/go-sdk/issues/179)) ([29a47f9](https://github.com/limrun-inc/go-sdk/commit/29a47f92c3632a798a47d052db245fcc5fad29c2))

## [0.38.0](https://github.com/limrun-inc/go-sdk/compare/v0.37.1...v0.38.0) (2026-12-30)


### Features

* let instance clients and tunnels renew their token ([#176](https://github.com/limrun-inc/go-sdk/issues/176)) ([e3b2dc5](https://github.com/limrun-inc/go-sdk/commit/e3b2dc5120ce077fe576c44e0b559d9ff0f1439f))

## [0.37.1](https://github.com/limrun-inc/go-sdk/compare/v0.37.0...v0.37.1) (2026-12-29)


### Features

* agent-device and T3 Code on instances, and VoiceOver on iOS ([#172](https://github.com/limrun-inc/go-sdk/issues/172)) ([2de2d39](https://github.com/limrun-inc/go-sdk/commit/2de2d399cc74d07419d48f5d70daf578ee8b222c))

## [0.37.0](https://github.com/limrun-inc/go-sdk/compare/v0.36.1...v0.37.0) (2026-12-29)


### Features

* **chrome:** block domains on Chrome instances ([#167](https://github.com/limrun-inc/go-sdk/issues/167)) ([3c906a7](https://github.com/limrun-inc/go-sdk/commit/3c906a7dd7f9edca0a2f8d055b3eb2a4ad2d4c88))

## [0.36.1](https://github.com/limrun-inc/go-sdk/compare/v0.36.0...v0.36.1) (2026-12-29)


### Bug Fixes

* keep spaces in iOS file paths and the end of forwarded responses ([#173](https://github.com/limrun-inc/go-sdk/issues/173)) ([3681c3a](https://github.com/limrun-inc/go-sdk/commit/3681c3a302688513c6938e47a847913399a2fde8))


### Documentation

* say which keys Android pressKey takes and that a digit types itself ([#166](https://github.com/limrun-inc/go-sdk/issues/166)) ([6d00dd5](https://github.com/limrun-inc/go-sdk/commit/6d00dd5c09d13a849d833615a1c14915e3ab34a2))

## [0.36.0](https://github.com/limrun-inc/go-sdk/compare/v0.35.1...v0.36.0) (2026-12-27)


### Features

* **chrome:** stealth option at create ([#169](https://github.com/limrun-inc/go-sdk/issues/169)) ([7594bce](https://github.com/limrun-inc/go-sdk/commit/7594bcec3d437d3f962792cc030c06ba115df700))

## [0.35.1](https://github.com/limrun-inc/go-sdk/compare/v0.35.0...v0.35.1) (2026-12-24)


### Bug Fixes

* end a command only on a record that says its instance ended ([#164](https://github.com/limrun-inc/go-sdk/issues/164)) ([a9dcdf4](https://github.com/limrun-inc/go-sdk/commit/a9dcdf4421609455794ee4a7d61c80ff7a643f0d))

## [0.35.0](https://github.com/limrun-inc/go-sdk/compare/v0.34.0...v0.35.0) (2026-12-23)


### Features

* Android hang reports, memory reports, heap dumps and janky frames ([#163](https://github.com/limrun-inc/go-sdk/issues/163)) ([b59ecd1](https://github.com/limrun-inc/go-sdk/commit/b59ecd128703f77e341a01e93604e0310c94b593))
* follow the save of a macOS, Windows or Chrome instance ([#156](https://github.com/limrun-inc/go-sdk/issues/156)) ([9f6e702](https://github.com/limrun-inc/go-sdk/commit/9f6e7024c0da77ffa8f50fa72a2a3a3df17a29d0))
* recognize proxy startup failures on instance creation ([#160](https://github.com/limrun-inc/go-sdk/issues/160)) ([881a449](https://github.com/limrun-inc/go-sdk/commit/881a4496def09e707b1335184b86acc7a4b77107))
* saved proxies and the managed proxy on Windows ([#145](https://github.com/limrun-inc/go-sdk/issues/145)) ([7f24357](https://github.com/limrun-inc/go-sdk/commit/7f24357e10e4907ef928cafd08cdd29c1fbe923b))


### Bug Fixes

* keep app archive extraction inside the app bundle ([#162](https://github.com/limrun-inc/go-sdk/issues/162)) ([4508fac](https://github.com/limrun-inc/go-sdk/commit/4508fac2bace1c3dfe5dbcc9f031c4d95e698fa0))
* report why an instance ended when a build's event stream dies ([#155](https://github.com/limrun-inc/go-sdk/issues/155)) ([fe00d03](https://github.com/limrun-inc/go-sdk/commit/fe00d03f62149b3fd3eb7a689fa452cbd6880ed2))
* **tunnel:** try every address a tunnel name resolves to ([#159](https://github.com/limrun-inc/go-sdk/issues/159)) ([c4d1295](https://github.com/limrun-inc/go-sdk/commit/c4d1295767efc2e35e8c8834fd13ae9cefe0affb))


### Documentation

* **ios:** say what InstalledApp.InstalledAt measures ([#161](https://github.com/limrun-inc/go-sdk/issues/161)) ([f851ca1](https://github.com/limrun-inc/go-sdk/commit/f851ca13d67dba097f2ff151a3cff44a25b2dc2e))

## [0.34.0](https://github.com/limrun-inc/go-sdk/compare/v0.33.0...v0.34.0) (2026-12-21)


### Features

* choose the residential proxy's exit country ([#143](https://github.com/limrun-inc/go-sdk/issues/143)) ([759ba89](https://github.com/limrun-inc/go-sdk/commit/759ba8996d8219f6cda9b976c0d9c04597a71937))
* **chrome:** capture the browser's console and network ([#150](https://github.com/limrun-inc/go-sdk/issues/150)) ([26fa44d](https://github.com/limrun-inc/go-sdk/commit/26fa44d81f1d461c3a5f02badcfeedc26a70607b))
* **chrome:** drive a Chrome instance's screen and open URLs ([#147](https://github.com/limrun-inc/go-sdk/issues/147)) ([b25db12](https://github.com/limrun-inc/go-sdk/commit/b25db12ca97cc04427614d0e7a4bab0265b90362))
* **chrome:** keep a browser profile between instances ([#152](https://github.com/limrun-inc/go-sdk/issues/152)) ([59307dd](https://github.com/limrun-inc/go-sdk/commit/59307dd98590846776e6dafb66e2b41b64206f24))
* **chrome:** move files in and out of the browser's folder ([#148](https://github.com/limrun-inc/go-sdk/issues/148)) ([ddf21ee](https://github.com/limrun-inc/go-sdk/commit/ddf21eeb0269976069d759023ba8db832cae9f57))
* **chrome:** proxies and a tunnel to localhost ([#151](https://github.com/limrun-inc/go-sdk/issues/151)) ([9e44be3](https://github.com/limrun-inc/go-sdk/commit/9e44be3036512fddc8ab43134cdf02eb7a8d5cb5))
* **chrome:** screen size, locale, timezone and extensions at create ([#149](https://github.com/limrun-inc/go-sdk/issues/149)) ([ee81d43](https://github.com/limrun-inc/go-sdk/commit/ee81d43faa3006987cf1541a0ff9cb4e7f97c6a3))
* send an iOS simulator's proxied traffic through a residential proxy that Limrun runs ([#140](https://github.com/limrun-inc/go-sdk/issues/140)) ([ee3aacb](https://github.com/limrun-inc/go-sdk/commit/ee3aacb6eaba6b148aa7862f7c87a3cba5b65ea6))
* the residential proxy and a proxy for all traffic on Android ([#144](https://github.com/limrun-inc/go-sdk/issues/144)) ([13944c6](https://github.com/limrun-inc/go-sdk/commit/13944c6eb044562fcea22e49fe9545822fefbd0f))


### Bug Fixes

* **tunnel:** send ResetsInactivityTimeout whenever the caller sets it ([#154](https://github.com/limrun-inc/go-sdk/issues/154)) ([da7e5d7](https://github.com/limrun-inc/go-sdk/commit/da7e5d772eebae3244ce89177367dca0fb741093))


### Documentation

* an iOS instance takes a proxy of your own through the simulator's system proxy ([#142](https://github.com/limrun-inc/go-sdk/issues/142)) ([b905888](https://github.com/limrun-inc/go-sdk/commit/b9058885a261b8cf0ed452f7f26744605392260d))
* say that an iOS instance takes the residential proxy, not a proxy of your own ([#141](https://github.com/limrun-inc/go-sdk/issues/141)) ([7a933b5](https://github.com/limrun-inc/go-sdk/commit/7a933b53b87f39359b48c4fffd721a08727ffcfc))
* **windows:** say which .exe installers run silently and which install as portable apps ([#138](https://github.com/limrun-inc/go-sdk/issues/138)) ([24eecc8](https://github.com/limrun-inc/go-sdk/commit/24eecc8a9b61a8a075e4fd2264973327a5b8a830))

## [0.33.0](https://github.com/limrun-inc/go-sdk/compare/v0.32.0...v0.33.0) (2026-12-16)


### Features

* **windows:** keep screen recordings after the instance ends ([#136](https://github.com/limrun-inc/go-sdk/issues/136)) ([17d18f5](https://github.com/limrun-inc/go-sdk/commit/17d18f5511408adbdae1dfd8dfb3ec571e505ec0))

## [0.32.0](https://github.com/limrun-inc/go-sdk/compare/v0.31.0...v0.32.0) (2026-12-16)


### Features

* send a Mac's traffic through a residential proxy that Limrun runs ([#134](https://github.com/limrun-inc/go-sdk/issues/134)) ([db73baf](https://github.com/limrun-inc/go-sdk/commit/db73bafbbefb6eab8500347583c79fea12330974))
* **xcode:** encrypt Xcode snapshots with a key the caller holds ([#129](https://github.com/limrun-inc/go-sdk/issues/129)) ([0ffc8e8](https://github.com/limrun-inc/go-sdk/commit/0ffc8e857343c8b7d1ea85cc40dbe0143d98918b))

## [0.31.0](https://github.com/limrun-inc/go-sdk/compare/v0.30.0...v0.31.0) (2026-12-16)


### Features

* **windows:** install apps from assets and app archives ([#131](https://github.com/limrun-inc/go-sdk/issues/131)) ([df4c5ae](https://github.com/limrun-inc/go-sdk/commit/df4c5ae43938a3da9570ffb8fd96a1751e557775))
* **windows:** record a Windows instance's screen ([#132](https://github.com/limrun-inc/go-sdk/issues/132)) ([12038ec](https://github.com/limrun-inc/go-sdk/commit/12038ecd11b66e783639939df439cd7c5a792e12))

## [0.30.0](https://github.com/limrun-inc/go-sdk/compare/v0.29.0...v0.30.0) (2026-12-15)


### Features

* **chrome:** Chrome instances ([#124](https://github.com/limrun-inc/go-sdk/issues/124)) ([5a9cbd5](https://github.com/limrun-inc/go-sdk/commit/5a9cbd55054fc6f039b27f30eb092dec0b2a1e4b))

## [0.29.0](https://github.com/limrun-inc/go-sdk/compare/v0.28.0...v0.29.0) (2026-12-15)


### Features

* **ios:** encrypt simulator snapshots with a key the caller holds ([#127](https://github.com/limrun-inc/go-sdk/issues/127)) ([66a6f55](https://github.com/limrun-inc/go-sdk/commit/66a6f559b53df7b5629f2b0bf6e5815ed1cd0a63))
* **ios:** restore and save simulator snapshots on IosInstances.New ([#63](https://github.com/limrun-inc/go-sdk/issues/63)) ([9188096](https://github.com/limrun-inc/go-sdk/commit/9188096d2bc0346616a27b019a16df6b595d34f2))
* manage proxies and send an instance's traffic through one ([#125](https://github.com/limrun-inc/go-sdk/issues/125)) ([00b0a95](https://github.com/limrun-inc/go-sdk/commit/00b0a951d4ba6e303223889fb4e111b4f362cc46))

## [0.28.0](https://github.com/limrun-inc/go-sdk/compare/v0.27.0...v0.28.0) (2026-12-14)


### Features

* **ios:** sample stacks and report memory with only the API URL and token ([#122](https://github.com/limrun-inc/go-sdk/issues/122)) ([9c1f141](https://github.com/limrun-inc/go-sdk/commit/9c1f141d66f5b960248e56a38dcb0e3c4a301926))

## [0.27.0](https://github.com/limrun-inc/go-sdk/compare/v0.26.0...v0.27.0) (2026-12-14)


### Features

* **windows:** disk snapshots on Windows instances ([#119](https://github.com/limrun-inc/go-sdk/issues/119)) ([8d329ed](https://github.com/limrun-inc/go-sdk/commit/8d329ed3fee2a2d489c5ea8746bfdff9e38d88f9))

## [0.26.0](https://github.com/limrun-inc/go-sdk/compare/v0.25.1...v0.26.0) (2026-12-14)


### Features

* **windows:** match an empty Value and list the text actions ([#115](https://github.com/limrun-inc/go-sdk/issues/115)) ([ae0e9ad](https://github.com/limrun-inc/go-sdk/commit/ae0e9ad0e3f82284eeb2f7256785d5e0b23dcb89))


### Bug Fixes

* **syncfolder:** warn when an ignore pattern drops a file tracked in git ([#118](https://github.com/limrun-inc/go-sdk/issues/118)) ([53a28e9](https://github.com/limrun-inc/go-sdk/commit/53a28e936e37e4c78081ca600b3edf6589389b15))

## [0.25.1](https://github.com/limrun-inc/go-sdk/compare/v0.25.0...v0.25.1) (2026-12-12)


### Bug Fixes

* SetEnv and GetEnv for variables every later sandbox command gets ([78f4c66](https://github.com/limrun-inc/go-sdk/commit/78f4c6606f706acc0b88638c6de425c25cb6cd1a))

## [0.25.0](https://github.com/limrun-inc/go-sdk/compare/v0.24.0...v0.25.0) (2026-12-11)


### Features

* **windows:** native UI Automation keys for Windows elements ([#111](https://github.com/limrun-inc/go-sdk/issues/111)) ([6ca48cf](https://github.com/limrun-inc/go-sdk/commit/6ca48cf29cf66876511dba7dfe61308db5db3a32))

## [0.24.0](https://github.com/limrun-inc/go-sdk/compare/v0.23.0...v0.24.0) (2026-12-11)


### Features

* **windows:** run, files, folder sync, port forwarding, SSH and element commands in the Windows client ([#107](https://github.com/limrun-inc/go-sdk/issues/107)) ([ad2f2a8](https://github.com/limrun-inc/go-sdk/commit/ad2f2a84f2e73f4964fd61dfee08485f397c2e24))

## [0.23.0](https://github.com/limrun-inc/go-sdk/compare/v0.22.0...v0.23.0) (2026-12-10)


### Features

* document the foldable Android model ([#99](https://github.com/limrun-inc/go-sdk/issues/99)) ([1cb6c86](https://github.com/limrun-inc/go-sdk/commit/1cb6c8696db27473a48aa05c56f9c9aa0b469324))
* **ios:** sample an app's call stacks and report its memory ([#42](https://github.com/limrun-inc/go-sdk/issues/42)) ([049ba37](https://github.com/limrun-inc/go-sdk/commit/049ba3747c6a04edb8adc9d8da7c598cf907d274))


### Bug Fixes

* leave a Windows guest's size to the API, as for a Mac ([#103](https://github.com/limrun-inc/go-sdk/issues/103)) ([62777b5](https://github.com/limrun-inc/go-sdk/commit/62777b5aa5325c26b225dbc50f6af760b8aaee16))


### Documentation

* the foldable Android model runs Android 14 to 17 ([#105](https://github.com/limrun-inc/go-sdk/issues/105)) ([9efcf3a](https://github.com/limrun-inc/go-sdk/commit/9efcf3a397e7ea6a3fe6af281ad0f95387915259))

## [0.22.0](https://github.com/limrun-inc/go-sdk/compare/v0.21.2...v0.22.0) (2026-12-09)


### Features

* **android:** stream the battery estimate and list saved battery captures ([#94](https://github.com/limrun-inc/go-sdk/issues/94)) ([892f317](https://github.com/limrun-inc/go-sdk/commit/892f3170090eac2fcda74f58ada67bc906b5c650))


### Bug Fixes

* offer Windows instances in one size, 4c15g ([#98](https://github.com/limrun-inc/go-sdk/issues/98)) ([98d81ff](https://github.com/limrun-inc/go-sdk/commit/98d81ff92581370e7fd4b9e4e9dc2efd849c498c))

## [0.21.2](https://github.com/limrun-inc/go-sdk/compare/v0.21.1...v0.21.2) (2026-12-09)


### Features

* name an Xcode instance at create ([#84](https://github.com/limrun-inc/go-sdk/issues/84)) ([0aa699c](https://github.com/limrun-inc/go-sdk/commit/0aa699cf9c3aaf9b0c461dffae9e97c45600c1e0))
* Windows instances ([#83](https://github.com/limrun-inc/go-sdk/issues/83)) ([3f849cb](https://github.com/limrun-inc/go-sdk/commit/3f849cb039f5deb4fccdbb4b2ba8fdafc49f56db))


### Chores

* release 0.21.2 ([#100](https://github.com/limrun-inc/go-sdk/issues/100)) ([85819c4](https://github.com/limrun-inc/go-sdk/commit/85819c492af04ec1f850fb5810d2fb7a4f6e5e07))


### Documentation

* add a cover image to the README ([#78](https://github.com/limrun-inc/go-sdk/issues/78)) ([ee92ece](https://github.com/limrun-inc/go-sdk/commit/ee92ece337b71211a0fa672c167cf27e7d1ce499))

## [0.21.1](https://github.com/limrun-inc/go-sdk/compare/v0.21.0...v0.21.1) (2026-12-07)


### Features

* **macos:** read and act on a Mac's element tree ([#85](https://github.com/limrun-inc/go-sdk/issues/85)) ([10ec3b6](https://github.com/limrun-inc/go-sdk/commit/10ec3b634ce706a28c430bcd2ff094e919f5f2fa))


### Chores

* release 0.21.1 ([#96](https://github.com/limrun-inc/go-sdk/issues/96)) ([f965fe3](https://github.com/limrun-inc/go-sdk/commit/f965fe39340007cb983fbfb914a18da2ff6432f4))

## [0.21.0](https://github.com/limrun-inc/go-sdk/compare/v0.20.0...v0.21.0) (2026-12-07)


### Features

* macOS egress headers on the running instance, and header secrets ([#66](https://github.com/limrun-inc/go-sdk/issues/66)) ([234fec1](https://github.com/limrun-inc/go-sdk/commit/234fec16fc3c06f205b2d07065d5911a77987fe3))
* name a private tunnel on Xcode instances ([#92](https://github.com/limrun-inc/go-sdk/issues/92)) ([4e5ef26](https://github.com/limrun-inc/go-sdk/commit/4e5ef26a6421be627f77c849a913b0adc8efe59a))


### Bug Fixes

* **deps:** require Go 1.26 and update x/net and x/text ([#91](https://github.com/limrun-inc/go-sdk/issues/91)) ([2b2e89f](https://github.com/limrun-inc/go-sdk/commit/2b2e89f8e276f766fab2bebf73b3213f60fa2536))


### Chores

* annotate gosec findings that are safe in context ([#93](https://github.com/limrun-inc/go-sdk/issues/93)) ([6626b2b](https://github.com/limrun-inc/go-sdk/commit/6626b2b0c3b0f021e04ffbcf4e87f0480c77b1cd))
* scope code scanning to shipped code and patch x/net and x/text ([#87](https://github.com/limrun-inc/go-sdk/issues/87)) ([4e7077e](https://github.com/limrun-inc/go-sdk/commit/4e7077ebbda60c03d9e797a521dea70a98df8ddf))

## [0.20.0](https://github.com/limrun-inc/go-sdk/compare/v0.19.0...v0.20.0) (2026-12-05)


### Features

* **macos:** grant and revoke guest privacy permissions with SetPermissions ([#80](https://github.com/limrun-inc/go-sdk/issues/80)) ([e53e95d](https://github.com/limrun-inc/go-sdk/commit/e53e95d9deb5feae13cb2517f5d62408a292f6ae))

## [0.19.0](https://github.com/limrun-inc/go-sdk/compare/v0.18.0...v0.19.0) (2026-12-05)


### Features

* name a private tunnel on Gradle instances ([#77](https://github.com/limrun-inc/go-sdk/issues/77)) ([0944195](https://github.com/limrun-inc/go-sdk/commit/094419505c1f2210c7dabff27f98a54d1a9f45bf))

## [0.18.0](https://github.com/limrun-inc/go-sdk/compare/v0.17.0...v0.18.0) (2026-12-04)


### Features

* follow snapshot restores over the instance's status stream ([#72](https://github.com/limrun-inc/go-sdk/issues/72)) ([49407ef](https://github.com/limrun-inc/go-sdk/commit/49407efecbfe9d92ccd9e7266a2376a5615ca155))
* **macos:** answer the guest's password prompt with AcceptAuthDialog ([#79](https://github.com/limrun-inc/go-sdk/issues/79)) ([2eba133](https://github.com/limrun-inc/go-sdk/commit/2eba1334fe8371fed4051df84e28e817c2fa7e3f))
* **macos:** exclude paths from a disk snapshot save ([#74](https://github.com/limrun-inc/go-sdk/issues/74)) ([1c4f1ff](https://github.com/limrun-inc/go-sdk/commit/1c4f1ff4b96779dcd2c2f5c40e4b7fda71d25e3a))


### Chores

* remove leftover Stainless references ([#67](https://github.com/limrun-inc/go-sdk/issues/67)) ([778fcc3](https://github.com/limrun-inc/go-sdk/commit/778fcc3d006ef6a6316d0f90537e216303bb9c7e))

## [0.17.0](https://github.com/limrun-inc/go-sdk/compare/v0.16.0...v0.17.0) (2026-12-02)


### Features

* **assets:** accept the macos platform ([#61](https://github.com/limrun-inc/go-sdk/issues/61)) ([68ff796](https://github.com/limrun-inc/go-sdk/commit/68ff796bd52049ffde328b5330999e6c4d80f88a))
* save app performance samples as performance captures on Android and iOS ([#65](https://github.com/limrun-inc/go-sdk/issues/65)) ([86cb8dd](https://github.com/limrun-inc/go-sdk/commit/86cb8dd43c58e1427bb7a4e39d6fbbe8cd060de7))

## [0.16.0](https://github.com/limrun-inc/go-sdk/compare/v0.15.0...v0.16.0) (2026-11-30)


### Features

* **android:** stream app performance samples ([#59](https://github.com/limrun-inc/go-sdk/issues/59)) ([31deb32](https://github.com/limrun-inc/go-sdk/commit/31deb3247b72ffaad57942f52d6714507710b02e))
* **macos:** install Mac apps on a running instance ([#58](https://github.com/limrun-inc/go-sdk/issues/58)) ([689a104](https://github.com/limrun-inc/go-sdk/commit/689a104e69c64439096e22cf971cbcb5a12980bb))

## [0.15.0](https://github.com/limrun-inc/go-sdk/compare/v0.14.0...v0.15.0) (2026-11-30)


### Features

* **android:** add speaker recording and screen audio options ([#54](https://github.com/limrun-inc/go-sdk/issues/54)) ([abd5df4](https://github.com/limrun-inc/go-sdk/commit/abd5df4ece4fc5c13352d7033a633a44a2c2c9d5))
* **macos:** send macOS commands over the signaling WebSocket ([#46](https://github.com/limrun-inc/go-sdk/issues/46)) ([e5f2ff8](https://github.com/limrun-inc/go-sdk/commit/e5f2ff889a5c8931f15c91a44d6915a918054d01))
* **macos:** sync folders and push, pull, list and delete guest files ([#57](https://github.com/limrun-inc/go-sdk/issues/57)) ([00fd59f](https://github.com/limrun-inc/go-sdk/commit/00fd59fcedd3c31358b3dd2763b370e11b63292f))
* **xcode:** add the hot reload build option ([#52](https://github.com/limrun-inc/go-sdk/issues/52)) ([f99b71c](https://github.com/limrun-inc/go-sdk/commit/f99b71caaf2e0fa1c36ed6576da71d185f583f60))
* **xcode:** attach a macOS instance to an Xcode client ([#51](https://github.com/limrun-inc/go-sdk/issues/51)) ([be381a4](https://github.com/limrun-inc/go-sdk/commit/be381a4dbd3e68ee97a180aa9cbe4c75a56a074d))
* **xcode:** hot reload Mac apps on an attached macOS instance ([#55](https://github.com/limrun-inc/go-sdk/issues/55)) ([2c418c5](https://github.com/limrun-inc/go-sdk/commit/2c418c5474165fac5762c4571e49afa1091e5327))


### Bug Fixes

* **xcode:** sync a project into the same folder from every worktree ([#47](https://github.com/limrun-inc/go-sdk/issues/47)) ([80779f7](https://github.com/limrun-inc/go-sdk/commit/80779f7de7d7854a85dc51d6a31dc2c440b249f4))


### Build System

* accept store credentials as secret references ([#56](https://github.com/limrun-inc/go-sdk/issues/56)) ([50e4c8c](https://github.com/limrun-inc/go-sdk/commit/50e4c8c12eb53167ddac301ff08ad45d3312c637))

## [0.14.0](https://github.com/limrun-inc/go-sdk/compare/v0.13.1...v0.14.0) (2026-11-26)


### Features

* **ios:** element tree source, idle wait, focused element and command error codes ([#44](https://github.com/limrun-inc/go-sdk/issues/44)) ([0987e3f](https://github.com/limrun-inc/go-sdk/commit/0987e3f0128e913f3d6494e6de381592be2a130f))

## [0.13.1](https://github.com/limrun-inc/go-sdk/compare/v0.13.0...v0.13.1) (2026-11-25)


### Features

* add support ticket creation ([#33](https://github.com/limrun-inc/go-sdk/issues/33)) ([718c6e1](https://github.com/limrun-inc/go-sdk/commit/718c6e17da8c58d28e51b9951b67599bad899223))
* macOS instances ([#40](https://github.com/limrun-inc/go-sdk/issues/40)) ([d63ae7a](https://github.com/limrun-inc/go-sdk/commit/d63ae7a7c7a5e431290274481d810adc246a2516))


### Chores

* release 0.13.1 as a patch ([#45](https://github.com/limrun-inc/go-sdk/issues/45)) ([142f6ce](https://github.com/limrun-inc/go-sdk/commit/142f6ce40268c1f770156bb9551fab77f210533f))

## [0.13.0](https://github.com/limrun-inc/go-sdk/compare/v0.12.0...v0.13.0) (2026-11-23)


### Features

* **ios:** drive a remote simulator with Argent through StartArgentBridge ([#37](https://github.com/limrun-inc/go-sdk/issues/37)) ([5e276ab](https://github.com/limrun-inc/go-sdk/commit/5e276ab42c04f6f518d03090a839960dae2807e3))

## 0.12.0 (2026-11-23)

Full Changelog: [v0.11.1...v0.12.0](https://github.com/limrun-inc/go-sdk/compare/v0.11.1...v0.12.0)

### Features

* Add Gradle disk snapshots. `GradleInstanceNewParamsSpec.Snapshot` restores a saved build state after assignment and saves it at termination. `GradleInstances` gains `GetSnapshot`, `BindSnapshotKey` and `FollowSnapshot`, `FollowGradleSnapshot` follows a restore or save on its own, and the `GradleSnapshots` service lists, reads and deletes saved snapshots ([#32](https://github.com/limrun-inc/go-sdk/pull/32)).

## 0.11.1 (2026-11-15)

Full Changelog: [v0.11.0...v0.11.1](https://github.com/limrun-inc/go-sdk/compare/v0.11.0...v0.11.1)

### Features

* Add `InstallAppByName` for iOS and Android. The instance fetches the named asset using its delegated asset read permission, so callers do not need to obtain a signed download URL ([#26](https://github.com/limrun-inc/go-sdk/pull/26)).

### Bug Fixes

* Correlate Android asset replies by request ID so concurrent installs and late replies cannot complete the wrong request. Preserve URL-based reply matching for older servers ([#26](https://github.com/limrun-inc/go-sdk/pull/26)).

## 0.11.0 (2026-11-12)

Full Changelog: [v0.10.0...v0.11.0](https://github.com/limrun-inc/go-sdk/compare/v0.10.0...v0.11.0)

### Features

* Add the `terminating` instance state for Android, iOS, Xcode, and Gradle instances deleted while their region is unavailable, plus the optional `metadata.terminatingAt` billing cutoff. `terminationReason` is now present in both `terminating` and `terminated`, and `CapacityTimeout` is documented as a reason. Callers that switch on `status.state` should handle `terminating` ([d7ac43b](https://github.com/limrun-inc/go-sdk/commit/d7ac43b))
* Add `WithWebSocketDialer` for iOS, Android, and build clients, and accept a dialer in standalone tunnels and connectors, so callers can enforce SSRF/address policies on every WebSocket connection and reconnection ([33432f2](https://github.com/limrun-inc/go-sdk/commit/33432f2))

## 0.10.0 (2026-11-09)

Full Changelog: [v0.9.0...v0.10.0](https://github.com/limrun-inc/go-sdk/compare/v0.9.0...v0.10.0)

### Compatibility

* Raise the minimum supported Go version from 1.22 to **1.25** to adopt patched compression, networking, and text dependencies. Use a currently supported Go release with the latest security patches for production builds.

### Features

* Bring the Go SDK's instance clients and helpers in line with TypeScript SDK v0.69.1, including app monitoring with crash and hang details, app logs, iOS syslog, and Android logcat streams.
* Add simulator and emulator controls, accessibility helpers, file transfer, screenshots, recording, and network tunnels with HTTP inspection and HAR output.
* Add Xcode and Gradle sandbox clients, remote execution and build-log streaming, incremental folder sync, and RBE lifecycle and tunnel helpers.
* Add access-token, analytics, Xcode/Gradle instance, and snapshot services, plus the corresponding asset and instance API fields.
* Use the same embedded xdelta3 WebAssembly encoder as TypeScript for incremental sync; SDK users do not need cgo or a separately installed xdelta binary.
* Add self-contained Go equivalents of all 18 TypeScript example scenarios, including app monitoring, Appium, Playwright, fullstack applications, device installation, and store publishing.

### Bug Fixes

* Stream asset checksums and uploads with bounded buffers, accept successful HTTP 2xx responses, and preserve progress reporting and redirect replay.
* Preserve zero-valued location coordinates and correct late-detach process completion behavior.
* Preserve WebSocket handshake status classification and retry behavior.
* Update Brotli, Zstandard, IDNA, and Unicode-normalization dependencies for reported security fixes.

### Known Limitations

* Live validation reproduced iOS destination-tunnel unavailability, Android inspected-forwarding failures, and missing Safari system-app exit notifications in both Go and TypeScript. These service behaviors remain unresolved; custom-app monitoring and uninspected Android forwarding passed.
* The device-install and publish-to-stores example backends retain caller-selected filesystem paths. Security review of that behavior remains open; these are local development examples with an unauthenticated loopback API and a separately authenticated webhook listener.

## 0.9.0 (2026-02-11)

Full Changelog: [v0.8.0...v0.9.0](https://github.com/limrun-inc/go-sdk/compare/v0.8.0...v0.9.0)

### Features

* **api:** add displayName to asset ([0e158a0](https://github.com/limrun-inc/go-sdk/commit/0e158a0c6d8000bd2e44a77f57c81e4163a81acb))
* **api:** add ios sandbox properties and app store for assets ([1c50018](https://github.com/limrun-inc/go-sdk/commit/1c50018ee90ac3922b70d3b3232ce218f55b6504))
* **api:** add optional os field to assets ([eb6f431](https://github.com/limrun-inc/go-sdk/commit/eb6f431684382700dc16b5e2093f12929aadb110))
* **api:** add status.mcpUrl for ios ([f606eec](https://github.com/limrun-inc/go-sdk/commit/f606eec9377b1f834b447663c5a8cb0726e24f27))
* **client:** add a convenient param.SetJSON helper ([da032fb](https://github.com/limrun-inc/go-sdk/commit/da032fbc4cd28b32dfb98acdd5316ed8e863b39b))


### Bug Fixes

* **docs:** add missing pointer prefix to api.md return types ([f1f6ed6](https://github.com/limrun-inc/go-sdk/commit/f1f6ed6744f3ccd6ca25be3cc56e9e5725e3b95d))
* **encoder:** correctly serialize NullStruct ([80cb5d8](https://github.com/limrun-inc/go-sdk/commit/80cb5d87f4c1945654e0e648e98a6a635f76a731))
* skip usage tests that don't work with Prism ([bfca4af](https://github.com/limrun-inc/go-sdk/commit/bfca4af9a3431b9cfa12c290b4dd3634dccb3e6a))


### Chores

* add float64 to valid types for RegisterFieldValidator ([04f66e5](https://github.com/limrun-inc/go-sdk/commit/04f66e5a22b0ff782201bc5b0555e792a09ff3d0))
* **internal:** update `actions/checkout` version ([604a7bc](https://github.com/limrun-inc/go-sdk/commit/604a7bc474b13c1058941c17bb20f43206e2cf2d))


### Documentation

* add more examples ([32ab661](https://github.com/limrun-inc/go-sdk/commit/32ab661cfa367a8d6a313d8fbde232ba3c7b3853))

## 0.8.0 (2025-12-15)

Full Changelog: [v0.7.0...v0.8.0](https://github.com/limrun-inc/go-sdk/compare/v0.7.0...v0.8.0)

### Features

* **api:** add android sandbox api ([1ebbc62](https://github.com/limrun-inc/go-sdk/commit/1ebbc6211465635a7e06d2caf45179cd511fd4a0))
* **api:** add asset type configuration with chrome flag ([f0259ce](https://github.com/limrun-inc/go-sdk/commit/f0259ce84f1d4146ba8c86851924895cd56e69e9))
* **api:** add the optional errorMessage field in status ([75f6be0](https://github.com/limrun-inc/go-sdk/commit/75f6be0d675d917bd28b909d724222e616cfc216))
* **api:** make chromeFlag enum with supported value ([4bd9879](https://github.com/limrun-inc/go-sdk/commit/4bd9879a8b02f431fed31bcc00460116efcec01d))
* **api:** manual updates ([4d9e4be](https://github.com/limrun-inc/go-sdk/commit/4d9e4be4bfd16aaf4f6da39fa8ad3c4801602f30))
* **api:** manual updates ([ca417f1](https://github.com/limrun-inc/go-sdk/commit/ca417f1298add1f830e5c982d8a71d64c0a99c1b))
* **encoder:** support bracket encoding form-data object members ([5964857](https://github.com/limrun-inc/go-sdk/commit/596485735b8895a73364bb2ed779da9fb4d54a16))


### Bug Fixes

* **client:** correctly specify Accept header with */* instead of empty ([42d4d55](https://github.com/limrun-inc/go-sdk/commit/42d4d5577655d9f2f96b4cc590ded1b3ea698244))
* **mcp:** correct code tool API endpoint ([64ecd45](https://github.com/limrun-inc/go-sdk/commit/64ecd45b9797ae6d15a32f4864fe37bb37aed4ec))
* rename param to avoid collision ([8023146](https://github.com/limrun-inc/go-sdk/commit/8023146858cfc83bd8eb435b93931b82c40522a3))


### Chores

* bump gjson version ([978c3d9](https://github.com/limrun-inc/go-sdk/commit/978c3d93de6cb43297a70bf2164ff5d9313e64ad))
* elide duplicate aliases ([bbaa5e7](https://github.com/limrun-inc/go-sdk/commit/bbaa5e739978a9b2b93642fd96412e21bed69c34))
* **internal:** codegen related update ([d92de46](https://github.com/limrun-inc/go-sdk/commit/d92de46bdfe93470baee5c04109f88f6c3997779))

## 0.7.0 (2025-11-11)

Full Changelog: [v0.6.0...v0.7.0](https://github.com/limrun-inc/go-sdk/compare/v0.6.0...v0.7.0)

### Features

* **api:** add assetId as asset source kind ([56c0220](https://github.com/limrun-inc/go-sdk/commit/56c0220d990c5c6a3d0704b0fa3b07e18ea43c56))
* **api:** add reuseIfExists to creation endpoint ([dfb5f86](https://github.com/limrun-inc/go-sdk/commit/dfb5f865f4fd1477cfddb922d65a6e7e9b0f50b0))
* **api:** update to use LIM_API_KEY instead of LIM_TOKEN ([0e5edaf](https://github.com/limrun-inc/go-sdk/commit/0e5edaf3346ce21c452337d8ff50d4c77787d7e9))

## 0.6.0 (2025-11-07)

Full Changelog: [v0.5.3...v0.6.0](https://github.com/limrun-inc/go-sdk/compare/v0.5.3...v0.6.0)

### Features

* **api:** add comma-separated state for multi-state listings ([983dbdc](https://github.com/limrun-inc/go-sdk/commit/983dbdcf3ba96ddd67612722f556b8bc5c38b600))
* **api:** add pagination for ios instances and assets as well ([ab0138c](https://github.com/limrun-inc/go-sdk/commit/ab0138ceca7c164dc08c2cb0d7487ddd35fdf3ee))
* **api:** add pagination to asset spec ([d32b77e](https://github.com/limrun-inc/go-sdk/commit/d32b77e501a2e12abbba5cab2fe0fa25a70f7b40))
* **api:** disable pagination for assets ([3007624](https://github.com/limrun-inc/go-sdk/commit/3007624de08e4813a3e753ed8a0c21b156d4b02f))
* **api:** enable pagination for android_instances ([f71655b](https://github.com/limrun-inc/go-sdk/commit/f71655b56deace52b8d0232f87f849b48bbd13eb))
* **api:** manual updates ([cf32b69](https://github.com/limrun-inc/go-sdk/commit/cf32b69d76451d1218e399d1ad7ae302f0848a06))
* **api:** manual updates ([daadc36](https://github.com/limrun-inc/go-sdk/commit/daadc3629072b1492e0509aaa36921e9a949f2b3))
* **api:** move pagination prop to openapi ([fb183b2](https://github.com/limrun-inc/go-sdk/commit/fb183b26d51dc2fdb5069c8ce013e61e07b09e94))
* **api:** regenerate new pagination fields ([c5c72bc](https://github.com/limrun-inc/go-sdk/commit/c5c72bc447f7ca7b7f2b894ae1fd72b631c97faf))
* **api:** update comment ([4a27752](https://github.com/limrun-inc/go-sdk/commit/4a277525beb8fa3a4c69b2af99b50c7055d62ce6))

## 0.5.3 (2025-11-05)

Full Changelog: [v0.5.2...v0.5.3](https://github.com/limrun-inc/go-sdk/compare/v0.5.2...v0.5.3)

### Features

* **api:** add asset deletion endpoint ([51f1b6b](https://github.com/limrun-inc/go-sdk/commit/51f1b6bf509fb68b4f3b36a7794d0cfc0c09784c))
* **api:** add the assigned state to both android and ios instance states ([b22d05e](https://github.com/limrun-inc/go-sdk/commit/b22d05ecade6f01d03020749d18fc4219b4f5c67))

## 0.5.2 (2025-11-04)

Full Changelog: [v0.5.1...v0.5.2](https://github.com/limrun-inc/go-sdk/compare/v0.5.1...v0.5.2)

### Features

* **api:** add launchMode to iOS asset object ([3e7e52b](https://github.com/limrun-inc/go-sdk/commit/3e7e52b60cc97437bd899a2006c5812dda7cb2f7))


### Chores

* **internal:** grammar fix (it's -&gt; its) ([9a41dcc](https://github.com/limrun-inc/go-sdk/commit/9a41dccda01041b8b3a50b64ccae6d7081abbc21))

## 0.5.1 (2025-10-31)

Full Changelog: [v0.5.0...v0.5.1](https://github.com/limrun-inc/go-sdk/compare/v0.5.0...v0.5.1)

### Features

* **api:** add ios port-forward endpoint url to return type ([0f1451f](https://github.com/limrun-inc/go-sdk/commit/0f1451f44876562d5f97addeca510f583ec4e38b))

## 0.5.0 (2025-10-29)

Full Changelog: [v0.4.2...v0.5.0](https://github.com/limrun-inc/go-sdk/compare/v0.4.2...v0.5.0)

### Features

* **api:** add explicit pagination fields ([ccfb77f](https://github.com/limrun-inc/go-sdk/commit/ccfb77fa7038030fa35b659e0d6861b43c61b88e))
* **api:** add os version clue ([0e1ab7f](https://github.com/limrun-inc/go-sdk/commit/0e1ab7f71dd62915731e152f5575d66d0abddc5e))
* **api:** limit pagination only to limit parameter temporarily ([aed4f11](https://github.com/limrun-inc/go-sdk/commit/aed4f11700c1456717167957204d75f141a15fc2))
* **api:** manual updates ([580e699](https://github.com/limrun-inc/go-sdk/commit/580e6999ce131e268ef52873e0dc0ce96562f205))
* **api:** manual updates ([8ef0cf6](https://github.com/limrun-inc/go-sdk/commit/8ef0cf67956a19b44952347e759be2b940429974))
* **api:** mark public urls as required ([ae0cb78](https://github.com/limrun-inc/go-sdk/commit/ae0cb78284cd5f52565bdc5974746cb2c65e4692))
* **api:** os version description to show possible values ([3801b23](https://github.com/limrun-inc/go-sdk/commit/3801b232cc406d3dfc1fcad6262295dcf47d410a))
* **api:** osVersion clue is available only in Android yet ([a2be626](https://github.com/limrun-inc/go-sdk/commit/a2be626adc9f9d1121797748def9eb415b2bdefa))
* **api:** remaining pieces of pagionation removed temporarily ([4059c88](https://github.com/limrun-inc/go-sdk/commit/4059c88d7ca1adbf8c1cf843a476ae8f4b17366a))
* **api:** revert api change ([ed7f2a6](https://github.com/limrun-inc/go-sdk/commit/ed7f2a65dc8a35851128b869282259615dcf7020))
* **api:** update assets and ios_instances endpoints with pagination ([ddd136b](https://github.com/limrun-inc/go-sdk/commit/ddd136bfe89fb384fca499c0a622e3712c2002d2))
* **api:** update stainless schema for pagination ([e53151e](https://github.com/limrun-inc/go-sdk/commit/e53151e9a6f895d40eb454d0c899b3b2b7dde47a))

## 0.4.2 (2025-10-06)

Full Changelog: [v0.4.1...v0.4.2](https://github.com/limrun-inc/go-sdk/compare/v0.4.1...v0.4.2)

### Features

* **api:** add the new multiple apk installation options ([0d3233b](https://github.com/limrun-inc/go-sdk/commit/0d3233b091b86a923ef572889ac917ac91b2b337))


### Bug Fixes

* bugfix for setting JSON keys with special characters ([a47cddf](https://github.com/limrun-inc/go-sdk/commit/a47cddfbe787d753c8d703e01e51f3acb167afae))
* use slices.Concat instead of sometimes modifying r.Options ([d28471e](https://github.com/limrun-inc/go-sdk/commit/d28471ee3e1133033e2a60656e86e8578d88fcf8))


### Chores

* bump minimum go version to 1.22 ([6118da1](https://github.com/limrun-inc/go-sdk/commit/6118da1a28b0abfd775ba62b928c70e88f4a5992))
* do not install brew dependencies in ./scripts/bootstrap by default ([46d3bb2](https://github.com/limrun-inc/go-sdk/commit/46d3bb2dc3f056d9764fb910ef8454ec19d9dab2))
* update more docs for 1.22 ([cfda39e](https://github.com/limrun-inc/go-sdk/commit/cfda39eabdfa379f8c7323b266e36cffcccca252))

## 0.4.1 (2025-09-18)

Full Changelog: [v0.4.0...v0.4.1](https://github.com/limrun-inc/go-sdk/compare/v0.4.0...v0.4.1)

## 0.4.0 (2025-09-12)

Full Changelog: [v0.3.0...v0.4.0](https://github.com/limrun-inc/go-sdk/compare/v0.3.0...v0.4.0)

### Features

* **api:** manual updates ([6d1a15b](https://github.com/limrun-inc/go-sdk/commit/6d1a15b4f6306f1aa3b0141d127c9e5b936fd863))
* **api:** manual updates ([d48432f](https://github.com/limrun-inc/go-sdk/commit/d48432ffefbe7deb632923ae9f7d2366c2ce2a1e))

## 0.3.0 (2025-09-11)

Full Changelog: [v0.2.0...v0.3.0](https://github.com/limrun-inc/go-sdk/compare/v0.2.0...v0.3.0)

### Features

* **api:** add typescript ([cf4d01c](https://github.com/limrun-inc/go-sdk/commit/cf4d01c86ff162864e552a50174f1179a9ac5fa4))
* **api:** remove md5filter from list assets ([b2cbdde](https://github.com/limrun-inc/go-sdk/commit/b2cbdde31120941ed20885d219c5682f45b306d6))
* **api:** rename retrieve to get ([ba13401](https://github.com/limrun-inc/go-sdk/commit/ba13401c798500501c30eb4fdd035c275e7b901a))

## 0.2.0 (2025-09-08)

Full Changelog: [v0.1.0...v0.2.0](https://github.com/limrun-inc/go-sdk/compare/v0.1.0...v0.2.0)

### Features

* **assets:** add getOrUpload method and example ([1debc0c](https://github.com/limrun-inc/go-sdk/commit/1debc0cae08deb62f7e9a5335f7b182d94b668b8))
* **assets:** rename create to getOrCreate ([2df7ff5](https://github.com/limrun-inc/go-sdk/commit/2df7ff5817290e496f848bcc8ad0c0dd1a8732b1))
* **examples:** add server example ([0d5b692](https://github.com/limrun-inc/go-sdk/commit/0d5b692334b3b3da0bc4351d4ccbc7c3a0584946))
* **tunnel:** add tunnel package and example ([4e84071](https://github.com/limrun-inc/go-sdk/commit/4e840719bdc54e0d15d96e7ba0857f2cc2b8f5a4))

## 0.1.0 (2025-09-08)

Full Changelog: [v0.0.1...v0.1.0](https://github.com/limrun-inc/go-sdk/compare/v0.0.1...v0.1.0)

### Features

* **api:** manual updates ([e66fbf6](https://github.com/limrun-inc/go-sdk/commit/e66fbf665558ec3fb1cf52ed2d02630bd6807617))
* **api:** manual updates ([41c8d8a](https://github.com/limrun-inc/go-sdk/commit/41c8d8a105dbd196270fec13d72348a57ea84c2b))


### Chores

* update SDK settings ([e1fe11c](https://github.com/limrun-inc/go-sdk/commit/e1fe11c0ac894be47fba0aeed7106bdd13c92b57))
