# StatHop advanced setup

[User guide](../README.md)

## Linux desktop setup

Choose the Linux **x64** or **ARM64** archive for your processor and extract it. Open Terminal in that folder from your desktop session.

```sh
./stathop
```

StatHop opens a page in your browser. If the browser did not open, paste the full `127.0.0.1` address from Terminal into it, including the part after `#`.

These packages add parts of StatHop. The names are those of Debian and Ubuntu.

| Package | What it is for |
| --- | --- |
| `gstreamer1.0-pipewire`, `gstreamer1.0-tools` | See the screen on Wayland |
| `wl-clipboard` | Type letters such as ư and copy files on Wayland |
| `pulseaudio-utils` | Volume and microphone, also with PipeWire |
| `libnotify-bin` | Alerts |
| `librsvg2-bin` | Icons of some apps |
| `openssh-client` | Data of a VPS |

On Wayland, StatHop needs the RemoteDesktop portal of the desktop, which GNOME and KDE Plasma have. Sway and other wlroots desktops do not have it yet, so there a phone cannot type or move the mouse. On X11 nothing else is needed.

GNOME shows the icon in the panel only with the AppIndicator extension, which Ubuntu includes. Starting StatHop again also opens its page.

## Optional workflows

### Correct dictionary terms

On your phone, open **Settings → Vietnamese–English vocabulary**. Enter one correction per line, such as `type script => TypeScript`, and save. StatHop shows suggestions before you send. Tap **Apply suggestions** if the text looks right. Clear the list and save to turn off suggestions. The dictionary is saved for the current StatHop address in that browser.

### Translate before typing

By default, **Output language** is set to **Original**. To add output languages, run LibreTranslate on the same computer at `127.0.0.1:5700`. This Docker example loads English and Vietnamese.

```sh
docker run --rm -p 127.0.0.1:5700:5000 -e LT_LOAD_ONLY=en,vi -v stathop-libretranslate-models:/home/libretranslate/.local libretranslate/libretranslate:v1.9.6
```

When the models are ready, choose a language under **Output language** in the Windows window or desktop control panel. To load Japanese as well, stop the existing container, use `LT_LOAD_ONLY=en,vi,ja` with the same volume, and set `LT_UPDATE_MODELS=true` for the model update. If the typing target changes while translating, click the intended field again and use **Retry** on your phone. [LibreTranslate setup](https://docs.libretranslate.com/guides/installation/)

### Share selected text from another app

On a paired phone, open **Settings → Set up sending from other apps → Show connection details**. Keep the link and authorization value private. They end with the session, unless you switch on **Keep a lasting code**. That code still works after the session ends or StatHop restarts. Switch it off to end it, or on again for a new one. Over HTTP, someone who can watch the network could take the code, so use it only on a network you trust.

**Android.** Install the [Android companion APK](#build-the-android-companion), copy the connection link from the paired page, and save it in the companion. Select text in an Android app and choose **Send to StatHop** from the selection or Share menu. Before sending, click the destination field on the computer.

**iPhone.** The paired page shows the URL, authorization value, and steps for building a shortcut. Create a shortcut called **Send to StatHop** and enable **Show in Share Sheet** for **Text** input. Add these actions in order.

1. Add two **Text** actions. Put the StatHop URL in one and the full authorization value, including `Bearer`, in the other.
2. Add **Get Contents of URL** with the first value as the URL. Choose `POST` and set the `Authorization` header to the second value. In the JSON body, set the text field `text` to **Shortcut Input**.
3. Read `message` or `messageEn` from the result using **Get Dictionary Value** and display it with **Show Notification**.
4. Read `receipt` from the same result. If it has a value, send a second `POST` to the same URL with the same header and the JSON text field `confirm` set to that receipt.

To use the shortcut, click the destination field on your computer, then select text on the phone and choose **Share → Send to StatHop**. Without a lasting code, update the two Text values with fresh connection details after the PC issues a new session. [Share a shortcut from another app](https://support.apple.com/guide/shortcuts/run-a-shortcut-from-another-app-apd163eb9f95/ios) · [Make an API request in Shortcuts](https://support.apple.com/guide/shortcuts/apd58d46713f/ios)

### Dictate with an iPhone shortcut

One press on the iPhone, speak, and the words appear at the cursor of the computer. The StatHop page does not have to be open, and it works over HTTP. Switch on **Keep a lasting code** as described above, then create a shortcut called **Dictate to StatHop** with these actions.

1. **Dictate Text.** Choose the language and stop listening after a pause.
2. **Get Contents of URL.** Paste the dictation URL, which ends in `/api/share/dictation`. Choose `POST` and set the `Authorization` header to the full authorization value, including `Bearer`. In the JSON body, set the text field `text` to **Dictated Text** and type a space after it, so that the next sentence does not touch this one.
3. **Get Dictionary Value** for `message` or `messageEn`, then **Show Notification**. It tells you when no text field is active on the computer.

Assign the shortcut to the Action button, to Back Tap or to the Home Screen. iOS turns your voice into text and StatHop only receives the words. There is no draft to check, so use **Text** on the page for text that has to be exact.

### Manage Windows connections and files

- Use **Connection settings** to set the next QR session to one, eight, or 24 hours. Remembered phones can request a new session. Each QR code is single-use and expires after two minutes.
- Use **Optional HTTPS setup** if you already have a certificate and name that the phone trusts. To return to trusted-LAN HTTP, choose **Use local network QR** if shown.
- Rename a connected device with **Rename phone** in the tray. Windows can send to several selected phones at once.
- Use **Received file storage** in **Connection settings** to choose how the Windows app handles incoming files. **Show most recent file in Explorer** opens the last saved file's location.
- Photos sent from the phone support JPEG and PNG up to 20 MiB each. Supported documents are PDF, DOCX, XLSX, PPTX, CSV, TXT, and Markdown up to 50 MiB each. PC-to-phone sending allows 20 files per batch and up to 50 MiB per file.
- To open StatHop from Windows Search, right-click its tray icon and choose **Add to Start menu**. If you move the executable, run it from the new location and refresh that shortcut.

## Build from source

Install Git and Go 1.26 or later. On Windows, use an x64 Go toolchain and PowerShell 7.4 or later. The first build downloads the Go dependencies. [Git](https://git-scm.com/install/) · [Go](https://go.dev/doc/install) · [PowerShell](https://learn.microsoft.com/en-us/powershell/scripting/install/installing-powershell-on-windows)

```sh
git clone https://github.com/qthanhfc/StatHop.git
cd StatHop
```

### Build the Windows release

From the repository directory, run the script with the version label you want in the app.

```powershell
pwsh -File scripts/build.ps1 -Version v1.0.0-dev
```

The script prints the path to `dist/v1.0.0-dev/StatHop.exe` and builds `StatHop-v1.0.0-dev-windows-x64.zip` with a SHA-256 checksum. The version label identifies the build. The source comes from your current checkout.

### Build on macOS or Linux

```sh
CGO_ENABLED=0 go build -trimpath -o stathop ./cmd/stathop
./stathop
```

The public source builds a small version for these systems: it types text from the phone and receives photos and documents. On macOS, grant Accessibility access to the app the system lists. On Linux, that version types with `xdotool` on X11 or `wtype` on Wayland. To verify typing, put the caret in a local text editor, pair your phone, and send a test sentence.

### Build the Android companion

Install JDK 17, Android SDK Platform 36, and Android SDK Build-Tools 36.1.0. Use PowerShell 7.4 or later. [Android SDK Manager](https://developer.android.com/tools/sdkmanager)

```powershell
pwsh -File scripts/build-android.ps1
```

If needed, supply `-AndroidSdk` and `-Jdk` paths. The result is `dist/StatHop-Android-debug.apk`. Keep the signing key under `.build/android/` if you want to update a previous local build of the companion.

### Run tests and package a release

Run the Go and phone-page checks from the repository directory.

```sh
go test ./...
node internal/receiver/web/phone.test.mjs
```

The Windows build script also accepts `-Target macos-x64`, `-Target macos-arm64`, `-Target linux-x64`, or `-Target linux-arm64` to produce ZIPs and checksums. macOS packages contain a Finder-launchable app. GitHub Actions runs tests and builds the release targets when a version tag is pushed. A tag with a suffix, such as `v1.1.0-beta.1`, becomes a pre-release that only the Beta channel offers. Add release notes as `docs/releases/<tag>.md` before you push the tag.

### Sign a release for Update now

StatHop installs a new version by itself only when the ZIP for its system has a signature from a key in `internal/updates/release-keys.txt`. The private key stays on the maintainer's PC and never goes to GitHub, so access to the GitHub account alone is not enough to send an update to people. This is separate from a Windows digital signature.

1. Once, run `go run ./cmd/stathop-release key` and choose a password. It adds the public key to `release-keys.txt`, which belongs in the repository. Copy the private key it creates to a safe place outside this PC. **Without that file and its password you cannot sign, and everyone has to download the next version by hand.**
2. After GitHub Actions has published a tag, run `go run ./cmd/stathop-release sign v1.1.0`. It downloads the five published ZIPs, compares their SHA-256 and writes a `.sig` file for each.
3. Add these files to the release on GitHub. Until then, StatHop offers a normal download.

To change the key, add the new public key on another line and publish a version signed with the old key. Sign later versions with the new key. GitHub Actions refuses to publish a tag when `release-keys.txt` has no key.
